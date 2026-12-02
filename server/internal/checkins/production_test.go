package checkins

import (
	"reflect"
	"testing"
)

func TestCleanTeams(t *testing.T) {
	got := cleanTeams([]string{"議程組", "unknown", "議程組", "機動組"})
	if !reflect.DeepEqual(got, []string{"議程組", "機動組"}) {
		t.Fatal(got)
	}
}
func TestLevelAndWeight(t *testing.T) {
	for _, tt := range []struct {
		q     int
		level string
		bonus int
	}{{0, "Q", 1}, {199, "Q", 1}, {200, "S", 3}, {599, "S", 3}, {600, "SS", 5}, {1199, "SS", 5}, {1200, "SSS", 7}} {
		level, bonus := levelOf(tt.q)
		if level != tt.level || bonus != tt.bonus {
			t.Errorf("%d: %s %d", tt.q, level, bonus)
		}
	}
	for i, want := range []float64{1, .75, .5, .25, .25} {
		if got := winFactor(i); got != want {
			t.Errorf("%d: %v", i, got)
		}
	}
}
func TestParticipationPoints(t *testing.T) {
	p := participationRule{ladder: []int{25, 10, 5}}
	for i, want := range []int{25, 10, 5, 5} {
		if got := p.points(i); got != want {
			t.Errorf("%d: %d", i, got)
		}
	}
}
func TestSignupLabel(t *testing.T) {
	for _, tt := range []struct {
		index int
		want  string
	}{{1, "#01 票"}, {10, "#10 票"}, {100, "#100 票"}} {
		if got := signupLabel(tt.index, "票"); got != tt.want {
			t.Errorf("got %q", got)
		}
	}
}
