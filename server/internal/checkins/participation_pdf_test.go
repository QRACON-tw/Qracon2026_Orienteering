package checkins

import (
	"bytes"
	"encoding/json"
	"os"
	"testing"
	"time"
)

// TestRenderParticipationPDF renders a sample 冒險紀錄. Set QRACON_PDF_OUT to keep the file for visual review.
func TestRenderParticipationPDF(t *testing.T) {
	d := time.Date(2026, 12, 13, 9, 30, 0, 0, taipei)
	names := []string{"開場嘉賓對談：量子計算如何影響我們的未來", "走進量子計算的世界", "量子退火與組合最佳化", "高速計算與量子", "量子錯誤更正：讓量子電腦可靠", "量子遊戲與教育的交會", "青年百億量子之旅分享", "量子生物學的前沿", "產業與學習的對話", "量子雷達與感測"}
	rec := participationRecord{RealName: pdfName(), Nickname: "量子探險家", Level: "S", QXP: 312, Tickets: 9, Posters: []string{"01", "02", "04", "05", "07", "08", "09", "11", "12", "14", "15"}, Avatar: "compass-keeper"}
	stationIDs := []string{"keynote-dialogue", "quantum-annealing", "quantum-basics", "talk-ke-zhong-ting", "high-speed-computing", "error-correction", "quantum-games", "quantum-journey", "talk-huang-yi-de", "quantum-compilers"}
	for i, n := range names {
		rec.Sessions = append(rec.Sessions, participationSession{Name: n, Speaker: "柯忠廷", ID: stationIDs[i], Place: "第一演講廳",
			Starts: d.Add(time.Duration(i) * 50 * time.Minute), Ends: d.Add(time.Duration(i)*50*time.Minute + 40*time.Minute),
			Attended: i%3 != 2, ReflectionChars: 80 * (i % 4), NoteMinutes: 3 * (i % 5)})
	}
	rec.Extras = []participationExtra{
		{Kind: "lab", Title: "量子實驗室參訪 3", Place: "QC-Fab 和 QC-Test", Starts: d.Add(90 * time.Minute), Ends: d.Add(110 * time.Minute)},
		{Kind: "workshop", Title: "量子電腦工作坊（NVIDIA）", Place: "學人會館 多功能會議室 (2)", Starts: d.Add(5 * time.Hour), Ends: d.Add(6 * time.Hour)},
	}
	for _, r := range []participationRecord{rec, {RealName: "測試", Level: "Q"}} {
		out, err := renderParticipationPDF(r, d)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.HasPrefix(out, []byte("%PDF")) {
			t.Fatal("not a PDF")
		}
		if p := os.Getenv("QRACON_PDF_OUT"); p != "" && r.RealName != "測試" {
			if err := os.WriteFile(p, out, 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func pdfName() string {
	if n := os.Getenv("QRACON_PDF_NAME"); n != "" {
		return n
	}
	return "王小明"
}

// TestRenderParticipationPDFFromJSON renders a record dumped from the database (QRACON_PDF_JSON -> QRACON_PDF_OUT).
func TestRenderParticipationPDFFromJSON(t *testing.T) {
	in, out := os.Getenv("QRACON_PDF_JSON"), os.Getenv("QRACON_PDF_OUT")
	if in == "" || out == "" {
		t.Skip("QRACON_PDF_JSON / QRACON_PDF_OUT not set")
	}
	raw, err := os.ReadFile(in)
	if err != nil {
		t.Fatal(err)
	}
	var rec participationRecord
	var ids struct{ Sessions []struct{ ID string } }
	if err := json.Unmarshal(raw, &rec); err != nil || json.Unmarshal(raw, &ids) != nil {
		t.Fatal(err)
	}
	for i := range rec.Sessions {
		rec.Sessions[i].ID = ids.Sessions[i].ID
		rec.Sessions[i].Speaker = reflectionSpeakers[ids.Sessions[i].ID]
	}
	var bonus int
	rec.Level, bonus = levelOf(rec.QXP)
	rec.Tickets = rec.QXP/50 + bonus
	if rec.Code == "" { // numbered with a sample key: it is not an issued record number
		rec.Code = recordCode([]byte("sample-key"), "adventure", "li-zhongyuan", rec.digest())
	}
	if os.Getenv("QRACON_PDF_EXTRAS") != "" { // worst case: 13 talks + a lab tour + the workshop = 15 rows
		d := time.Date(2026, 12, 13, 14, 0, 0, 0, taipei)
		rec.Extras = []participationExtra{
			{Kind: "lab", Title: "量子實驗室參訪 3", Place: "QC-Fab 和 QC-Test", Starts: d, Ends: d.Add(20 * time.Minute)},
			{Kind: "workshop", Title: "量子電腦工作坊（NVIDIA）", Place: "學人會館 多功能會議室 (2)", Starts: d.Add(75 * time.Minute), Ends: d.Add(135 * time.Minute)},
		}
	}
	rec.Code = recordCode([]byte("test-key"), "adventure", "crew-test", rec.digest())
	pdf, err := renderParticipationPDF(rec, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(out, pdf, 0o600); err != nil {
		t.Fatal(err)
	}
}
