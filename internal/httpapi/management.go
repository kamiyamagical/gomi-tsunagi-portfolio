package httpapi

import (
	"database/sql"
	"encoding/json"
	"gomi-support/internal/access"
	"gomi-support/internal/auth"
	"gomi-support/internal/municipal"
	"gomi-support/internal/workflow"
	"net/http"
	"strconv"
)

func registerManagement(mux *http.ServeMux, opts Options, protect func(string, func(http.ResponseWriter, *http.Request, auth.Account)) http.HandlerFunc, fail func(http.ResponseWriter, *http.Request, error), envelope func(http.ResponseWriter, string, any)) {
	s := workflow.Store{DB: opts.DB}
	mux.HandleFunc("GET /api/v1/municipalities", protect("desk", func(w http.ResponseWriter, r *http.Request, a auth.Account) {
		rows, e := opts.DB.QueryContext(r.Context(), `SELECT m.code,m.name,m.desk_contact,m.support_url,m.no_waste_actions FROM municipalities m JOIN account_municipalities am ON am.municipality_code=m.code WHERE am.account_id=? AND am.active=TRUE ORDER BY m.code`, a.ID)
		if e != nil {
			fail(w, r, e)
			return
		}
		defer rows.Close()
		out := []map[string]any{}
		for rows.Next() {
			var code, name, contact, url string
			var raw []byte
			if e = rows.Scan(&code, &name, &contact, &url, &raw); e != nil {
				fail(w, r, e)
				return
			}
			out = append(out, map[string]any{"code": code, "name": name, "desk_contact": contact, "support_url": url, "no_waste_actions": json.RawMessage(raw)})
		}
		if e = rows.Err(); e != nil {
			fail(w, r, e)
			return
		}
		envelope(w, "items", out)
	}))
	mux.HandleFunc("GET /api/v1/municipal-sources", protect("desk", func(w http.ResponseWriter, r *http.Request, a auth.Account) {
		out, e := (municipal.Store{DB: opts.DB}).Snapshots(r.Context(), opts.Now())
		if e != nil {
			fail(w, r, e)
			return
		}
		envelope(w, "items", out)
	}))
	mux.HandleFunc("GET /api/v1/collection-areas", protect("desk", func(w http.ResponseWriter, r *http.Request, a auth.Account) {
		code := r.URL.Query().Get("municipality_code")
		if e := access.Municipality(r.Context(), opts.DB, a.ID, code); e != nil {
			fail(w, r, e)
			return
		}
		all, e := (municipal.Store{DB: opts.DB}).Snapshots(r.Context(), opts.Now())
		if e != nil {
			fail(w, r, e)
			return
		}
		out := []municipal.Snapshot{}
		mainSource, _ := municipal.Lookup(code)
		for _, x := range all {
			if x.MunicipalityCode == code && (x.Document != nil || x.SourceID == mainSource.SourceID) {
				out = append(out, x)
			}
		}
		envelope(w, "items", out)
	}))
	mux.HandleFunc("GET /api/v1/assignees", protect("desk", func(w http.ResponseWriter, r *http.Request, a auth.Account) {
		code := r.URL.Query().Get("municipality_code")
		if e := access.Municipality(r.Context(), opts.DB, a.ID, code); e != nil {
			fail(w, r, e)
			return
		}
		rows, e := opts.DB.QueryContext(r.Context(), `SELECT a.id,a.display_name FROM accounts a JOIN account_municipalities am ON am.account_id=a.id WHERE am.municipality_code=? AND am.active=TRUE AND a.active=TRUE AND a.role='field' ORDER BY a.id`, code)
		if e != nil {
			fail(w, r, e)
			return
		}
		defer rows.Close()
		out := []map[string]any{}
		for rows.Next() {
			var id int64
			var name string
			if e = rows.Scan(&id, &name); e != nil {
				fail(w, r, e)
				return
			}
			out = append(out, map[string]any{"id": id, "name": name})
		}
		if e = rows.Err(); e != nil {
			fail(w, r, e)
			return
		}
		envelope(w, "items", out)
	}))
	saveHousehold := func(w http.ResponseWriter, r *http.Request, a auth.Account) {
		id := int64(0)
		var e error
		if r.PathValue("id") != "" {
			id, e = pathID(r)
			if e != nil {
				fail(w, r, e)
				return
			}
		}
		in, e := body[workflow.HouseholdInput](w, r)
		if e != nil {
			fail(w, r, e)
			return
		}
		out, e := s.SaveHousehold(r.Context(), a.ID, id, r.Header.Get("Idempotency-Key"), in, opts.Now())
		if e != nil {
			fail(w, r, e)
			return
		}
		envelope(w, "data", out)
	}
	mux.HandleFunc("POST /api/v1/households", protect("desk", saveHousehold))
	mux.HandleFunc("PATCH /api/v1/households/{id}", protect("desk", saveHousehold))
	planHandler := func(preview bool) func(http.ResponseWriter, *http.Request, auth.Account) {
		return func(w http.ResponseWriter, r *http.Request, a auth.Account) {
			id := int64(0)
			if raw := r.PathValue("id"); raw != "" {
				var e error
				id, e = strconv.ParseInt(raw, 10, 64)
				if e != nil || id < 1 {
					fail(w, r, sql.ErrNoRows)
					return
				}
			}
			in, e := body[workflow.PlanInput](w, r)
			if e != nil {
				fail(w, r, e)
				return
			}
			if preview {
				out, e := s.PreviewPlan(r.Context(), a.ID, id, in, opts.Now())
				if e != nil {
					fail(w, r, e)
					return
				}
				envelope(w, "data", out)
			} else {
				out, e := s.SavePlan(r.Context(), a.ID, id, r.Header.Get("Idempotency-Key"), in, opts.Now())
				if e != nil {
					fail(w, r, e)
					return
				}
				envelope(w, "data", out)
			}
		}
	}
	mux.HandleFunc("POST /api/v1/plans/preview", protect("desk", planHandler(true)))
	mux.HandleFunc("POST /api/v1/plans", protect("desk", planHandler(false)))
	mux.HandleFunc("POST /api/v1/plans/{id}/preview", protect("desk", planHandler(true)))
	mux.HandleFunc("PATCH /api/v1/plans/{id}", protect("desk", planHandler(false)))
}
