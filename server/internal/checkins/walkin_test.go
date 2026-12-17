package checkins

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Requests that fail validation never reach the database, so the handler can be exercised with a zero-value one.
func TestWalkInRejectsBadInput(t *testing.T) {
	h := &handler{}
	for _, tc := range []struct {
		name, body, want string
		status           int
	}{
		{"unknown kind", `{"kind":"x"}`, "invalid_kind", http.StatusBadRequest},
		{"bad diet", `{"kind":"ticket","name":"甲","email":"a@example.com","diet":"fish"}`, "invalid_diet", http.StatusBadRequest},
		{"meal needs a diet", `{"kind":"meal","userId":"u1"}`, "invalid_diet", http.StatusBadRequest},
		{"ticket needs a name", `{"kind":"ticket","name":"  ","email":"a@example.com"}`, "invalid_name", http.StatusBadRequest},
		{"name too long", `{"kind":"ticket","name":"` + strings.Repeat("長", 41) + `","email":"a@example.com"}`, "invalid_name", http.StatusBadRequest},
		{"nickname too long", `{"kind":"ticket","name":"甲","nickname":"` + strings.Repeat("暱", 21) + `","email":"a@example.com"}`, "invalid_name", http.StatusBadRequest},
		{"email missing", `{"kind":"ticket","name":"甲"}`, "invalid_email", http.StatusBadRequest},
		{"email malformed", `{"kind":"ticket","name":"甲","email":"nope"}`, "invalid_email", http.StatusBadRequest},
		{"email with display name", `{"kind":"ticket","name":"甲","email":"Eve <a@example.com>"}`, "invalid_email", http.StatusBadRequest},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/api/worker/walkin", strings.NewReader(tc.body))
			req.Header.Set("Content-Type", "application/json")
			h.walkIn(rec, req)
			if rec.Code != tc.status || !strings.Contains(rec.Body.String(), tc.want) {
				t.Fatalf("got %d %s, want %d %s", rec.Code, rec.Body.String(), tc.status, tc.want)
			}
		})
	}
}

func TestWalkInFindNeedsTwoCharacters(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/worker/walkin/find", strings.NewReader(`{"q":"李"}`))
	req.Header.Set("Content-Type", "application/json")
	(&handler{}).walkInFind(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"matches":[]`) {
		t.Fatalf("got %d %s", rec.Code, rec.Body.String())
	}
}
