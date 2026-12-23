package checkins

import (
	"os"
	"testing"
	"time"
)

func TestRenderCertificatePDF(t *testing.T) {
	rec := certificateRecord{RealName: "王小明", Nickname: "鮪魚"}
	rec.Code = recordCode([]byte("test-key"), "certificate", "user-1", rec.digest())
	body, err := renderCertificatePDF(rec, time.Date(2026, 12, 17, 9, 0, 0, 0, taipei))
	if err != nil {
		t.Fatal(err)
	}
	if len(body) < 1000 || string(body[:4]) != "%PDF" {
		t.Fatalf("not a pdf: %d bytes", len(body))
	}
	if again := recordCode([]byte("test-key"), "certificate", "user-1", rec.digest()); again != rec.Code {
		t.Fatalf("code not stable: %s vs %s", again, rec.Code)
	}
}

// TestRenderCertificatePDFMock writes a sample 參與證明 for visual review when QRACON_CERT_MOCK is set.
func TestRenderCertificatePDFMock(t *testing.T) {
	path := os.Getenv("QRACON_CERT_MOCK")
	if path == "" {
		t.Skip("QRACON_CERT_MOCK not set")
	}
	rec := certificateRecord{RealName: "王小明", Nickname: "鮪魚"}
	rec.Code = recordCode([]byte("mock-key"), "certificate", "mock-user", rec.digest())
	body, err := renderCertificatePDF(rec, time.Date(2026, 12, 17, 9, 0, 0, 0, taipei))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, body, 0o644); err != nil {
		t.Fatal(err)
	}
}

// An emoji in a nickname or a reflection used to make fpdf panic (index out of range while writing the font subset).
func TestPDFsSurviveEmoji(t *testing.T) {
	now := time.Date(2026, 12, 17, 9, 0, 0, 0, taipei)
	if _, err := renderCertificatePDF(certificateRecord{RealName: "鮪魚🍣", Code: "ABCD23"}, now); err != nil {
		t.Fatal(err)
	}
	rec := participationRecord{RealName: "鮪魚", Nickname: "鮪魚🍣", Code: "ABCD23"}
	if _, err := renderParticipationPDF(rec, now); err != nil {
		t.Fatal(err)
	}
	ref := reflectionRecord{RealName: "鮪魚", Nickname: "🍣鮪魚", Code: "ABCD23", Items: []exportEntry{{ID: "quantum-basics", Name: "走進量子計算的世界", Body: "很好吃🍣，也很好玩😄", Chars: 10, Starts: now, Ends: now, Updated: now}}}
	if _, err := renderReflectionsPDF(ref, now); err != nil {
		t.Fatal(err)
	}
	if got := holderName("鮪魚", "🍣"); got != "鮪魚・" && got != "鮪魚" {
		t.Fatalf("holderName kept an emoji: %q", got)
	}
}
