package checkins

import (
	"bytes"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/go-pdf/fpdf"
)

// TestRenderReflectionsPDF checks the cover plus content pages render. Set QRACON_PDF_OUT to a path to keep the
// output for visual review.
func TestRenderReflectionsPDF(t *testing.T) {
	start := time.Date(2026, 12, 20, 9, 30, 0, 0, taipei)
	items := []exportEntry{
		{Name: "開場嘉賓對談：量子計算如何影響我們的未來", Speaker: reflectionSpeakers["keynote-dialogue"], Place: "國際會議廳", Starts: start, Ends: start.Add(50 * time.Minute), Updated: start.Add(9 * time.Hour), Chars: 111,
			Body: "這場對談讓我第一次具體想像量子計算離我們有多近。講者提到產業界最在意的不是位元數，而是錯誤率與可用的應用場景，這和我原本以為「量子電腦越大越好」的想法很不一樣。"},
		{Name: "走進量子計算的世界", Place: "第一演講廳", Starts: start.Add(70 * time.Minute), Ends: start.Add(2 * time.Hour), Updated: start.Add(9 * time.Hour), Chars: 105,
			Body: "從古典位元講到量子位元，再用布洛赫球說明疊加，順序非常清楚。最有收穫的是測量那一段：演算法的關鍵是讓正確答案的機率被放大。"},
	}
	for i, want := range []string{
		"講者：柯忠廷、黃靜瑜　地點：國際會議廳　時間：12/20 09:30–10:20",
		"地點：第一演講廳　時間：12/20 10:40–11:30",
	} {
		if got := items[i].meta(); got != want {
			t.Errorf("entry %d metadata = %q, want %q", i, got, want)
		}
	}

	long := items[0]
	long.Body = strings.Repeat("我想再整理這段筆記。\n", 45)
	long.Chars = countChars(long.Body)

	pdf := fpdf.New("P", "mm", "A4", "")
	pdf.AddUTF8FontFromBytes("wenkai", "", wenkai)
	pdf.SetFont("wenkai", "", 11.5)
	const sentence = "量子態的相位可以影響量測結果。"
	lines := reflectionPDFLines(pdf, sentence, pdf.GetStringWidth("量子態的")+0.1)
	if len(lines) < 2 || strings.Join(lines, "") != sentence {
		t.Fatalf("wrapped lines did not preserve the full sentence: %q", lines)
	}
	for _, s := range []string{"量子態，相位。", "看見「量子」這件事"} {
		for _, w := range []float64{3, 4, 5, 6, 8} {
			got := reflectionPDFLines(pdf, s, pdf.GetStringWidth(strings.Repeat("量", int(w)))+0.1)
			for i, line := range got {
				r := []rune(line)
				if i > 0 && len(r) > 0 && strings.ContainsRune(noLineStart, r[0]) {
					t.Errorf("%q at width %v: line %d starts with punctuation: %q", s, w, i, got)
				}
				if i < len(got)-1 && len(r) > 1 && strings.ContainsRune(noLineEnd, r[len(r)-1]) {
					t.Errorf("%q at width %v: line %d ends with opening bracket: %q", s, w, i, got)
				}
			}
			if strings.Join(got, "") != s {
				t.Errorf("%q at width %v: text changed: %q", s, w, got)
			}
		}
	}
	for _, tc := range []struct {
		name  string
		items []exportEntry
		pages int
	}{{"with reflections", items, 2}, {"empty", nil, 2}, {"long reflection", []exportEntry{long}, 3}} {
		out, err := renderReflectionsPDF(tc.items, true, start.Add(10*time.Hour))
		if err != nil {
			t.Fatalf("%s: render: %v", tc.name, err)
		}
		if !bytes.HasPrefix(out, []byte("%PDF-")) {
			t.Fatalf("%s: not a PDF", tc.name)
		}
		if got := len(regexp.MustCompile(`/Type /Page\b`).FindAll(out, -1)); got != tc.pages {
			t.Fatalf("%s: pages = %d, want %d", tc.name, got, tc.pages)
		}
		if path := os.Getenv("QRACON_PDF_OUT"); path != "" && tc.name == "with reflections" {
			if err := os.WriteFile(path, out, 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
}
