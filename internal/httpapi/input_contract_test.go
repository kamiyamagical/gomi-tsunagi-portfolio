package httpapi

import (
	"gomi-support/internal/workflow"
	"net/http/httptest"
	"strings"
	"testing"
)

func decodeInput[T any](raw string) error {
	r := httptest.NewRequest("POST", "/", strings.NewReader(raw))
	r.Header.Set("Content-Type", "application/json")
	_, err := body[T](httptest.NewRecorder(), r)
	return err
}

func TestRequiredInputContract(t *testing.T) {
	for _, raw := range []string{
		`{"result":"collected","performed_at":"2026-10-18T00:00:00Z","reason":"","request_followup":false}`,
		`{"result":"collected","performed_at":"2026-10-18T00:00:00Z","reason":null,"note":"","request_followup":false}`,
		`{"result":"not_visited","reason":"suspension","note":"","request_followup":false}`,
	} {
		if err := decodeInput[workflow.ReportInput](raw); err == nil {
			t.Errorf("accepted missing or null non-nullable field: %s", raw)
		}
	}
	if err := decodeInput[workflow.ReportInput](`{"result":"not_visited","performed_at":null,"reason":"suspension","note":"","request_followup":false}`); err != nil {
		t.Fatalf("explicit nullable timestamp must be accepted: %v", err)
	}
	if err := decodeInput[workflow.NoticeInput](`{"recipient":"本人","method":"phone","outcome":"undelivered","contacted_at":"2026-10-18T00:00:00Z"}`); err == nil {
		t.Fatal("missing delivery_confirmed accepted")
	}
}
