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
		{ID: "keynote-dialogue", Name: "開場嘉賓對談：量子計算如何影響我們的未來", Speaker: reflectionSpeakers["keynote-dialogue"], Place: "國際會議廳", Starts: start, Ends: start.Add(50 * time.Minute), Updated: start.Add(9 * time.Hour), Chars: 111,
			Body: "這場對談讓我第一次具體想像量子計算離我們有多近。講者提到產業界最在意的不是位元數，而是錯誤率與可用的應用場景，這和我原本以為「量子電腦越大越好」的想法很不一樣。"},
		{ID: "quantum-basics", Name: "走進量子計算的世界", Place: "第一演講廳", Starts: start.Add(70 * time.Minute), Ends: start.Add(2 * time.Hour), Updated: start.Add(9 * time.Hour), Chars: 105,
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
		rec := reflectionRecord{RealName: "王小明", Nickname: "鮪魚", Draft: true, Items: tc.items}
		rec.Code = recordCode([]byte("test-key"), "reflection", "crew-test", rec.digest())
		out, err := renderReflectionsPDF(rec, start.Add(10*time.Hour))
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

// TestRenderReflectionsPDFMock writes a sample 學習心得 for visual review when QRACON_PDF_MOCK is set.
func TestRenderReflectionsPDFMock(t *testing.T) {
	path := os.Getenv("QRACON_PDF_MOCK")
	if path == "" {
		t.Skip("QRACON_PDF_MOCK not set")
	}
	day := time.Date(2026, 12, 13, 9, 30, 0, 0, taipei)
	body := func(parts ...string) string { return strings.Join(parts, "\n\n") }
	mk := func(id, name, place string, from time.Duration, text string) exportEntry {
		return exportEntry{ID: id, Name: name, Speaker: reflectionSpeakers[id], Place: place, Starts: day.Add(from), Ends: day.Add(from + 50*time.Minute),
			Updated: day.Add(from + 2*time.Hour), Body: text, Chars: countChars(text)}
	}
	items := []exportEntry{
		mk("keynote-dialogue", "開場嘉賓對談：量子計算如何影響我們的未來", "國際會議廳", 0, body(
			"這場對談讓我第一次具體想像量子計算離我們有多近。講者提到產業界最在意的不是位元數，而是錯誤率與可用的應用場景，這和我原本以為「量子電腦越大越好」的想法很不一樣。",
			"另外印象很深的是兩位講者都強調：現在入門的人不需要先學完物理，先從可以動手的小實驗開始，邊做邊補觀念就好。")),
		mk("quantum-basics", "走進量子計算的世界", "第一演講廳", 70*time.Minute, body(
			"從古典位元講到量子位元，再用布洛赫球說明疊加，順序非常清楚。最有收穫的是測量那一段：演算法的關鍵是讓正確答案的機率被放大，而不是一次算出所有答案。",
			"我回去想用 Qiskit 把講者示範的單量子位元電路自己重做一次。")),
		mk("error-correction", "量子錯誤更正", "第二演講廳", 3*time.Hour, body(
			"以前只知道量子位元很脆弱，今天才理解為什麼要用很多個實體位元換一個邏輯位元。表面碼的圖看起來像棋盤，講者用「檢查員」比喻穩定子測量，我覺得很好記。",
			"最後講到目前的實驗已經能讓邏輯錯誤率隨規模下降，這是很重要的里程碑。",
			"如果之後有機會，我想更深入了解解碼器是怎麼即時判斷錯誤位置的，這部分今天只講了概念。")),
		mk("quantum-games", "從遊戲認識量子", "第二演講廳", 5*time.Hour, "用遊戲帶入量子閘的概念很有趣，現場互動的環節讓我第一次真正「玩」到疊加與糾纏。"),
		mk("quantum-radar", "量子雷達與感測", "第一演講廳", 6*time.Hour, body(
			"原本以為雷達跟量子沒什麼關係，聽完才知道糾纏光子可以提升在雜訊裡偵測目標的能力。講者也坦白說明目前距離實用還有一段路。")),
	}
	rec := reflectionRecord{RealName: "王小明", Nickname: "鮪魚", Items: items}
	rec.Code = recordCode([]byte("test-key"), "reflection", "crew-test", rec.digest())
	out, err := renderReflectionsPDF(rec, day.Add(10*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, out, 0o600); err != nil {
		t.Fatal(err)
	}
}
