package workbench

import (
	"context"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"al.essio.dev/pkg/shellescape"

	"github.com/sylvinus/agent-vm/internal/cage"
	"github.com/sylvinus/agent-vm/internal/diagnostics"
)

// Only distribution/tool origins are reachable through this temporary channel.
// Guest business traffic continues through EgressGate without any grant here.
var maintenanceOrigins = map[string]bool{
	"deb.debian.org": true, "security.debian.org": true,
	"archive.ubuntu.com": true, "security.ubuntu.com": true, "ports.ubuntu.com": true,
	"github.com": true, "objects.githubusercontent.com": true, "release-assets.githubusercontent.com": true,
	"registry.npmjs.org": true, "downloads.claude.ai": true, "deb.nodesource.com": true,
}

type maintenanceProxy struct {
	clientOrigin string
	authorize    func(context.Context, bool) bool
	token        string
	ctx          context.Context
	dial         func(context.Context, string, string) (net.Conn, error)
	transport    *http.Transport
	mu           sync.Mutex
	connections  map[net.Conn]bool
	closed       bool
}

func maintenanceDestination(address string, connect bool) bool {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return false
	}
	if connect && port != "443" {
		return false
	}
	if !connect && port != "80" {
		return false
	}
	host = strings.ToLower(host)
	switch host {
	case "mirrors.nju.edu.cn", "mirrors.ustc.edu.cn", "cdn.npmmirror.com", "api.snapcraft.io", "storage.snapcraftcontent.com", "canonical-lgw01.cdn.snapcraftcontent.com", "canonical-lcy01.cdn.snapcraftcontent.com", "canonical-lcy02.cdn.snapcraftcontent.com", "canonical-bos01.cdn.snapcraftcontent.com", "cloudfront.cdn.snapcraftcontent.com", "codeload.github.com":
		return connect
	}
	return maintenanceOrigins[host]
}
func (p *maintenanceProxy) allowed(address string, connect bool) bool {
	if p.clientOrigin == aiOfflineOrigin {
		return false
	}
	if p.clientOrigin == "" {
		return maintenanceDestination(address, connect)
	}
	return connect && (address == p.clientOrigin+":443" || address == "deb.debian.org:443")
}
func (p *maintenanceProxy) track(conn net.Conn) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		conn.Close()
		return false
	}
	p.connections[conn] = true
	return true
}
func (p *maintenanceProxy) close() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.closed = true
	for conn := range p.connections {
		conn.Close()
	}
	p.transport.CloseIdleConnections()
}
func (p *maintenanceProxy) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	expected := "Basic " + base64.StdEncoding.EncodeToString([]byte("cage-install:"+p.token))
	if subtle.ConstantTimeCompare([]byte(r.Header.Get("Proxy-Authorization")), []byte(expected)) != 1 {
		w.Header().Set("Proxy-Authenticate", `Basic realm="Cage maintenance"`)
		http.Error(w, "Maintenance authentication required", 407)
		return
	}
	// A local-only commit check. No DNS lookup or upstream connection. The
	// temporary proxy is closed when the job or unlock generation is revoked.
	commit := p.clientOrigin != "" && r.Method == http.MethodHead && r.URL.String() == "http://ccbox.invalid/commit"
	if p.ctx.Err() != nil || p.authorize != nil && !p.authorize(p.ctx, commit) {
		http.Error(w, "Maintenance authorization expired", 403)
		return
	}
	if commit {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if r.Method == http.MethodConnect {
		if !p.allowed(r.Host, true) {
			http.Error(w, "Not a CCBox software source", 403)
			return
		}
		remote, err := p.dial(p.ctx, "tcp", r.Host)
		if err != nil {
			http.Error(w, "Software source proxy unavailable", 502)
			return
		}
		if !p.track(remote) {
			return
		}
		defer func() { remote.Close(); p.mu.Lock(); delete(p.connections, remote); p.mu.Unlock() }()
		hijacker, ok := w.(http.Hijacker)
		if !ok {
			http.Error(w, "Tunnel unavailable", 500)
			return
		}
		local, buffer, err := hijacker.Hijack()
		if err != nil {
			return
		}
		if !p.track(local) {
			return
		}
		defer func() { local.Close(); p.mu.Lock(); delete(p.connections, local); p.mu.Unlock() }()
		if _, err = buffer.WriteString("HTTP/1.1 200 Connection Established\r\n\r\n"); err != nil {
			return
		}
		if err = buffer.Flush(); err != nil {
			return
		}
		done := make(chan struct{})
		go func() { _, _ = io.Copy(remote, buffer); remote.Close(); close(done) }()
		_, _ = io.Copy(local, remote)
		local.Close()
		remote.Close()
		<-done
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "Read-only software source", 405)
		return
	}
	address := r.URL.Host
	if r.URL.Port() == "" {
		address = net.JoinHostPort(r.URL.Hostname(), "80")
	}
	if r.URL.Scheme != "http" || r.URL.User != nil || !p.allowed(address, false) {
		http.Error(w, "Not a CCBox software source", 403)
		return
	}
	request := r.Clone(p.ctx)
	request.RequestURI = ""
	request.Header = r.Header.Clone()
	request.Header.Del("Proxy-Authorization")
	request.Header.Del("Proxy-Connection")
	response, err := p.transport.RoundTrip(request)
	if err != nil {
		http.Error(w, "Software source proxy unavailable", 502)
		return
	}
	defer response.Body.Close()
	for name, values := range response.Header {
		if strings.EqualFold(name, "Connection") {
			continue
		}
		for _, value := range values {
			w.Header().Add(name, value)
		}
	}
	w.WriteHeader(response.StatusCode)
	_, _ = io.Copy(w, response.Body)
}

