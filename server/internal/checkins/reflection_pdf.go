package checkins

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/go-pdf/fpdf"

	"qracon-orienteering/server/internal/auth"
)

// LXGW WenKai TC, SIL Open Font License 1.1 (see fonts/OFL.txt).
//
//go:embed fonts/LXGWWenKaiTC-Regular.ttf
var wenkai []byte

// Cover background: grey paper with the official QRACON wordmark (top left) and the Schrödinger cat (bottom
// right), 1086 × 1536 px = A4. The title block sits below the wordmark and above the cat.
//
//go:embed assets/reflection-paper.jpg
var reflectionPaper []byte

//go:embed assets/reflection-wordmark.png
var reflectionWordmark []byte

// reflectionRecord is everything printed on the 學習心得 PDF.
type reflectionRecord struct {
	RealName, Nickname, Code string
	Draft                    bool
	Items                    []exportEntry
}

func (r reflectionRecord) fullName() string { return holderName(r.RealName, r.Nickname) }

func (r reflectionRecord) chars() (n int) {
	for _, e := range r.Items {
		n += e.Chars
	}
	return
}

// digest changes whenever a reflection is added, removed or edited, so the printed number follows the content.
func (r reflectionRecord) digest() string {
	h := sha256.New()
	fmt.Fprintf(h, "%s|", r.RealName)
	for _, e := range r.Items {
		body := sha256.Sum256([]byte(e.Body))
		fmt.Fprintf(h, "%s:%d:%x|", e.ID, e.Chars, body[:8])
	}
	return hex.EncodeToString(h.Sum(nil))
}

// exportReflectionsPDF renders the caller's reflections as an A4 PDF.
func (h *handler) exportReflectionsPDF(w http.ResponseWriter, r *http.Request) {
	items, draft, err := h.loadExport(r)
	if err != nil {
		internal(w)
		return
	}
	user, _ := auth.SessionIdentity(r)
	rec := reflectionRecord{Draft: draft, Items: items}
	if err := h.db.QueryRowContext(r.Context(), `SELECT display_name, COALESCE(NULLIF(nickname,''),'') FROM users WHERE id=$1`,
		user).Scan(&rec.RealName, &rec.Nickname); err != nil {
		internal(w)
		return
	}
	rec.Code = recordCode(h.key, "reflection", user, rec.digest())
	body, err := renderReflectionsPDF(rec, time.Now())
	if err != nil {
		internal(w)
		return
	}
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", `attachment; filename="qracon-2026-reflections.pdf"`)
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	_, _ = w.Write(body)
}

