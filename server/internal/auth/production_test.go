package auth

import (
	"strings"
	"testing"
)

func TestPrincipalAllows(t *testing.T) {
	for _, tt := range []struct {
		p    Principal
		role string
		want bool
	}{
		{Principal{Role: "attendee"}, "attendee", true}, {Principal{Role: "attendee"}, "admin", false},
		{Principal{Role: "attendee", Crew: true}, "worker", true}, {Principal{Role: "attendee", Crew: true}, "admin", true},
		{Principal{Role: "worker"}, "admin", false}, {Principal{Role: "admin"}, "admin", true},
	} {
		if got := tt.p.allows(map[string]struct{}{tt.role: {}}); got != tt.want {
			t.Errorf("%+v %s: %v", tt.p, tt.role, got)
		}
	}
}

func TestAuditRedaction(t *testing.T) {
	raw := `{"password":"escaped\\\"secret","nested":[{"NewPassword":"secret2","token":"secret3"}],"note":"visible"}`
	got := redactAuditJSON([]byte(raw))
	for _, secret := range []string{"secret", "secret2", "secret3"} {
		if strings.Contains(got, secret) {
			t.Errorf("secret exposed: %s", got)
		}
	}
	if !strings.Contains(got, "visible") || strings.Count(got, "***") != 3 {
		t.Errorf("unexpected redaction: %s", got)
	}
	if got := redactAuditJSON([]byte(`{"password":"unfinished`)); strings.Contains(got, "unfinished") {
		t.Fatal("malformed JSON exposed")
	}
}
