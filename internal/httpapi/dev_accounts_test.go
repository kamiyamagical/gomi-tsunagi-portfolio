package httpapi

import (
	"context"
	"gomi-support/internal/auth"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type devTestAuth struct {
	fakeAuth
	revoked []string
}

func (a *devTestAuth) Login(_ context.Context, name, password string, _ time.Time) (auth.Account, string, error) {
	if name != "field1" || password != "server-only-secret" {
		return auth.Account{}, "", auth.ErrUnauthorized
	}
	return auth.Account{ID: 3, Name: "収集担当", Role: "field"}, strings.Repeat("a", 64), nil
}
func (a *devTestAuth) Logout(_ context.Context, token string) error {
	a.revoked = append(a.revoked, token)
	return nil
}

func TestDevelopmentAccounts(t *testing.T) {
	for _, tc := range []struct {
		name, method, path, host, remote, origin, body string
		enabled                                        bool
		status                                         int
	}{
		{"disabled list", "GET", "/api/v1/dev/accounts", "localhost:8081", "127.0.0.1:1234", "", "", false, 404},
		{"disabled login", "POST", "/api/v1/dev/session", "localhost:8081", "127.0.0.1:1234", "http://localhost:8081", `{"login_name":"field1"}`, false, 404},
		{"list", "GET", "/api/v1/dev/accounts", "localhost:8081", "127.0.0.1:1234", "", "", true, 200},
		{"remote", "GET", "/api/v1/dev/accounts", "localhost:8081", "192.168.1.5:1234", "", "", true, 404},
		{"foreign host", "GET", "/api/v1/dev/accounts", "example.com", "127.0.0.1:1234", "", "", true, 404},
		{"foreign origin", "POST", "/api/v1/dev/session", "localhost:8081", "127.0.0.1:1234", "https://example.com", `{"login_name":"field1"}`, true, 403},
		{"no origin", "POST", "/api/v1/dev/session", "localhost:8081", "127.0.0.1:1234", "", `{"login_name":"field1"}`, true, 403},
		{"unknown account", "POST", "/api/v1/dev/session", "localhost:8081", "127.0.0.1:1234", "http://localhost:8081", `{"login_name":"admin"}`, true, 422},
		{"extra field", "POST", "/api/v1/dev/session", "localhost:8081", "127.0.0.1:1234", "http://localhost:8081", `{"login_name":"field1","role":"desk"}`, true, 400},
		{"switch", "POST", "/api/v1/dev/session", "localhost:8081", "127.0.0.1:1234", "http://localhost:8081", `{"login_name":"field1"}`, true, 200},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := &devTestAuth{}
			opts := Options{Auth: a, Origins: []string{"http://localhost:8081"}}
			if tc.enabled {
				opts.DevAccounts = []DevAccount{{LoginName: "field1", Label: "収集担当者", Password: "server-only-secret"}}
			}
			r := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
			r.Host = tc.host
			r.RemoteAddr = tc.remote
			r.Header.Set("Origin", tc.origin)
			r.Header.Set("Content-Type", "application/json")
			r.AddCookie(&http.Cookie{Name: cookieName, Value: "previous"})
			w := httptest.NewRecorder()
			New(fakeReader{}, opts).ServeHTTP(w, r)
			if w.Code != tc.status {
				t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
			}
			if strings.Contains(w.Body.String(), "server-only-secret") {
				t.Fatal("password exposed")
			}
			if tc.name == "switch" {
				if len(a.revoked) != 1 || a.revoked[0] != "previous" {
					t.Fatal("old session not revoked")
				}
				if len(w.Result().Cookies()) != 1 || !w.Result().Cookies()[0].HttpOnly {
					t.Fatal("session cookie missing")
				}
				if !strings.Contains(w.Body.String(), `"role":"field"`) {
					t.Fatal("wrong role")
				}
			}
		})
	}
}
