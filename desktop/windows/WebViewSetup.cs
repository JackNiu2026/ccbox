#if CCBOX_LITE
namespace Cage.Windows;

// This is the only UI available when the machine cannot yet display the workbench.
internal sealed class WebViewSetup : Form
{
    private readonly Label status = new() { Dock = DockStyle.Fill, TextAlign = ContentAlignment.MiddleLeft };
    private readonly ProgressBar progress = new() { Dock = DockStyle.Fill, Maximum = 1000 };
    private readonly Button retry = new() { AutoSize = true };
    private readonly Button website = new() { AutoSize = true };
    private readonly Button import = new() { AutoSize = true };
    private readonly Button cancel = new() { AutoSize = true };
    private readonly WebViewRuntime runtime;
    private readonly WebViewPackage pin;
    private readonly string language;
    private CancellationTokenSource? active;
    private RuntimeStage? next;
    private bool installing;

    internal static int Run(string language, bool silent)
    {
        try
        {
            if (WebViewRuntime.Present()) return 0;
            var pin = WebViewPackage.Load();
            using var http = new HttpClient(new SocketsHttpHandler {
                AllowAutoRedirect = false, ConnectTimeout = TimeSpan.FromSeconds(15)
            }) { Timeout = TimeSpan.FromSeconds(30) };
            var runtime = new WebViewRuntime(pin, http, WebViewRuntime.Present, Authenticode.IsMicrosoft, WebViewRuntime.InstallAsync);
            if (silent)
                return runtime.EnsureAsync(null, (_, _) => {}, default).GetAwaiter().GetResult() == RuntimeResult.Ready ? 0 : 1;
            ApplicationConfiguration.Initialize();
            using var dialog = new WebViewSetup(language, pin, runtime);
            return dialog.ShowDialog() == DialogResult.OK ? 0 : 1602;
        }
        catch (Exception) { return 1; } // The installer owns the failure log and staging rollback.
    }

    private string Local(string en, string zh, string tw) => language switch { "2052" => zh, "1028" => tw, _ => en };

    internal WebViewSetup(string language, WebViewPackage pin, WebViewRuntime runtime)
    {
        this.language = language;
        this.pin = pin;
        this.runtime = runtime;
        Text = "CCBox · Microsoft Edge WebView2";
        StartPosition = FormStartPosition.CenterScreen;
        FormBorderStyle = FormBorderStyle.FixedDialog;
        MaximizeBox = false;
        AutoScaleMode = AutoScaleMode.Dpi;
        AutoScaleDimensions = new SizeF(96, 96);
        ClientSize = new Size(540, 230);
        var layout = new TableLayoutPanel { Dock = DockStyle.Fill, ColumnCount = 1, RowCount = 5, Padding = new Padding(16) };
        foreach (int height in new[] { 28, 53, 25, 43, 48 }) layout.RowStyles.Add(new RowStyle(SizeType.Absolute, height));
        layout.Controls.Add(new Label { Dock = DockStyle.Fill, Text = Local(
            "CCBox needs Microsoft Edge WebView2 to display the workbench.",
            "CCBox 需要 Microsoft Edge WebView2 才能显示工作台。",
            "CCBox 需要 Microsoft Edge WebView2 才能顯示工作台。") });
        layout.Controls.Add(status);
        layout.Controls.Add(progress);
        var copy = new LinkLabel { Dock = DockStyle.Fill, TextAlign = ContentAlignment.MiddleLeft,
            Text = Local("Copy Microsoft download link for offline import", "复制微软下载链接，供离线导入使用", "複製微軟下載連結，供離線匯入使用") };
        copy.LinkClicked += (_, _) => {
            try { Clipboard.SetText(pin.Microsoft.AbsoluteUri); copy.Text = Local("Link copied", "链接已复制", "連結已複製"); }
            catch (System.Runtime.InteropServices.ExternalException) { MessageBox.Show(this, pin.Microsoft.AbsoluteUri, Text); }
        };
        layout.Controls.Add(copy);
        var actions = new FlowLayoutPanel { Dock = DockStyle.Fill, FlowDirection = FlowDirection.RightToLeft };
        retry.Text = Local("Retry", "重试", "重試");
        import.Text = Local("Import installer…", "导入安装包…", "匯入安裝包…");
        cancel.Text = Local("Cancel", "取消", "取消");
        website.Text = Local("Use ccbox.org", "切换到官网", "切換至官網");
        actions.Controls.AddRange([cancel, import, website, retry]);
        layout.Controls.Add(actions);
        Controls.Add(layout);
        retry.Click += async (_, _) => await StartAsync(null);
        website.Click += (_, _) => { next = RuntimeStage.Website; active?.Cancel(); };
        import.Click += async (_, _) => {
            if (active == null) await SelectAsync();
            else { next = RuntimeStage.Manual; active.Cancel(); }
        };
        cancel.Click += (_, _) => Close();
        FormClosing += (_, e) => {
            if (active == null) return;
            e.Cancel = true;
            if (!installing) { next = null; active.Cancel(); }
        };
        Shown += async (_, _) => await StartAsync(null);
    }

