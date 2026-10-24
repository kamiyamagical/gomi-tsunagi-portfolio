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

func TestFollowupInputContract(t *testing.T) {
	for _, raw := range []string{`{}`, `{"expected_version":1,"next_action":"電話","due_at":null}`, `{"expected_version":1,"next_action":"電話","due_at":"2026-10-25T10:00:00"}`, `{"expected_version":1,"next_action":"電話","due_at":"2026-10-25T10:00:00Z","owner_id":2}`} {
		if decodeInput[workflow.ClaimInput](raw) == nil {
			t.Errorf("accepted %s", raw)
		}
	}
	for _, raw := range []string{`{"expected_version":1,"decision":"accept","next_action":"電話","due_at":"2026-10-25T10:00:00Z"}`, `{"expected_version":1,"decision":"decline","reason":"不可","next_action":"電話"}`, `{"expected_version":1,"decision":"cancel","reason":null}`, `{"expected_version":1,"decision":"unknown"}`} {
		if decodeInput[workflow.HandoverDecisionInput](raw) == nil {
			t.Errorf("accepted %s", raw)
		}
	}
	for _, raw := range []string{`{"expected_version":1,"decision":"accept","next_action":"電話","due_at":"2026-10-25T10:00:00+09:00","due_change_reason":""}`, `{"expected_version":1,"decision":"decline","reason":"不可"}`, `{"expected_version":1,"decision":"cancel","reason":"不要"}`} {
		if e := decodeInput[workflow.HandoverDecisionInput](raw); e != nil {
			t.Error(e)
		}
	}
}
