package managedproxy

import (
	"context"
	"errors"
	"net"
	"os/exec"
	"regexp"
	"runtime"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"
)

// PhysicalInterface uses the system's preferred reachable IPv4 hardware port.
// A route through utun is not a physical uplink, even when it is the default.
func PhysicalInterface(ctx context.Context) (string, error) {
	if runtime.GOOS == "windows" {
		return windowsPhysicalInterface(ctx)
	}
	if runtime.GOOS == "linux" {
		return linuxPhysicalInterface(ctx)
	}
	if runtime.GOOS != "darwin" {
		return "", errors.New("物理网卡识别当前支持 macOS")
	}
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	hardware, err := exec.CommandContext(ctx, "/usr/sbin/networksetup", "-listallhardwareports").Output()
	if err != nil {
		return "", errors.New("无法读取物理网卡，请检查主机网络后重试")
	}
	route, _ := exec.CommandContext(ctx, "/sbin/route", "-n", "get", "default").Output()
	nwi, _ := exec.CommandContext(ctx, "/usr/sbin/scutil", "--nwi").Output()
	usable := map[string]bool{}
	interfaces, err := net.Interfaces()
	if err != nil {
		return "", err
	}
	for _, iface := range interfaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addresses, _ := iface.Addrs()
		for _, address := range addresses {
			ip, _, err := net.ParseCIDR(address.String())
			if err == nil && ip.To4() != nil && !ip.IsLinkLocalUnicast() && !ip.IsUnspecified() {
				usable[iface.Name] = true
			}
		}
	}
	return selectPhysicalInterface(string(route), string(hardware), string(nwi), usable)
}

// macOS also exposes packet tunnels, bridges, VM links, AWDL and other
// service interfaces through network tools. They can carry an IPv4 address,
// but they are not a physical uplink and must not become the proxy's binding.
var macVirtualInterface = regexp.MustCompile(`(?i)^(?:utun|bridge|vmen|vmenet|vmnet|tap|lima|awdl|llw|p2p|gif|stf|anpi|ap)[0-9]+$`)

func isVirtualMACInterface(name string) bool {
	return macVirtualInterface.MatchString(name)
}

func selectPhysicalInterface(route, hardware, nwi string, usable map[string]bool) (string, error) {
	physical := map[string]bool{}
	for _, line := range strings.Split(hardware, "\n") {
		fields := strings.Fields(line)
		if len(fields) == 2 && fields[0] == "Device:" && usable[fields[1]] && !isVirtualMACInterface(fields[1]) {
			physical[fields[1]] = true
		}
	}
	// scutil lists interfaces in network priority order. Only its reachable
	// IPv4 section is relevant to the proxy's IPv4 infrastructure transport.
	inIPv4, candidate := false, ""
	reachable := []string{}
	for _, line := range strings.Split(nwi, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "IPv4 network interface information") {
			inIPv4 = true
		} else if strings.HasPrefix(line, "IPv6 network interface information") {
			break
		}
		if !inIPv4 {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) >= 3 && fields[1] == ":" && fields[2] == "flags" {
			candidate = fields[0]
		}
		if strings.HasPrefix(line, "reach") && strings.Contains(line, "(Reachable)") && physical[candidate] {
			reachable = append(reachable, candidate)
		}
	}
	for _, line := range strings.Split(route, "\n") {
		fields := strings.Fields(line)
		if len(fields) == 2 && fields[0] == "interface:" {
			for _, name := range reachable {
				if fields[1] == name {
					return name, nil
				}
			}
		}
	}
	if len(reachable) > 0 {
		return reachable[0], nil
	}
	return "", errors.New("未找到可用的物理 IPv4 网卡；CCBox 外网保持关闭，请连接网络后重试")
}

