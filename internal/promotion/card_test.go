package promotion

import "testing"

func TestPromotionTarget(t *testing.T) {
	const host = "shop.example.com"
	if !ValidTarget("https://shop.example.com/p?ref=ccbox&sku=x%2By", host) {
		t.Fatal("referral rejected")
	}
	for _, u := range []string{"http://shop.example.com", "https://shop.example.com.bad.org", "https://shop.example.com@bad.org", "https://shop.example.com:443", "file:///x", "https://shop.example.com\\@example.org", "https://shop.example.com/%0a", "https://shop.example.com/#bad", "https://shop.example.com//bad", "https://shop.example.com/a b"} {
		if ValidTarget(u, host) {
			t.Error(u)
		}
	}
	for _, d := range []string{"localhost", "127.0.0.1", "[::1]", "bad.local", "*.example.org", "x..org", "0x7f.1", "2130706433", "xn--pay.com", "shop.example.com."} {
		if ValidDomain(d) {
			t.Error(d)
		}
	}
}
