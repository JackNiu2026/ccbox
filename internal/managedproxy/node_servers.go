package managedproxy

import "strings"

// Older sources can use mixed-case peer fields. Treat malformed peer
// lists as unusable rather than routing only the first endpoint.
func endpointOption(m map[string]any, key string) any {
	if v, ok := m[key]; ok {
		return v
	}
	for k, v := range m {
		if strings.EqualFold(k, key) {
			return v
		}
	}
	return nil
}

func ambiguousOption(m map[string]any, key string) bool {
	found := false
	for k := range m {
		if strings.EqualFold(k, key) {
			if found {
				return true
			}
			found = true
		}
	}
	return false
}

func nodeServers(m map[string]any) ([]string, bool) {
	if ambiguousOption(m, "type") || ambiguousOption(m, "server") || ambiguousOption(m, "peers") {
		return nil, false
	}
	top, _ := endpointOption(m, "server").(string)
	typ, _ := endpointOption(m, "type").(string)
	var peers []any
	if strings.EqualFold(typ, "wireguard") {
		switch list := endpointOption(m, "peers").(type) {
		case nil:
		case []any:
			peers = list
		case []map[string]any:
			for _, item := range list {
				peers = append(peers, item)
			}
		default:
			return nil, false
		}
	}
	if len(peers) == 0 {
		return []string{top}, true
	}
	var hosts []string
	valid := true
	for _, item := range peers {
		peer, _ := item.(map[string]any)
		server, _ := endpointOption(peer, "server").(string)
		server = strings.TrimSpace(server)
		if server == "" || ambiguousOption(peer, "server") {
			valid = false
			continue
		}
		hosts = append(hosts, server)
	}
	return hosts, valid
}

func (l *localServers) containsNode(top string, hosts []string) bool {
	if l.contains(top) {
		return true
	}
	for _, host := range hosts {
		if host != top && l.contains(host) {
			return true
		}
	}
	return false
}

// A node uses one dialer. Assign an alternate interface only if every
// direct peer agrees on it.
func commonNodeInterface(hosts []string, via, physical string, r **nodeInterfaceResolver) string {
	var match string
	for _, host := range hosts {
		name := resolveNodeInterface(host, via, physical, r)
		if name == "" || match != "" && name != match {
			return ""
		}
		match = name
	}
	return match
}
