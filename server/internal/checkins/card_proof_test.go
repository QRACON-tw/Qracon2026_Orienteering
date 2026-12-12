package checkins

import "testing"

func TestParseCardInput(t *testing.T) {
	cases := map[string]string{
		"https://qracon.entangletech.tw/2026/orienteering/b/?c=HJZBG3FY86": "HJZBG3FY86",
		"https://x.test/b/?c=HJZBG3FY86&utm=1":                             "",
		"https://x.test/b/HJZBG3FY86":                                      "HJZBG3FY86",
		"HJZBG3FY86":                                                       "HJZBG3FY86",
		"hjzbg3fy86":                                                       "HJZBG3FY86",
		" https://x.test/b/?c=HJZBG3FY86 \n":                               "HJZBG3FY86",
		"https://x.test/p/?t=HJZBG3FY86":                                   "HJZBG3FY86",
		"not a card":                                                       "",
	}
	for in, want := range cases {
		got, ok := parseCardInput(in)
		if (want == "") == ok || got != want {
			t.Errorf("parseCardInput(%q) = %q,%v want %q", in, got, ok, want)
		}
	}
}
