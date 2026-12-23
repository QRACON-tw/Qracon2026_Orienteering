package checkins

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"embed"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/go-pdf/fpdf"

	"qracon-orienteering/server/internal/auth"
)

// posterTotal is the number of posters in the exhibition (量子進程展).
const posterTotal = 15

//go:embed assets/adv/*
var advAssets embed.FS

// talkOrdinal mirrors talkAgendaIds in src/data/map-islands.ts: the island artwork number of each talk.
var talkOrdinal = map[string]int{"keynote-dialogue": 1, "quantum-annealing": 2, "quantum-basics": 3, "talk-ke-zhong-ting": 4,
	"high-speed-computing": 5, "error-correction": 6, "quantum-games": 7, "quantum-journey": 8, "talk-huang-yi-de": 9,
	"quantum-compilers": 10, "quantum-biology": 11, "industry-and-study": 12, "quantum-radar": 13}

// talkShort are the short island labels printed under the footprint map, indexed by island number.
var talkShort = [...]string{"", "開場嘉賓對談", "量子退火", "走進量子計算", "超導量子電腦", "高效能量子運算", "量子錯誤更正", "從遊戲認識量子",
	"量子之旅", "雲端量子電腦", "量子軟體編譯", "量子遇見生命", "量子產業與升學", "量子雷達"}

// participationExtra is an attended on-site lab tour or the NVIDIA workshop (attendance only, no score).
// posterTitle are the 15 collectable posters (圖鑑「量子入門」topics 01–15, src/data/quantum-guide.ts). Poster N is
// page N+2 of the exhibition (page 1 is the cover, page 2 the contents), which is how the thumbnails are numbered.
var posterTitle = [...]string{"", "古典危機與黑體", "光電效應", "物質波與二象性", "雙狹縫實驗", "波函數與量子態", "量子疊加與測量", "量子糾纏",
	"量子干涉與相位", "Bit 到 Qubit", "量子態與布洛赫球", "量子邏輯閘", "多位元量子電路", "量子演算法", "量子硬體與挑戰", "量子應用與未來"}

type participationExtra struct {
	Kind, Title, Place string // Kind is "lab" or "workshop"
	Starts, Ends       time.Time
}

type participationSession struct {
	ID, Name, Speaker, Place string
	Starts, Ends             time.Time
	Attended                 bool
	ReflectionChars          int
	NoteMinutes              int
}

// participationRecord is everything the 冒險紀錄 PDF prints. Games are intentionally absent.
type participationRecord struct {
	RealName, Nickname, Level, Avatar, Code string
	QXP, Tickets                            int
	Posters                                 []string
	Sessions                                []participationSession
	Extras                                  []participationExtra
}

// contactEmail is where anyone can ask the organisers to verify an exported record.
const contactEmail = "sqcs12345@gmail.com"

// recordCode is the verification number printed on an exported record: an HMAC (server key) over the kind of
// record, the holder and a digest of the printed content, so the organisers can recompute and confirm it.
func recordCode(key []byte, kind, userID, digest string) string {
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte("qracon:record:v1:" + kind + ":" + userID + ":" + digest))
	sum := mac.Sum(nil)
	n := binary.BigEndian.Uint64(sum[:8])
	out := make([]byte, codeLen)
	for i := range out {
		out[i] = codeAlphabet[n%uint64(len(codeAlphabet))]
		n /= uint64(len(codeAlphabet))
	}
	return string(out)
}

// codeAlphabet is the set of letters and digits that exist in the seal's own lettering (cut out of the stamp
// art as assets/adv/code-*.png); look-alikes such as O/0 and Q are left out.
const (
	codeAlphabet = "ACDEMNRTUV26"
	codeLen      = 6
)

// codeGlyph: pixel width, height and cap-line offset of each cut-out glyph (cap height is 73 px).
var codeGlyph = map[byte]struct{ w, h, top float64 }{
	'A': {78, 81, 3}, 'C': {69, 81, 3}, 'D': {70, 81, 3}, 'E': {64, 81, 3}, 'M': {86, 81, 3}, 'N': {77, 81, 3},
	'R': {73, 81, 2.9}, 'T': {68, 81, 2.9}, 'U': {76, 81, 2.9}, 'V': {74, 81, 2.9}, '2': {65, 81, 2.9}, '6': {67, 81, 2.9},
}

const codeCapPx = 73.0

