package checkins

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"time"

	"github.com/go-pdf/fpdf"
)

// certificateRecord is everything printed on a certificate: who it is for and the verification number. Staff
// is the 工作人員證明 (the same page with the staff wording and the holder's teams) instead of the 參與證明.
type certificateRecord struct {
	RealName, Nickname, Code string
	Staff                    bool
	Teams                    []string // staff only, e.g. 機動組
	Leads                    []string // staff only: the teams (a subset of Teams) the holder leads; in the others they are 組員
}

// roleText says which teams the holder leads and which they only belong to: "財務組組長、機動組、開發組組員".
func (c certificateRecord) roleText() string {
	leads := map[string]bool{}
	for _, t := range c.Leads {
		leads[t] = true
	}
	var lead, member []string // the teams they lead come first
	var parts []string
	for _, t := range c.Teams {
		if t == "召集組" { // the conveners are all 總召集人, whatever their place in the roster
			parts = append(parts, "總召集人")
		} else if leads[t] {
			lead = append(lead, t)
		} else {
			member = append(member, t)
		}
	}
	if len(lead) > 0 {
		parts = append(parts, strings.Join(lead, "、")+"組長")
	}
	if len(member) > 0 {
		parts = append(parts, strings.Join(member, "、")+"組員")
	}
	return strings.Join(parts, "、")
}

// kind is the record-code kind, so a staff certificate's number never verifies as a participation one.
func (c certificateRecord) kind() string {
	if c.Staff {
		return "staffcert"
	}
	return "certificate"
}

// name is what the certificate calls the holder: the real name, or the nickname if no real name is on file.
func (c certificateRecord) name() string {
	if c.RealName != "" {
		return pdfSafe(c.RealName)
	}
	return pdfSafe(c.Nickname)
}

// digest only covers the holder's name: every attendee gets the same wording, so the number proves the
// certificate was issued by the organisers to that name.
func (c certificateRecord) digest() string {
	sum := sha256.Sum256([]byte(c.kind() + "|2026|" + c.name() + "|" + strings.Join(c.Teams, ",") + "|" + strings.Join(c.Leads, ",")))
	return hex.EncodeToString(sum[:])
}

// spacedText writes s centred on cx with extra letter spacing (mm) between characters.
func spacedText(pdf *fpdf.Fpdf, cx, y, spacing float64, s string) {
	rs := []rune(s)
	total := -spacing
	for _, r := range rs {
		total += pdf.GetStringWidth(string(r)) + spacing
	}
	x := cx - total/2
	for _, r := range rs {
		pdf.Text(x, y, string(r))
		x += pdf.GetStringWidth(string(r)) + spacing
	}
}