const maintenancePort = 18961

// The script and one-use local credential travel on SSH stdin, never argv.
// APT_CONFIG is passed explicitly through sudo by the owned install scripts.
func maintenanceScript(script, token string) string {
	return fmt.Sprintf(`set -euo pipefail
umask 077
cage_maintenance_dir=$(mktemp -d)
trap 'rm -rf "$cage_maintenance_dir"' EXIT
export CAGE_INSTALL_PROXY='http://cage-install:%s@127.0.0.1:%d'
export CAGE_APT_CONFIG="$cage_maintenance_dir/apt.conf"
printf 'Acquire::http::Proxy "%%s";\nAcquire::https::Proxy "%%s";\nAcquire::Retries "1";\nAcquire::http::Timeout "15";\nAcquire::https::Timeout "15";\n' "$CAGE_INSTALL_PROXY" "$CAGE_INSTALL_PROXY" > "$CAGE_APT_CONFIG"
unset ALL_PROXY all_proxy NO_PROXY no_proxy FTP_PROXY ftp_proxy
export http_proxy="$CAGE_INSTALL_PROXY" https_proxy="$CAGE_INSTALL_PROXY" HTTP_PROXY="$CAGE_INSTALL_PROXY" HTTPS_PROXY="$CAGE_INSTALL_PROXY"
(
umask 022
%s
)
`, token, maintenancePort, script)
}

