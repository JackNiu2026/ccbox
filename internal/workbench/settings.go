// Package workbench owns the trusted host UI; guest web content never runs in it.
package workbench

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/sylvinus/agent-vm/internal/cage"
	"github.com/sylvinus/agent-vm/internal/exitpolicy"
	"github.com/sylvinus/agent-vm/internal/host"
	"github.com/sylvinus/agent-vm/internal/mobilelink"
	"github.com/sylvinus/agent-vm/internal/mounts"
	"github.com/sylvinus/agent-vm/internal/paths"
)

type Preferences struct {
	BrowserVNCOnly        bool   `json:"browser_vnc_only"`
	BalancedDisplay       bool   `json:"balanced_display"`
	ProjectFileCache      bool   `json:"project_file_cache"`
	MobileRelay           string `json:"mobile_relay,omitempty"`
	Workspace             string `json:"workspace"`
	BrowserHomeURL        string `json:"browser_home_url"`
	BrowserHomePending    bool   `json:"browser_home_pending,omitempty"`
	ClaudeTerminalCommand string `json:"claude_terminal_command"`
	Keyboard              string `json:"keyboard"`
	Clock12Hour           bool   `json:"clock_12_hour"`
	AutoTimezone          bool   `json:"auto_timezone"`
	AutoLanguage          bool   `json:"auto_language"`
	TLSClientHelloSplit   bool   `json:"tls_client_hello_split,omitempty"`
}

const defaultBrowserHomeURL = "https://www.google.com/"

func defaultPreferences() Preferences {
	return Preferences{Keyboard: defaultKeyboard(), AutoTimezone: true, AutoLanguage: true, BalancedDisplay: true, ProjectFileCache: true}
}

func readPreferences(profile string) Preferences {
	p := defaultPreferences()
	if data, err := os.ReadFile(filepath.Join(profile, "workbench.json")); err == nil {
		// Existing profiles without these fields used manual language and sharp display.
		p.AutoLanguage, p.BalancedDisplay = false, false
		_ = json.Unmarshal(data, &p)
	}
	return p
}

func claudeTerminalCommand(p Preferences) string {
	if strings.TrimSpace(p.ClaudeTerminalCommand) == "" {
		return "claude"
	}
	return strings.TrimSpace(p.ClaudeTerminalCommand)
}

func browserHomeURL(p Preferences) string {
	if p.BrowserHomeURL == "" {
		return defaultBrowserHomeURL
	}
	return p.BrowserHomeURL
}

// The environment directory identifies the VM and stores download transfers.
// It is independent of project selection and never grants a project by itself.
func environmentWorkspace(profile string) string { return cage.EnvironmentDir(profile) }

func guestPath(path string) string { return paths.Guest(paths.Host(path)) }

func sameEnvironmentDirectory(a, b string) bool {
	if paths.Equal(a, b) {
		return true
	}
	resolvedA, errA := paths.Resolve(a)
	resolvedB, errB := paths.Resolve(b)
	return errA == nil && errB == nil && paths.Equal(resolvedA, resolvedB)
}

func (s *Server) prepareEnvironment() error {
	record, err := cage.LoadEnvironmentRecord(s.profile)
	if err != nil {
		return err
	}
	s.mu.Lock()
	p := s.preferences
	s.mu.Unlock()
	originalRecord, originalPreferences := record, p
	path := environmentWorkspace(s.profile)
	// Promote an existing installation's VM once, preserving its disk and login state.
	if _, err := os.Stat(filepath.Join(s.profile, "environment.json")); os.IsNotExist(err) {
		previous := s.workspace()
		if previous != "" {
			if _, err := os.Stat(filepath.Join(s.profile, "state", "lima", cage.InstanceName(s.profile, previous), "lima.yaml")); err == nil {
				path = previous
			}
		}
	}
	// Keep the original naming input so an existing virtual disk is reused.
	// Project files remain at their original path; only transfers use this root.
	defaultDirectory := cage.DefaultEnvironmentDir(s.profile)
	if !sameEnvironmentDirectory(path, defaultDirectory) {
		if info, e := os.Stat(path); e == nil && !info.IsDir() {
			return errors.New("环境目录被文件占用，请保留原数据并恢复目录后重试")
		} else if e != nil && !os.IsNotExist(e) {
			return e
		}
		if record.IdentityDirectory == "" {
			record.IdentityDirectory = path
		}
		path = defaultDirectory
	}
	if err := os.MkdirAll(path, 0700); err != nil {
		return err
	}
	path, err = validateWorkspace(path, s.profile)
	if err != nil {
		return err
	}
	if record.Directory == "" || !sameEnvironmentDirectory(record.Directory, path) {
		record.Directory = path
	}
	if record != originalRecord {
		if err = writePrivate(filepath.Join(s.profile, "environment.json"), record); err != nil {
			return err
		}
	}
	if p.Workspace != "" && record.IdentityDirectory != "" && paths.Equal(paths.Host(p.Workspace), paths.Host(record.IdentityDirectory)) {
		// A private legacy directory cannot remain an authorized project.
		if _, err := validateWorkspace(p.Workspace, s.profile); err != nil {
			p.Workspace = ""
		}
	}
	preferencesPath := filepath.Join(s.profile, "workbench.json")
	if _, err := os.Stat(preferencesPath); p != originalPreferences || errors.Is(err, os.ErrNotExist) {
		if err := writePrivate(preferencesPath, p); err != nil {
			return err
		}
	} else if err != nil {
		return err
	}
	s.mu.Lock()
	s.preferences = p
	s.mu.Unlock()
	return nil
}

