package checkins

import "testing"

func TestPlainSummary(t *testing.T) {
	got := plainSummary("## 注意\n**兩議程廳**全面禁止飲食，詳見[公告頁](https://x.test/a)。", 100)
	if want := "注意 兩議程廳全面禁止飲食，詳見公告頁。"; got != want {
		t.Errorf("got %q want %q", got, want)
	}
	if got := plainSummary("一二三四五六七八九十", 5); got != "一二三四五…" {
		t.Errorf("truncate got %q", got)
	}
}
