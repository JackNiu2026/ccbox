// Package litemedia warms a new Lite guest's cache. Host mirror metadata
// is only a hint: the guest must authenticate each package independently.
package litemedia

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/ulikunitz/xz"
)

const (
	maxFile  = 180 << 20
	maxBatch = 650 << 20
)

var mirrors = []string{"https://mirrors.tuna.tsinghua.edu.cn/", "https://mirrors.nju.edu.cn/", "https://mirrors.ustc.edu.cn/", "https://deb.debian.org/"}

// Large packages from the actual Debian setup transactions. Never follow
// dependencies or arbitrary URLs supplied by an unauthenticated index.
var groups = [][]string{
	{"chromium", "chromium-common", "chromium-l10n"},
	{"fonts-noto-cjk", "fonts-noto-color-emoji", "fonts-dejavu-core", "tigervnc-standalone-server", "novnc", "websockify", "openbox", "xvfb", "pulseaudio", "ibus", "libgtk-3-0t64", "locales"},
	{"git", "zsh", "ripgrep", "libssl-dev", "python3-pip", "python3-venv", "python3-dev", "libpython3.13-dev", "gcc-14-x86-64-linux-gnu", "g++-14-x86-64-linux-gnu", "cpp-14-x86-64-linux-gnu", "gcc-14-aarch64-linux-gnu", "g++-14-aarch64-linux-gnu", "cpp-14-aarch64-linux-gnu"},
}

var poolPath = regexp.MustCompile(`^pool/(?:updates/)?main/[a-z0-9]+/[a-z0-9][a-z0-9.+-]*/[A-Za-z0-9.+~_-]+\.deb$`)
var digest = regexp.MustCompile("^[a-f0-9]{64}$")

type asset struct {
	name, sum string
	size      int64
	urls      []string
}

func index(r io.Reader, arch, repo string) (map[string]asset, error) {
	wanted := map[string]bool{}
	for _, group := range groups {
		for _, p := range group {
			wanted[p] = true
		}
	}
	found := map[string]asset{}
	s := bufio.NewScanner(r)
	s.Buffer(nil, 1<<20)
	var pkg, filename, sum, cpu string
	var size int64
	for s.Scan() {
		line := s.Text()
		if line == "" {
			if wanted[pkg] && (cpu == arch || cpu == "all") && size > 0 && size <= maxFile && digest.MatchString(sum) &&
				poolPath.MatchString(filename) && strings.HasPrefix(path.Base(filename), pkg+"_") && strings.HasSuffix(filename, "_"+cpu+".deb") {
				a := asset{name: pkg + ".deb", sum: sum, size: size}
				for _, mirror := range mirrors {
					a.urls = append(a.urls, mirror+repo+"/"+filename)
				}
				found[pkg] = a
			}
			pkg, filename, sum, cpu, size = "", "", "", "", 0
			continue
		}
		key, v, _ := strings.Cut(line, ": ")
		if key == "Package" {
			pkg = v
		}
		if !wanted[pkg] {
			continue
		}
		switch key {
		case "Architecture":
			cpu = v
		case "Filename":
			filename = v
		case "SHA256":
			sum = v
		case "Size":
			size, _ = strconv.ParseInt(v, 10, 64)
		}
	}
	if s.Err() != nil {
		return nil, s.Err()
	}
	return found, nil
}

