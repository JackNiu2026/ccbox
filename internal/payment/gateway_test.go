package payment

import "testing"

func TestConfirmedSettlement(t *testing.T) {
	intent := Intent{Channel: Mock, Merchant: "ccbox-sandbox", Order: "ord1", AmountFen: 3900, Currency: "CNY", Expires: 200}
	paid := Simulate(intent, 150)
	if !intent.Accepts(paid) {
		t.Fatal("valid mock settlement refused")
	}
	for _, change := range []func(*Settlement){
		func(p *Settlement) { p.Channel = Alipay },
		func(p *Settlement) { p.Merchant = "other" },
		func(p *Settlement) { p.Order = "ord2" },
		func(p *Settlement) { p.AmountFen = 1 },
		func(p *Settlement) { p.Currency = "USD" },
		func(p *Settlement) { p.Transaction = "" },
		func(p *Settlement) { p.PaidAt = 200 },
		func(p *Settlement) { p.PaidAt = 0 },
		func(p *Settlement) { p.Success = false },
	} {
		bad := paid
		change(&bad)
		if intent.Accepts(bad) {
			t.Fatalf("accepted mismatched settlement %+v", bad)
		}
	}
	for _, channel := range []string{WeChat, Alipay, ""} {
		intent.Channel = channel
		if intent.Accepts(Simulate(intent, 150)) {
			t.Fatal("simulated real payment")
		}
	}
}
