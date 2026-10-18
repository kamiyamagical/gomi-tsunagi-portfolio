package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"testing"
	"time"

	"gomi-support/internal/auth"
	"gomi-support/internal/calendar"
)

type fakeReader struct{ err error }

func (f fakeReader) Current(_ context.Context, now time.Time) (calendar.Response, error) {
	return calendar.Response{Items: []calendar.Rule{{District: "勝どき", WasteType: "burnable", Weekdays: []int{1, 4}}}, FetchedAt: now}, f.err
}

func TestResponses(t *testing.T) {
	for _, tc := range []struct {
		name, method, path string
		err                error
		status             int
	}{
		{"rules", "GET", "/api/v1/collection-rules", nil, 200},
		{"no import", "GET", "/api/v1/collection-rules", calendar.ErrUnavailable, 503},
		{"db down", "GET", "/api/v1/collection-rules", errors.New("private database details"), 503},
		{"unknown", "GET", "/api/v1/missing", nil, 404},
		{"method", "POST", "/api/v1/collection-rules", nil, 405},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			r := httptest.NewRequest(tc.method, tc.path, nil)
			r.Header.Set("Cookie", "gomi_session=test")
			r.Header.Set("Origin", "http://test")
			r.Header.Set("X-CSRF-Token", auth.CSRF("test"))
			New(fakeReader{err: tc.err}, Options{Auth: fakeAuth{}, Origins: []string{"http://test"}}).ServeHTTP(w, r)
			if w.Code != tc.status {
				t.Fatalf("status %d", w.Code)
			}
			var body map[string]any
			if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			if w.Header().Get("Cache-Control") != "no-store" {
				t.Fatal("missing cache control")
			}
			if tc.status != 200 {
				if body["request_id"] == "" || body["request_id"] != w.Header().Get("X-Request-ID") {
					t.Fatal("missing request id")
				}
				if body["message"] == "private database details" {
					t.Fatal("DB error leaked")
				}
			} else if body["items"] == nil || body["fetched_at"] == nil {
				t.Fatal("missing envelope")
			}
		})
	}
}

type fakeAuth struct{}

func (fakeAuth) Session(context.Context, string, time.Time) (auth.Account, error) {
	return auth.Account{ID: 1, Role: "desk"}, nil
}
func (fakeAuth) Login(context.Context, string, string, time.Time) (auth.Account, string, error) {
	return auth.Account{}, "", auth.ErrUnauthorized
}
func (fakeAuth) Logout(context.Context, string) error { return nil }
