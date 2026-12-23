package checkins

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestExportAttendeeSets renders the three documents for every attendee in the JSON dump QRACON_ATTENDEES_JSON
// ({"draft":bool,"people":[…]}, each person shaped like the record fields plus UserID and Items) into one folder per person
// under QRACON_ATTENDEES_OUT. The 學習心得 is only written for people who wrote at least one reflection.
// The verification numbers use a stand-in key, not the server's, so they cannot be verified against the server.
func TestExportAttendeeSets(t *testing.T) {
	in, out := os.Getenv("QRACON_ATTENDEES_JSON"), os.Getenv("QRACON_ATTENDEES_OUT")
	if in == "" || out == "" {
		t.Skip("QRACON_ATTENDEES_JSON / QRACON_ATTENDEES_OUT not set")
	}
	raw, err := os.ReadFile(in)
	if err != nil {
		t.Fatal(err)
	}
	var dump struct {
		Draft  bool
		People []struct {
			participationRecord
			UserID string
			Items  []exportEntry
		}
	}
	if err := json.Unmarshal(raw, &dump); err != nil {
		t.Fatal(err)
	}
	key := []byte("stand-in-key")
	now := time.Date(2026, 12, 17, 9, 0, 0, 0, taipei)
	write := func(dir, file string, body []byte, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, file), body, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	reflections := 0
	codes := loadIssued(t)
	for i, p := range dump.People {
		name := strings.ReplaceAll(p.RealName, "/", "-")
		no := fmt.Sprintf("%03d", i+1)
		if len(p.Items) > 0 {
			writeRoster(t, no, p.RealName, p.Nickname, "certificate", "adventure", "reflection")
		} else {
			writeRoster(t, no, p.RealName, p.Nickname, "certificate", "adventure")
		}
		dir := filepath.Join(out, fmt.Sprintf("%03d-%s", i+1, name))
		if !registryOnly() {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
		}
		cert := certificateRecord{RealName: p.RealName, Nickname: p.Nickname}
		cert.Code = issuedCode(t, codes, "certificate", no, recordCode(key, cert.kind(), p.UserID, cert.digest()))
		registerIssued(t, cert.Code, cert.kind(), p.RealName, "")
		if !registryOnly() {
			body, err := renderCertificatePDF(cert, now)
			write(dir, "參與證明-"+name+".pdf", body, err)
		}

		rec := p.participationRecord
		var bonus int
		rec.Level, bonus = levelOf(rec.QXP)
		rec.Tickets = rec.QXP/50 + bonus
		for j := range rec.Sessions {
			rec.Sessions[j].Speaker = reflectionSpeakers[rec.Sessions[j].ID]
		}
		rec.Code = issuedCode(t, codes, "adventure", no, recordCode(key, "adventure", p.UserID, rec.digest()))
		attended, _, _ := rec.attended()
		registerIssued(t, rec.Code, "adventure", p.RealName,
			fmt.Sprintf("探索等級 %s・%d QXP・到場 %d/%d 場", rec.Level, rec.QXP, attended, len(rec.Sessions)))
		if !registryOnly() {
			body, err := renderParticipationPDF(rec, now)
			write(dir, "冒險紀錄-"+name+".pdf", body, err)
		}

		if len(p.Items) > 0 {
			ref := reflectionRecord{RealName: p.RealName, Nickname: p.Nickname, Draft: dump.Draft, Items: p.Items}
			for j := range ref.Items {
				ref.Items[j].Speaker = reflectionSpeakers[ref.Items[j].ID]
			}
			ref.Code = issuedCode(t, codes, "reflection", no, recordCode(key, "reflection", p.UserID, ref.digest()))
			registerIssued(t, ref.Code, "reflection", p.RealName, fmt.Sprintf("%d 篇心得・共 %d 字", len(ref.Items), ref.chars()))
			if !registryOnly() {
				body, err := renderReflectionsPDF(ref, now)
				write(dir, "學習心得-"+name+".pdf", body, err)
			}
			reflections++
		}
	}
	t.Logf("%d people, %d with a 學習心得", len(dump.People), reflections)
}
