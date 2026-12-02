package checkins

import (
	"net/http"
	"strings"
	"unicode/utf8"

	"qracon-orienteering/server/internal/auth"
)

// myNickname: one KKTIX order can hold several tickets under the same buyer name, so every attendee sets a
// nickname on first sign-in; it is what the game, lottery and results show publicly.
func (h *handler) myNickname(w http.ResponseWriter, r *http.Request) {
	user, _ := auth.SessionIdentity(r)
	if r.Method == http.MethodGet {
		var nick string
		if err := h.db.QueryRowContext(r.Context(), `SELECT nickname FROM users WHERE id=$1`, user).Scan(&nick); err != nil {
			internal(w)
			return
		}
		respond(w, http.StatusOK, map[string]string{"nickname": nick})
		return
	}
	var in struct {
		Nickname string `json:"nickname"`
	}
	if !decodeLimit(w, r, &in, 512) {
		return
	}
	nick := strings.TrimSpace(in.Nickname)
	if n := utf8.RuneCountInString(nick); n == 0 || n > 20 || strings.ContainsAny(nick, "<>@") {
		failure(w, http.StatusBadRequest, "invalid_nickname")
		return
	}
	if taken, err := h.nicknameTaken(r, nick, user); err != nil || taken {
		if err != nil {
			internal(w)
		} else {
			failure(w, http.StatusConflict, "nickname_taken")
		}
		return
	}
	if _, err := h.db.ExecContext(r.Context(), `UPDATE users SET nickname=$2 WHERE id=$1`, user, nick); err != nil {
		internal(w)
		return
	}
	respond(w, http.StatusOK, map[string]string{"nickname": nick})
}

func (h *handler) nicknameTaken(r *http.Request, nick, except string) (bool, error) {
	if nick == "" {
		return false, nil
	}
	var taken bool
	err := h.db.QueryRowContext(r.Context(), `SELECT EXISTS(SELECT 1 FROM users WHERE lower(nickname)=lower($1) AND id<>$2)`, nick, except).Scan(&taken)
	return taken, err
}
