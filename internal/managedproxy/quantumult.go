package managedproxy

import (
	"net"
	"strings"
)

// Read local declarations only. No remote profile, script or rewrite is run.
func localQuantumult(data []byte) ([]map[string]any, []string) {
	var proxies []map[string]any
	var issues []string
	section := ""
	for raw := range strings.Lines(strings.TrimPrefix(string(data), "\ufeff")) {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, ";") || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "//") {
			continue
		}
		if strings.HasPrefix(line, "[") {
			if section == "" && len(proxies) > 0 {
				return nil, nil
			}
			section = strings.ToLower(line)
			continue
		}
		if section != "" && section != "[server_local]" {
			continue
		}
		key, _, _ := strings.Cut(line, "=")
		if section == "" && !strings.EqualFold(strings.TrimSpace(key), "vless") {
			return nil, nil
		}
		node := quantumultVLESS(line)
		issue := ""
		if node == nil {
			issue = "Quantumult X 节点参数无效或暂不支持"
		}
		proxies = append(proxies, node)
		issues = append(issues, issue)
		if len(proxies) > 3000 {
			break
		}
	}
	return proxies, issues
}

func quantumultVLESS(line string) map[string]any {
	fields := map[string]string{}
	for item := range strings.SplitSeq(line, ",") {
		key, value, ok := strings.Cut(item, "=")
		key = strings.ToLower(strings.TrimSpace(key))
		value = strings.TrimSpace(value)
		if !ok || value == "" || fields[key] != "" {
			return nil
		}
		switch key {
		case "tag", "password", "vless", "obfs", "obfs-uri", "obfs-host", "method":
		case "fast-open", "udp-relay", "tls-verification":
			if value != "true" && value != "false" {
				return nil
			}
		default:
			return nil
		}
		fields[key] = value
	}
	server, port, err := net.SplitHostPort(fields["vless"])
	if err != nil || fields["method"] != "none" || fields["password"] == "" {
		return nil
	}
	secure := fields["obfs"] == "wss"
	if !secure && (fields["obfs"] != "ws" || fields["tls-verification"] != "") {
		return nil
	}
	ws := map[string]any{}
	node := map[string]any{"type": "vless", "name": fields["tag"], "uuid": fields["password"], "server": server, "port": port, "network": "ws", "ws-opts": ws, "tls": secure, "tfo": fields["fast-open"] == "true"}
	if path := fields["obfs-uri"]; path != "" {
		ws["path"] = path
	}
	if secure {
		node["skip-cert-verify"] = fields["tls-verification"] == "false"
	}
	if authority := fields["obfs-host"]; authority != "" {
		host, err := importedHost(authority)
		if err != nil {
			return nil
		}
		ws["headers"] = map[string]any{"Host": host}
		if secure {
			node["servername"] = host
		}
	}
	return node
}
