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

func TestPlainSummaryDropsListMarkers(t *testing.T) {
	got := plainSummary("加開兩場：\n\n- **第 5 梯**：14:00\n- **第 6 梯**：14:30\n1. 先報名\n2) 再入場\n- [ ] 帶證件", 200)
	want := "加開兩場： 第 5 梯：14:00 第 6 梯：14:30 先報名 再入場 帶證件"
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestKnownPushEndpoint(t *testing.T) {
	for endpoint, want := range map[string]bool{
		"https://fcm.googleapis.com/fcm/send/abc":                true,
		"https://updates.push.services.mozilla.com/wpush/v2/abc": true,
		"https://web.push.apple.com/QabC":                        true,
		"https://wns2-par02p.notify.windows.com/?token=abc":      true,
		"https://evil.example/x":                                 false,
		"https://fcm.googleapis.com.evil.example/x":              false,
		"http://fcm.googleapis.com/fcm/send/abc":                 false,
		"https://user@fcm.googleapis.com/fcm/send/abc":           false,
		"https://fcm.googleapis.com:8443/fcm/send/abc":           false,
		"https://127.0.0.1/x":                                    false,
		"https://x.push.apple.com.evil.example/":                 false,
	} {
		if got := knownPushEndpoint(endpoint); got != want {
			t.Errorf("%s: got %v want %v", endpoint, got, want)
		}
	}
}
