package settlement

import "testing"

// Exported CSV opens in spreadsheets: a cell starting with a formula character must be neutralised.
func TestCSVSafeFieldNeutralisesFormulas(t *testing.T) {
	for in, want := range map[string]string{
		"=1+1":           "'=1+1",
		"+886912":        "'+886912",
		"-2":             "'-2",
		"@SUM(A1)":       "'@SUM(A1)",
		"  =HYPERLINK()": "'  =HYPERLINK()",
		"\t=cmd":         "'\t=cmd",
		"王小明":            "王小明",
		"":               "",
		"   ":            "   ",
		"a=b":            "a=b",
	} {
		if got := csvSafeField(in); got != want {
			t.Errorf("csvSafeField(%q) = %q; want %q", in, got, want)
		}
	}
}