// Read the workbench preference at service startup so CLI and desktop launches
// use the same setting without modifying the network configuration.
func ProvisionGuestServices(ctx context.Context, configPath string, stdout, stderr io.Writer) error {
	prefs := Preferences{BalancedDisplay: true}
	data, err := os.ReadFile(filepath.Join(filepath.Dir(configPath), "workbench.json"))
	if err == nil {
		prefs.BalancedDisplay = false
		if err = json.Unmarshal(data, &prefs); err != nil {
			return fmt.Errorf("读取工作台画质设置失败: %w", err)
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	scale := "2"
	if prefs.BalancedDisplay {
		scale = "1.5"
	}
	cfg, err := cage.Load(configPath)
	if err != nil {
		return err
	}
	return runMaintenanceScript(ctx, configPath, cfg, "export CAGE_DISPLAY_SCALE="+scale+"\n"+cfg.StartScript(), stdout, stderr)
}

func ResumeGuestServices(ctx context.Context, configPath string, stdout, stderr io.Writer) error {
	cfg, err := cage.Load(configPath)
	if err != nil {
		return err
	}
	s := &Server{profile: filepath.Dir(configPath), configPath: configPath}
	cmd := s.sshCommand(ctx, "-T", s.sshTarget(), "--", "exec /bin/bash --noprofile --norc -c "+shellescape.Quote(resumeWithTranslation(cfg.ResumeScript())))
	cmd.Stdin = strings.NewReader(cage.BrowserTranslationRuntime())
	cmd.Stdout, cmd.Stderr = stdout, stderr
	return cmd.Run()
}

func resumeWithTranslation(resume string) string {
	// Optional, local-only adapter. Do not interrupt an existing browser or
	// make a failed plugin load prevent a normal start.
	const plugin = `if ! systemctl is-active --quiet cage-browser.service; then
  sudo -n python3 -I - || echo 'CCBox: bundled browser runtime unavailable, using installed components' >&2
fi
`
	const fallback = `drop=/run/systemd/system/cage-browser.service.d/ccbox-translation.conf
if [ -f "$drop" ] && ! systemctl is-active --quiet cage-browser.service; then
  sudo -n rm -f -- "$drop" && sudo -n systemctl daemon-reload || exit 1
else
  exit 1
fi
`
	// Invoke the subshell outside an if/AND list so its own set -e remains
	// effective. Retry only a failed browser start with our overlay present.
	return plugin + "ccbox_resume() (\n" + resume + "\n)\nccbox_resume\nif [ $? -eq 0 ]; then exit 0; fi\n" + fallback + "ccbox_resume"
}

const guestComponentManifestProbe = `
if test -e /etc/claude-cage/components.updating || test -L /etc/claude-cage/components.updating; then
  exit 0
fi
if test -e /etc/claude-cage/components.json || test -L /etc/claude-cage/components.json; then
  printf installed
fi`

func HasGuestComponentManifest(ctx context.Context, configPath string) (bool, error) {
	s := &Server{profile: filepath.Dir(configPath), configPath: configPath}
	data, err := s.guest(ctx, "sudo /bin/sh -c "+shellescape.Quote(guestComponentManifestProbe))
	return string(data) == "installed", err
}

func RunMaintenanceScript(ctx context.Context, configPath, script string, stdout, stderr io.Writer) error {
	cfg, err := cage.Load(configPath)
	if err != nil {
		return err
	}
	return runMaintenanceScript(ctx, configPath, cfg, cfg.GuestProfile.Linux(script), stdout, stderr)
}

func runMaintenanceScript(ctx context.Context, configPath string, cfg cage.Config, script string, stdout, stderr io.Writer) error {
	return runMaintenanceOrigin(ctx, configPath, cfg, cage.DebianPrepareScript+"\n"+script, "", nil, stdout, stderr)
}

func runMaintenanceOrigin(ctx context.Context, configPath string, cfg cage.Config, script, origin string, authorize func(context.Context, bool) bool, stdout, stderr io.Writer) error {
	profile := filepath.Dir(configPath)
	proxy := &maintenanceProxy{clientOrigin: origin, authorize: authorize, token: randomToken(), connections: make(map[net.Conn]bool)}
	if origin != aiOfflineOrigin {
		if err := cfg.RequireManagedProxy(profile); err != nil {
			return err
		}
		egress, err := cage.NewEgress(cfg)
		if err != nil {
			return err
		}
		proxy.dial = egress.DialContext
	}
	// Each download detects inactivity; cancellation still closes forwarding
	// and stops the guest operation without imposing a total install duration.
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	proxy.ctx = ctx
	proxy.transport = &http.Transport{Proxy: nil, DialContext: proxy.dial, DisableKeepAlives: true}
	if authorize != nil {
		go func() {
			ticker := time.NewTicker(2 * time.Second)
			defer ticker.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
					if !authorize(ctx, false) {
						cancel()
						return
					}
				}
			}
		}()
	}
	server := &http.Server{Handler: proxy, ReadHeaderTimeout: 10 * time.Second}
	go func() { _ = server.Serve(listener) }()
	defer server.Close()
	defer proxy.close()
	stop := context.AfterFunc(ctx, func() { _ = server.Close(); proxy.close() })
	defer stop()
	s := &Server{profile: profile}
	forward := fmt.Sprintf("127.0.0.1:%d:%s", maintenancePort, listener.Addr().String())
	command := "sudo systemd-run --quiet --pipe --wait --collect --unit=cage-maintenance-operation --property=User=cage --property=RuntimeMaxSec=infinity --property=KillMode=control-group --setenv=HOME=/home/cage "
	command = cfg.GuestProfile.Linux(command) + "--working-directory=" + shellescape.Quote(guestPath(s.environmentDir())) + " /bin/bash -se"
	waitContext := ctx
	if origin != "" {
		// Revocation closes the proxy above. Keep the SSH waiter (and the
		// operation lock) until any local dpkg commit has actually exited.
		var finish context.CancelFunc
		waitContext, finish = context.WithTimeout(context.WithoutCancel(ctx), 30*time.Minute)
		defer finish()
	}
	cmd := s.sshCommandWithForwarding(waitContext, "-o", "ExitOnForwardFailure=yes", "-R", forward, "-T", s.sshTarget(), "--", command)
	cmd.Stdin = strings.NewReader(maintenanceScript(script, proxy.token))
	var output failureOutput
	cmd.Stdout = output.writer(stdout)
	cmd.Stderr = output.writer(stderr)
	if err = cmd.Run(); err != nil {
		if origin != "" {
			// The client protocol reports fixed codes only. Keep even transient
			// credentials and package output out of logs and job results.
			return errAIInstall
		}
		if ctx.Err() != nil {
			cleanup, finish := context.WithTimeout(context.Background(), 5*time.Second)
			defer finish()
			_, _ = s.guest(cleanup, "sudo systemctl stop cage-maintenance-operation.service")
			return ctx.Err()
		}
		diagnostics.Log("error", "maintenance", fmt.Sprintf("software installation error=%v", err))
		return executionFailure("安装或更新环境软件", err, output.String())
	}
	return nil
}