func get(ctx context.Context, c *http.Client, url string) (io.ReadCloser, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept-Encoding", "identity")
	req.Header.Set("User-Agent", "CCBox-Lite/1.0 (+https://ccbox.org/)")
	resp, err := c.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != 200 {
		resp.Body.Close()
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return resp.Body, nil
}

func catalog(ctx context.Context, c *http.Client, arch, repo, suite string) map[string]asset {
	for _, base := range mirrors {
		if ctx.Err() != nil {
			break
		}
		items, err := func() (map[string]asset, error) {
			reqCtx, cancel := context.WithTimeout(ctx, 35*time.Second)
			defer cancel()
			body, err := get(reqCtx, c, base+repo+"/dists/"+suite+"/main/binary-"+arch+"/Packages.xz")
			if err != nil {
				return nil, err
			}
			defer body.Close()
			reader, err := (xz.ReaderConfig{DictCap: 32 << 20}).NewReader(io.LimitReader(body, 24<<20))
			if err != nil {
				return nil, err
			}
			return index(io.LimitReader(reader, 96<<20), arch, repo)
		}()
		if err == nil && len(items) > 0 {
			return items
		}
	}
	return nil
}

func matches(root *os.Root, a asset) bool {
	info, err := root.Lstat(a.name)
	if err != nil || !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > maxFile || (a.size != 0 && info.Size() != a.size) {
		return false
	}
	f, err := root.Open(a.name)
	if err != nil {
		return false
	}
	defer f.Close()
	h := sha256.New()
	_, err = io.Copy(h, io.LimitReader(f, maxFile+1))
	return err == nil && hex.EncodeToString(h.Sum(nil)) == a.sum
}

func fetch(ctx context.Context, c *http.Client, root *os.Root, a asset, url string) error {
	body, err := get(ctx, c, url)
	if err != nil {
		return err
	}
	defer body.Close()
	tmp := a.name + "." + rand.Text() + ".part"
	f, err := root.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer root.Remove(tmp)
	h := sha256.New()
	limit := a.size
	if limit == 0 {
		limit = maxFile
	}
	n, err := io.Copy(io.MultiWriter(f, h), io.LimitReader(body, limit+1))
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if n == 0 || n > limit || (a.size != 0 && n != a.size) || hex.EncodeToString(h.Sum(nil)) != a.sum {
		return errors.New("cache digest or size mismatch")
	}
	return root.Rename(tmp, a.name)
}

// Warm is best effort. An unreachable mirror cannot block the workbench.
// The outer job remains responsible for distinguishing user cancellation.
func Warm(ctx context.Context, dir, arch, version, pin string, transport http.RoundTripper, progress func(int, int)) int {
	cpu := map[string]string{"amd64": "x64", "arm64": "arm64"}[arch]
	if cpu == "" || os.MkdirAll(dir, 0700) != nil {
		return 0
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return 0
	}
	defer root.Close()
	ctx, cancel := context.WithTimeout(ctx, 4*time.Minute)
	defer cancel()
	c := &http.Client{Transport: transport, Timeout: 55 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	progress(0, 0)
	var batch []asset
	if digest.MatchString(pin) && version != "" {
		u := fmt.Sprintf("https://cdn.npmmirror.com/packages/%%40jdxcode/mise-linux-%s/%s/mise-linux-%s-%s.tgz", cpu, version, cpu, version)
		batch = append(batch, asset{name: "mise.tgz", sum: pin, urls: []string{u}})
	}
	indexCtx, stopIndex := context.WithTimeout(ctx, 50*time.Second)
	stable := catalog(indexCtx, c, arch, "debian", "trixie")
	security := catalog(indexCtx, c, arch, "debian-security", "trixie-security")
	stopIndex()
	var budget int64 = maxBatch - maxFile
	for _, group := range groups {
		for _, p := range group {
			a, ok := security[p]
			if !ok {
				a, ok = stable[p]
			}
			if ok && a.size <= budget {
				budget -= a.size
				batch = append(batch, a)
			}
		}
	}
	ready, misses := 0, 0
	for i, a := range batch {
		if ctx.Err() != nil || misses >= 3 {
			break
		}
		progress(i, len(batch))
		hit := matches(root, a)
		if !hit {
			for _, url := range a.urls {
				if fetch(ctx, c, root, a, url) == nil {
					hit = true
					break
				}
			}
		}
		if hit {
			ready++
			misses = 0
		} else {
			misses++
		}
	}
	return ready
}