// digest summarises everything the 冒險紀錄 prints, so the code changes if any figure changes.
func (r participationRecord) digest() string {
	h := sha256.New()
	fmt.Fprintf(h, "%s|%d|%s|%v|", r.RealName, r.QXP, r.Level, r.Posters)
	for _, s := range r.Sessions {
		fmt.Fprintf(h, "%s:%t:%d:%d|", s.ID, s.Attended, s.ReflectionChars, s.NoteMinutes)
	}
	for _, x := range r.Extras {
		fmt.Fprintf(h, "%s:%d|", x.Title, x.Starts.Unix())
	}
	return hex.EncodeToString(h.Sum(nil))
}

// fullName is the real name followed by a middle dot and the nickname, e.g. 王小明・鮪魚.
func (r participationRecord) fullName() string { return holderName(r.RealName, r.Nickname) }

// pdfSafe drops the characters the PDF library cannot embed: anything beyond the Basic Multilingual Plane (emoji such
// as 🍣) makes fpdf panic while writing the font subset, so a nickname or a reflection with one would break the export.
func pdfSafe(s string) string {
	return strings.Map(func(r rune) rune {
		if r > 0xFFFF {
			return -1
		}
		return r
	}, s)
}

func holderName(realName, nickname string) string {
	realName, nickname = pdfSafe(realName), pdfSafe(nickname)
	if nickname == "" || nickname == realName {
		return realName
	}
	return realName + "・" + nickname
}

func (r participationRecord) attended() (n, chars, minutes int) {
	for _, s := range r.Sessions {
		if s.Attended {
			n++
			chars += s.ReflectionChars
			minutes += s.NoteMinutes
		}
	}
	return
}

// exportParticipationPDF renders the caller's 冒險紀錄 (participation record) as an A4 PDF.
func (h *handler) exportParticipationPDF(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	on, err := h.postEventEnabled(ctx)
	if err != nil {
		internal(w)
		return
	}
	if !on {
		failure(w, http.StatusForbidden, "post_event_feature_closed")
		return
	}
	user, _ := auth.SessionIdentity(r)
	var rec participationRecord
	err = h.db.QueryRowContext(ctx, `SELECT u.display_name, COALESCE(NULLIF(u.nickname,''),''), COALESCE(u.avatar_id,''),
			(SELECT COALESCE(sum(points),0) FROM score_events e WHERE e.user_id=u.id AND e.status='posted')
		FROM users u WHERE u.id=$1`, user).Scan(&rec.RealName, &rec.Nickname, &rec.Avatar, &rec.QXP)
	if err != nil {
		internal(w)
		return
	}
	var bonus int
	rec.Level, bonus = levelOf(rec.QXP)
	rec.Tickets = rec.QXP/50 + bonus
	if prow, err := h.db.QueryContext(ctx, `SELECT DISTINCT poster_id FROM poster_scans WHERE user_id=$1 ORDER BY 1`, user); err == nil {
		for prow.Next() {
			var id string
			if prow.Scan(&id) == nil {
				rec.Posters = append(rec.Posters, id)
			}
		}
		prow.Close()
	}
	if erows, err := h.db.QueryContext(ctx, `SELECT e.kind, e.title, e.place, e.starts_at, e.ends_at
		FROM signup_events e WHERE e.starts_at IS NOT NULL AND EXISTS(SELECT 1 FROM participation_logs l
			WHERE l.user_id=$1 AND (l.target='lab:'||e.id OR l.target=e.id)) ORDER BY e.starts_at, e.position`, user); err == nil {
		for erows.Next() {
			var x participationExtra
			if erows.Scan(&x.Kind, &x.Title, &x.Place, &x.Starts, &x.Ends) == nil {
				rec.Extras = append(rec.Extras, x)
			}
		}
		erows.Close()
	}
	rows, err := h.db.QueryContext(ctx, `SELECT s.id, s.name, s.place, s.starts_at, s.ends_at,
			EXISTS(SELECT 1 FROM station_checkins c WHERE c.user_id=$1 AND c.station_id=s.id),
			COALESCE((SELECT f.char_count FROM reflections f WHERE f.user_id=$1 AND f.station_id=s.id),0),
			(SELECT count(*) FROM note_edit_minutes n WHERE n.user_id=$1 AND n.station_id=s.id)
		FROM stations s ORDER BY s.starts_at, s.id`, user)
	if err != nil {
		internal(w)
		return
	}
	defer rows.Close()
	for rows.Next() {
		var s participationSession
		if err := rows.Scan(&s.ID, &s.Name, &s.Place, &s.Starts, &s.Ends, &s.Attended, &s.ReflectionChars, &s.NoteMinutes); err != nil {
			internal(w)
			return
		}
		s.Speaker = reflectionSpeakers[s.ID]
		rec.Sessions = append(rec.Sessions, s)
	}
	if rows.Err() != nil {
		internal(w)
		return
	}
	rec.Code = recordCode(h.key, "adventure", user, rec.digest())
	body, err := renderParticipationPDF(rec, time.Now())
	if err != nil {
		internal(w)
		return
	}
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", `attachment; filename="qracon-2026-adventure-record.pdf"`)
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	_, _ = w.Write(body)
}