    private async Task SelectAsync()
    {
        using var picker = new OpenFileDialog { FileName = pin.File, Filter = "Microsoft Edge WebView2 x64 (*.exe)|*.exe" };
        if (picker.ShowDialog(this) == DialogResult.OK) await StartAsync(picker.FileName);
    }

    private void Report(RuntimeStage stage, long bytes)
    {
        if (active?.IsCancellationRequested != false) return;
        installing = stage == RuntimeStage.Installing;
        website.Enabled = stage == RuntimeStage.Microsoft;
        cancel.Enabled = !installing;
        import.Enabled = stage is RuntimeStage.Microsoft or RuntimeStage.Website;
        progress.Value = (int)(1000 * bytes / pin.Size);
        string amount = $"   {bytes / 1048576.0:F1} / {pin.Size / 1048576.0:F1} MiB";
        status.Text = stage switch {
            RuntimeStage.Microsoft => Local("Downloading from Microsoft", "正在从微软下载", "正在從微軟下載") + amount,
            RuntimeStage.Website => Local("Downloading from ccbox.org", "正在从 CCBox 官网下载", "正在從 CCBox 官網下載") + amount,
            RuntimeStage.Manual => Local("Importing", "正在导入", "正在匯入") + amount,
            RuntimeStage.Verifying => Local("Verifying SHA-256 and Microsoft signature…", "正在校验 SHA-256 和微软签名…", "正在驗證 SHA-256 和微軟簽章…"),
            _ => Local("Installing WebView2…", "正在安装 WebView2…", "正在安裝 WebView2…")
        };
    }

    private async Task StartAsync(string? file, bool websiteOnly = false)
    {
        retry.Enabled = website.Enabled = import.Enabled = false;
        next = null;
        using var attempt = active = new CancellationTokenSource();
        RuntimeResult result;
        try
        {
            result = await Task.Run(() => runtime.EnsureAsync(file, (stage, size) =>
                Invoke(() => Report(stage, size)), attempt.Token, websiteOnly));
        }
        catch (OperationCanceledException)
        {
            active = null;
            if (next == null) { Close(); return; }
            if (next == RuntimeStage.Website) { await StartAsync(null, websiteOnly: true); return; }
            website.Enabled = false;
            import.Enabled = true;
            status.Text = Local("Select the x64 installer or retry.", "请选择 x64 安装包或重试。", "請選擇 x64 安裝包或重試。");
            retry.Enabled = true;
            await SelectAsync();
            return;
        }
        catch (Exception) { result = RuntimeResult.Unavailable; }
        finally { if (active == attempt) active = null; }
        if (result == RuntimeResult.Ready) { DialogResult = DialogResult.OK; return; }
        installing = false;
        website.Enabled = false;
        cancel.Enabled = import.Enabled = retry.Enabled = true;
        progress.Value = 0;
        status.Text = result switch {
            RuntimeResult.InstallFailed => Local("Installation failed. Install WebView2 manually and retry.",
                "安装失败，请手动安装 WebView2 后重试。", "安裝失敗，請手動安裝 WebView2 後重試。"),
            RuntimeResult.Invalid => Local("Verification failed. Import the exact x64 installer from the link below.",
                "文件校验失败，请使用下方链接下载对应的 x64 安装包后导入。", "檔案驗證失敗，請使用下方連結下載對應的 x64 安裝包後匯入。"),
            _ => Local("Download failed. Check your connection, retry or import a local installer.",
                "下载失败，请检查网络后重试，或导入本地安装包。", "下載失敗，請檢查網路後重試，或匯入本機安裝包。")
        };
    }
}
#endif
