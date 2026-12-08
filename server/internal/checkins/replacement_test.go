package checkins

import (
	"testing"
	"time"

	"qracon-orienteering/server/internal/auth"
)

func TestReplacementProofScope(t *testing.T) {
	h := &handler{key: []byte("test-key")}
	logistics := auth.Principal{ID: "staff-a", Logistics: true}
	valid := h.sign("replacement:staff-a", "member-a", time.Now().Unix())
	expired := h.sign("replacement:staff-a", "member-a", time.Now().Add(-6*time.Minute).Unix())
	for _, tc := range []struct {
		name      string
		principal auth.Principal
		member    string
		proof     string
		want      bool
	}{
		{"verified member", logistics, "member-a", valid, true},
		{"other ticket in same order", logistics, "member-b", valid, false},
		{"other staff session owner", auth.Principal{ID: "staff-b", Logistics: true}, "member-a", valid, false},
		{"staff without permission", auth.Principal{ID: "staff-a", Crew: true}, "member-a", valid, false},
		{"expired proof", logistics, "member-a", expired, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := h.validReplacement(tc.principal, tc.member, tc.proof); got != tc.want {
				t.Errorf("validReplacement() = %v, want %v", got, tc.want)
			}
		})
	}
}