// advImage registers an embedded asset once and returns its registered name.
func advImage(pdf *fpdf.Fpdf, name string) string {
	if pdf.GetImageInfo(name) != nil {
		return name
	}
	raw, err := advAssets.ReadFile("assets/adv/" + name)
	if err != nil {
		raw, err = readPrivateAsset(name)
		if err != nil {
			return ""
		}
	}
	typ := "PNG"
	if strings.HasSuffix(name, ".jpg") {
		typ = "JPG"
	}
	pdf.RegisterImageOptionsReader(name, fpdf.ImageOptions{ImageType: typ}, bytes.NewReader(raw))
	return name
}

// readPrivateAsset loads artwork that must not live in the public repository, such as the organisers'
// handwritten signatures, from the folder named by QRACON_PRIVATE_ASSETS. Without that folder the
// artwork is simply left out of the document.
func readPrivateAsset(name string) ([]byte, error) {
	dir := os.Getenv("QRACON_PRIVATE_ASSETS")
	if dir == "" || name != filepath.Base(name) {
		return nil, os.ErrNotExist
	}
	return os.ReadFile(filepath.Join(dir, name))
}

// placeImage draws an embedded asset at (x, y) with the given width at the given opacity.
func placeImage(pdf *fpdf.Fpdf, name string, x, y, w float64, alpha float64) {
	n := advImage(pdf, name)
	if n == "" {
		return
	}
	pdf.SetAlpha(alpha, "Normal")
	pdf.ImageOptions(n, x, y, w, 0, false, fpdf.ImageOptions{ReadDpi: false}, 0, "")
	pdf.SetAlpha(1, "Normal")
}

// card draws a translucent white panel with a thin ink border.
func card(pdf *fpdf.Fpdf, x, y, w, h float64) {
	pdf.SetAlpha(0.62, "Normal")
	pdf.SetFillColor(255, 255, 255)
	pdf.Rect(x, y, w, h, "F")
	pdf.SetAlpha(1, "Normal")
	pdf.SetDrawColor(40, 40, 40)
	pdf.SetLineWidth(0.25)
	pdf.Rect(x, y, w, h, "D")
	// corner ticks, like a survey map
	pdf.SetLineWidth(0.6)
	for _, c := range [][4]float64{{x, y, 1, 1}, {x + w, y, -1, 1}, {x, y + h, 1, -1}, {x + w, y + h, -1, -1}} {
		pdf.Line(c[0], c[1], c[0]+c[2]*3, c[1])
		pdf.Line(c[0], c[1], c[0], c[1]+c[3]*3)
	}
	pdf.SetLineWidth(0.2)
}

func sectionTitle(pdf *fpdf.Fpdf, en, zh string) {
	pdf.SetFont("wenkai", "", 8.5)
	pdf.SetTextColor(110, 110, 110)
	pdf.CellFormat(0, 4.5, en, "", 1, "L", false, 0, "")
	pdf.SetFont("wenkai", "", 17)
	pdf.SetTextColor(20, 20, 20)
	pdf.CellFormat(0, 9, zh, "", 1, "L", false, 0, "")
	pdf.SetDrawColor(20, 20, 20)
	pdf.SetLineWidth(0.7)
	pdf.Line(20, pdf.GetY()+0.5, 44, pdf.GetY()+0.5)
	pdf.SetLineWidth(0.2)
	pdf.Ln(5)
}