type Settings struct {
	Preferences
	DNSURL              string          `json:"dns_url"`
	DNSFallbackURLs     []string        `json:"dns_fallback_urls"`
	DNSBootstrapURLs    []string        `json:"dns_bootstrap_urls"`
	DNSPublicFallback   *bool           `json:"dns_public_fallback"`
	TLSClientHelloSplit *bool           `json:"tls_client_hello_split"`
	Timezone            string          `json:"timezone"`
	Locale              string          `json:"locale"`
	BrowserLanguage     string          `json:"browser_language"`
	ExitPolicy          cage.ExitPolicy `json:"exit_policy"`
}
type Location struct {
	IP                       string    `json:"ip"`
	Country                  string    `json:"country"`
	CountryCode              string    `json:"country_code"`
	Region                   string    `json:"region"`
	RegionCode               string    `json:"region_code,omitempty"`
	SuggestedLocale          string    `json:"suggested_locale,omitempty"`
	SuggestedBrowserLanguage string    `json:"suggested_browser_language,omitempty"`
	City                     string    `json:"city"`
	Timezone                 string    `json:"timezone"`
	CheckedAt                time.Time `json:"checked_at"`
}
type savedProfile struct {
	Config      cage.Config `json:"config"`
	Preferences Preferences `json:"preferences"`
}

type restorableProfile struct {
	savedProfile
	FallbackDNS    []string `json:"dns_fallback_urls,omitempty"`
	BootstrapDNS   []string `json:"dns_bootstrap_urls,omitempty"`
	PublicFallback bool     `json:"dns_public_fallback,omitempty"`
}

