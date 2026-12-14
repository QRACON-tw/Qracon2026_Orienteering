package checkins

import (
	"bytes"
	_ "embed"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/go-pdf/fpdf"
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

// exportReflectionsPDF renders the caller's reflections as an A4 PDF.
func (h *handler) exportReflectionsPDF(w http.ResponseWriter, r *http.Request) {
	items, draft, err := h.loadExport(r)
	if err != nil {
		internal(w)
		return
	}
	body, err := renderReflectionsPDF(items, draft, time.Now())
	if err != nil {
		internal(w)
		return
	}
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", `attachment; filename="qracon-2026-reflections.pdf"`)
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	_, _ = w.Write(body)
}

// renderReflectionsPDF lays out the cover page followed by one block per reflection.
func renderReflectionsPDF(items []exportEntry, draft bool, now time.Time) ([]byte, error) {
	pdf := fpdf.New("P", "mm", "A4", "")
	pdf.SetMargins(20, 20, 20)
	pdf.SetAutoPageBreak(true, 20)
	pdf.SetTitle("QRACON 2026 學習心得", true)
	pdf.SetCreationDate(now)
	pdf.AddUTF8FontFromBytes("wenkai", "", wenkai)
	pdf.RegisterImageOptionsReader("cover", fpdf.ImageOptions{ImageType: "JPG"}, bytes.NewReader(reflectionPaper))
	wordmarkOptions := fpdf.ImageOptions{ImageType: "PNG"}
	pdf.RegisterImageOptionsReader("wordmark", wordmarkOptions, bytes.NewReader(reflectionWordmark))
	pdf.SetHeaderFunc(func() {
		if pdf.PageNo() == 1 {
			return
		}
		pdf.SetAlpha(0.045, "Normal")
		pdf.ImageOptions("wordmark", 35, 130, 140, 0, false, wordmarkOptions, 0, "")
		pdf.SetAlpha(1, "Normal")

		pdf.SetFillColor(217, 217, 217)
		pdf.Rect(20, 10, 170, 10, "F")
		pdf.SetDrawColor(20, 20, 20)
		pdf.SetLineWidth(0.2)
		pdf.Line(20, 20, 190, 20)
		pdf.SetXY(24, 10)
		pdf.SetFont("wenkai", "", 10)
		pdf.SetTextColor(20, 20, 20)
		pdf.CellFormat(162, 10, "QRACON 2026 學習心得", "", 0, "L", false, 0, "")
		pdf.SetXY(20, 28)
	})
	pdf.SetFooterFunc(func() {
		if pdf.PageNo() == 1 { // the cover carries no page number
			return
		}
		pdf.SetDrawColor(20, 20, 20)
		pdf.SetLineWidth(0.2)
		pdf.Line(20, 281, 190, 281)
		pdf.SetXY(20, 282)
		pdf.SetFont("wenkai", "", 9)
		pdf.SetTextColor(55, 55, 55)
		pdf.CellFormat(0, 6, strconv.Itoa(pdf.PageNo()-1), "", 0, "C", false, 0, "")
	})

	// Cover: full-bleed paper, then the title block between the wordmark (ends ≈ 47 mm) and the cat (≈ 180 mm).
	pdf.AddPage()
	pdf.SetAutoPageBreak(false, 0)
	pdf.ImageOptions("cover", 0, 0, 210, 297, false, fpdf.ImageOptions{ImageType: "JPG"}, 0, "")
	chars := 0
	for _, e := range items {
		chars += e.Chars
	}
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
	pdf.SetFont("wenkai", "", 13)
	pdf.SetTextColor(50, 50, 50)
	summary := "尚未撰寫任何心得"
	if len(items) > 0 {
		summary = fmt.Sprintf("%d 場議程・共 %d 字", len(items), chars)
	}
	pdf.CellFormat(0, 8, summary, "", 1, "L", false, 0, "")
	pdf.SetFont("wenkai", "", 10)
	pdf.SetTextColor(110, 110, 110)
	note := "匯出時間：" + now.In(taipei).Format("2006/01/02 15:04")
	if draft {
		note += "　草稿：計分截止前內容仍可修改"
	}
	pdf.CellFormat(0, 6, note, "", 1, "L", false, 0, "")
	pdf.SetLineWidth(0.2)
	pdf.SetLeftMargin(20)
	pdf.SetAutoPageBreak(true, 20)

	pdf.AddPage()
	if len(items) == 0 {
		pdf.SetFont("wenkai", "", 12)
		pdf.SetTextColor(30, 30, 30)
		pdf.CellFormat(0, 7, "尚未撰寫任何心得。", "", 1, "L", false, 0, "")
	}
	const textWidth = 170
	lineWidth := textWidth - 2*pdf.GetCellMargin()
	for i, e := range items {
		pdf.SetFont("wenkai", "", 15)
		title := reflectionPDFLines(pdf, e.Name, lineWidth)
		pdf.SetFont("wenkai", "", 9.5)
		meta := reflectionPDFLines(pdf, e.meta(), lineWidth)
		if i > 0 {
			// Keep the heading, metadata and first line of the reflection together.
			needed := 4 + 3 + float64(len(title))*8 + float64(len(meta))*5.5 + 2 + 7
			if pdf.GetY()+needed > 277 {
				pdf.AddPage()
			} else {
				pdf.Ln(4)
				pdf.SetDrawColor(20, 20, 20)
				pdf.Line(20, pdf.GetY(), 190, pdf.GetY())
				pdf.Ln(3)
			}
		}
		pdf.SetFont("wenkai", "", 15)
		pdf.SetTextColor(20, 20, 20)
		for _, line := range title {
			pdf.CellFormat(0, 8, line, "", 1, "L", false, 0, "")
		}
		pdf.SetFont("wenkai", "", 9.5)
		pdf.SetTextColor(75, 75, 75)
		for _, line := range meta {
			pdf.CellFormat(0, 5.5, line, "", 1, "L", false, 0, "")
		}
		pdf.Ln(2)
		pdf.SetFont("wenkai", "", 11.5)
		pdf.SetTextColor(30, 30, 30)
		for _, line := range reflectionPDFLines(pdf, e.Body, lineWidth) {
			pdf.CellFormat(0, 7, line, "", 1, "L", false, 0, "")
		}
	}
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
