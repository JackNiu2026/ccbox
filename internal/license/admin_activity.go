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
