package checkins

import (
	"bytes"
	_ "embed"
	"net/http"
	"strconv"
	"time"

	"github.com/go-pdf/fpdf"
)

// LXGW WenKai TC, SIL Open Font License 1.1 (see fonts/OFL.txt).
//
//go:embed fonts/LXGWWenKaiTC-Regular.ttf
var wenkai []byte

// exportReflectionsPDF renders the caller's reflections as an A4 PDF.
func (h *handler) exportReflectionsPDF(w http.ResponseWriter, r *http.Request) {
	items, draft, err := h.loadExport(r)
	if err != nil {
		internal(w)
		return
	}
	pdf := fpdf.New("P", "mm", "A4", "")
	pdf.SetMargins(20, 20, 20)
	pdf.SetAutoPageBreak(true, 20)
	pdf.SetTitle("QRACON 2026 學習心得", true)
	pdf.SetCreationDate(time.Now())
	pdf.AddUTF8FontFromBytes("wenkai", "", wenkai)
	pdf.SetFooterFunc(func() {
		pdf.SetY(-14)
		pdf.SetFont("wenkai", "", 9)
		pdf.SetTextColor(120, 120, 120)
		pdf.CellFormat(0, 6, strconv.Itoa(pdf.PageNo()), "", 0, "C", false, 0, "")
	})
	pdf.AddPage()
	pdf.SetFont("wenkai", "", 20)
	pdf.SetTextColor(20, 20, 20)
	pdf.CellFormat(0, 12, "QRACON 2026 學習心得", "", 1, "L", false, 0, "")
	pdf.SetFont("wenkai", "", 10)
	pdf.SetTextColor(110, 110, 110)
	note := "匯出時間：" + time.Now().In(taipei).Format("2006/01/02 15:04")
	if draft {
		note += "　草稿：計分截止前內容仍可修改"
	}
	pdf.CellFormat(0, 6, note, "", 1, "L", false, 0, "")
	pdf.Ln(4)
	if len(items) == 0 {
		pdf.SetFont("wenkai", "", 12)
		pdf.MultiCell(0, 7, "尚未撰寫任何心得。", "", "L", false)
	}
	for i, e := range items {
		if i > 0 {
			pdf.Ln(4)
		}
		pdf.SetDrawColor(200, 200, 200)
		pdf.Line(20, pdf.GetY(), 190, pdf.GetY())
		pdf.Ln(3)
		pdf.SetFont("wenkai", "", 15)
		pdf.SetTextColor(20, 20, 20)
		pdf.MultiCell(0, 8, e.Name, "", "L", false)
		pdf.SetFont("wenkai", "", 9.5)
		pdf.SetTextColor(110, 110, 110)
		pdf.MultiCell(0, 5.5, e.meta(), "", "L", false)
		pdf.Ln(2)
		pdf.SetFont("wenkai", "", 11.5)
		pdf.SetTextColor(30, 30, 30)
		pdf.MultiCell(0, 7, e.Body, "", "L", false)
	}
	var buf bytes.Buffer
	if pdf.Output(&buf) != nil {
		internal(w)
		return
	}
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", `attachment; filename="qracon-2026-reflections.pdf"`)
	w.Header().Set("Content-Length", strconv.Itoa(buf.Len()))
	_, _ = w.Write(buf.Bytes())
}