// BindInterface changes only the core's host transport. MATCH routing and
// proxy credentials remain intact; this does not create a guest direct route.
// Direct proxy nodes whose literal server IP is routed via Tailscale or a
// directly attached private subnet on another host interface get a per-node
// interface-name so they follow the host's route to that node while DNS and
// public proxy nodes remain pinned to the physical uplink.
func BindInterface(data []byte, name string) ([]byte, error) {
	if name == "" {
		return nil, errors.New("缺少物理网卡，不能启动代理")
	}
	var config map[string]any
	if err := yaml.Unmarshal(data, &config); err != nil || config == nil {
		return nil, errors.New("代理运行配置无效")
	}
	config["interface-name"] = name
	// Older imports may carry a node-level binding, which overrides the global.
	// This pass writes the runtime copy of every node, so nodes imported by
	// earlier versions also get their SSH host key algorithms here.
	var resolver *nodeInterfaceResolver
	if nodes, ok := config["proxies"].([]any); ok {
		for _, item := range nodes {
			if node, ok := item.(map[string]any); ok {
				hosts, valid := nodeServers(node)
				if !valid {
					return nil, errors.New("节点端点格式无效")
				}
				dialerProxy, _ := node["dialer-proxy"].(string)
				if routed := commonNodeInterface(hosts, dialerProxy, name, &resolver); routed != "" {
					node["interface-name"] = routed
				} else if _, bound := node["interface-name"]; bound {
					node["interface-name"] = name
				}
				pinSSHHostKeyAlgorithms(node)
			}
		}
	}
	return yaml.Marshal(config)
}

// Cache only the fields needed by the watcher, never credentials.
type runtimeBinding struct {
	top, via, iface string
	hosts           []string
	invalid         bool
}

type runtimeBindings struct {
	name  string
	nodes []runtimeBinding
}

var lastBindings parsedConfig[*runtimeBindings]
var errInvalidNodeEndpoints = errors.New("节点端点格式无效，请检查后重新应用节点")

func readRuntimeBindings(path string) (*runtimeBindings, error) {
	return lastBindings.read(path, 64<<20, func(data []byte) (*runtimeBindings, error) {
		var config struct {
			Interface string           `yaml:"interface-name"`
			Proxies   []map[string]any `yaml:"proxies"`
		}
		if err := yaml.Unmarshal(data, &config); err != nil {
			return nil, err
		}
		b := &runtimeBindings{name: config.Interface}
		for _, node := range config.Proxies {
			top, ok := endpointOption(node, "server").(string)
			if !ok && endpointOption(node, "server") != nil {
				return nil, errInvalidNodeEndpoints
			}
			hosts, valid := nodeServers(node)
			if !valid {
				return nil, errInvalidNodeEndpoints
			}
			via, vok := node["dialer-proxy"].(string)
			iface, iok := node["interface-name"].(string)
			invalidRoute := (!vok && node["dialer-proxy"] != nil) || (!iok && node["interface-name"] != nil)
			b.nodes = append(b.nodes, runtimeBinding{
				top: top, hosts: hosts, via: via, iface: iface,
				invalid: invalidRoute,
			})
		}
		return b, nil
	})
}

func BoundInterface(path string) (string, error) {
	b, err := readRuntimeBindings(path)
	if err != nil {
		return "", err
	}
	local := newLocalServers()
	for _, p := range b.nodes {
		if local.containsNode(p.top, p.hosts) {
			return "", ErrLocalProxyNode
		}
	}
	return b.name, nil
}

func BindingMatches(path, physical string) bool {
	if physical == "" {
		return false
	}
	b, err := readRuntimeBindings(path)
	if err != nil || b.name != physical {
		return false
	}
	local := newLocalServers()
	var resolver *nodeInterfaceResolver
	for _, p := range b.nodes {
		if p.invalid || local.containsNode(p.top, p.hosts) {
			return false
		}
		want := commonNodeInterface(p.hosts, p.via, physical, &resolver)
		have := p.iface
		if have == physical {
			have = ""
		}
		if have != want {
			return false
		}
	}
	return true
}
