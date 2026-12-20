package managedproxy

import (
	"errors"
	"net/netip"
	"strings"

	"go.yaml.in/yaml/v3"
)

// NodeHosts belongs to one input document. Do not install these names in
// the resolver used by applications or other subscriptions.
type NodeHosts map[string]string

func hostKey(host string) string {
	return strings.ToLower(strings.TrimSuffix(host, "."))
}

func (h *NodeHosts) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind != yaml.MappingNode {
		return nil
	}
	var values map[string]any
	if err := n.Decode(&values); err != nil {
		return err
	}
	local := newLocalServers()
	table := NodeHosts{}
	for raw, value := range values {
		prefix := ""
		for _, p := range []string{"*.", "+.", "."} {
			if strings.HasPrefix(raw, p) {
				prefix = p
				raw = raw[len(p):]
				break
			}
		}
		key, err := importedHost(raw)
		if err != nil {
			continue
		}
		key = prefix + hostKey(key)
		target := mappingTarget(value, &local)
		if prev, ok := table[key]; ok && prev != target {
			target = ""
		}
		table[key] = target
	}
	*h = table
	return nil
}

var benchmarkNetwork = netip.MustParsePrefix("198.18.0.0/15")

func mappingTarget(value any, local *localServers) string {
	list, ok := value.([]any)
	if !ok {
		list = []any{value}
	}
	var fallback string
	for _, v := range list {
		raw, _ := v.(string)
		host, err := importedHost(raw)
		if err != nil || local.contains(host) {
			continue
		}
		name := hostKey(host)
		ip, err := netip.ParseAddr(name)
		if err != nil {
			ip = legacyIPv4(name)
		}
		if !ip.IsValid() {
			if len(list) == 1 && strings.Contains(name, ".") && !strings.HasSuffix(name, ".local") && !strings.HasSuffix(name, ".lan") && !strings.HasSuffix(name, ".internal") {
				return host
			}
			continue
		}
		ip = ip.Unmap()
		if !ip.IsGlobalUnicast() || ip.IsPrivate() || isTailscaleAddr(ip) || benchmarkNetwork.Contains(ip) {
			continue
		}
		if ip.Is4() {
			return ip.String()
		}
		if fallback == "" {
			fallback = ip.String()
		}
	}
	return fallback
}

func (h NodeHosts) match(name string) string {
	if _, ok := h[name]; ok {
		return name
	}
	if _, ok := h["+."+name]; ok {
		return "+." + name
	}
	suffix := name
	for {
		_, rest, ok := strings.Cut(suffix, ".")
		if !ok {
			return ""
		}
		if suffix == name {
			if _, ok := h["*."+rest]; ok {
				return "*." + rest
			}
		}
		if _, ok := h["."+rest]; ok {
			return "." + rest
		}
		if _, ok := h["+."+rest]; ok {
			return "+." + rest
		}
		suffix = rest
	}
}

// Bound work per node even on adversarial alias chains. An unsafe entry
// cancels the whole substitution, including any preceding aliases.
func (h NodeHosts) resolve(server string, used NodeHosts) (string, error) {
	current := server
	seen := map[string]bool{}
	for len(h) > 0 {
		if _, ok := parseLiteralServerIP(current); ok {
			break
		}
		key := h.match(hostKey(current))
		if key == "" {
			break
		}
		if seen[key] || len(seen) >= 32 {
			return "", errors.New("节点域名映射循环或过长")
		}
		seen[key] = true
		current = h[key]
		if used != nil {
			used[key] = current
		}
		if current == "" {
			return server, nil
		}
	}
	return current, nil
}

// ForNodes limits the local import snapshot to the referenced records.
func (h NodeHosts) ForNodes(nodes []map[string]any) NodeHosts {
	if len(h) == 0 {
		return nil
	}
	used := NodeHosts{}
	for _, node := range nodes {
		servers, _ := nodeServers(node)
		for _, server := range servers {
			if name, err := importedHost(server); err == nil {
				_, _ = h.resolve(name, used)
			}
		}
	}
	return used
}

func (h NodeHosts) apply(p map[string]any) error {
	if len(h) == 0 {
		return nil
	}
	if p["type"] == "wireguard" {
		if peers, _ := p["peers"].([]any); len(peers) > 0 {
			for _, item := range peers {
				peer := item.(map[string]any)
				target, err := h.resolve(peer["server"].(string), nil)
				if err != nil {
					return err
				}
				peer["server"] = target
			}
			return nil
		}
	}
	server := p["server"].(string)
	target, err := h.resolve(server, nil)
	if err != nil || target == server {
		return err
	}
	if err := keepNodeAuthority(p, server); err != nil {
		return err
	}
	p["server"] = target
	return nil
}

func keepNodeAuthority(p map[string]any, server string) error {
	if err := normalizeImportKeys(p, "network", "tls"); err != nil {
		return err
	}
	if p["network"] == "ws" {
		fields := p
		for _, key := range []string{"ws-opts", "headers"} {
			if err := normalizeImportKeys(fields, key); err != nil {
				return err
			}
			if fields[key] == nil {
				fields[key] = map[string]any{}
			}
			nested, ok := fields[key].(map[string]any)
			if !ok {
				return errors.New("无法保留 WebSocket 主机名")
			}
			fields = nested
		}
		if endpointOption(fields, "Host") == nil {
			fields["Host"] = server
		}
	}
	key := "sni"
	switch p["type"] {
	case "vless", "vmess", "http", "socks5":
		if p["tls"] == nil || p["tls"] == false {
			return nil
		}
		if p["type"] == "socks5" {
			return errors.New("无法在替换 SOCKS5 地址时保留 TLS 主机名")
		}
		if p["type"] != "http" {
			key = "servername"
		}
	case "trojan", "hysteria", "hysteria2", "tuic", "anytls":
	default:
		return nil
	}
	if err := normalizeImportKeys(p, key); err != nil {
		return err
	}
	if p[key] == nil || p[key] == "" {
		p[key] = server
	}
	return nil
}
