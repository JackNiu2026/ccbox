package managedproxy

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func wgFixtureKey(b byte) string {
	return base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{b}, 32))
}

func wgFixture() string {
	return "[Interface]\nAddress = 10.6.0.2/32, fd00::2/128\nPrivateKey=" + wgFixtureKey(1) + "\nDNS=10.44.7.1\nMTU=1380\n" +
		"[Peer]\nPublicKey=" + wgFixtureKey(2) + "\nPresharedKey=" + wgFixtureKey(3) + "\nEndpoint = 203.0.113.20:51820\nAllowedIPs=0.0.0.0/1\nAllowedIPs=128.0.0.0/1\nPersistentKeepalive=25\n"
}

func TestWireGuardConfValidatedByBundledCore(t *testing.T) {
	for _, extra := range []string{"", "[Peer]\nPublicKey=" + wgFixtureKey(4) + "\nEndpoint=[2001:db8::1]:51822\nAllowedIPs=::/0\n"} {
		profile := t.TempDir()
		s, _ := Load(profile)
		raw := "\ufeff# Example\r\n" + strings.ReplaceAll(wgFixture()+extra, "\n", "\r\n")
		if err := s.Import("wg", "", []byte(raw), "wg", 0, ""); err != nil {
			t.Fatal(err)
		}
		n := s.Sources[0].Nodes[0]
		if n.Type != "wireguard" || n.Config["udp"] != false || n.Config["mtu"] != 1380 || n.Config["persistent-keepalive"] != 25 || n.Config["dns"] != nil || len(s.Sources[0].NodeDNS) != 0 {
			t.Fatal("incorrect options")
		}
		hosts, ok := nodeServers(n.Config)
		if !ok || hosts[0] != "203.0.113.20" || extra != "" && (len(hosts) != 2 || hosts[1] != "2001:db8::1") {
			t.Fatal("lost endpoints")
		}
		s.Selected = n.ID
		if err := s.Save(profile); err != nil {
			t.Fatal(err)
		}
		loaded, err := Load(profile)
		if err != nil {
			t.Fatal(err)
		}
		data, err := loaded.Runtime(profile)
		if err != nil || bytes.Contains(data, []byte("10.44.7.1")) || !bytes.Contains(data, []byte("128.0.0.0/1")) || !bytes.Contains(data, []byte("0.0.0.0/1")) || !bytes.Contains(data, []byte(wgFixtureKey(3))) {
			t.Fatal("lost constraints or adopted DNS", err)
		}
		if os.Getenv("CAGE_PROXY_INTEGRATION") == "1" {
			if err := Validate(context.Background(), profile, loaded); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func TestWireGuardConfRejectsUnsafeAndAmbiguousInputs(t *testing.T) {
	for i, pair := range [][2]string{
		{"[Peer]", "PostUp = dangerous-test-value\n[Peer]"}, {"DNS=", "Table=1\nDNS="}, {"DNS=", "Foo=whatever\nDNS="},
		{wgFixtureKey(1), "/private/key"}, {wgFixtureKey(2), "not-base64"}, {wgFixtureKey(3), wgFixtureKey(0)},
		{"[Peer]", "PrivateKey=" + wgFixtureKey(1) + "\n[Peer]"}, {"203.0.113.20", "localhost"}, {":51820", ":65536"}, {"0.0.0.0/1", "192.0.2.2/33"},
		{"25\n", "25\n[Peer]\nPublicKey=" + wgFixtureKey(4) + "\nEndpoint=localhost:7\nAllowedIPs=::/0\n"},
		{"25\n", "25\n[Peer]\nPublicKey=" + wgFixtureKey(4) + "\nEndpoint=example.org:7\n"},
		{"1380", "99999999999"}, {"25\n", "25\nEndpoint=example.org:1090\n"},
	} {
		data := strings.Replace(wgFixture(), pair[0], pair[1], 1)
		nodes, issues, err := parseNodes([]byte(data), "wg")
		if err == nil || len(nodes) != 0 {
			t.Fatalf("accepted case %d", i)
		}
		detail, _ := json.Marshal(issues)
		for _, secret := range []string{wgFixtureKey(1), wgFixtureKey(2), wgFixtureKey(3), "dangerous-test-value", "/private/key"} {
			if strings.Contains(err.Error()+string(detail), secret) {
				t.Fatalf("leaked data case %d", i)
			}
		}
	}
}

func TestWireGuardMultiInterfaceProtectsRefresh(t *testing.T) {
	profile := t.TempDir()
	s, _ := Load(profile)
	second := strings.Replace(wgFixture(), "203.0.113.20", "203.0.113.21", 1)
	if err := s.Import("conf", "", []byte(wgFixture()+second), "wg", 0, ""); err != nil || s.Count() != 2 {
		t.Fatal(err)
	}
	s.Selected = s.Sources[0].Nodes[1].ID
	bad := strings.Replace(second, wgFixtureKey(1), "invalid", 1)
	if err := s.Import("conf", "", []byte(wgFixture()+bad), "wg", 0, ""); err == nil || s.Count() != 2 {
		t.Fatal("failed refresh changed selected route")
	}
}
