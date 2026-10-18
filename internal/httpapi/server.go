package httpapi

import (
	"context"
	"crypto/subtle"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"gomi-support/internal/auth"
	"gomi-support/internal/calendar"
	"gomi-support/internal/schedule"
	"gomi-support/internal/views"
	"gomi-support/internal/workflow"
)

type CalendarReader interface {
	Current(context.Context, time.Time) (calendar.Response, error)
}
type AuthStore interface {
	Login(context.Context, string, string, time.Time) (auth.Account, string, error)
	Session(context.Context, string, time.Time) (auth.Account, error)
	Logout(context.Context, string) error
}
type Options struct {
	DB           *sql.DB
	Auth         AuthStore
	Origins      []string
	SecureCookie bool
	StaticDir    string
	Now          func() time.Time
}

const cookieName = "gomi_session"

func New(reader CalendarReader, opts Options) http.Handler {
	if opts.Now == nil {
		opts.Now = time.Now
	}
	if opts.Auth == nil {
		opts.Auth = auth.Store{DB: opts.DB}
	}
	store := views.Store{DB: opts.DB}
	allowed := map[string]bool{}
	for _, o := range opts.Origins {
		if o != "" {
			allowed[o] = true
		}
	}
	mux := http.NewServeMux()
	errResponse := func(w http.ResponseWriter, r *http.Request, err error) {
		var problem *workflow.Problem
		switch {
		case errors.As(err, &problem):
			writeError(w, r, problem.Status, "business_rule", problem.Message)
		case errors.Is(err, auth.ErrUnauthorized):
			writeError(w, r, 401, "unauthorized", "ログインしてください。")
		case errors.Is(err, sql.ErrNoRows):
			writeError(w, r, 404, "not_found", "対象が見つかりません。")
		default:
			logInternalError(r, w.Header().Get("X-Request-ID"), err)
			writeError(w, r, 503, "unavailable", "情報を取得できません。時間をおいて再度お試しください。")
		}
	}
	envelope := func(w http.ResponseWriter, key string, value any) {
		writeJSON(w, 200, map[string]any{key: value, "fetched_at": opts.Now().UTC()})
	}
	setCookie := func(w http.ResponseWriter, r *http.Request, token string, maxAge int) {
		http.SetCookie(w, &http.Cookie{Name: cookieName, Value: token, Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: opts.SecureCookie || r.TLS != nil, MaxAge: maxAge})
	}
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, 200, map[string]string{"status": "ok"}) })
	mux.HandleFunc("/api/v1/session", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" {
			if !allowed[r.Header.Get("Origin")] {
				writeError(w, r, 403, "origin_forbidden", "接続元が許可されていません。")
				return
			}
			if strings.Split(r.Header.Get("Content-Type"), ";")[0] != "application/json" {
				writeError(w, r, 400, "invalid_json", "JSON形式で送信してください。")
				return
			}
			var input struct {
				LoginName string `json:"login_name"`
				Password  string `json:"password"`
			}
			d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16*1024))
			d.DisallowUnknownFields()
			if err := d.Decode(&input); err != nil {
				writeError(w, r, 400, "invalid_json", "入力を読み取れません。")
				return
			}
			if d.Decode(&struct{}{}) != io.EOF {
				writeError(w, r, 400, "invalid_json", "入力を読み取れません。")
				return
			}
			if strings.TrimSpace(input.LoginName) == "" || len(input.LoginName) > 100 || len(input.Password) > 256 || len(input.Password) == 0 {
				writeError(w, r, 422, "invalid_input", "ログイン名とパスワードを確認してください。")
				return
			}
			a, token, err := opts.Auth.Login(r.Context(), input.LoginName, input.Password, opts.Now())
			if err != nil {
				errResponse(w, r, err)
				return
			}
			// Rotate the previous session on successful reauthentication.
			if old, e := r.Cookie(cookieName); e == nil {
				if err := opts.Auth.Logout(r.Context(), old.Value); err != nil {
					_ = opts.Auth.Logout(r.Context(), token)
					errResponse(w, r, err)
					return
				}
			}
			setCookie(w, r, token, int(auth.Lifetime.Seconds()))
			envelope(w, "data", map[string]any{"account": a, "csrf_token": auth.CSRF(token)})
			return
		}
		if r.Method != "GET" && r.Method != "DELETE" {
			writeError(w, r, 405, "method_not_allowed", "この操作は利用できません。")
			return
		}
		cookie, err := r.Cookie(cookieName)
		if err != nil {
			errResponse(w, r, auth.ErrUnauthorized)
			return
		}
		a, err := opts.Auth.Session(r.Context(), cookie.Value, opts.Now())
		if err != nil {
			errResponse(w, r, err)
			return
		}
		if r.Method == "DELETE" {
			if !allowed[r.Header.Get("Origin")] || subtle.ConstantTimeCompare([]byte(r.Header.Get("X-CSRF-Token")), []byte(auth.CSRF(cookie.Value))) != 1 {
				writeError(w, r, 403, "csrf_forbidden", "接続元または操作確認情報が不正です。")
				return
			}
			if err = opts.Auth.Logout(r.Context(), cookie.Value); err != nil {
				errResponse(w, r, err)
				return
			}
			setCookie(w, r, "", -1)
			envelope(w, "data", map[string]bool{"logged_out": true})
			return
		}
		envelope(w, "data", map[string]any{"account": a, "csrf_token": auth.CSRF(cookie.Value)})
	})
	protect := func(roles string, fn func(http.ResponseWriter, *http.Request, auth.Account)) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			cookie, err := r.Cookie(cookieName)
			if err != nil {
				errResponse(w, r, auth.ErrUnauthorized)
				return
			}
			a, err := opts.Auth.Session(r.Context(), cookie.Value, opts.Now())
			if err != nil {
				errResponse(w, r, err)
				return
			}
			if !strings.Contains(","+roles+",", ","+a.Role+",") {
				writeError(w, r, 403, "forbidden", "この操作は利用できません。")
				return
			}
			if r.Method != "GET" && r.Method != "HEAD" {
				if !allowed[r.Header.Get("Origin")] || subtle.ConstantTimeCompare([]byte(r.Header.Get("X-CSRF-Token")), []byte(auth.CSRF(cookie.Value))) != 1 {
					writeError(w, r, 403, "csrf_forbidden", "接続元または操作確認情報が不正です。")
					return
				}
			}
			fn(w, r, a)
		}
	}
	registerWorkflow(mux, opts, protect, errResponse, envelope)
	mux.HandleFunc("/api/v1/collection-rules", protect("desk", func(w http.ResponseWriter, r *http.Request, a auth.Account) {
		if r.Method != "GET" {
			writeError(w, r, 405, "method_not_allowed", "この操作は利用できません。")
			return
		}
		res, err := reader.Current(r.Context(), opts.Now())
		if err != nil {
			errResponse(w, r, err)
			return
		}
		writeJSON(w, 200, res)
	}))
	mux.HandleFunc("GET /api/v1/households", protect("desk", func(w http.ResponseWriter, r *http.Request, a auth.Account) {
		items, err := store.Households(r.Context(), a.ID, false, r.URL.Query().Get("q"))
		if err != nil {
			errResponse(w, r, err)
			return
		}
		plans, err := (schedule.Store{DB: opts.DB}).Plans(r.Context())
		if err != nil {
			errResponse(w, r, err)
			return
		}
		type Summary struct {
			views.HouseholdSummary
			NeedsReview bool `json:"needs_review"`
		}
		out := []Summary{}
		for _, h := range items {
			needs := false
			for _, p := range plans {
				if p.HouseholdID == h.ID && p.NeedsReview {
					needs = true
				}
			}
			out = append(out, Summary{h, needs})
		}
		envelope(w, "items", out)
	}))
	mux.HandleFunc("GET /api/v1/households/{id}", protect("desk", func(w http.ResponseWriter, r *http.Request, a auth.Account) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil || id < 1 {
			errResponse(w, r, sql.ErrNoRows)
			return
		}
		data, err := store.Household(r.Context(), id)
		if err != nil {
			errResponse(w, r, err)
			return
		}
		envelope(w, "data", data)
	}))
	mux.HandleFunc("GET /api/v1/visits", protect("desk,field", func(w http.ResponseWriter, r *http.Request, a auth.Account) {
		f := views.VisitFilter{Date: r.URL.Query().Get("date"), Waiting: r.URL.Query().Get("waiting")}
		parseID := func(key string) (int64, error) {
			raw := r.URL.Query().Get(key)
			if raw == "" {
				return 0, nil
			}
			id, err := strconv.ParseInt(raw, 10, 64)
			if err != nil || id < 1 {
				return 0, sql.ErrNoRows
			}
			return id, nil
		}
		var err error
		f.ID, err = parseID("id")
		if err != nil {
			errResponse(w, r, err)
			return
		}
		f.HouseholdID, err = parseID("household_id")
		if err != nil {
			errResponse(w, r, err)
			return
		}
		if f.Waiting != "" && f.Waiting != "pending" && f.Waiting != "undelivered" {
			writeError(w, r, 422, "invalid_filter", "対応待ちの条件が不正です。")
			return
		}
		if a.Role == "field" && (f.Waiting != "" || f.HouseholdID > 0) {
			writeError(w, r, 403, "forbidden", "この検索は利用できません。")
			return
		}
		if f.Date != "" {
			if _, err = time.Parse(time.DateOnly, f.Date); err != nil {
				writeError(w, r, 422, "invalid_date", "日付をYYYY-MM-DD形式で指定してください。")
				return
			}
		} else if a.Role == "field" || (f.Waiting == "" && f.HouseholdID == 0) {
			writeError(w, r, 422, "invalid_date", "日付を指定してください。")
			return
		}
		items, err := store.Visits(r.Context(), a.Role, a.ID, f, opts.Now())
		if err != nil {
			errResponse(w, r, err)
			return
		}
		envelope(w, "items", items)
	}))
	mux.HandleFunc("GET /api/v1/portal/households", protect("supporter", func(w http.ResponseWriter, r *http.Request, a auth.Account) {
		items, err := store.Households(r.Context(), a.ID, true, "")
		if err != nil {
			errResponse(w, r, err)
			return
		}
		envelope(w, "items", items)
	}))
	mux.HandleFunc("GET /api/v1/portal/households/{id}", protect("supporter", func(w http.ResponseWriter, r *http.Request, a auth.Account) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil || id < 1 {
			errResponse(w, r, sql.ErrNoRows)
			return
		}
		data, err := store.Portal(r.Context(), a.ID, id, opts.Now())
		if err != nil {
			errResponse(w, r, err)
			return
		}
		envelope(w, "data", data)
	}))
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			writeError(w, r, 404, "not_found", "対象が見つかりません。")
			return
		}
		if r.Method != "GET" && r.Method != "HEAD" {
			writeError(w, r, 405, "method_not_allowed", "この操作は利用できません。")
			return
		}
		if opts.StaticDir == "" {
			writeError(w, r, 404, "not_found", "対象が見つかりません。")
			return
		}
		path := filepath.Join(opts.StaticDir, filepath.FromSlash(strings.TrimPrefix(filepath.Clean("/"+r.URL.Path), "/")))
		if info, err := os.Stat(path); err == nil && !info.IsDir() {
			http.ServeFile(w, r, path)
			return
		}
		if filepath.Ext(r.URL.Path) != "" {
			writeError(w, r, 404, "not_found", "対象が見つかりません。")
			return
		}
		http.ServeFile(w, r, filepath.Join(opts.StaticDir, "index.html"))
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Request-ID", auth.Token()[:24])
		// A browser Origin on any request must be explicitly allowed. Same-origin GET may omit it.
		if origin := r.Header.Get("Origin"); origin != "" && !allowed[origin] {
			writeError(w, r, 403, "origin_forbidden", "接続元が許可されていません。")
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		mux.ServeHTTP(w, r.WithContext(ctx))
	})
}
func writeError(w http.ResponseWriter, r *http.Request, status int, code, message string) {
	writeJSON(w, status, map[string]string{"code": code, "message": message, "request_id": w.Header().Get("X-Request-ID")})
}
func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
