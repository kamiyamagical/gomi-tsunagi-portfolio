package httpapi

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"gomi-support/internal/auth"
	"gomi-support/internal/workflow"
	"io"
	"net/http"
	"strconv"
	"strings"
)

func body[T any](w http.ResponseWriter, r *http.Request) (T, error) {
	var in T
	if strings.Split(r.Header.Get("Content-Type"), ";")[0] != "application/json" {
		return in, &workflow.Problem{Status: 400, Message: "JSON形式で送信してください。"}
	}
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16*1024))
	var raw json.RawMessage
	if err := d.Decode(&raw); err != nil {
		return in, &workflow.Problem{Status: 400, Message: "入力を読み取れません。日時・文字数・項目名を確認してください。"}
	}
	if d.Decode(&struct{}{}) != io.EOF {
		return in, &workflow.Problem{Status: 400, Message: "入力を読み取れません。"}
	}
	// Go's decoder treats missing fields and JSON null as zero values. Keep
	// these distinct from explicit empty strings/false as required by OpenAPI.
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil || fields == nil {
		return in, &workflow.Problem{Status: 400, Message: "JSONオブジェクトを指定してください。"}
	}
	var required []string
	nullable := ""
	switch any(in).(type) {
	case workflow.SuspendInput:
		required = []string{"visit_id", "requester_type", "received_method", "received_at"}
	case workflow.DecisionInput:
		required = []string{"status", "expected_version"}
	case workflow.NoticeInput:
		required = []string{"recipient", "method", "outcome", "delivery_confirmed", "contacted_at"}
	case workflow.ReportInput:
		required = []string{"result", "performed_at", "reason", "note", "request_followup"}
		nullable = "performed_at"
	case workflow.CloseInput:
		required = []string{"status", "expected_version", "resolution"}
	}
	for _, name := range required {
		if _, exists := fields[name]; !exists {
			return in, &workflow.Problem{Status: 400, Message: "必須項目が不足しています。"}
		}
	}
	for name, value := range fields {
		if name != nullable && bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			return in, &workflow.Problem{Status: 400, Message: "nullを指定できない項目があります。"}
		}
	}
	typed := json.NewDecoder(bytes.NewReader(raw))
	typed.DisallowUnknownFields()
	if err := typed.Decode(&in); err != nil {
		return in, &workflow.Problem{Status: 400, Message: "入力を読み取れません。日時・文字数・項目名を確認してください。"}
	}
	return in, nil
}
func pathID(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		return 0, sql.ErrNoRows
	}
	return id, nil
}
func registerWorkflow(mux *http.ServeMux, opts Options, protect func(string, func(http.ResponseWriter, *http.Request, auth.Account)) http.HandlerFunc, fail func(http.ResponseWriter, *http.Request, error), envelope func(http.ResponseWriter, string, any)) {
	s := workflow.Store{DB: opts.DB}
	mutation := func(status int, fn func(http.ResponseWriter, *http.Request, auth.Account, int64) (workflow.Receipt, error)) func(http.ResponseWriter, *http.Request, auth.Account) {
		return func(w http.ResponseWriter, r *http.Request, a auth.Account) {
			id, err := pathID(r)
			if err != nil {
				fail(w, r, err)
				return
			}
			result, err := fn(w, r, a, id)
			if err != nil {
				fail(w, r, err)
				return
			}
			writeJSON(w, status, map[string]any{"data": map[string]any{"id": result.ID, "version": result.Version}, "fetched_at": result.FetchedAt})
		}
	}
	mux.HandleFunc("POST /api/v1/households/{id}/suspensions", protect("desk", mutation(201, func(w http.ResponseWriter, r *http.Request, a auth.Account, id int64) (workflow.Receipt, error) {
		in, err := body[workflow.SuspendInput](w, r)
		if err != nil {
			return workflow.Receipt{}, err
		}
		return s.Suspend(r.Context(), a.ID, id, r.Header.Get("Idempotency-Key"), in, opts.Now())
	})))
	mux.HandleFunc("PATCH /api/v1/suspensions/{id}", protect("desk", mutation(200, func(w http.ResponseWriter, r *http.Request, a auth.Account, id int64) (workflow.Receipt, error) {
		in, err := body[workflow.DecisionInput](w, r)
		if err != nil {
			return workflow.Receipt{}, err
		}
		return s.Decide(r.Context(), a.ID, id, in, opts.Now())
	})))
	mux.HandleFunc("POST /api/v1/suspensions/{id}/notices", protect("desk", mutation(201, func(w http.ResponseWriter, r *http.Request, a auth.Account, id int64) (workflow.Receipt, error) {
		in, err := body[workflow.NoticeInput](w, r)
		if err != nil {
			return workflow.Receipt{}, err
		}
		return s.Notice(r.Context(), a.ID, id, r.Header.Get("Idempotency-Key"), in, opts.Now())
	})))
	mux.HandleFunc("PUT /api/v1/visits/{id}/report", protect("field", mutation(200, func(w http.ResponseWriter, r *http.Request, a auth.Account, id int64) (workflow.Receipt, error) {
		in, err := body[workflow.ReportInput](w, r)
		if err != nil {
			return workflow.Receipt{}, err
		}
		return s.Report(r.Context(), a.ID, id, in, opts.Now())
	})))
	mux.HandleFunc("PATCH /api/v1/followup-cases/{id}", protect("desk", mutation(200, func(w http.ResponseWriter, r *http.Request, a auth.Account, id int64) (workflow.Receipt, error) {
		in, err := body[workflow.CloseInput](w, r)
		if err != nil {
			return workflow.Receipt{}, err
		}
		return s.Close(r.Context(), a.ID, id, in, opts.Now())
	})))
	mux.HandleFunc("GET /api/v1/suspensions/{id}", protect("desk", func(w http.ResponseWriter, r *http.Request, a auth.Account) {
		id, err := pathID(r)
		if err != nil {
			fail(w, r, err)
			return
		}
		data, err := s.Suspension(r.Context(), id)
		if err != nil {
			fail(w, r, err)
			return
		}
		envelope(w, "data", data)
	}))
	mux.HandleFunc("GET /api/v1/followup-cases", protect("desk", func(w http.ResponseWriter, r *http.Request, a auth.Account) {
		status := r.URL.Query().Get("status")
		if status == "" {
			status = "open"
		}
		data, err := s.Cases(r.Context(), status)
		if err != nil {
			fail(w, r, err)
			return
		}
		envelope(w, "items", data)
	}))
}
