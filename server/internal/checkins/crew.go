package checkins

import (
	"crypto/rand"
	"net/http"
	"strings"
	"unicode/utf8"

	"qracon-orienteering/server/internal/auth"
)

// Teams a crew member can belong to (multi-select).
var crewTeams = map[string]bool{"召組": true, "議程組": true, "機動組": true, "設計組": true, "行銷組": true, "財務組": true, "攝影組": true}

func principalSuper(r *http.Request) bool {
	p, ok := auth.PrincipalFromRequest(r)
	return ok && p.Super
}

func requireSuper(w http.ResponseWriter, r *http.Request) bool {
	if p, ok := auth.PrincipalFromRequest(r); ok && p.Super {
		return true
	}
	failure(w, http.StatusForbidden, "super_admin_only")
	return false
}

// newSerial inserts one fresh unbound card serial (optionally bound right away) and returns it.
func (h *handler) newSerial(r *http.Request) (string, error) {
	for range 5 {
		buf := make([]byte, 10)
		if _, err := rand.Read(buf); err != nil {
			return "", err
		}
		var s strings.Builder
		for _, b := range buf {
			s.WriteByte(crockford[int(b)%len(crockford)])
		}
		res, err := h.db.ExecContext(r.Context(), "INSERT INTO nfc_cards(serial) VALUES($1) ON CONFLICT DO NOTHING", s.String())
		if err != nil {
			return "", err
		}
		if n, _ := res.RowsAffected(); n == 1 {
			return s.String(), nil
		}
	}
	return "", errSerialExhausted
}

type serialError string

func (e serialError) Error() string { return string(e) }

const errSerialExhausted = serialError("serial space exhausted")

// newCrewCard (super admin only): create a crew member with nickname and team(s), and a card already bound to
// them. The phone then writes the card.
func (h *handler) newCrewCard(w http.ResponseWriter, r *http.Request) {
	if !requireSuper(w, r) {
		return
	}
	var in struct {
		Nickname string   `json:"nickname"`
		Teams    []string `json:"teams"`
	}
	if !decodeLimit(w, r, &in, 2048) {
		return
	}
	nick := strings.TrimSpace(in.Nickname)
	if n := utf8.RuneCountInString(nick); n == 0 || n > 20 || strings.ContainsAny(nick, "<>@") {
		failure(w, http.StatusBadRequest, "invalid_nickname")
		return
	}
	teams := []string{}
	seen := map[string]bool{}
	for _, t := range in.Teams {
		if crewTeams[t] && !seen[t] {
			seen[t] = true
			teams = append(teams, t)
		}
	}
	if len(teams) == 0 {
		failure(w, http.StatusBadRequest, "invalid_teams")
		return
	}
	if taken, err := h.nicknameTaken(r, nick, ""); err != nil || taken {
		if err != nil {
			internal(w)
		} else {
			failure(w, http.StatusConflict, "nickname_taken")
		}
		return
	}
	serial, err := h.newSerial(r)
	if err != nil {
		internal(w)
		return
	}
	actor, _ := auth.SessionIdentity(r)
	var id string
	err = h.db.QueryRowContext(r.Context(), `WITH u AS (
			INSERT INTO users(id,ticket_number,password_hash,display_name,nickname,avatar_id,role,status,teams)
			VALUES('crew-'||lower($1),'CREW-'||$1,'!',$2,$2,'quantum-scout','attendee','active',$3) RETURNING id)
		UPDATE nfc_cards SET user_id=(SELECT id FROM u), bound_at=clock_timestamp(), bound_by=$4 WHERE serial=$1 RETURNING user_id`,
		serial, nick, "{"+strings.Join(teams, ",")+"}", actor).Scan(&id)
	if err != nil {
		internal(w)
		return
	}
	respond(w, http.StatusCreated, map[string]string{"serial": serial, "userId": id})
}

// teamStandings: crew competition by team (a member in several teams counts for each).
func (h *handler) teamStandings(w http.ResponseWriter, r *http.Request) {
	rows, err := h.db.QueryContext(r.Context(), `
		WITH m AS (SELECT u.id, COALESCE(NULLIF(u.nickname,''),u.display_name) name, t team,
			(SELECT COALESCE(sum(points),0) FROM score_events e WHERE e.user_id=u.id AND e.status='posted') qxp
			FROM users u, unnest(u.teams) t WHERE u.status='active')
		SELECT team, count(*), COALESCE(sum(qxp),0), COALESCE(round(avg(qxp))::int,0),
			(SELECT name FROM m m2 WHERE m2.team=m.team ORDER BY qxp DESC, name LIMIT 1),
			COALESCE(max(qxp),0)
		FROM m GROUP BY team ORDER BY 4 DESC, 3 DESC`)
	if err != nil {
		internal(w)
		return
	}
	defer rows.Close()
	type row struct {
		Team    string `json:"team"`
		Members int    `json:"members"`
		Total   int    `json:"total"`
		Average int    `json:"average"`
		Top     string `json:"top"`
		TopQXP  int    `json:"topQxp"`
	}
	out := []row{}
	for rows.Next() {
		var x row
		if rows.Scan(&x.Team, &x.Members, &x.Total, &x.Average, &x.Top, &x.TopQXP) != nil {
			internal(w)
			return
		}
		out = append(out, x)
	}
	respond(w, http.StatusOK, out)
}
