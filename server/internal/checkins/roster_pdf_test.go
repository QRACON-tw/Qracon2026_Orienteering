package checkins

import (
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
)

// TestRenderRosterPDF writes the attendee roster: QRACON_ROSTER_IN (one name per line) -> QRACON_ROSTER_OUT.
func TestRenderRosterPDF(t *testing.T) {
	in, out := os.Getenv("QRACON_ROSTER_IN"), os.Getenv("QRACON_ROSTER_OUT")
	if in == "" || out == "" {
		t.Skip("QRACON_ROSTER_IN / QRACON_ROSTER_OUT not set")
	}
	raw, err := os.ReadFile(in)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, l := range strings.Split(string(raw), "\n") {
		if l = strings.TrimSpace(l); l != "" {
			names = append(names, l)
		}
	}
	subtitle := "QRACON 2026　第四屆學生量子電腦年會　2026.12.13　到場 " + strconv.Itoa(len(names)) + " 人"
	if v := os.Getenv("QRACON_ROSTER_SUBTITLE"); v != "" { // e.g. "報名 {n} 人（含未到場）"
		subtitle = strings.ReplaceAll(v, "{n}", strconv.Itoa(len(names)))
	}
	body, err := renderRosterPDF("會眾名單", subtitle, names, time.Date(2026, 12, 17, 9, 0, 0, 0, taipei))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(out, body, 0o644); err != nil {
		t.Fatal(err)
	}
}