func writePrivate(path string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	if err = host.EnsurePrivateDir(filepath.Dir(path)); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".cage-write-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if err = host.ProtectFile(f.Name()); err == nil {
		_, err = f.Write(append(b, '\n'))
	}
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), path)
}
func settingsView(c cage.Config, p Preferences) Settings {
	if p.MobileRelay == mobilelink.OfficialRelay {
		p.MobileRelay = ""
	}
	p.BrowserHomeURL = browserHomeURL(p)
	p.ClaudeTerminalCommand = claudeTerminalCommand(p)
	return Settings{Preferences: p, DNSURL: c.DNSURL, DNSFallbackURLs: c.DNS.FallbackURLs(), DNSBootstrapURLs: c.DNS.BootstrapURLs(), DNSPublicFallback: &c.DNS.PublicFallback, TLSClientHelloSplit: &c.TLSClientHelloSplit, Timezone: c.Timezone, Locale: c.Locale, BrowserLanguage: c.BrowserLanguage, ExitPolicy: c.ExitPolicy.Normalized()}
}
func proposedSettings(input Settings, old cage.Config, profile string) (cage.Config, Preferences, error) {
	if input.ExitPolicy == (cage.ExitPolicy{}) {
		input.ExitPolicy = old.ExitPolicy
	}
	c := old
	c.DNSURL, c.Timezone, c.Locale, c.BrowserLanguage, c.ExitPolicy = input.DNSURL, input.Timezone, input.Locale, input.BrowserLanguage, input.ExitPolicy.Normalized()
	fallback, bootstrap, publicFallback := c.DNS.FallbackURLs(), c.DNS.BootstrapURLs(), c.DNS.PublicFallback
	if input.DNSFallbackURLs != nil {
		fallback = input.DNSFallbackURLs
	}
	if input.DNSBootstrapURLs != nil {
		bootstrap = input.DNSBootstrapURLs
	}
	if input.DNSPublicFallback != nil {
		publicFallback = *input.DNSPublicFallback
	}
	c.DNS = cage.NewDNSOptions(fallback, bootstrap, publicFallback)
	if input.TLSClientHelloSplit != nil {
		c.TLSClientHelloSplit = *input.TLSClientHelloSplit
	}
	if err := c.Validate(); err != nil {
		return c, input.Preferences, err
	}
	if input.Keyboard != "mac" && input.Keyboard != "native" {
		return c, input.Preferences, errors.New("请选择 Mac 或原生 Linux 按键习惯")
	}
	p := input.Preferences
	p.TLSClientHelloSplit = c.TLSClientHelloSplit
	p.MobileRelay = strings.TrimSuffix(strings.TrimSpace(p.MobileRelay), "/")
	if p.MobileRelay != "" && (!strings.HasPrefix(p.MobileRelay, "https://") || !mobilelink.ValidRelayOrigin(p.MobileRelay)) {
		return c, p, errors.New("中继地址须为 HTTPS 地址，只包含主机和可选端口")
	}
	if len(p.ClaudeTerminalCommand) > 4096 || strings.ContainsAny(p.ClaudeTerminalCommand, "\x00\r\n") {
		return c, p, errors.New("Claude 终端命令必须为一行，且不超过 4096 字节")
	}
	p.ClaudeTerminalCommand = claudeTerminalCommand(p)
	p.BrowserHomeURL = strings.TrimSpace(browserHomeURL(p))
	home, e := url.Parse(p.BrowserHomeURL)
	if e != nil || home == nil || (home.Scheme != "https" && home.Scheme != "http") || home.Hostname() == "" || home.User != nil {
		return c, p, errors.New("浏览器默认网站必须是完整的 HTTP 或 HTTPS 网址，且不能包含用户名或密码")
	}
	if p.Workspace != "" {
		workspace, err := validateWorkspace(p.Workspace, profile)
		if err != nil {
			return c, p, err
		}
		p.Workspace = workspace
	}
	return c, p, nil
}
func validateWorkspace(path, profile string) (string, error) {
	home, _ := os.UserHomeDir()
	if strings.HasPrefix(path, "~/") {
		path = filepath.Join(home, path[2:])
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", errors.New("项目路径无效")
	}
	abs, err = paths.Resolve(abs)
	if err != nil {
		return "", errors.New("项目目录不存在或无法访问")
	}
	st, err := os.Stat(abs)
	if err != nil || !st.IsDir() {
		return "", errors.New("请选择一个项目文件夹")
	}
	if realHome, err := paths.Resolve(home); err == nil {
		home = realHome
	}
	if executable, e := os.Executable(); e == nil {
		if real, e := paths.Resolve(executable); e == nil && cage.StorageContains(abs, real) {
			return "", errors.New("不能共享正在运行的工作台程序所在目录。请将安装版 CCBox 放在项目外，并重启控制服务后选择此项目。")
		}
	}
	if mounts.UnderName(filepath.ToSlash(abs), nil) {
		return "", errors.New("请选择项目根目录，不要共享 Git 等版本控制元数据目录")
	}
	if paths.Equal(abs, home) || filepath.Dir(abs) == abs {
		return "", errors.New("请选择具体项目，不要共享主目录、CCBox 配置或包含配置的上级目录")
	}
	private, err := privateProjectDirectories(profile)
	if err != nil {
		return "", err
	}
	for _, dir := range private {
		if cage.StoragePathsOverlap(abs, dir) {
			return "", errors.New("CCBox 配置、环境存储、迁移备份及其上级目录不能共享给虚拟机")
		}
	}
	if err := validateHostProjectData(abs, profile); err != nil {
		return "", err
	}
	return abs, nil
}

// probeLocation uses the same fail-closed transport as the VM. No host resolver,
// environment proxy, or direct fallback participates, including redirects.
func probeLocation(ctx context.Context, c cage.Config) (Location, error) {
	ip, err := cage.ProbeExitIP(ctx, c)
	if err != nil {
		return Location{}, err
	}
	if state, message := exitpolicy.CheckExitCountry(ip, nil); state == cage.CheckFailed {
		return Location{IP: ip, CheckedAt: time.Now()}, errors.New(message)
	}
	loc, err := probeLocationForIP(ctx, c, ip)
	if err != nil {
		return Location{IP: ip, CheckedAt: time.Now()}, err
	}
	observed := loc.exitLocation()
	if state, message := exitpolicy.CheckExitCountry(ip, &observed); state != cage.CheckPassed {
		return loc, errors.New(message)
	}
	return loc, nil
}

// All exit modes need country evidence. Manual locale settings only control
// whether the observed timezone/language is applied to the environment.
var probeEnvironmentLocation = func(ctx context.Context, c cage.Config, _ Preferences) (Location, error) {
	return probeLocation(ctx, c)
}

func (l Location) exitLocation() cage.ExitLocation {
	return cage.ExitLocation{IP: l.IP, CountryCode: l.CountryCode, Region: l.Region, City: l.City}
}

func probeLocationForIP(ctx context.Context, c cage.Config, ip string) (Location, error) {
	address := net.ParseIP(ip)
	if address == nil {
		return Location{}, errors.New("出口地址无效")
	}
	client, err := exitProbeClient(c)
	if err != nil {
		return Location{}, err
	}
	defer client.CloseIdleConnections()
	return lookupLocation(ctx, client, address)
}

func exitProbeClient(c cage.Config) (*http.Client, error) {
	e, err := cage.NewEgress(c)
	if err != nil {
		return nil, err
	}
	transport := &http.Transport{Proxy: nil, DialContext: e.DialContext, ForceAttemptHTTP2: true}
	return &http.Client{Transport: transport, Timeout: 8 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return errors.New("redirect refused") }}, nil
}
