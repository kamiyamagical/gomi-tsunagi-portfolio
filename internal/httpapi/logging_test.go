package httpapi

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-sql-driver/mysql"
	"gomi-support/internal/auth"
	"gomi-support/internal/workflow"
)

func TestInternalErrorLogging(t *testing.T) {
	for _, tc := range []struct {
		name   string
		err    error
		status int
		class  string
	}{
		{"mysql", &mysql.MySQLError{Number: 1064, SQLState: [5]byte{'4', '2', '0', '0', '0'}, Message: "PRIVATE_SQL"}, 503, "mysql"},
		{"timeout", context.DeadlineExceeded, 503, "deadline_exceeded"},
		{"unknown", errors.New("PRIVATE_ERROR"), 503, "internal"},
		{"unauthorized", auth.ErrUnauthorized, 401, ""},
		{"missing", sql.ErrNoRows, 404, ""},
		{"business", &workflow.Problem{Status: 422, Message: "invalid"}, 422, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var log bytes.Buffer
			previous := slog.Default()
			slog.SetDefault(slog.New(slog.NewJSONHandler(&log, nil)))
			defer slog.SetDefault(previous)
			r := httptest.NewRequest("GET", "/api/v1/collection-rules?q=PRIVATE_QUERY", strings.NewReader("PRIVATE_BODY"))
			r.Header.Set("Cookie", "gomi_session=PRIVATE_COOKIE")
			r.Header.Set("Authorization", "PRIVATE_AUTH")
			w := httptest.NewRecorder()
			New(fakeReader{err: tc.err}, Options{Auth: fakeAuth{}}).ServeHTTP(w, r)
			if w.Code != tc.status {
				t.Fatalf("status %d", w.Code)
			}
			if tc.class == "" {
				if log.Len() != 0 {
					t.Fatal("expected error was logged as internal")
				}
				return
			}
			var entry map[string]any
			if err := json.Unmarshal(log.Bytes(), &entry); err != nil {
				t.Fatalf("missing structured log: %v", err)
			}
			if entry["request_id"] != w.Header().Get("X-Request-ID") || entry["method"] != "GET" || entry["route"] != "/api/v1/collection-rules" || entry["status"] != float64(503) || entry["error_class"] != tc.class {
				t.Fatalf("unexpected log fields: %v", entry)
			}
			if tc.name == "mysql" && (entry["mysql_number"] != float64(1064) || entry["mysql_sqlstate"] != "42000") {
				t.Fatal("missing mysql classification")
			}
			if strings.Contains(log.String(), "PRIVATE_") || strings.Contains(w.Body.String(), "PRIVATE_") {
				t.Fatal("sensitive data leaked")
			}
		})
	}
}
