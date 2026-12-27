package license

// AdminActivity is a read-only projection. It never exports login sessions,
// contact details, signed tokens or checkout secrets.
type AdminActivity struct {
	Trials  []Trial
	Devices map[string][]DeviceInfo
}

func (s *Store) AdminActivity() (AdminActivity, error) {
	out := AdminActivity{Devices: make(map[string][]DeviceInfo)}
	err := s.read(func(state *ledger) {
		out.Trials = append(out.Trials, state.Trials...)
		for id, u := range state.Users {
			for device, d := range u.Devices {
				out.Devices[id] = append(out.Devices[id], DeviceInfo{ID: device, Platform: d.Platform, Seen: d.Seen, Added: d.Added})
			}
		}
	})
	return out, err
}

// AdminFirstActivations returns one timestamp per activated account. Read
// durable grants so renewals never replace the first event in a limited history.
func (s *Store) AdminFirstActivations() ([]int64, error) {
	var stamps []int64
	err := s.read(func(state *ledger) {
		first := make(map[string]int64)
		add := func(id string, at int64) {
			if _, exists := state.Users[id]; exists && at > 0 && (first[id] == 0 || at < first[id]) {
				first[id] = at
			}
		}
		for _, c := range state.Codes {
			if c.Kind != "" && c.Kind != KindCode {
				continue
			}
			id := c.Account
			if id == "" {
				id = state.Owners[c.Device]
			}
			add(id, c.Redeemed)
		}
		// Prefer actual delivery time. A receipt is retained even when the
		// corresponding event has rolled out of the bounded account history.
		granted := make(map[string]int64)
		for id, u := range state.Users {
			for _, e := range u.Events {
				if e.Source == SourceShop && e.Seconds > 0 && state.Purchases[e.Ref].Account == id {
					granted[e.Ref] = e.Time
				}
			}
		}
		for id, p := range state.Purchases {
			if (p.Receipt.Channel != "wechat" && p.Receipt.Channel != "alipay") || p.Receipt.GrantedUntil <= 0 || !licenseSKU(p.Product) {
				continue
			}
			at := granted[id]
			if at == 0 {
				at = p.Receipt.PaidAt
			}
			add(p.Account, at)
		}
		stamps = make([]int64, 0, len(first))
		for _, at := range first {
			stamps = append(stamps, at)
		}
	})
	return stamps, err
}
