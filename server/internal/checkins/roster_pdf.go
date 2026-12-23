package checkins

import (
	_ "embed"

	"bytes"
	"fmt"
	"time"

	"github.com/go-pdf/fpdf"
)

// rareGlyph is the one name character LXGW WenKai lacks (寊, U+5BCA), drawn from Noto Sans CJK TC as a picture.
// fpdf cannot embed Noto's CFF outlines, so a font fallback is not possible.
//
//go:embed fonts/rare-5bca.png
var rareGlyph []byte

const rareRune = '寊'

// rosterName writes "number  name" at (x, y): a small grey running number, then the name (the rare character is
// drawn as a picture).
func rosterName(pdf *fpdf.Fpdf, x, y, h float64, no int, name string) {
	pdf.SetFont("wenkai", "", 7.5)
	pdf.SetTextColor(130, 130, 130)
	pdf.SetXY(x, y)
	pdf.CellFormat(7.5, h, fmt.Sprintf("%03d", no), "", 0, "L", false, 0, "")
	x += 8.5
	pdf.SetTextColor(24, 24, 24)
	pdf.SetFont("wenkai", "", 10.5)
	const em = 3.7 // one 10.5 pt character in mm
	for _, r := range name {
		if r == rareRune {
			pdf.ImageOptions("rare-5bca", x+0.1, y+(h-em)/2, em-0.2, 0, false, fpdf.ImageOptions{ImageType: "PNG"}, 0, "")
			x += em
			continue
		}
		pdf.SetXY(x, y)
		w := pdf.GetStringWidth(string(r))
		pdf.CellFormat(w, h, string(r), "", 0, "L", false, 0, "")
		x += w
	}
}

// renderRosterPDF draws a plain A4 portrait list of names (a header on the first page, four columns, page numbers)
// on the same grey interference paper as the other documents.
func renderRosterPDF(title, subtitle string, names []string, now time.Time) ([]byte, error) {
	const pw, ph = 210.0, 297.0
	const cols, rowH, left, right, bottom = 4, 6.4, 16.0, 16.0, 278.0
	pdf := fpdf.New("P", "mm", "A4", "")
	pdf.SetMargins(0, 0, 0)
	pdf.SetAutoPageBreak(false, 0)
	pdf.SetTitle(title, true)
	pdf.SetCreationDate(now)
	pdf.AddUTF8FontFromBytes("wenkai", "", wenkai)
	pdf.RegisterImageOptionsReader("rare-5bca", fpdf.ImageOptions{ImageType: "PNG"}, bytes.NewReader(rareGlyph))
	markOptions := fpdf.ImageOptions{ImageType: "PNG"}
	pdf.RegisterImageOptionsReader("wordmark", markOptions, bytes.NewReader(reflectionWordmark))

	paper := func() {
		pdf.ClipRect(0, 0, pw, ph, false)
		pdf.ImageOptions(advImage(pdf, "paper.jpg"), 0, 0, pw, pw*1774/887, false, fpdf.ImageOptions{}, 0, "")
		pdf.SetAlpha(0.5, "Normal")
		pdf.SetFillColor(236, 236, 236)
		pdf.Rect(0, 0, pw, ph, "F")
		pdf.SetAlpha(1, "Normal")
		pdf.ClipEnd()
	}

	colW := (pw - left - right) / cols
	i, page := 0, 0
	var pages int
	{ // count pages first so every footer can say "n / N"
		n, y0 := len(names), 66.0
		for n > 0 {
			per := int((bottom-y0)/rowH) * cols
			n -= per
			pages++
			y0 = 30
		}
		if pages == 0 {
			pages = 1
		}
	}
	for first := true; i < len(names) || first; first = false {
		page++
		pdf.AddPage()
		paper()
		y0 := 30.0
		if first {
			y0 = 66.0
			pdf.ImageOptions("wordmark", (pw-62)/2, 14, 62, 0, false, markOptions, 0, "")
			pdf.SetTextColor(24, 24, 24)
			pdf.SetFont("wenkai", "", 24)
			pdf.SetXY(0, 36)
			pdf.CellFormat(pw, 11, title, "", 0, "C", false, 0, "")
			pdf.SetFont("wenkai", "", 10)
			pdf.SetTextColor(90, 90, 90)
			pdf.SetXY(0, 49)
			pdf.CellFormat(pw, 6, subtitle, "", 0, "C", false, 0, "")
		} else {
			pdf.SetFont("wenkai", "", 9)
			pdf.SetTextColor(90, 90, 90)
			pdf.SetXY(left, 14)
			pdf.CellFormat(pw-left-right, 5, "QRACON 2026　"+title, "", 0, "L", false, 0, "")
		}
		pdf.SetDrawColor(20, 20, 20)
		pdf.SetLineWidth(0.4)
		pdf.Line(left, y0-5, pw-right, y0-5)
		rows := int((bottom - y0) / rowH)
		pdf.SetFont("wenkai", "", 10.5)
		pdf.SetTextColor(24, 24, 24)
		for c := 0; c < cols && i < len(names); c++ {
			for r := 0; r < rows && i < len(names); r++ {
				rosterName(pdf, left+float64(c)*colW, y0+float64(r)*rowH, rowH, i+1, names[i])
				i++
			}
		}
		pdf.SetDrawColor(120, 120, 120)
		pdf.SetLineWidth(0.2)
		pdf.Line(left, 284, pw-right, 284)
		pdf.SetFont("wenkai", "", 8.5)
		pdf.SetTextColor(100, 100, 100)
		pdf.SetXY(0, 286)
		pdf.CellFormat(pw, 5, fmt.Sprintf("%d / %d", page, pages), "", 0, "C", false, 0, "")
	}
	var buf bytes.Buffer
	if err := pdf.Output(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
