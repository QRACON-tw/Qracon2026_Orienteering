package checkins

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"strconv"
	"strings"
	"time"
)

func (h *handler) sign(kind, id string, period int64) string {
	body := id + "." + strconv.FormatInt(period, 36)
	mac := hmac.New(sha256.New, h.key)
	mac.Write([]byte("qracon:checkin:" + kind + ":" + body))
	return body + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil)[:16])
}

func (h *handler) verify(kind, code string, now time.Time) (string, bool) {
	parts := strings.Split(code, ".")
	if len(code) > 160 || len(parts) != 3 || parts[0] == "" {
		return "", false
	}
	period, err := strconv.ParseInt(parts[1], 36, 64)
	if err != nil {
		return "", false
	}
	minimum, maximum := now.Unix()/30-1, now.Unix()/30
	if kind == "receipt" || strings.HasPrefix(kind, "replacement:") {
		minimum, maximum = now.Unix()-300, now.Unix()
	}
	return parts[0], period >= minimum && period <= maximum &&
		hmac.Equal([]byte(code), []byte(h.sign(kind, parts[0], period)))
}