// renderParticipationPDF lays out the 冒險紀錄: a cover, an overview with statistic cards and the island
// footprint, the agenda with a 已參與 stamp per attended session, and the poster collection. Pages sit on the
// grey interference paper used by the official site; the holder's real name is the watermark.
func renderParticipationPDF(rec participationRecord, now time.Time) ([]byte, error) {
	rec.RealName, rec.Nickname = pdfSafe(rec.RealName), pdfSafe(rec.Nickname)
	pdf := fpdf.New("P", "mm", "A4", "")
	pdf.SetMargins(20, 20, 20)
	pdf.SetAutoPageBreak(true, 20)
	pdf.SetTitle("QRACON 2026 冒險紀錄", true)
	pdf.SetCreationDate(now)
	pdf.AddUTF8FontFromBytes("wenkai", "", wenkai)
	pdf.RegisterImageOptionsReader("cover", fpdf.ImageOptions{ImageType: "JPG"}, bytes.NewReader(reflectionPaper))
	markOptions := fpdf.ImageOptions{ImageType: "PNG"}
	pdf.RegisterImageOptionsReader("wordmark", markOptions, bytes.NewReader(reflectionWordmark))

	paper := func(page int) {
		pdf.ClipRect(0, 0, 210, 297, false)
		offset := -float64((page*53)%120) - 5
		pdf.ImageOptions(advImage(pdf, "paper.jpg"), 0, offset, 210, 420, false, fpdf.ImageOptions{}, 0, "")
		// Wash the interference lines out so they stay a quiet background.
		pdf.SetAlpha(0.55, "Normal")
		pdf.SetFillColor(236, 236, 236)
		pdf.Rect(0, 0, 210, 297, "F")
		pdf.SetAlpha(1, "Normal")
		pdf.ClipEnd()
	}
	watermark := func() {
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
	}
	pdf.SetHeaderFunc(func() {
		if pdf.PageNo() == 1 {
			return
		}
		paper(pdf.PageNo())
		watermark()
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
		if pdf.PageNo() == 1 {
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

	n, chars, minutes := rec.attended()

	// Cover.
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
	pdf.CellFormat(0, 16, "冒險紀錄", "", 1, "L", false, 0, "")
	pdf.SetDrawColor(20, 20, 20)
	pdf.SetLineWidth(0.8)
	pdf.Line(17, pdf.GetY()+3, 120, pdf.GetY()+3)
	pdf.Ln(9)
	pdf.SetFont("wenkai", "", 20)
	pdf.CellFormat(0, 11, rec.fullName(), "", 1, "L", false, 0, "")
	pdf.SetFont("wenkai", "", 13)
	pdf.SetTextColor(50, 50, 50)
	pdf.CellFormat(0, 8, fmt.Sprintf("探索等級 %s　・　參與 %d / %d 場議程", rec.Level, n, len(rec.Sessions)), "", 1, "L", false, 0, "")
	pdf.SetFont("wenkai", "", 10)
	pdf.SetTextColor(110, 110, 110)
	pdf.CellFormat(0, 6, "2026.12.13　中央研究院南部院區", "", 1, "L", false, 0, "")
	pdf.SetLineWidth(0.2)
	pdf.SetLeftMargin(20)
	pdf.SetAutoPageBreak(true, 20)

	// Overview: profile, statistic cards, island footprint.
	pdf.AddPage()
	avatar := rec.Avatar
	if _, err := advAssets.ReadFile("assets/adv/avatar-" + avatar + ".png"); err != nil {
		avatar = "quantum-scout"
	}
	top := pdf.GetY()
	card(pdf, 20, top, 170, 38)
	placeImage(pdf, "avatar-"+avatar+".png", 24, top+3, 32, 1)
	pdf.SetXY(62, top+6)
	pdf.SetFont("wenkai", "", 8.5)
	pdf.SetTextColor(110, 110, 110)
	pdf.CellFormat(0, 4.5, "EXPLORER", "", 1, "L", false, 0, "")
	pdf.SetX(62)
	pdf.SetFont("wenkai", "", 22)
	pdf.SetTextColor(20, 20, 20)
	pdf.CellFormat(100, 11, rec.fullName(), "", 1, "L", false, 0, "")
	pdf.SetX(62)
	pdf.SetFont("wenkai", "", 10.5)
	pdf.SetTextColor(75, 75, 75)
	pdf.SetX(62)
	pdf.CellFormat(90, 6, "2026.12.13　中央研究院南部院區", "", 1, "L", false, 0, "")
	// level seal: Codex-designed black ink stamp for the holder's level
	lvl := rec.Level
	if _, err := advAssets.ReadFile("assets/adv/stamp-level-" + lvl + ".png"); err != nil {
		lvl = "Q"
	}
	if rec.Code != "" { // a blank template (no record number yet) carries no stamp
		pdf.TransformBegin()
		pdf.TransformRotate(-8, 171, top+19)
		placeImage(pdf, "stamp-level-"+lvl+".png", 171-17, top+19-17, 34, 0.95)
		pdf.TransformEnd()
	}
	pdf.SetY(top + 46)

	sectionTitle(pdf, "EXPLORATION", "探索統計")
	stats := [][3]string{
		{"量子探索值", strconv.Itoa(rec.QXP), "QXP"},
		{"抽獎券", strconv.Itoa(rec.Tickets), "張"},
		{"參與議程", fmt.Sprintf("%d / %d", n, len(rec.Sessions)), "場"},
		{"心得字數", strconv.Itoa(chars), "字"},
		{"共編時間", strconv.Itoa(minutes), "分鐘"},
		{"海報收集", fmt.Sprintf("%d / %d", len(rec.Posters), posterTotal), "張"},
	}
	gy := pdf.GetY()
	const cw, ch, gap = 54.0, 27.0, 4.0
	for i, s := range stats {
		x := 20 + float64(i%3)*(cw+gap)
		y := gy + float64(i/3)*(ch+gap)
		card(pdf, x, y, cw, ch)
		pdf.SetXY(x+4, y+3.5)
		pdf.SetFont("wenkai", "", 9)
		pdf.SetTextColor(110, 110, 110)
		pdf.CellFormat(cw-8, 4.5, s[0], "", 1, "L", false, 0, "")
		pdf.SetXY(x+4, y+10)
		pdf.SetFont("wenkai", "", 25)
		pdf.SetTextColor(20, 20, 20)
		pdf.CellFormat(cw-8, 12, s[1], "", 0, "L", false, 0, "")
		pdf.SetXY(x+4, y+21)
		pdf.SetFont("wenkai", "", 8.5)
		pdf.SetTextColor(110, 110, 110)
		pdf.CellFormat(cw-8, 4, s[2], "", 0, "L", false, 0, "")
	}
	pdf.SetY(gy + 2*ch + gap + 9)

	items := rec.items()
	sectionTitle(pdf, "ISLAND FOOTPRINT", "島嶼足跡")
	iy := pdf.GetY()
	const perRow, iw = 5, 29.0
	for i, it := range items {
		col, row := i%perRow, i/perRow
		x := 20 + float64(col)*((170-iw)/float64(perRow-1))
		y := iy + float64(row)*31
		a := 0.2
		if it.Attended {
			a = 1
		}
		placeImage(pdf, it.Image, x, y, iw, a)
		pdf.SetXY(x-4, y+18)
		pdf.SetFont("wenkai", "", 7)
		pdf.SetTextColor(130, 130, 130)
		pdf.CellFormat(iw+8, 3.5, it.Tag, "", 1, "C", false, 0, "")
		pdf.SetX(x - 4)
		pdf.SetFont("wenkai", "", 8.5)
		if it.Attended {
			pdf.SetTextColor(20, 20, 20)
		} else {
			pdf.SetTextColor(150, 150, 150)
		}
		pdf.CellFormat(iw+8, 4.5, it.Short, "", 0, "C", false, 0, "")
	}

	// Agenda with island, stamp and per-session figures, in time order. Use as few pages as fit at a
	// readable minimum row height, split the rows evenly over them, and stretch the rows so each page is
	// filled instead of ending half empty.
	const minRow, maxRow, bottom = 15.5, 30.0, 279.0
	agenda := rec.agendaRows()
	pdf.AddPage()
	sectionTitle(pdf, "SESSIONS", "議程參與")
	pdf.SetAutoPageBreak(false, 0)
	avail := bottom - pdf.GetY()
	pages := int(math.Ceil(float64(len(agenda)) * minRow / avail))
	if pages < 1 {
		pages = 1
	}
	each := (len(agenda) + pages - 1) / pages
	rowH := math.Min(maxRow, avail/float64(each))
	for i, it := range agenda {
		if i > 0 && i%each == 0 {
			pdf.AddPage()
		}
		y := pdf.GetY()
		a := 0.28
		if it.Attended {
			a = 1
		}
		iw := math.Min(26, rowH*1.25)
		placeImage(pdf, it.Image, 20+(26-iw)/2, y+(rowH-iw*0.62)/2, iw, a)
		// Compact type when 15 rows share one page.
		titleSize, titleH, subSize, subH := 11.5, 6.0, 8.5, 4.5
		if rowH < 19 {
			titleSize, titleH, subSize, subH = 10.5, 5.2, 7.8, 4.0
		}
		textH := titleH + subH
		if it.Attended && it.Detail != "" {
			textH += subH
		}
		pdf.SetXY(48, y+(rowH-textH)/2)
		pdf.SetFont("wenkai", "", titleSize)
		if it.Attended {
			pdf.SetTextColor(20, 20, 20)
		} else {
			pdf.SetTextColor(135, 135, 135)
		}
		pdf.CellFormat(102, titleH, truncatePDF(pdf, it.Name, 100), "", 1, "L", false, 0, "")
		pdf.SetX(48)
		pdf.SetFont("wenkai", "", subSize)
		pdf.SetTextColor(110, 110, 110)
		pdf.CellFormat(102, subH, truncatePDF(pdf, it.Tag+"　"+it.Meta, 100), "", 1, "L", false, 0, "")
		if it.Attended {
			if it.Detail != "" {
				pdf.SetX(48)
				pdf.CellFormat(102, subH, it.Detail, "", 1, "L", false, 0, "")
			}
			attendedStamp(pdf, 172, y+rowH/2, math.Min(27, (rowH-2)*2))
		}
		// No divider under the last row of a page: the footer rule is right there.
		if i%each != each-1 && i != len(agenda)-1 {
			pdf.SetDrawColor(150, 150, 150)
			pdf.SetLineWidth(0.15)
			pdf.Line(20, y+rowH, 190, y+rowH)
		}
		pdf.SetY(y + rowH)
	}

	// Poster collection over two pages (9 + 6), each poster with its title and, once collected,
	// a round seal pressed on its lower right corner. The second page ends with a closing note.
	have := map[string]bool{}
	for _, p := range rec.Posters {
		if _, err := strconv.Atoi(p); err == nil {
			have[p] = true
		}
	}
	got := 0
	for i := 1; i <= posterTotal; i++ {
		if have[fmt.Sprintf("%02d", i)] {
			got++
		}
	}
	pdf.SetAutoPageBreak(false, 0)
	const pw, cols, perPage = 46.5, 3, 9
	ph := pw * 678 / 480
	const pitchY = 78.7
	colGap := (170 - cols*pw) / (cols - 1)
	var py float64
	for i := 1; i <= posterTotal; i++ {
		if (i-1)%perPage == 0 {
			pdf.AddPage()
			if i == 1 {
				// One heading only; the collected stamps on the posters already say what is collected.
				sectionTitle(pdf, "POSTER COLLECTION", "海報收集")
				py = 46
			} else {
				py = 32
			}
		}
		id := fmt.Sprintf("%02d", i)
		k := (i - 1) % perPage
		x := 20 + float64(k%cols)*(pw+colGap)
		y := py + float64(k/cols)*pitchY
		a := 0.22
		if have[id] {
			a = 1
		}
		placeImage(pdf, "poster-"+id+".jpg", x, y, pw, a)
		pdf.SetDrawColor(40, 40, 40)
		pdf.SetLineWidth(0.2)
		pdf.Rect(x, y, pw, ph, "D")
		pdf.SetXY(x-8, y+ph+2.5)
		pdf.SetFont("wenkai", "", 11.5)
		if have[id] {
			pdf.SetTextColor(20, 20, 20)
		} else {
			pdf.SetTextColor(150, 150, 150)
		}
		pdf.CellFormat(pw+16, 6.5, truncatePDF(pdf, posterTitle[i], pw+14), "", 0, "C", false, 0, "")
		if have[id] {
			collectedStamp(pdf, x+pw-11.5, y+ph-6, 23)
		}
	}
	closingNote(pdf, 188, "謝謝你，一起探索量子", []string{
		"2026 年 12 月 13 日，你走進了中央研究院南部院區，",
		"在各個議程之間留下了屬於自己的足跡。",
		"每一次的好奇停留，都是一次的交流與思考，",
		"這都是你今年在量子世界中探索的一部分。",
		"願這份紀錄，是你與量子世界下一次相遇的起點。",
	}, fmt.Sprintf("%d 場議程 ・ %d 張海報 ・ %d QXP ・ 等級 %s", n, got, rec.QXP, rec.Level), rec.Code)

	var buf bytes.Buffer
	if err := pdf.Output(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// advItem is one island / agenda entry of the record: a talk, a lab tour or the NVIDIA workshop.
type advItem struct {
	Image, Tag, Short, Name, Meta, Detail string
	Attended                              bool
	Starts                                time.Time
}

// items lists the islands of the footprint: every talk, then the attended lab tours and workshop.
func (r participationRecord) items() []advItem {
	var out []advItem
	for _, s := range r.Sessions {
		o, ok := talkOrdinal[s.ID]
		if !ok {
			continue
		}
		out = append(out, advItem{Image: fmt.Sprintf("island-%02d.png", o), Tag: fmt.Sprintf("NO.%02d", o), Short: talkShort[o],
			Name: s.Name, Meta: e2meta(s), Attended: s.Attended, Starts: s.Starts,
			Detail: fmt.Sprintf("心得 %d 字　・　共編 %d 分鐘", s.ReflectionChars, s.NoteMinutes)})
	}
	for _, x := range r.Extras {
		it := advItem{Image: "island-lab.png", Tag: "LAB", Short: "實驗室參訪", Name: x.Title, Attended: true, Starts: x.Starts,
			Meta:   fmt.Sprintf("%s　%s–%s", x.Place, x.Starts.In(taipei).Format("15:04"), x.Ends.In(taipei).Format("15:04")),
			Detail: "現場報到"}
		if x.Kind == "workshop" {
			it.Image, it.Tag, it.Short = "island-workshop.png", "WORKSHOP", "NVIDIA 工作坊"
		}
		out = append(out, it)
	}
	return out
}

// agendaRows is items() sorted by start time (stable, so talks keep their order).
func (r participationRecord) agendaRows() []advItem {
	out := r.items()
	sort.SliceStable(out, func(i, j int) bool { return out[i].Starts.Before(out[j].Starts) })
	return out
}

func e2meta(s participationSession) string {
	m := fmt.Sprintf("%s　%s–%s", s.Place, s.Starts.In(taipei).Format("15:04"), s.Ends.In(taipei).Format("15:04"))
	if s.Speaker != "" {
		m = "講者：" + s.Speaker + "　" + m
	}
	return m
}

// issuedSeals maps a verification code to the seal PNG the certificate tool made for it. It is only filled by the
// batch exports (from QRACON_SEALS_JSON); the live server keeps the built-in seal.
var issuedSeals = map[string]string{}

// officialSeal presses the navy QRACON seal centred on (cx, cy), at a per-record random tilt, and prints the record number
// inside its ribbon so the number is part of the seal itself.
func officialSeal(pdf *fpdf.Fpdf, cx, cy, d float64, code string) {
	if code == "" { // blank template: the frame stays empty
		return
	}
	// Pressed by hand: a hair off-centre and a degree or two crooked, but always essentially upright. The pose
	// comes from the record number, so re-exporting the same record gives the same page. The record number is
	// set in the seal's own lettering on the blank band between the cat and the lower ring text.
	pose := sha256.Sum256([]byte("seal-pose:" + code))
	angle := float64(int(pose[0])%61-30) / 10 // −3.0° … +3.0°
	cx += float64(int(pose[1])%19-9) / 10     // ±0.9 mm
	cy += float64(int(pose[2])%19-9) / 10
	pdf.TransformBegin()
	defer pdf.TransformEnd()
	pdf.TransformRotate(angle, cx, cy)
	// A seal issued by the (private) certificate tool replaces the built-in one: it already carries the year, the code
	// and the document's slogan, and is a little wider than the inner frame because its ring text sits outside it.
	if file, ok := issuedSeals[code]; ok {
		if raw, err := os.ReadFile(file); err == nil {
			name := "seal-" + code
			if pdf.GetImageInfo(name) == nil {
				pdf.RegisterImageOptionsReader(name, fpdf.ImageOptions{ImageType: "PNG"}, bytes.NewReader(raw))
			}
			placeImage(pdf, name, cx-d/2, cy-d/2, d, 0.94)
			return
		}
	}
	placeImage(pdf, "stamp-official9.png", cx-d/2, cy-d/2, d, 0.94)
	const gap = 9.0 // px between glyphs: tightly set, like the ring text
	total := -gap
	for i := 0; i < len(code); i++ {
		g, ok := codeGlyph[code[i]]
		if !ok {
			return
		}
		total += g.w + gap
	}
	scale := 0.44 * d / total // mm per px
	x := cx - total*scale/2
	mid := cy - d/2 + 0.683*d
	for i := 0; i < len(code); i++ {
		g := codeGlyph[code[i]]
		placeImage(pdf, "code-"+string(code[i])+".png", x, mid-codeCapPx*scale/2-g.top*scale, g.w*scale, 0.94)
		x += (g.w + gap) * scale
	}
}

// closingNote is the sign-off at the bottom of the last page: a thank-you, the day in numbers, the handwritten
// signature and the cat. Everything is centred between the rule at top and the footer rule (y = 282).
func closingNote(pdf *fpdf.Fpdf, top float64, title string, lines []string, summary, code string) {
	pdf.SetDrawColor(20, 20, 20)
	pdf.SetLineWidth(0.2)
	pdf.Line(20, top, 190, top)
	const bottom, textH = 282.0, 90.0
	y0 := top + (bottom-top-textH)/2
	// Right column: the cat peeking over a lens frame (with thin quantum orbits around it) whose empty middle is the
	// frame the seal is pressed into. cat-lens.png is 873 × 1100 px; the empty circle is centred at (410.1, 649.8)
	// with radius 318.4.
	const artW, artPx, artH = 64.0, 873.0, 1100.0
	k := artW / artPx
	artX, artY := 190-artW, 282.1-artH*k // the handle's end sits right on the footer rule
	placeImage(pdf, "cat-lens.png", artX, artY, artW, 1)
	officialSeal(pdf, artX+410.1*k, artY+649.8*k, 2*318.4*k*0.985, code)
	pdf.SetXY(20, y0)
	pdf.SetFont("wenkai", "", 9.5)
	pdf.SetTextColor(110, 110, 110)
	pdf.CellFormat(104, 5.2, "THANK YOU FOR EXPLORING", "", 1, "L", false, 0, "")
	pdf.SetX(20)
	pdf.SetFont("wenkai", "", 24)
	pdf.SetTextColor(20, 20, 20)
	pdf.CellFormat(104, 14, title, "", 1, "L", false, 0, "")
	pdf.SetDrawColor(20, 20, 20)
	pdf.SetLineWidth(0.8)
	pdf.Line(20, pdf.GetY()+1.2, 46, pdf.GetY()+1.2)
	pdf.Ln(6)
	pdf.SetFont("wenkai", "", 11.5)
	pdf.SetTextColor(60, 60, 60)
	for _, l := range lines {
		pdf.SetX(20)
		pdf.CellFormat(104, 7.2, l, "", 1, "L", false, 0, "")
	}
	pdf.Ln(2.5)
	pdf.SetX(20)
	pdf.SetFont("wenkai", "", 11.5)
	pdf.SetTextColor(20, 20, 20)
	pdf.CellFormat(104, 6.6, summary, "", 1, "L", false, 0, "")
	pdf.Ln(5)
	// Signed by hand: the team's handwritten signature (as on the 參與證明) instead of a typeset sign-off.
	const signW = 64.0
	signH := signW * 190 / 1400
	if code != "" || signBlankTemplates { // a blank template is left unsigned unless asked for the signed base
		placeImage(pdf, "signature-team.png", 19, pdf.GetY()-1, signW, 0.96)
	}
	pdf.SetY(pdf.GetY() + signH + 1.5)
	pdf.SetX(20)
	pdf.SetFont("wenkai", "", 10)
	pdf.SetTextColor(110, 110, 110)
	pdf.CellFormat(80, 6, contactEmail, "", 1, "L", false, 0, "")
}

// attendedStamp presses the 「已參與」 seal (Codex-designed artwork, 2:1) centred on (cx, cy), tilted a little.
func attendedStamp(pdf *fpdf.Fpdf, cx, cy, w float64) {
	pdf.TransformBegin()
	pdf.TransformRotate(-6, cx, cy)
	placeImage(pdf, "stamp-attended.png", cx-w/2, cy-w/4, w, 0.94)
	pdf.TransformEnd()
}

// collectedStamp presses the rectangular 「已蒐集」 seal (Codex-designed artwork, 2:1) centred on (cx, cy), tilted
// a little. It is deliberately not round, so it never competes with the round level and official seals.
func collectedStamp(pdf *fpdf.Fpdf, cx, cy, w float64) {
	pdf.TransformBegin()
	pdf.TransformRotate(-8, cx, cy)
	placeImage(pdf, "stamp-collected.png", cx-w/2, cy-w/4, w, 0.94)
	pdf.TransformEnd()
}

// truncatePDF shortens text with an ellipsis so it fits in width mm on one line.
func truncatePDF(pdf *fpdf.Fpdf, text string, width float64) string {
	if pdf.GetStringWidth(text) <= width {
		return text
	}
	r := []rune(text)
	for len(r) > 1 && pdf.GetStringWidth(string(r)+"…") > width {
		r = r[:len(r)-1]
	}
	return string(r) + "…"
}