// renderReflectionsPDF lays out the 學習心得: a cover, one block per reflection and a closing note with the
// official seal. It shares the paper, header band, watermark and seal with the 冒險紀錄.
func renderReflectionsPDF(rec reflectionRecord, now time.Time) ([]byte, error) {
	rec.RealName, rec.Nickname = pdfSafe(rec.RealName), pdfSafe(rec.Nickname)
	items := make([]exportEntry, len(rec.Items)) // copies, so the caller's reflections stay untouched
	for i, e := range rec.Items {
		e.Name, e.Place, e.Speaker, e.Body = pdfSafe(e.Name), pdfSafe(e.Place), pdfSafe(e.Speaker), pdfSafe(e.Body)
		items[i] = e
	}
	rec.Items = items
	pdf := fpdf.New("P", "mm", "A4", "")
	pdf.SetMargins(20, 20, 20)
	pdf.SetAutoPageBreak(true, 20)
	pdf.SetTitle("QRACON 2026 學習心得", true)
	pdf.SetCreationDate(now)
	pdf.AddUTF8FontFromBytes("wenkai", "", wenkai)
	pdf.RegisterImageOptionsReader("cover", fpdf.ImageOptions{ImageType: "JPG"}, bytes.NewReader(reflectionPaper))
	markOptions := fpdf.ImageOptions{ImageType: "PNG"}
	pdf.RegisterImageOptionsReader("wordmark", markOptions, bytes.NewReader(reflectionWordmark))

	pdf.SetHeaderFunc(func() {
		if pdf.PageNo() == 1 {
			return
		}
		pdf.ClipRect(0, 0, 210, 297, false)
		offset := -float64((pdf.PageNo()*53)%120) - 5
		pdf.ImageOptions(advImage(pdf, "paper.jpg"), 0, offset, 210, 420, false, fpdf.ImageOptions{}, 0, "")
		pdf.SetAlpha(0.55, "Normal")
		pdf.SetFillColor(236, 236, 236)
		pdf.Rect(0, 0, 210, 297, "F")
		pdf.SetAlpha(1, "Normal")
		pdf.ClipEnd()
		pdf.SetAlpha(0.05, "Normal")
		pdf.ImageOptions("wordmark", 35, 130, 140, 0, false, markOptions, 0, "")
		pdf.SetFont("wenkai", "", 22)
		pdf.SetTextColor(20, 20, 20)
		for _, y := range []float64{70, 150, 230} {
			pdf.TransformBegin()
			pdf.TransformRotate(35, 105, y)
			pdf.Text(105-pdf.GetStringWidth(rec.RealName)/2, y, rec.RealName)
			pdf.TransformEnd()
		}
		pdf.SetAlpha(1, "Normal")
		pdf.SetFillColor(30, 30, 30)
		pdf.Rect(20, 10, 170, 9, "F")
		pdf.SetXY(24, 10)
		pdf.SetFont("wenkai", "", 9.5)
		pdf.SetTextColor(240, 240, 240)
		pdf.CellFormat(100, 9, "QRACON 2026　QUANTUM ADVENTURE RECORD", "", 0, "L", false, 0, "")
		pdf.CellFormat(62, 9, rec.fullName(), "", 0, "R", false, 0, "")
		pdf.SetXY(20, 28)
	})
	pdf.SetFooterFunc(func() {
		if pdf.PageNo() == 1 { // the cover carries no page number
			return
		}
		pdf.SetDrawColor(20, 20, 20)
		pdf.SetLineWidth(0.2)
		pdf.Line(20, 282, 190, 282)
		pdf.SetXY(20, 283)
		pdf.SetFont("wenkai", "", 9)
		pdf.SetTextColor(55, 55, 55)
		pdf.CellFormat(0, 6, strconv.Itoa(pdf.PageNo()-1), "", 0, "C", false, 0, "")
	})

	// Cover: full-bleed paper, then the title block between the wordmark (ends ≈ 47 mm) and the cat (≈ 180 mm).
	pdf.AddPage()
	pdf.SetAutoPageBreak(false, 0)
	pdf.ImageOptions("cover", 0, 0, 210, 297, false, fpdf.ImageOptions{ImageType: "JPG"}, 0, "")
	pdf.SetLeftMargin(17)
	pdf.SetXY(17, 66)
	pdf.SetTextColor(20, 20, 20)
	pdf.SetFont("wenkai", "", 12)
	pdf.CellFormat(0, 7, "QUANTUM ADVENTURE RECORD", "", 1, "L", false, 0, "")
	pdf.Ln(2)
	pdf.SetFont("wenkai", "", 34)
	pdf.CellFormat(0, 16, "學習心得報告", "", 1, "L", false, 0, "")
	pdf.SetDrawColor(20, 20, 20)
	pdf.SetLineWidth(0.8)
	pdf.Line(17, pdf.GetY()+3, 120, pdf.GetY()+3)
	pdf.Ln(9)
	pdf.SetFont("wenkai", "", 20)
	pdf.CellFormat(0, 11, rec.fullName(), "", 1, "L", false, 0, "")
	pdf.SetFont("wenkai", "", 13)
	pdf.SetTextColor(50, 50, 50)
	summary := "尚未撰寫任何心得"
	if len(rec.Items) > 0 {
		summary = fmt.Sprintf("%d 場議程心得　・　共 %d 字", len(rec.Items), rec.chars())
	}
	pdf.CellFormat(0, 8, summary, "", 1, "L", false, 0, "")
	pdf.SetFont("wenkai", "", 10)
	pdf.SetTextColor(110, 110, 110)
	pdf.CellFormat(0, 6, "2026.12.13　中央研究院南部院區", "", 1, "L", false, 0, "")
	pdf.SetLineWidth(0.2)
	pdf.SetLeftMargin(20)
	pdf.SetAutoPageBreak(true, 20)

	pdf.AddPage()
	if len(rec.Items) == 0 {
		pdf.SetFont("wenkai", "", 12)
		pdf.SetTextColor(30, 30, 30)
		pdf.CellFormat(0, 7, "尚未撰寫任何心得。", "", 1, "L", false, 0, "")
	}
	const islandW, textX = 17.0, 42.0
	const pageTop, capFull, capLast, minGap = 28.0, 249.0, 152.0, 7.0
	type refBlock struct {
		island                 string
		title, meta, body      []string
		textH, islandH, blockH float64
		head, total            float64
		headX, headW           float64
	}
	blocks := make([]refBlock, len(rec.Items))
	tallest := 0.0
	for i, e := range rec.Items {
		b := &blocks[i]
		if o, ok := talkOrdinal[e.ID]; ok {
			b.island = fmt.Sprintf("island-%02d.png", o)
		}
		b.headX, b.headW = 20.0, 170.0
		if b.island != "" {
			b.headX, b.headW = textX, 190-textX
		}
		lineWidth := b.headW - 2*pdf.GetCellMargin()
		pdf.SetFont("wenkai", "", 15)
		b.title = reflectionPDFLines(pdf, e.Name, lineWidth)
		pdf.SetFont("wenkai", "", 9.5)
		b.meta = reflectionPDFLines(pdf, e.meta()+fmt.Sprintf("　字數：%d", e.Chars), lineWidth)
		pdf.SetFont("wenkai", "", 11.5)
		b.body = reflectionPDFLines(pdf, e.Body, 170-2*pdf.GetCellMargin())
		b.textH = float64(len(b.title))*8 + float64(len(b.meta))*5.5
		if b.island != "" {
			if info := pdf.GetImageInfo(advImage(pdf, b.island)); info != nil {
				b.islandH = islandW * info.Height() / info.Width()
			}
		}
		// The island sits in the vertical middle of the heading block; the block is as tall as the taller of the two.
		b.blockH = math.Max(b.textH, b.islandH)
		b.head = b.blockH + 2
		b.total = b.head + float64(len(b.body))*7
		tallest = math.Max(tallest, b.total)
	}
	drawBlock := func(i int, top float64) {
		b := blocks[i]
		if b.island != "" {
			placeImage(pdf, b.island, 20, top+(b.blockH-b.islandH)/2, islandW, 1)
		}
		pdf.SetXY(b.headX, top+(b.blockH-b.textH)/2)
		pdf.SetFont("wenkai", "", 15)
		pdf.SetTextColor(20, 20, 20)
		for _, line := range b.title {
			pdf.SetX(b.headX)
			pdf.CellFormat(b.headW, 8, line, "", 1, "L", false, 0, "")
		}
		pdf.SetFont("wenkai", "", 9.5)
		pdf.SetTextColor(75, 75, 75)
		for _, line := range b.meta {
			pdf.SetX(b.headX)
			pdf.CellFormat(b.headW, 5.5, line, "", 1, "L", false, 0, "")
		}
		pdf.SetXY(20, top+b.head)
		pdf.SetFont("wenkai", "", 11.5)
		pdf.SetTextColor(30, 30, 30)
		for _, line := range b.body {
			pdf.CellFormat(0, 7, line, "", 1, "L", false, 0, "")
		}
	}
	rule := func(y float64) {
		pdf.SetDrawColor(20, 20, 20)
		pdf.SetLineWidth(0.2)
		pdf.Line(20, y, 190, y)
	}

	closeOwnPage := false
	if tallest <= capFull && len(blocks) > 0 {
		// Every reflection fits on one page: spread them evenly over the fewest pages, leaving room for the
		// closing note under the last page when possible.
		load := func(i, j int) float64 {
			t := float64(j-i-1) * minGap
			for k := i; k < j; k++ {
				t += blocks[k].total
			}
			return t
		}
		n := len(blocks)
		plan := func(pages int, lastCap float64) ([]int, bool) {
			const inf = 1e9
			dp := make([][]float64, pages+1)
			cut := make([][]int, pages+1)
			for p := range dp {
				dp[p] = make([]float64, n+1)
				cut[p] = make([]int, n+1)
				for j := range dp[p] {
					dp[p][j] = inf
				}
			}
			dp[0][0] = 0
			for p := 1; p <= pages; p++ {
				cp := capFull
				if p == pages {
					cp = lastCap
				}
				for j := 1; j <= n; j++ {
					for i := 0; i < j; i++ {
						if dp[p-1][i] >= inf {
							continue
						}
						if v := math.Max(dp[p-1][i], load(i, j)/cp); v < dp[p][j] {
							dp[p][j], cut[p][j] = v, i
						}
					}
				}
			}
			if dp[pages][n] > 1 {
				return nil, false
			}
			starts := make([]int, pages)
			for p, j := pages, n; p >= 1; p-- {
				starts[p-1] = cut[p][j]
				j = cut[p][j]
			}
			return starts, true
		}
		var starts []int
		for pages := 1; pages <= n && starts == nil; pages++ {
			starts, _ = plan(pages, capLast)
		}
		if starts == nil { // the last page cannot share with the closing note
			closeOwnPage = true
			for pages := 1; pages <= n && starts == nil; pages++ {
				starts, _ = plan(pages, capFull)
			}
		}
		ends := append(append([]int{}, starts[1:]...), n)
		for k := range starts {
			if k > 0 {
				pdf.AddPage()
			}
			y, gap := pageTop, minGap
			cnt := ends[k] - starts[k]
			if cnt > 1 {
				// Open the spacing a little so the pages feel evenly filled, without stretching it.
				target := capFull - 8
				if k == len(starts)-1 && !closeOwnPage {
					target = capLast - 8
				}
				gap += math.Min(math.Max((target-load(starts[k], ends[k]))/float64(cnt-1), 0), 6)
			}
			for i := starts[k]; i < ends[k]; i++ {
				if i > starts[k] {
					rule(y + gap*4/7)
					y += gap
				}
				drawBlock(i, y)
				y += blocks[i].total
			}
		}
	} else {
		for i := range blocks {
			if i > 0 {
				// Keep the heading, metadata and first line of the reflection together.
				if pdf.GetY()+minGap+blocks[i].head+7 > 277 {
					pdf.AddPage()
				} else {
					pdf.Ln(minGap * 4 / 7)
					rule(pdf.GetY())
					pdf.Ln(minGap * 3 / 7)
				}
			}
			drawBlock(i, pdf.GetY())
		}
	}

	// Closing: on the same page when the text ends high enough, otherwise on a page of its own.
	top := 188.0
	if closeOwnPage || (tallest > capFull && pdf.GetY() > 180) {
		pdf.AddPage()
		top = 170
	}
	pdf.SetAutoPageBreak(false, 0)
	closingNote(pdf, top, "謝謝你，記下這趟探索", []string{
		"2026 年 12 月 13 日，你走進了中央研究院南部院區，",
		"把每一場議程裡的所見所想，寫成了屬於自己的文字。",
		"每一段心得，都是對這趟量子冒險留下來的註腳。",
		"謝謝你的認真聆聽，也謝謝你願意把想法都寫下來。",
		"願這些文字，是你與量子世界下一次相遇的起點。",
	}, fmt.Sprintf("%d 場議程心得 ・ 共 %d 字", len(rec.Items), rec.chars()), rec.Code)
	var buf bytes.Buffer
	if err := pdf.Output(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// fpdf v0.9.0 drops the CJK rune at a MultiCell wrap. Keep each break rune
// in the line and let CellFormat handle vertical pagination.
const (
	noLineStart = "，。、；：？！）」』》〉】〕…—,.;:?!)]}%"
	noLineEnd   = "（「『《〈【〔([{"
)

func reflectionPDFLines(pdf *fpdf.Fpdf, text string, maxWidth float64) []string {
	text = strings.TrimRight(strings.ReplaceAll(text, "\r", ""), "\n")
	var lines []string
	for _, paragraph := range strings.Split(text, "\n") {
		runes := []rune(paragraph)
		start, breakAt := 0, 0
		width := 0.0
		for end := 0; end < len(runes); {
			char := runes[end]
			charWidth := pdf.GetStringWidth(string(char))
			if end > start && width+charWidth > maxWidth {
				if breakAt > start {
					end = breakAt
				}
				// Kinsoku: closing punctuation never starts a line (it hangs into the margin instead),
				// and an opening bracket never ends one.
				for end < len(runes) && strings.ContainsRune(noLineStart, runes[end]) {
					end++
				}
				if end-1 > start && strings.ContainsRune(noLineEnd, runes[end-1]) {
					end--
				}
				lines = append(lines, string(runes[start:end]))
				start, width = end, 0
				continue
			}
			width += charWidth
			end++
			if unicode.IsSpace(char) || unicode.Is(unicode.Han, char) {
				breakAt = end
			}
		}
		lines = append(lines, string(runes[start:]))
	}
	return lines
}
