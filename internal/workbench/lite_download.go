package workbench

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"time"

	"github.com/sylvinus/agent-vm/internal/cage"
	"github.com/sylvinus/agent-vm/internal/hostimage"
	"github.com/sylvinus/agent-vm/internal/litemedia"
	"github.com/sylvinus/agent-vm/internal/vm"
)

// Change only the first hop of an embedded Debian request. Keep the
// canonical plan (including its digest and subsequent redirect policy).
type liteMirror struct {
	http.RoundTripper
	official, source string
}

func (m liteMirror) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.String() != m.official {
		return m.RoundTripper.RoundTrip(r)
	}
	u, err := url.Parse(m.source)
	if err != nil {
		return nil, err
	}
	req := r.Clone(r.Context())
	req.URL = u
	req.Host = u.Host
	req.Header.Set("User-Agent", "CCBox-Lite/1.0 (+https://ccbox.org/)")
	return m.RoundTripper.RoundTrip(req)
}

func downloadLiteImage(ctx context.Context, cache string, plan hostimage.Plan, out io.Writer, transport http.RoundTripper) error {
	var err error
	if transport == nil {
		transport = http.DefaultTransport
	}
	for i, source := range vm.LiteDebianSources(plan.URL) {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if i > 0 {
			fmt.Fprintln(out, "正在切换 Debian 镜像源，继续校验同一份系统镜像…")
		}
		_, err = hostimage.Prepare(ctx, cache, plan, out, liteMirror{transport, plan.URL, source})
		if err == nil {
			return nil
		}
		// A final file is never overwritten or re-downloaded on local failure.
		if _, statErr := os.Lstat(plan.CachedPath(cache)); !os.IsNotExist(statErr) {
			break
		}
	}
	return err
}

func prepareLitePackages(ctx context.Context, cache, arch string, job *jobExecution, transport http.RoundTripper) {
	version, pin := cage.LiteMisePin(arch)
	if t, ok := transport.(*http.Transport); ok {
		fast := t.Clone()
		fast.ResponseHeaderTimeout = 10 * time.Second
		defer fast.CloseIdleConnections()
		transport = fast
	}
	ready := litemedia.Warm(ctx, filepath.Join(cache, litemedia.Directory), arch, version, pin, transport, func(i, total int) {
		label := "正在检查 Debian 软件源"
		if total > 0 {
			label = "正在预下载基础软件"
			i++
		}
		job.setSetupProgress(&SetupProgress{Phase: "packages", System: "debian-13", Operation: "prefetch", Label: label, PackageIndex: i, PackageCount: total})
	})
	if ctx.Err() == nil {
		fmt.Fprintf(job, "已缓存 %d 个基础软件包。配置线路后将在客机内核对版本、补齐并安装。\n", ready)
	}
}
