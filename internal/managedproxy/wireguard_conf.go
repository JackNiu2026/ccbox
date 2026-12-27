package managedproxy

import (
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"net"
	"net/netip"
	"strconv"
	"strings"
)

// Convert only the data needed by the bundled userspace outbound. In
// particular never pass a wg-quick file, hook, DNS setting or route to the OS.
// Keep AllowedIPs on a peers list even for one peer: Mihomo's flat form
// synthesizes default routes instead of honoring per-peer prefixes.
type wgImport struct {
	node     map[string]any
	peers    []any
	peer     map[string]any
	keys     map[string]bool
	prefixes map[netip.Prefix]bool
	problem  string
}

func wireGuardConfig(data []byte) (nodes []map[string]any, issues []string, matched bool) {
	var current *wgImport
	finish := func() {
		if current == nil {
			return
		}
		node, issue := current.result()
		nodes = append(nodes, node)
		issues = append(issues, issue)
	}
	for raw := range strings.Lines(strings.TrimPrefix(string(data), "\ufeff")) {
		line, _, _ := strings.Cut(raw, "#")
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, ";") {
			continue
		}
		if strings.EqualFold(line, "[Interface]") {
			finish()
			if len(nodes) > 3000 {
				return nodes, issues, true
			}
			matched = true
			current = &wgImport{node: map[string]any{"type": "wireguard"}, keys: make(map[string]bool), prefixes: make(map[netip.Prefix]bool)}
			continue
		}
		if !matched {
			return nil, nil, false
		}
		if current.problem != "" {
			continue
		}
		if strings.EqualFold(line, "[Peer]") {
			if len(current.peers) >= 256 {
				current.problem = "WireGuard 对端数量过多"
				continue
			}
			current.peer = map[string]any{}
			current.peers = append(current.peers, current.peer)
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		value = strings.TrimSpace(value)
		if !ok || value == "" || len(line) > 65536 || strings.ContainsAny(line, "\r\x00") || !current.field(strings.ToLower(strings.TrimSpace(key)), value) {
			current.problem = "WireGuard 字段无效、重复或不受支持，请移除系统指令并检查配置"
		}
	}
	finish()
	return
}

func wgInlineKey(value string) bool {
	decoded, err := base64.StdEncoding.Strict().DecodeString(value)
	return err == nil && len(decoded) == 32 && [32]byte(decoded) != [32]byte{}
}

func (w *wgImport) field(key, value string) bool {
	target := w.node
	if w.peer != nil {
		target = w.peer
	}
	if key != "address" && key != "allowedips" && key != "dns" {
		seen := strconv.Itoa(len(w.peers)) + ":" + key
		if w.keys[seen] {
			return false
		}
		w.keys[seen] = true
	}
	if w.peer == nil {
		switch key {
		case "privatekey":
			if !wgInlineKey(value) {
				return false
			}
			target["private-key"] = value
		case "address":
			for item := range strings.SplitSeq(value, ",") {
				text := strings.TrimSpace(item)
				ip, err := netip.ParseAddr(text)
				if err != nil {
					prefix, e := netip.ParsePrefix(text)
					if e != nil {
						return false
					}
					ip = prefix.Addr()
				}
				if !ip.IsGlobalUnicast() || ip.Is4In6() || ip.Zone() != "" {
					return false
				}
				k := "ip"
				if ip.Is6() {
					k = "ipv6"
				}
				if target[k] != nil {
					return false
				}
				target[k] = ip.String()
			}
		case "mtu":
			mtu, err := strconv.Atoi(value)
			if err != nil || mtu < 576 || mtu > 65535 {
				return false
			}
			target["mtu"] = mtu
		case "dns":
			// Keep CCBox's configured resolvers.
		default:
			return false
		}
		return true
	}
	switch key {
	case "publickey", "presharedkey":
		if !wgInlineKey(value) {
			return false
		}
		if key == "publickey" {
			if w.keys[value] {
				return false
			}
			w.keys[value] = true
			target["public-key"] = value
		} else {
			target["pre-shared-key"] = value
		}
	case "endpoint":
		host, port, err := net.SplitHostPort(value)
		if err != nil || len(host) > 253 {
			return false
		}
		host, err = importedHost(host)
		if err != nil {
			return false
		}
		number, err := strconv.ParseUint(port, 10, 16)
		if err != nil || number == 0 {
			return false
		}
		target["server"], target["port"] = host, int(number)
	case "allowedips":
		allowed, _ := target["allowed-ips"].([]string)
		for part := range strings.SplitSeq(value, ",") {
			prefix, err := netip.ParsePrefix(strings.TrimSpace(part))
			if err != nil || prefix.Addr().Is4In6() || len(w.prefixes) >= 4096 {
				return false
			}
			prefix = prefix.Masked()
			if w.prefixes[prefix] {
				return false
			}
			w.prefixes[prefix] = true
			allowed = append(allowed, prefix.String())
		}
		target["allowed-ips"] = allowed
	case "persistentkeepalive":
		if strings.EqualFold(value, "off") {
			value = "0"
		}
		seconds, err := strconv.ParseUint(value, 10, 16)
		if err != nil {
			return false
		}
		// The core has only one interval for all peers.
		if previous := w.node["persistent-keepalive"]; previous != nil && previous != int(seconds) {
			return false
		}
		w.node["persistent-keepalive"] = int(seconds)
	default:
		return false
	}
	return true
}

func (w *wgImport) result() (map[string]any, string) {
	invalid := map[string]any{"type": "wireguard"}
	if w.problem != "" {
		return invalid, w.problem
	}
	if w.node["private-key"] == nil || w.node["ip"] == nil && w.node["ipv6"] == nil || len(w.peers) == 0 {
		return invalid, "WireGuard 需要私钥、接口地址和对端"
	}
	// Bind refresh identity to the interface and the ordered peers. A missing
	// hop must not be silently replaced by the next entry in the file.
	identity := sha256.New()
	fmt.Fprintln(identity, w.node["ip"], w.node["ipv6"])
	for _, raw := range w.peers {
		peer := raw.(map[string]any)
		if peer["public-key"] == nil || peer["server"] == nil || peer["allowed-ips"] == nil {
			return invalid, "WireGuard 对端需要公钥、端点和 AllowedIPs"
		}
		fmt.Fprintln(identity, peer["public-key"], peer["server"], peer["port"])
	}
	first := w.peers[0].(map[string]any)
	w.node["name"] = fmt.Sprintf("WireGuard %x", identity.Sum(nil)[:6])
	w.node["server"], w.node["port"] = first["server"], first["port"]
	w.node["peers"] = w.peers
	return w.node, ""
}
