package checkins

import (
	"fmt"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"
)

// TestRenderBlankTemplates writes empty-state copies of the three documents (no holder, no number, nothing done)
// when QRACON_BLANK_DIR is set. The agenda comes from the seed migration, so the blank 冒險紀錄 lists every talk.
// With QRACON_BLANK_SIGNED=1 the copies carry the handwritten signatures (needs QRACON_PRIVATE_ASSETS) and their
// names end in -簽名 instead of -空白.
func TestRenderBlankTemplates(t *testing.T) {
	dir := os.Getenv("QRACON_BLANK_DIR")
	if dir == "" {
		t.Skip("QRACON_BLANK_DIR not set")
	}
	suffix := "-空白.pdf"
	if os.Getenv("QRACON_BLANK_SIGNED") == "1" {
		signBlankTemplates, suffix = true, "-簽名.pdf"
		t.Cleanup(func() { signBlankTemplates = false })
	}
	now := time.Date(2026, 12, 13, 9, 0, 0, 0, taipei)

	cert, err := renderCertificatePDF(certificateRecord{}, now)
	if err != nil {
		t.Fatal(err)
	}
	must := func(name string, b []byte) {
		if err := os.WriteFile(dir+"/"+name, b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	must("參與證明"+suffix, cert)

	staff, err := renderCertificatePDF(certificateRecord{Staff: true}, now)
	if err != nil {
		t.Fatal(err)
	}
	must("工作人員證明"+suffix, staff)

	refl, err := renderReflectionsPDF(reflectionRecord{}, now)
	if err != nil {
		t.Fatal(err)
	}
	must("學習心得"+suffix, refl)

	seed, err := os.ReadFile("../../migrations/012_station_checkins.sql")
	if err != nil {
		t.Fatal(err)
	}
	re := regexp.MustCompile(`\('([^']+)', '([^']+)', '([^']+)', '([^']+)', '([^']+)'\)`)
	var rec participationRecord
	for _, m := range re.FindAllStringSubmatch(string(seed), -1) {
		st, e1 := time.Parse(time.RFC3339, m[4])
		en, e2 := time.Parse(time.RFC3339, m[5])
		if e1 != nil || e2 != nil {
			continue
		}
		rec.Sessions = append(rec.Sessions, participationSession{ID: m[1], Name: m[2], Place: m[3], Starts: st.In(taipei), Ends: en.In(taipei), Speaker: reflectionSpeakers[m[1]]})
	}
	if len(rec.Sessions) != 13 {
		t.Fatalf("expected 13 seeded talks, got %d", len(rec.Sessions))
	}
	adv, err := renderParticipationPDF(rec, now)
	if err != nil {
		t.Fatal(err)
	}
	must("冒險紀錄"+suffix, adv)
}

// TestExportDocumentSet writes the six final files into QRACON_SET_DIR: the three documents for 王小明 (the
// participation record from the dump in QRACON_SET_JSON, the certificate and the reflections with sample content,
// numbered with a sample key) and the three blank bases.
func TestExportDocumentSet(t *testing.T) {
	dir, in := os.Getenv("QRACON_SET_DIR"), os.Getenv("QRACON_SET_JSON")
	if dir == "" || in == "" {
		t.Skip("QRACON_SET_DIR / QRACON_SET_JSON not set")
	}
	now := time.Date(2026, 12, 17, 9, 0, 0, 0, taipei)
	cert := certificateRecord{RealName: "王小明"}
	cert.Code = recordCode([]byte("sample-key"), "certificate", "li-zhongyuan", cert.digest())
	body, err := renderCertificatePDF(cert, now)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dir+"/參與證明-王小明.pdf", body, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("QRACON_PDF_JSON", in)
	t.Setenv("QRACON_PDF_OUT", dir+"/冒險紀錄-王小明.pdf")
	TestRenderParticipationPDFFromJSON(t)
	t.Setenv("QRACON_PDF_MOCK", dir+"/學習心得-王小明.pdf")
	TestRenderReflectionsPDFMock(t)
	t.Setenv("QRACON_BLANK_DIR", dir)
	TestRenderBlankTemplates(t)
}

// TestExportStaffCertificates writes the 工作人員證明 sample (a name with two teams) and its blank base into QRACON_STAFF_DIR.
func TestExportStaffCertificates(t *testing.T) {
	dir := os.Getenv("QRACON_STAFF_DIR")
	if dir == "" {
		t.Skip("QRACON_STAFF_DIR not set")
	}
	now := time.Date(2026, 12, 17, 9, 0, 0, 0, taipei)
	sample := certificateRecord{RealName: "王小明", Staff: true, Teams: []string{"行銷組"}, Leads: []string{"行銷組"}}
	sample.Code = recordCode([]byte("sample-key"), sample.kind(), "li-zhongyuan", sample.digest())
	for name, rec := range map[string]certificateRecord{"工作人員證明-王小明（範例）.pdf": sample, "工作人員證明-空白.pdf": {Staff: true}} {
		body, err := renderCertificatePDF(rec, now)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(dir+"/"+name, body, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// TestExportStaffBatch writes one 工作人員證明 per person from the roster text in QRACON_STAFF_ROSTER (each line: a team
// name, then its members separated by spaces) into QRACON_STAFF_BATCH_DIR. A person in several teams gets one certificate.
func TestExportStaffBatch(t *testing.T) {
	in, dir := os.Getenv("QRACON_STAFF_ROSTER"), os.Getenv("QRACON_STAFF_BATCH_DIR")
	if in == "" || dir == "" {
		t.Skip("QRACON_STAFF_ROSTER / QRACON_STAFF_BATCH_DIR not set")
	}
	raw, err := os.ReadFile(in)
	if err != nil {
		t.Fatal(err)
	}
	teams := map[string][]string{}
	leaders := map[string][]string{}
	var order []string
	for _, line := range strings.Split(string(raw), "\n") {
		f := strings.Fields(line)
		for i, name := range f[min(1, len(f)):] {
			if _, ok := teams[name]; !ok {
				order = append(order, name)
			}
			team := f[0]
			if team == "召組" {
				team = "召集組"
			}
			teams[name] = append(teams[name], team)
			if i == 0 { // the first name after the team is its 組長; the rest are 組員
				leaders[name] = append(leaders[name], team)
			}
		}
	}
	// QRACON_STAFF_OVERRIDE ("姓名=組別,組別;姓名=…") replaces a person's teams, in that order.
	for _, kv := range strings.Split(os.Getenv("QRACON_STAFF_OVERRIDE"), ";") {
		if name, list, ok := strings.Cut(kv, "="); ok {
			teams[name] = strings.Split(list, ",")
		}
	}
	now := time.Date(2026, 12, 17, 9, 0, 0, 0, taipei)
	codes := loadIssued(t)
	for i, name := range order {
		no := fmt.Sprintf("S%02d", i+1)
		writeRoster(t, no, name, "", "staff")
		rec := certificateRecord{RealName: name, Staff: true, Teams: teams[name], Leads: leaders[name]}
		rec.Code = issuedCode(t, codes, "staff", no, recordCode([]byte("sample-key"), rec.kind(), "staff-"+name, rec.digest()))
		registerIssued(t, rec.Code, rec.kind(), name, rec.roleText())
		if registryOnly() {
			continue
		}
		body, err := renderCertificatePDF(rec, now)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(dir+"/工作人員證明-"+name+".pdf", body, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Logf("%d certificates", len(order))
}

// TestExportStaffThreeTeams renders one holder with three teams into QRACON_STAFF3_OUT (layout check).
func TestExportStaffThreeTeams(t *testing.T) {
	out := os.Getenv("QRACON_STAFF3_OUT")
	if out == "" {
		t.Skip("QRACON_STAFF3_OUT not set")
	}
	rec := certificateRecord{RealName: "陳大文", Staff: true, Teams: []string{"機動組", "設計組", "開發組"}}
	rec.Code = recordCode([]byte("sample-key"), rec.kind(), "staff-陳大文", rec.digest())
	body, err := renderCertificatePDF(rec, time.Date(2026, 12, 17, 9, 0, 0, 0, taipei))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(out, body, 0o644); err != nil {
		t.Fatal(err)
	}
}
