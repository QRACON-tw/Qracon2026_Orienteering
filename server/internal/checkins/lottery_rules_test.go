package checkins

import "testing"

// The 2026-12-02 rule (docs/15-scoring-rules-20261212.md): level by QXP (Q 0, S 200, SS 600, SSS 1200),
// tickets = ⌊QXP÷50⌋ + level bonus (1/3/5/7), and each earlier win lowers the draw weight.
func TestLevelOfFollowsQXPThresholds(t *testing.T) {
	for _, c := range []struct {
		qxp   int
		level string
		bonus int
	}{
		{0, "Q", 1}, {199, "Q", 1},
		{200, "S", 3}, {599, "S", 3},
		{600, "SS", 5}, {1199, "SS", 5},
		{1200, "SSS", 7}, {5000, "SSS", 7},
	} {
		level, bonus := levelOf(c.qxp)
		if level != c.level || bonus != c.bonus {
			t.Errorf("levelOf(%d) = %s,%d; want %s,%d", c.qxp, level, bonus, c.level, c.bonus)
		}
	}
}

func TestTicketsAreQXPOver50PlusBonus(t *testing.T) {
	for _, c := range []struct{ qxp, tickets int }{
		{0, 1}, {49, 1}, {50, 2}, {199, 4}, {200, 7}, {600, 17}, {1200, 31},
	} {
		_, bonus := levelOf(c.qxp)
		if got := c.qxp/50 + bonus; got != c.tickets {
			t.Errorf("tickets(%d) = %d; want %d", c.qxp, got, c.tickets)
		}
	}
}

func TestWinFactorLowersWeightPerWin(t *testing.T) {
	for wins, want := range map[int]float64{-1: 1, 0: 1, 1: .75, 2: .5, 3: .25, 9: .25} {
		if got := winFactor(wins); got != want {
			t.Errorf("winFactor(%d) = %v; want %v", wins, got, want)
		}
	}
}
