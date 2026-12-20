package managedproxy

import (
	"errors"
	"net/netip"
	"strconv"
	"strings"

	"golang.org/x/net/idna"
)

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

// Import only. Never resolve a subscription hostname using the host resolver.
func importedHost(value string) (string, error) {
	host := strings.TrimSpace(value)
	invalid := errors.New("节点服务器地址无效")
	if ip, err := netip.ParseAddr(host); err == nil && ip.Zone() == "" {
		return host, nil
	}
	if strings.HasPrefix(host, "[") && strings.HasSuffix(host, "]") {
		if ip, err := netip.ParseAddr(host[1 : len(host)-1]); err == nil && ip.Is6() && ip.Zone() == "" {
			return ip.String(), nil
		}
		return "", invalid
	}
	if strings.IndexFunc(host, func(r rune) bool { return r > 127 }) >= 0 {
		ascii, err := idna.Lookup.ToASCII(host)
		if err != nil {
			return "", invalid
		}
		host = ascii
	}
	name := strings.TrimSuffix(strings.ToLower(host), ".")
	if !exactDNSHost(name) || (strings.Count(name, ".") == 3 && strings.Trim(name, "0123456789.") == "" && !legacyIPv4(name).IsValid()) {
		return "", invalid
	}
	for _, label := range strings.Split(name, ".") {
		if strings.HasPrefix(label, "-") || strings.HasSuffix(label, "-") {
			return "", invalid
		}
	}
	return host, nil
}

func normalizeEndpoint(p map[string]any, optionalPort bool) error {
	if err := normalizeImportKeys(p, "server", "port"); err != nil {
		return err
	}
	host, _ := p["server"].(string)
	canonical, err := importedHost(host)
	if err != nil {
		return err
	}
	p["server"] = canonical
	raw, exists := p["port"]
	if optionalPort && !exists {
		return nil
	}
	port, ok := raw.(int)
	if text, isText := raw.(string); isText {
		port, err = strconv.Atoi(strings.TrimSpace(text))
		ok = err == nil
	}
	if !ok || port < 1 || port > 65535 {
		return errors.New("节点端口应为 1–65535")
	}
	p["port"] = port
	return nil
}

func normalizeImportEndpoints(p map[string]any) error {
	optional := false
	switch p["type"] {
	case "wireguard":
		if err := normalizeImportKeys(p, "peers"); err != nil {
			return err
		}
		peers, _ := p["peers"].([]any)
		for _, raw := range peers {
			peer, _ := raw.(map[string]any)
			if err := normalizeEndpoint(peer, false); err != nil {
				return err
			}
		}
		optional = len(peers) > 0
	case "hysteria", "hysteria2", "mieru":
		key := "ports"
		if p["type"] == "mieru" {
			key = "port-range"
		}
		ranges, _ := endpointOption(p, key).(string)
		optional = strings.TrimSpace(ranges) != ""
		// Some providers explicitly put zero in the single-port field
		// when the protocol selects its endpoint from a port range.
		if optional && (p["port"] == 0 || p["port"] == "0") {
			if _, err := hysteria2Ports(ranges); err != nil {
				return errors.New("节点端口范围无效")
			}
			delete(p, "port")
		}
	}
	return normalizeEndpoint(p, optional)
}
