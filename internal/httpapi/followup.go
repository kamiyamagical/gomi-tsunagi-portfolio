package httpapi

import (
	"gomi-support/internal/auth"
	"gomi-support/internal/workflow"
	"net/http"
)

func registerFollowup(mux *http.ServeMux, opts Options, protect func(string, func(http.ResponseWriter, *http.Request, auth.Account)) http.HandlerFunc, fail func(http.ResponseWriter, *http.Request, error), envelope func(http.ResponseWriter, string, any), mutation func(int, func(http.ResponseWriter, *http.Request, auth.Account, int64) (workflow.Receipt, error)) func(http.ResponseWriter, *http.Request, auth.Account), s workflow.Store) {
	mux.HandleFunc("GET /api/v1/followup-cases", protect("desk", func(w http.ResponseWriter, r *http.Request, a auth.Account) {
		status := r.URL.Query().Get("status")
		if status == "" {
			status = "open"
		}
		now := opts.Now()
		items, counts, e := s.CaseList(r.Context(), status, r.URL.Query().Get("queue"), now)
		if e != nil {
			fail(w, r, e)
			return
		}
		writeJSON(w, 200, map[string]any{"items": items, "counts": counts, "fetched_at": now})
	}))
	mux.HandleFunc("GET /api/v1/followup-cases/{id}", protect("desk", func(w http.ResponseWriter, r *http.Request, a auth.Account) {
		id, e := pathID(r)
		if e != nil {
			fail(w, r, e)
			return
		}
		now := opts.Now()
		data, e := s.CaseDetail(r.Context(), id, now)
		if e != nil {
			fail(w, r, e)
			return
		}
		writeJSON(w, 200, map[string]any{"data": data, "fetched_at": now})
	}))
	mux.HandleFunc("GET /api/v1/followup-cases/{id}/assignees", protect("desk", func(w http.ResponseWriter, r *http.Request, a auth.Account) {
		id, e := pathID(r)
		if e != nil {
			fail(w, r, e)
			return
		}
		data, e := s.CaseAssignees(r.Context(), id)
		if e != nil {
			fail(w, r, e)
			return
		}
		envelope(w, "items", data)
	}))
	mux.HandleFunc("POST /api/v1/followup-cases/{id}/claim", protect("desk", mutation(200, func(w http.ResponseWriter, r *http.Request, a auth.Account, id int64) (workflow.Receipt, error) {
		in, e := body[workflow.ClaimInput](w, r)
		if e != nil {
			return workflow.Receipt{}, e
		}
		return s.Claim(r.Context(), a.ID, id, r.Header.Get("Idempotency-Key"), in, opts.Now())
	})))
	mux.HandleFunc("POST /api/v1/followup-cases/{id}/progress", protect("desk", mutation(200, func(w http.ResponseWriter, r *http.Request, a auth.Account, id int64) (workflow.Receipt, error) {
		in, e := body[workflow.ProgressInput](w, r)
		if e != nil {
			return workflow.Receipt{}, e
		}
		return s.Progress(r.Context(), a.ID, id, r.Header.Get("Idempotency-Key"), in, opts.Now())
	})))
	mux.HandleFunc("POST /api/v1/followup-cases/{id}/handover", protect("desk", mutation(200, func(w http.ResponseWriter, r *http.Request, a auth.Account, id int64) (workflow.Receipt, error) {
		in, e := body[workflow.HandoverInput](w, r)
		if e != nil {
			return workflow.Receipt{}, e
		}
		return s.Handover(r.Context(), a.ID, id, r.Header.Get("Idempotency-Key"), in, opts.Now())
	})))
	mux.HandleFunc("POST /api/v1/followup-cases/{id}/handover/decision", protect("desk", mutation(200, func(w http.ResponseWriter, r *http.Request, a auth.Account, id int64) (workflow.Receipt, error) {
		in, e := body[workflow.HandoverDecisionInput](w, r)
		if e != nil {
			return workflow.Receipt{}, e
		}
		return s.HandoverDecision(r.Context(), a.ID, id, r.Header.Get("Idempotency-Key"), in, opts.Now())
	})))
	mux.HandleFunc("POST /api/v1/followup-cases/{id}/takeover", protect("desk", mutation(200, func(w http.ResponseWriter, r *http.Request, a auth.Account, id int64) (workflow.Receipt, error) {
		in, e := body[workflow.TakeoverInput](w, r)
		if e != nil {
			return workflow.Receipt{}, e
		}
		return s.Takeover(r.Context(), a.ID, id, r.Header.Get("Idempotency-Key"), in, opts.Now())
	})))
}