// renderCertificatePDF draws the A4 landscape 參與證明 on the grey interference paper: a survey-map style frame,
// the wordmark, the holder's name, the Schrödinger cat and the navy seal carrying the verification number.
func renderCertificatePDF(rec certificateRecord, now time.Time) ([]byte, error) {
	const pw, ph = 297.0, 210.0
	pdf := fpdf.New("L", "mm", "A4", "")
	pdf.SetMargins(0, 0, 0)
	pdf.SetAutoPageBreak(false, 0)
	pdf.SetTitle("QRACON 2026 "+map[bool]string{false: "參與證明", true: "工作人員證明"}[rec.Staff], true)
	pdf.SetCreationDate(now)
	pdf.AddUTF8FontFromBytes("wenkai", "", wenkai)
	markOptions := fpdf.ImageOptions{ImageType: "PNG"}
	pdf.RegisterImageOptionsReader("wordmark", markOptions, bytes.NewReader(reflectionWordmark))
	pdf.AddPage()

	// Paper: the interference lines, washed out so they stay a quiet background.
	pdf.ClipRect(0, 0, pw, ph, false)
	pdf.ImageOptions(advImage(pdf, "paper.jpg"), 0, -190, pw, pw*1774/887, false, fpdf.ImageOptions{}, 0, "")
	pdf.SetAlpha(0.5, "Normal")
	pdf.SetFillColor(236, 236, 236)
	pdf.Rect(0, 0, pw, ph, "F")
	pdf.SetAlpha(1, "Normal")
	pdf.ClipEnd()

	// Watermark in the middle: the wordmark, very faint.
	pdf.SetAlpha(0.03, "Normal")
	pdf.ImageOptions("wordmark", (pw-170)/2, 78, 170, 0, false, markOptions, 0, "")
	pdf.SetAlpha(1, "Normal")

	// Frame: a heavy outer line, a hairline inside it and survey-style corner ticks.
	pdf.SetDrawColor(20, 20, 20)
	pdf.SetLineWidth(0.8)
	pdf.Rect(8, 8, pw-16, ph-16, "D")
	pdf.SetLineWidth(0.25)
	pdf.Rect(11.5, 11.5, pw-23, ph-23, "D")
	pdf.SetLineWidth(0.9)
	for _, c := range [][4]float64{{15, 15, 1, 1}, {pw - 15, 15, -1, 1}, {15, ph - 15, 1, -1}, {pw - 15, ph - 15, -1, -1}} {
		pdf.Line(c[0], c[1], c[0]+c[2]*7, c[1])
		pdf.Line(c[0], c[1], c[0], c[1]+c[3]*7)
	}
	pdf.SetLineWidth(0.2)

	cx := pw / 2

	// Heading: wordmark, English line, the title.
	pdf.ImageOptions("wordmark", cx-27, 19, 54, 0, false, markOptions, 0, "")
	pdf.SetFont("wenkai", "", 9)
	pdf.SetTextColor(110, 110, 110)
	title, english := "參與證明", "CERTIFICATE OF PARTICIPATION"
	lines := []string{
		"於 2026 年 12 月 13 日，親自走進中央研究院南部院區，",
		"參與 QRACON 2026 第四屆學生量子電腦年會，",
		"在各個議程與展區之間完成了這趟量子冒險，特發此證。",
	}
	if rec.Staff {
		title, english = "工作人員證明", "CERTIFICATE OF SERVICE"
		who := "工作人員" // …以財務組組長、機動組組員的身分
		if len(rec.Teams) > 0 {
			who = rec.roleText()
		}
		lines = []string{
			"於 2026 年 12 月 13 日舉行的 QRACON 2026 第四屆學生量子電腦年會，",
			"以" + who + "的身分，投入籌備與現場服務，",
			"讓這場年會得以在中央研究院南部院區順利舉行，特發此證。",
		}
	}
	spacedText(pdf, cx, 43, 1.6, english)
	pdf.SetFont("wenkai", "", 54)
	pdf.SetTextColor(20, 20, 20)
	spacedText(pdf, cx, 66, 9, title)
	pdf.SetLineWidth(1)
	pdf.Line(cx-14, 72, cx+14, 72)
	pdf.SetLineWidth(0.2)

	// The holder.
	pdf.SetFont("wenkai", "", 12)
	pdf.SetTextColor(80, 80, 80)
	spacedText(pdf, cx, 86, 3, "茲證明")
	name := rec.name()
	size := 34.0
	pdf.SetFont("wenkai", "", size)
	for pdf.GetStringWidth(name) > 150 && size > 16 {
		size -= 1
		pdf.SetFont("wenkai", "", size)
	}
	pdf.SetTextColor(20, 20, 20)
	nameW := pdf.GetStringWidth(name)
	pdf.Text(cx-nameW/2, 102, name)
	ruleHalf := nameW/2 + 12
	if ruleHalf < 50 {
		ruleHalf = 50
	}
	pdf.SetDrawColor(20, 20, 20)
	pdf.SetLineWidth(0.35)
	pdf.Line(cx-ruleHalf, 106, cx+ruleHalf, 106)
	pdf.SetLineWidth(0.2)

	top, step := 113.0, 8.6

	// Wording.
	pdf.SetFont("wenkai", "", 13)
	pdf.SetTextColor(50, 50, 50)
	for i, l := range lines {
		pdf.SetXY(0, top+float64(i)*step)
		pdf.CellFormat(pw, 8, l, "", 0, "C", false, 0, "")
	}

	// Foot: three signatures and the seal. The three 總召集人 sign in separate blocks, each with its own
	// rule and caption, so their different hands and angles never have to line up with one another.
	type signer struct {
		file, name string
		w, h       float64 // pixel size of the signature artwork
	}
	const perPx = 0.07 // mm per pixel, the same pen size for everyone
	const blockW, gap, left, ruleY = 52.0, 7.0, 56.0, 164.0
	for i, sg := range []signer{
		{"sign-1.png", "林恩慈", 486, 240}, // scanned PNG 700 × 345 px, drawn about 34 mm wide
		{"sign-2.png", "賴品彤", 714, 149}, // scanned PNG 800 × 167 px, drawn about 50 mm wide
		{"sign-3.png", "林昀儒", 471, 305}, // his own signature (scanned PNG, 700 × 453 px), drawn smaller because it is taller
	} {
		bx := left + float64(i)*(blockW+gap) + blockW/2
		w, h := sg.w*perPx, sg.h*perPx
		pdf.SetDrawColor(20, 20, 20)
		pdf.SetLineWidth(0.3)
		pdf.Line(bx-blockW/2, ruleY, bx+blockW/2, ruleY)
		pdf.SetLineWidth(0.2)
		if rec.Code != "" || signBlankTemplates { // a blank template is left unsigned unless asked for the signed base
			placeImage(pdf, sg.file, bx-w/2, ruleY+2.5-h, w, 0.96)
		}
		pdf.SetFont("wenkai", "", 11)
		pdf.SetTextColor(40, 40, 40)
		pdf.SetXY(bx-blockW/2, ruleY+2.2)
		pdf.CellFormat(blockW, 6, sg.name, "", 0, "C", false, 0, "")
		pdf.SetFont("wenkai", "", 8)
		pdf.SetTextColor(110, 110, 110)
		pdf.SetXY(bx-blockW/2, ruleY+8)
		pdf.CellFormat(blockW, 4, "總召集人", "", 0, "C", false, 0, "")
	}
	officialSeal(pdf, pw-45, 157, 38, rec.Code)

	organisers(pdf, cx, 190.5)

	var buf bytes.Buffer
	if err := pdf.Output(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// signBlankTemplates makes the blank templates carry the handwritten signatures (still no holder, number or seal).
// Only the handover export sets it: the signed blank is what a reissue fills in when the signature files are absent.
var signBlankTemplates bool

// organisers prints the 主辦／協辦 logos in one row centred on cx, vertically centred on cy, under a hairline.
func organisers(pdf *fpdf.Fpdf, cx, cy float64) {
	type logo struct {
		file string
		h    float64
	}
	groups := []struct {
		label string
		logos []logo
	}{
		{"主辦單位", []logo{{"org-entangletech.png", 8.5}}},
		{"協辦單位", []logo{{"org-critical-issues.png", 6.5}, {"org-nceqis.png", 9}, {"org-sinica-south.png", 9}}},
	}
	const labelW, labelGap, logoGap, groupGap = 17.0, 3.0, 8.0, 12.0
	width := func(l logo) float64 {
		advImage(pdf, l.file)
		info := pdf.GetImageInfo(l.file)
		if info == nil {
			return 0
		}
		return l.h * info.Width() / info.Height()
	}
	total := -groupGap
	for _, g := range groups {
		total += groupGap + labelW + labelGap - logoGap
		for _, l := range g.logos {
			total += logoGap + width(l)
		}
	}
	pdf.SetDrawColor(20, 20, 20)
	pdf.SetLineWidth(0.2)
	pdf.Line(24, cy-8.2, 273, cy-8.2)
	x := cx - total/2
	pdf.SetFont("wenkai", "", 8.5)
	pdf.SetTextColor(110, 110, 110)
	for _, g := range groups {
		pdf.Text(x, cy+1.2, g.label)
		x += labelW + labelGap
		for i, l := range g.logos {
			if i > 0 {
				x += logoGap
			}
			w := width(l)
			placeImage(pdf, l.file, x, cy-l.h/2, w, 1)
			x += w
		}
		x += groupGap
	}
}
