using System.Text.Json;
using Microsoft.Web.WebView2.Core;
using Microsoft.Web.WebView2.WinForms;

namespace Cage.Windows;

internal sealed class MainWindow : Form
{
    private WebView2 web = new() { Dock = DockStyle.Fill, Visible = false };
    private readonly NativeInput nativeInput;
    private readonly Label message = new() { AutoSize = true, MaximumSize = new Size(720, 0), Text = "正在启动 CCBox 工作台…", Margin = new Padding(12) };
    private readonly FlowLayoutPanel status = new() { Dock = DockStyle.Fill, FlowDirection = FlowDirection.TopDown, Padding = new Padding(48), WrapContents = false };
    private readonly Button retry = new() { Text = "重试连接", AutoSize = true, Visible = false };
    private readonly Button existing = new() { Text = "打开现有环境保存文件", AutoSize = true, Visible = false };
    private readonly Button complete = new() { Text = "保存后停止环境并完成更新", AutoSize = true, Visible = false };
    private readonly NotifyIcon tray;
    private AlipayCheckout? cashier;
    private FormWindowState restoreState = FormWindowState.Normal;
    private readonly AppUpdater updater;
    private int expectedPort;
    private bool controllerNeedsUpdate, allowQuit, bootstrapping, webFailed;
    private bool completingSmoke;
    private string smokePhase = "starting";
    private readonly CancellationTokenSource lifetime = new();
    private readonly Dictionary<string, (string[] Paths, DateTime Expires)> fileSelections = new();

    private (string TerminalID, string ConnectionID)? pendingNotification;
    // The tray balloon reports clicks without saying which balloon was clicked.
    // Once two targets are outstanding, a click only brings CCBox forward.
    private bool pendingNotificationAmbiguous;

    protected override bool ShowWithoutActivation => Program.SmokeOutput != null || base.ShowWithoutActivation;

    private GpuHeads? gpu;
    private string gpuSession = "";
    private void ReleaseDisplay()
    {
        gpu?.Release();
        gpu = null;
        gpuSession = "";
    }

    private bool DisplayReport(JsonElement request)
    {
        if (Backend.ClientOnly || SystemInformation.TerminalServerSession ||
            Environment.GetEnvironmentVariable("CCBOX_GPU_DISPLAY") is not (null or "" or "1") ||
            string.IsNullOrEmpty(request.Text("connection_id"))) { ReleaseDisplay(); return false; }
        var token = request.Text("session");
        if (!GpuHeads.ValidSession(token)) return false;
        if (gpuSession != token)
        {
            if (request.TryGetProperty("hide", out _)) return false;
            ReleaseDisplay();
            gpu = new GpuHeads(token, this, () => web, () => Visible && web.Visible && !webFailed &&
                WindowState != FormWindowState.Minimized && !SystemInformation.TerminalServerSession);
            gpuSession = token;
        }
        try { return gpu!.Handle(request, web.ZoomFactor); }
        catch { ReleaseDisplay(); return false; }
    }

    public MainWindow()
    {
        // The isolated smoke profile loads a fresh setup page. Keep WebView2
        // fully initialized for the bridge test without showing a second wizard.
        if (Program.SmokeOutput != null)
        {
            ShowInTaskbar = false;
            Opacity = 0;
        }
        nativeInput = new NativeInput(value => Script("window.dispatchEvent(new CustomEvent('cage-native-input',{detail:" + JsonSerializer.Serialize(value) + "}));"));
        Deactivate += (_, _) => Script("window.dispatchEvent(new Event('cage-window-deactivated'));");
        AutoScaleMode = AutoScaleMode.Dpi; AutoScaleDimensions = new SizeF(96, 96);
        Text = "CCBox";
        StartPosition = FormStartPosition.CenterScreen; BackColor = Color.FromArgb(247, 247, 247);
        Icon = Icon.ExtractAssociatedIcon(Environment.ProcessPath!) ?? SystemIcons.Application;
        status.Controls.AddRange([message, retry, existing, complete]);
        Controls.Add(web); Controls.Add(status);
        Controls.Add(nativeInput);
        retry.Click += async (_, _) => {
            if (webFailed || web.CoreWebView2 == null) await Initialize(true); else await Bootstrap();
        };
        existing.Click += async (_, _) => await Bootstrap("--existing");
        complete.Click += async (_, _) => {
            if (ConfirmStop()) await Bootstrap("--complete-update");
        };
        var trayMenu = new TrayMenu();
        trayMenu.Items.Add("显示主界面", null, (_, _) => RestoreWindow());
        void TrayAction(string kind)
        {
            RestoreWindow();
            Script("window.dispatchEvent(new CustomEvent('ccbox-tray',{detail:" + JsonSerializer.Serialize(kind) + "}));");
        }
        trayMenu.Items.Add("暂停联网", null, (_, _) => TrayAction("pause"));
        trayMenu.Items.Add("停止环境…", null, (_, _) => TrayAction("stop"));
        trayMenu.Items.Add("检查更新", null, (_, _) => TrayAction("update"));
        trayMenu.Items.Add("退出", null, (_, _) => RequestQuit());
        trayMenu.Opening += (_, _) => (chrome ?? new WindowChrome(BackColor, ForeColor, false)).ApplyMenu(trayMenu);
        tray = new NotifyIcon { Icon = Icon, Text = "CCBox", Visible = Program.SmokeOutput == null, ContextMenuStrip = trayMenu };
        tray.MouseClick += (_, e) => { if (e.Button == MouseButtons.Left) RestoreWindow(); };
        tray.BalloonTipClicked += (_, _) => {
            RestoreWindow();
            var target = pendingNotification;
            var ambiguous = pendingNotificationAmbiguous;
            pendingNotification = null;
            pendingNotificationAmbiguous = false;
            if (!ambiguous && target != null && target.Value.TerminalID.Length > 0)
                Script("window.dispatchEvent(new CustomEvent('cage-notification-click',{detail:" + JsonSerializer.Serialize(new { terminal_id = target.Value.TerminalID, connection_id = target.Value.ConnectionID }) + "}));");
        };
        updater = new AppUpdater(PublishUpdate, () => { allowQuit = true; Close(); }, () => _ = Bootstrap());
        Shown += async (_, _) => {
            if (Program.SmokeOutput != null) _ = SmokeDeadline();
            await Initialize();
            if (Program.TrayStart && !IsDisposed && tray.Visible) Hide();
        };
        Resize += (_, _) =>
        {
            if (WindowState != FormWindowState.Minimized) restoreState = WindowState;
            PublishVisibility();
        };
        VisibleChanged += (_, _) => PublishVisibility();
        // A move also raises these events. Do not persist a DPI transition,
        // automatic startup layout, minimize, or maximize as a chosen size.
        Size originalSize = Size.Empty;
        int originalDpi = 0;
        ResizeBegin += (_, _) => { originalSize = Size; originalDpi = DeviceDpi; };
        ResizeEnd += (_, _) => {
            if (WindowState == FormWindowState.Normal && DeviceDpi == originalDpi && Size != originalSize)
                SaveWindowPlacement();
        };
        FormClosing += (_, e) => {
            if (allowQuit || e.CloseReason != CloseReason.UserClosing) return;
            e.Cancel = true;
            if (!Visible || WindowState == FormWindowState.Minimized) RestoreWindow();
            var choice = ClosePrompt.Ask(this);
            if (choice == CloseChoice.Tray) Hide();
            // Complete the cancelled WM_CLOSE before requesting a real exit.
            // The workbench still owns stop, memory backup and account cleanup.
            else if (choice == CloseChoice.Quit) BeginInvoke(RequestQuit);
        };
        VisibleChanged += (_, _) => { if (!Visible) gpu?.HideAll(); };
        Resize += (_, _) => { if (WindowState == FormWindowState.Minimized) gpu?.HideAll(); };
        FormClosed += (_, _) => { ReleaseDisplay(); lifetime.Cancel(); updater.Dispose(); tray.Dispose(); trayMenu.Dispose(); web.Dispose(); };
    }

    protected override void OnLoad(EventArgs e)
    {
        base.OnLoad(e);
        WindowPlacement? saved = null;
        try { saved = JsonSerializer.Deserialize<WindowPlacement>(File.ReadAllText(Path.Combine(Backend.Root, "window-placement.json"))); }
        catch (Exception error) when (error is IOException or UnauthorizedAccessException or JsonException) { }
        saved = WindowLayout.ForStartup(saved);
        var work = Screen.FromHandle(Handle).WorkingArea;
        MinimumSize = WindowLayout.Minimum(work, DeviceDpi);
        StartPosition = FormStartPosition.Manual;
        WindowState = FormWindowState.Normal;
        Bounds = WindowLayout.Bounds(work, DeviceDpi, saved);
    }

    private void SaveWindowPlacement()
    {
        var bounds = Bounds;
        if (bounds.Width <= 0 || bounds.Height <= 0) return;
        try
        {
            Directory.CreateDirectory(Backend.Root);
            File.WriteAllText(Path.Combine(Backend.Root, "window-placement.json"),
                JsonSerializer.Serialize(new WindowPlacement(bounds.X, bounds.Y, bounds.Width, bounds.Height, DeviceDpi,
                    Maximized: false, LayoutVersion: WindowLayout.CurrentVersion)));
        }
        catch (Exception error) when (error is IOException or UnauthorizedAccessException) { }
    }

    protected override bool ProcessCmdKey(ref Message msg, Keys keyData)
    {
        var action = keyData switch {
            Keys.Control | Keys.O => "openProject",
            Keys.Control | Keys.T => "newTab",
            Keys.Control | Keys.Shift | Keys.Enter => "newTerminal",
            Keys.Control | Keys.W => "closeTab",
            Keys.Control | Keys.Oemcomma => "settings",
            _ => null,
        };
        if (action == null) return base.ProcessCmdKey(ref msg, keyData);
        Action(action); return true;
    }

    private WindowChrome? chrome;

    private void ApplyWindowChrome()
    {
        if (IsHandleCreated)
            chrome?.Apply(Handle, MainMenuStrip);
        if (tray?.ContextMenuStrip != null)
            chrome?.ApplyMenu(tray.ContextMenuStrip);
    }

    protected override void OnHandleCreated(EventArgs e)
    {
        base.OnHandleCreated(e);
        ApplyWindowChrome();
    }

    protected override void OnSystemColorsChanged(EventArgs e)
    {
        base.OnSystemColorsChanged(e);
        ApplyWindowChrome();
    }

    private bool ConfirmStop() => MessageBox.Show(this,
        "请先保存编辑器中的文件并结束正在运行的工作。继续后 CCBox 会停止环境、安装已验证的更新并重新启动。",
        "保存并停止环境后安装重启", MessageBoxButtons.OKCancel, MessageBoxIcon.Information) == DialogResult.OK;

    public void RestoreWindow()
    {
        // Show() may reapply the minimized native placement. Restore only after
        // the window is visible and keep the pre-minimize state across Resize.
        var target = restoreState;
        var minimized = WindowState == FormWindowState.Minimized;
        Show();
        if (minimized || WindowState == FormWindowState.Minimized) WindowState = target;
        Activate();
        PublishVisibility();
    }
    private void RequestQuit()
    {
        RestoreWindow();
        if (web.Visible) Action("quit");
        else { allowQuit = true; Close(); }
    }
    private void Action(string name) => Script("window.cageNativeAction?.(" + JsonSerializer.Serialize(name) + ")");
    private void PublishVisibility() => Script($"window.cageWindowVisible = {(Visible && WindowState != FormWindowState.Minimized ? "true" : "false")}; window.dispatchEvent(new Event('cage-window-visibility'));");
    private void PublishUpdate(Dictionary<string, object?> state) {
        if (state.TryGetValue("phase", out var phase) && phase as string == "failed") _ = Backend.Report("App update failed: " + state.GetValueOrDefault("message"));
        Script("window.dispatchEvent(new CustomEvent('cage-app-update',{detail:" + JsonSerializer.Serialize(state) + "}));");
    }
    private async void Script(string script)
    {
        if (web.IsDisposed || web.CoreWebView2 == null || IsDisposed) return;
        try { await web.ExecuteScriptAsync(script); }
        catch (InvalidOperationException) { }
        catch (System.Runtime.InteropServices.COMException) { }
    }
    private void Error(string text)
    {
        ReleaseDisplay();
        cashier?.Dispose();
        _ = Backend.Report(text);
        message.Text = text; status.Show(); status.BringToFront(); retry.Show(); web.Hide();
    }

    private async Task Initialize(bool recreate = false)
    {
        smokePhase = "initializing_webview";
        retry.Enabled = false;
        try
        {
            if (recreate)
            {
                Controls.Remove(web); web.Dispose();
                web = new WebView2 { Dock = DockStyle.Fill, Visible = false };
                Controls.Add(web); status.BringToFront();
            }
            var environment = await CoreWebView2Environment.CreateAsync(null, Path.Combine(Backend.Root, "webview2"));
            await web.EnsureCoreWebView2Async(environment);
            smokePhase = "webview_initialized";
            var core = web.CoreWebView2;
            core.Settings.AreDevToolsEnabled = false; core.Settings.AreDefaultContextMenusEnabled = false;
            core.Settings.IsStatusBarEnabled = false; core.Settings.IsZoomControlEnabled = false;
            core.Settings.AreBrowserAcceleratorKeysEnabled = false;
            core.Settings.IsPasswordAutosaveEnabled = false; core.Settings.IsGeneralAutofillEnabled = false;
            core.NavigationStarting += (_, e) => { ReleaseDisplay(); cashier?.Dispose(); if (!UpdatePolicy.IsWorkbench(e.Uri, expectedPort)) e.Cancel = true; };
            core.NewWindowRequested += (_, e) => e.Handled = true;
            core.DownloadStarting += (_, e) => e.Cancel = true;
            core.PermissionRequested += (_, e) =>
            {
                e.SavesInProfile = false;
                e.State = e.PermissionKind == CoreWebView2PermissionKind.Microphone
                    && UpdatePolicy.IsWorkbench(e.Uri, expectedPort)
                    ? CoreWebView2PermissionState.Allow
                    : CoreWebView2PermissionState.Deny;
            };
            core.WebMessageReceived += Receive;
            core.ProcessFailed += (_, _) => { webFailed = true; Error("工作台显示进程已退出。后台任务保留，可重试连接。"); };
            core.NavigationCompleted += (_, e) => {
                if (!e.IsSuccess) {
                    var reason = e.WebErrorStatus.ToString() switch {
                        "Timeout" => "等待本机后台响应超时",
                        "CannotConnect" => "本机后台没有接受连接，可能尚未启动或已经退出",
                        "ConnectionAborted" or "ConnectionReset" => "本机工作台连接在加载完成前中断",
                        _ => "内置网页组件未能加载本机工作台（错误类型 " + e.WebErrorStatus + "）",
                    };
                    Error("打开工作台失败：" + reason + "。请点击“重试连接”；仍失败时请保留此错误提示并反馈给维护者。后台任务不会因此自动结束。"); return;
                }
                status.Hide(); web.Show();
                if (Program.SmokeOutput == null) web.Focus();
                PublishVisibility();
            };
            if (Environment.GetEnvironmentVariable("CCBOX_EXPERIMENTAL_DIRECT_DISPLAY") == "1"
                && !SystemInformation.TerminalServerSession)
                await core.AddScriptToExecuteOnDocumentCreatedAsync(
                    "if (window === window.top) Object.defineProperty(window, 'ccboxDirectDisplay', {value:true});");
            await core.AddScriptToExecuteOnDocumentCreatedAsync(BridgeScript);
            if (Program.SmokeOutput != null) await core.AddScriptToExecuteOnDocumentCreatedAsync(SmokeDiagnosticsScript);
            webFailed = false;
            await Bootstrap();
        }
        catch (WebView2RuntimeNotFoundException)
        {
            Error("缺少 Microsoft Edge WebView2 Runtime。请运行 CCBox 安装程序安装随附运行时后重试。");
            webFailed = true;
        }
        catch (Exception error) { webFailed = true; Error("无法初始化工作台：" + error.Message); }
        finally { retry.Enabled = true; }
    }

    private async Task SmokeDeadline()
    {
        try { await Task.Delay(TimeSpan.FromSeconds(120), lifetime.Token); await CompleteSmoke(false, "工作台未在自检期限内确认就绪"); }
        catch (OperationCanceledException) { }
    }

    private async Task CompleteSmoke(bool nativeBridgeReady = true, string? failure = null)
    {
        if (Program.SmokeOutput == null || completingSmoke) return;
        completingSmoke = true;
        JsonElement? page = null;
        var pageURL = web.Source?.GetLeftPart(UriPartial.Path);
        var environment = web.CoreWebView2?.Environment;
        var webviewVersion = environment?.BrowserVersionString;
        using var shutdown = CancellationTokenSource.CreateLinkedTokenSource(lifetime.Token);
        shutdown.CancelAfter(TimeSpan.FromSeconds(20));
        var errors = new List<string>();
        if (ShowInTaskbar || tray.Visible || !ShowWithoutActivation || Opacity != 0)
            errors.Add("打包自检窗口未处于后台模式");
        int? prepareExit = null;
        string? prepareStatus = null;
        string? prepareMessage = null;
        if (failure != null) errors.Add(failure);
        try
        {
            if (!nativeBridgeReady && web.CoreWebView2 != null)
            {
                try
                {
                    var snapshot = await web.CoreWebView2.ExecuteScriptAsync("({title:document.title,ready:document.readyState,text:(document.body?.innerText||'').slice(0,4096),errors:window.__cageSmokeErrors||[]})");
                    page = JsonDocument.Parse(snapshot).RootElement.Clone();
                    await using var capture = File.Create(Path.ChangeExtension(Program.SmokeOutput, ".png"));
                    await web.CoreWebView2.CapturePreviewAsync(CoreWebView2CapturePreviewImageFormat.Png, capture);
                }
                catch (Exception error) { errors.Add("无法保存工作台画面：" + error.Message); }
            }
            var controllers = Backend.CaptureSmokeControllers();
            try
            {
                if (nativeBridgeReady) smokePhase = "stopping_backend";
                var (exit, data) = await Backend.Json(["prepare-update", "--json"], shutdown.Token, TimeSpan.FromSeconds(20));
                prepareExit = exit;
                prepareStatus = data.Text("status") is "prepared" or "stop_required" or "error" ? data.Text("status") : "unexpected";
                // This report is uploaded by CI. Keep the shutdown error but
                // remove URL queries/fragments and bound its size.
                prepareMessage = System.Text.RegularExpressions.Regex.Replace(data.Text("message"), @"[?#][^\s""'<>)]*", "[redacted]");
                if (prepareMessage.Length > 768) prepareMessage = prepareMessage[..768];
                if (exit != 0 || data.Text("status") != "prepared") throw new IOException("自检结束时无法确认后台已停止");
                await Task.WhenAll(controllers.Select(process => process.WaitForExitAsync(shutdown.Token)));
            }
            finally { foreach (var process in controllers) process.Dispose(); }
        }
        catch (Exception error) { errors.Add(error.Message); }
        // WebView2 releases its processes asynchronously after Dispose. Its
        // browser can retain the app's working directory until this event.
        if (environment != null)
        {
            var exited = new TaskCompletionSource(TaskCreationOptions.RunContinuationsAsynchronously);
            void BrowserExited(object? sender, CoreWebView2BrowserProcessExitedEventArgs args) => exited.TrySetResult();
            environment.BrowserProcessExited += BrowserExited;
            try
            {
                if (nativeBridgeReady && errors.Count == 0) smokePhase = "stopping_browser";
                web.Dispose();
                await exited.Task.WaitAsync(shutdown.Token);
            }
            catch (Exception error) { errors.Add("自检浏览器尚未退出：" + error.Message); }
            finally { environment.BrowserProcessExited -= BrowserExited; }
        }
        try
        {
            if (nativeBridgeReady && errors.Count == 0) smokePhase = "completed";
            File.WriteAllText(Program.SmokeOutput, JsonSerializer.Serialize(new {
                success = nativeBridgeReady && errors.Count == 0, nativeBridgeReady, version = AppUpdater.Version,
                phase = smokePhase, nativeStatus = message.Text, prepareExit, prepareStatus, prepareMessage, errors, page,
                pageURL, webviewVersion,
                windowBounds = Bounds, workingArea = Screen.FromHandle(Handle).WorkingArea, deviceDpi = DeviceDpi,
                nativeMenuBar = MainMenuStrip != null,
            }));
        }
        catch (Exception error) { Error(error.Message); }
        finally { allowQuit = true; BeginInvoke(Close); }
    }

    private async Task Bootstrap(params string[] options)
    {
        if (bootstrapping || web.CoreWebView2 == null) return;
        bootstrapping = true;
        message.Text = "正在连接 CCBox 工作台…"; status.Show(); status.BringToFront();
        retry.Hide(); existing.Hide(); complete.Hide();
        try
        {
            smokePhase = "starting_backend";
            var (exit, data) = await Backend.Json(["desktop", "--json", ..options], lifetime.Token);
            smokePhase = "backend_returned";
            if (exit != 0) throw new IOException(data.Text("message") is { Length: > 0 } detail ? detail : "工作台未能启动");
            controllerNeedsUpdate = data.Text("status") != "ready";
            if (data.Text("status") == "upgrade_pending")
            {
                message.Text = data.Text("message"); existing.Show(); complete.Show(); return;
            }
            var entry = UpdatePolicy.Entry(data.Text("url")); expectedPort = entry.Port;
            smokePhase = "loading_workbench";
            Text = controllerNeedsUpdate ? "CCBox（更新待完成）" : "CCBox";
            web.CoreWebView2.Navigate(entry.AbsoluteUri);
        }
        catch (OperationCanceledException) { if (!lifetime.IsCancellationRequested) Error("启动工作台失败：等待本机后台响应超时。请点击“重试连接”；仍失败时请保留此提示并反馈给维护者。"); }
        catch (Exception error) {
            _ = Backend.Report("Workbench startup failed: " + error);
            Error(error.Message.Any(c => c is >= '\u4E00' and <= '\u9FFF') ? error.Message : "启动工作台失败：本机后台未返回可识别的原因（错误类型 " + error.GetType().Name + "）。请点击“重试连接”；仍失败时请保留此提示并反馈给维护者。");
        }
        finally { bootstrapping = false; }
    }

    private object RememberFiles(string[] paths)
    {
        if (paths.Length is 0 or > 100) throw new InvalidDataException("请选择 1 至 100 个文件");
        foreach (var path in paths)
        {
            if (!Path.IsPathFullyQualified(path) || path.StartsWith(@"\\", StringComparison.Ordinal)) throw new InvalidDataException("请选择本机文件");
            var file = new FileInfo(path);
            if (!file.Exists || (file.Attributes & (FileAttributes.Directory | FileAttributes.ReparsePoint)) != 0)
                throw new InvalidDataException("请选择普通文件，暂不支持文件夹或链接");
            if (file.Length > 2L * 1024 * 1024 * 1024) throw new InvalidDataException("每个文件不能超过 2 GB");
        }
        var now = DateTime.UtcNow;
        foreach (var key in fileSelections.Where(item => item.Value.Expires <= now).Select(item => item.Key).ToArray()) fileSelections.Remove(key);
        if (fileSelections.Count >= 16) fileSelections.Remove(fileSelections.MinBy(item => item.Value.Expires).Key);
        var selection = Guid.NewGuid().ToString();
        fileSelections[selection] = (paths, now.AddMinutes(10));
        return new { fileSelection = selection, count = paths.Length };
    }

    private async void Receive(object? sender, CoreWebView2WebMessageReceivedEventArgs e)
    {
        // CoreWebView2.WebMessageReceived is top-document only. Frame messages
        // have a separate CoreWebView2Frame event, which this host never handles.
        if (!UpdatePolicy.IsWorkbench(e.Source, expectedPort)) return;
        string id = "";
        try
        {
            var message = e.WebMessageAsJson;
            using var envelope = JsonDocument.Parse(message);
            var body = envelope.RootElement;
            id = body.Text("id");
            if (!Guid.TryParse(id, out _)) return;
            // Match the Linux bridge envelope limit. A 20 MiB PNG needs about
            // 27 MiB after Base64 encoding; retain the ID to reply on rejection.
            if (message.Length > 30 * 1024 * 1024) throw new InvalidDataException("请求内容过大，请减少图片或文本内容后重试");
            var request = body.GetProperty("request");
            object? result;
            switch (request.Text("action"))
            {
                case "alipayCheckout":
                {
                    var ticket = request.Text("ticket");
                    var connection = request.Text("connection_id");
                    result = false;
                    if (Backend.ClientOnly || !CheckoutPolicy.Token(ticket) || !CheckoutPolicy.Token(connection)) break;
                    if (request.Text("operation") == "close")
                    {
                        if (cashier?.Ticket == ticket) cashier.Dispose();
                        result = true;
                        break;
                    }
                    if (request.Text("operation") is "place" or "hide")
                    {
                        if (cashier?.Ticket != ticket) break;
                        double Number(string name) => request.TryGetProperty(name, out var value) &&
                            value.ValueKind == JsonValueKind.Number && value.TryGetDouble(out var number) ? number : double.NaN;
                        var bounds = request.Text("operation") == "hide" ? Rectangle.Empty :
                            CheckoutPolicy.Placement(Number("x"), Number("y"), Number("width"), Number("height"),
                                Number("dpr"), web.ClientSize.Width, web.ClientSize.Height);
                        if (!bounds.IsEmpty) bounds.Offset(web.Location);
                        cashier.Place(bounds, web.ZoomFactor);
                        result = true;
                        break;
                    }
                    if (request.Text("operation") != "open" || !Visible) break;
                    cashier?.Dispose();
                    var panel = cashier = new AlipayCheckout(ticket);
                    panel.Disposed += (_, _) => { if (cashier == panel) cashier = null; };
                    Controls.Add(panel);
                    result = await panel.OpenAsync(web.CoreWebView2, expectedPort, connection);
                    if (result is false && !panel.IsDisposed) panel.Dispose();
                    break;
                }
                case "ccboxDisplay":
                    result = message.Length <= 8192 && DisplayReport(request);
                    break;
                case "remoteInput":
                    var accepted = nativeInput.ProcessRequest(request, web, web.ZoomFactor, out var returnedFocus);
                    result = request.TryGetProperty("returnFocus", out var restore) && restore.ValueKind == JsonValueKind.True
                        ? new { returnedFocus = accepted && returnedFocus } : accepted;
                    break;
                case "exportDiagnostics":
                    using (var picker = new SaveFileDialog { Title = "导出诊断包", Filter = "诊断包 (*.zip)|*.zip", FileName = "CCBox-diagnostics.zip", DefaultExt = "zip", AddExtension = true })
                    {
                        if (picker.ShowDialog(this) != DialogResult.OK) { result = new { canceled = true }; break; }
                        var connection = request.Text("connection_id");
                        var exported = await Backend.Json(["diagnostics", "--json", "--connection", string.IsNullOrEmpty(connection) ? "local" : connection, picker.FileName], lifetime.Token, TimeSpan.FromSeconds(60));
                        if (exported.Exit != 0) throw new IOException(exported.Data.Text("message"));
                        result = exported.Data;
                    }
                    break;
                case "workbenchReady":
                    if (controllerNeedsUpdate) throw new IOException("后台版本尚未同步，更新未完成");
                    updater.MarkReady(); result = true; _ = CompleteSmoke(); break;
                case "trayStatus":
                    tray.Text = "CCBox · " + (request.Text("status") switch {
                        "online" => "已连接", "paused" => "外网已暂停", "starting" => "正在启动",
                        "stopping" => "正在停止环境", "checking" => "正在检测网络",
                        "routing" => "正在更新线路", "busy" => "正在处理任务",
                        "offline" => "环境已停止", _ => "等待确认"
                    });
                    result = true;
                    break;
                case "loginStart":
                    {
                        const string key = @"Software\Microsoft\Windows\CurrentVersion\Run";
                        string launch = "\"" + Environment.ProcessPath + "\"";
                        using var readStartup = Microsoft.Win32.Registry.CurrentUser.OpenSubKey(key);
                        var previous = readStartup?.GetValue("CCBox") as string;
                        var entry = previous;
                        var op = request.Text("operation");
                        if (op is "enable" or "minimized" or "disable")
                        {
                            if (previous != null && previous != launch && previous != launch + " --tray")
                                throw new InvalidOperationException("已有其他安装目录的启动项，请先检查系统设置。");
                            if (previous != null || op != "disable" && MessageBox.Show(this,
                                "允许 CCBox 在登录 Windows 时启动？", "CCBox", MessageBoxButtons.YesNo,
                                MessageBoxIcon.Question, MessageBoxDefaultButton.Button2) == DialogResult.Yes)
                            {
                                using var startup = Microsoft.Win32.Registry.CurrentUser.CreateSubKey(key);
                                if (op == "disable") startup.DeleteValue("CCBox", false);
                                else startup.SetValue("CCBox", launch + (op == "minimized" ? " --tray" : ""));
                                entry = startup.GetValue("CCBox") as string;
                            }
                        }
                        result = new { enabled = entry == launch || entry == launch + " --tray", minimized = entry == launch + " --tray" };
                    }
                    break;
                case "appUpdate": result = updater.Handle(request.Text("operation"), request.Text("version")); break;
                case "importTheme":
                    using (var picker = new OpenFileDialog { Filter = "CCBox 主题 (*.json)|*.json", Title = "导入主题", Multiselect = false })
                    {
                        if (picker.ShowDialog(this) != DialogResult.OK) { result = ""; break; }
                        using var stream = File.OpenRead(picker.FileName);
                        if (stream.Length > 256 * 1024) throw new InvalidDataException("主题文件不能超过 256 KB");
                        using var reader = new StreamReader(stream, new System.Text.UTF8Encoding(false, true));
                        result = reader.ReadToEnd();
                    }
                    break;
                case "exportTheme":
                    var themeText = request.Text("text");
                    if (System.Text.Encoding.UTF8.GetByteCount(themeText) > 256 * 1024) throw new InvalidDataException("主题文件不能超过 256 KB");
                    var themeDocument = JsonDocument.Parse(themeText).RootElement;
                    if (themeDocument.Text("format") != "cage-theme" || themeDocument.GetProperty("version").GetInt32() != 1) throw new InvalidDataException("主题文件格式无效");
                    using (var picker = new SaveFileDialog { Filter = "CCBox 主题 (*.json)|*.json", Title = "导出主题", FileName = Path.GetFileName(request.Text("filename")), DefaultExt = "json", AddExtension = true })
                    {
                        if (picker.ShowDialog(this) != DialogResult.OK) { result = false; break; }
                        File.WriteAllText(picker.FileName, themeText, new System.Text.UTF8Encoding(false)); result = true;
                    }
                    break;
                case "shareLocalProject":
                {
                    var connection = request.Text("connection_id");
                    var accessMode = request.Text("mode");
                    if (connection.Length == 0 || accessMode is not ("read" or "write")) throw new InvalidDataException("请在云端工作台重新选择项目");
                    using var picker = new FolderBrowserDialog {
                        Description = accessMode == "write" ? "云端 CCBox 可以读取、修改和删除所选项目中的文件。" : "云端 CCBox 可以读取所选项目中的文件。",
                        UseDescriptionForTitle = true, ShowNewFolderButton = false
                    };
                    if (picker.ShowDialog(this) != DialogResult.OK) { result = new { canceled = true }; break; }
                    var response = await Backend.Json(["share-project", "--json", "--connection", connection, accessMode, picker.SelectedPath], lifetime.Token, TimeSpan.FromSeconds(90));
                    if (response.Exit != 0) throw new IOException(response.Data.Text("message"));
                    result = response.Data; break;
                }
                case "chooseMigrationPath":
                {
                    var operation = request.Text("operation");
                    if (operation == "target")
                    {
                        using var folder = new FolderBrowserDialog { Description = "选择新环境的父目录", UseDescriptionForTitle = true };
                        result = folder.ShowDialog(this) == DialogResult.OK ? folder.SelectedPath : "";
                        break;
                    }
                    using FileDialog picker = operation == "export"
                        ? new SaveFileDialog { FileName = "CCBox.ccbox", DefaultExt = "ccbox", OverwritePrompt = false }
                        : new OpenFileDialog();
                    picker.Filter = "CCBox (*.ccbox)|*.ccbox|所有文件 (*.*)|*.*";
                    result = picker.ShowDialog(this) == DialogResult.OK ? picker.FileName : "";
                    break;
                }
                case "chooseFolder":
                    using (var picker = new FolderBrowserDialog { Description = request.Text("purpose") switch
                    {
                        "memoryBackup" => "请选择用于保存加密记忆备份的文件夹。",
                        "environmentStorage" => "请选择用于保存镜像和虚拟磁盘的空文件夹。",
                        _ => "仅此文件夹会与 CCBox 共享。请选择具体项目。"
                    }, UseDescriptionForTitle = true, ShowNewFolderButton = true })
                    {
                        result = picker.ShowDialog(this) == DialogResult.OK ? picker.SelectedPath : "";
                        if (request.Text("purpose") == "environmentStorage" && request.TryGetProperty("volumeInfo", out var wantVolume) &&
                            wantVolume.ValueKind == JsonValueKind.True && result is string selectedDir && selectedDir.Length > 0)
                        {
                            try {
                                var drive = new System.IO.DriveInfo(System.IO.Path.GetPathRoot(selectedDir)!);
                                if (drive.DriveType == System.IO.DriveType.Fixed)
                                    result = new { directory = selectedDir, freeGiB = drive.AvailableFreeSpace >> 30 };
                            } catch (Exception ex) when (ex is IOException or UnauthorizedAccessException or ArgumentException) { /* Optional hint. */ }
                        }
                    }
                    break;
                case "clipboardRead": result = (await ClipboardReader.Capture(lifetime.Token, textOnly: true))?.Text ?? throw new IOException("剪贴板正忙，请重试"); break;
                case "clipboardRevision": result = SharedClipboard.Revision; break;
                case "clipboardSyncCancel": SharedClipboard.Cancel(); result = true; break;
                case "clipboardSyncRead": result = await SharedClipboard.Read(request, lifetime.Token); break;
                case "clipboardSyncWrite": result = await SharedClipboard.Write(request, lifetime.Token); break;
                case "clipboardSyncRelease": result = await SharedClipboard.Release(request, lifetime.Token); break;
                case "desktopFileAction":
                {
                    var fileRequestID = request.Text("id");
                    if (!Guid.TryParse(fileRequestID, out _)) throw new InvalidDataException("文件打开标识无效");
                    var connection = request.Text("connection_id");
                    var response = await Backend.Json(["desktop-file", "--json", "--connection", string.IsNullOrEmpty(connection) ? "local" : connection, fileRequestID], lifetime.Token, TimeSpan.FromMinutes(30));
                    if (response.Exit != 0) throw new IOException(response.Data.Text("message"));
                    result = response.Data; break;
                }
                case "saveBrowserDownload":
                case "browserDownloadAction":
                {
                    var downloadID = request.Text("id");
                    if (!Guid.TryParse(downloadID, out _)) throw new InvalidDataException("下载标识无效");
                    var operation = request.Text("action") == "saveBrowserDownload" ? "save" : request.Text("operation");
                    if (operation is not ("save" or "open" or "reveal")) throw new InvalidDataException("下载操作无效");
                    var connection = request.Text("connection_id");
                    var arguments = new List<string> { "browser-file", "--json", "--connection", string.IsNullOrEmpty(connection) ? "local" : connection, operation, downloadID };
                    if (operation == "save")
                    {
                        var fileName = Path.GetFileName(request.Text("name"));
                        foreach (var character in Path.GetInvalidFileNameChars()) fileName = fileName.Replace(character, '_');
                        using var picker = new SaveFileDialog { Title = "将下载另存为到本机", FileName = fileName, OverwritePrompt = true, AddExtension = false };
                        if (picker.ShowDialog(this) != DialogResult.OK) { result = new { canceled = true }; break; }
                        arguments.Add(picker.FileName);
                    }
                    var response = await Backend.Json(arguments.ToArray(), lifetime.Token, TimeSpan.FromMinutes(30));
                    if (response.Exit != 0) throw new IOException(response.Data.Text("message"));
                    result = response.Data; break;
                }
                case "clipboardReadContent":
                {
                    var selection = await ClipboardReader.Capture(lifetime.Token) ?? throw new IOException("剪贴板正忙，请重试");
                    if (selection.Files is { } paths) result = RememberFiles(paths);
                    else if (selection.Png is { } png) result = new { png };
                    else result = new { text = selection.Text ?? "" };
                    break;
                }
                case "chooseGuestMedia":
                    using (var picker = new OpenFileDialog { Title = "选择 Windows 11 x64 安装镜像", Filter = "Windows ISO (*.iso)|*.iso", Multiselect = false })
                        result = picker.ShowDialog(this) == DialogResult.OK ? picker.FileName : "";
                    break;
                case "appReference":
                    var downloadVersion = request.Text("version");
                    var appReference = request.Text("kind") == "update-installer" && downloadVersion.Length <= 32 &&
                        System.Text.RegularExpressions.Regex.IsMatch(downloadVersion, @"\A[0-9]+\.[0-9]+\.[0-9]+\z")
                        ? $"https://ccbox.org/downloads/{downloadVersion}/CCBox-{downloadVersion}-windows-amd64-setup.exe"
                        : request.Text("kind") == "support" ? "https://ccbox.org/support/" : request.Text("kind") == "changelog" ? "https://ccbox.org/releases/" : "https://ccbox.org/";
                    System.Diagnostics.Process.Start(new System.Diagnostics.ProcessStartInfo(appReference) { UseShellExecute = true });
                    result = true; break;
                case "guestInstallReference":
                    var reference = request.Text("kind") switch {
                        "windows-media" => "https://www.microsoft.com/software-download/windows11",
                        "editor-license" => "https://aka.ms/vscode-server-license",
                        _ => throw new InvalidDataException("未知的安装参考页面")
                    };
                    System.Diagnostics.Process.Start(new System.Diagnostics.ProcessStartInfo(reference) { UseShellExecute = true });
                    result = true; break;
                case "chooseUploadFiles":
                    using (var picker = new OpenFileDialog { Title = "选择本机文件", Multiselect = request.TryGetProperty("multiple", out var multiple) && multiple.ValueKind == JsonValueKind.True, CheckFileExists = true })
                        result = picker.ShowDialog(this) == DialogResult.OK ? RememberFiles(picker.FileNames) : new { canceled = true };
                    break;
                case "uploadHostFiles":
                {
                    var target = request.Text("target");
                    var uploadID = request.Text("id");
                    if (target is not ("browser" or "desktop" or "terminal") || !(target == "terminal" ? System.Text.RegularExpressions.Regex.IsMatch(uploadID, "^[a-f0-9]{16}$") : Guid.TryParse(uploadID, out _))) throw new InvalidDataException("文件上传目标无效");
                    if (!fileSelections.Remove(request.Text("selection"), out var selected) || selected.Expires <= DateTime.UtcNow)
                        throw new InvalidDataException("文件选择已过期，请重新复制或选择文件");
                    var connection = request.Text("connection_id");
                    var arguments = new List<string> { "upload-files", "--json", "--connection", string.IsNullOrEmpty(connection) ? "local" : connection, target, uploadID };
                    arguments.AddRange(selected.Paths);
                    var response = await Backend.Json(arguments.ToArray(), lifetime.Token, TimeSpan.FromMinutes(30));
                    if (response.Exit != 0) throw new IOException(response.Data.Text("message"));
                    result = response.Data;
                    break;
                }
                case "clipboardWrite":
                    if (request.Text("text") is { Length: > 0 } text) Clipboard.SetText(text); else Clipboard.Clear();
                    result = true; break;
                case "appearance":
                    var mode = request.Text("mode"); var background = request.Text("background");
                    if (mode is not ("system" or "light" or "dark") || !System.Text.RegularExpressions.Regex.IsMatch(background, "^#[0-9a-fA-F]{6}$"))
                        throw new InvalidDataException("外观参数无效");
                    var foreground = request.Text("foreground");
                    BackColor = ColorTranslator.FromHtml(background); web.DefaultBackgroundColor = BackColor;
                    var ink = System.Text.RegularExpressions.Regex.IsMatch(foreground, "^#[0-9a-fA-F]{6}$")
                        ? ColorTranslator.FromHtml(foreground) : WindowChrome.ContrastingText(BackColor);
                    chrome = new WindowChrome(BackColor, ink, request.Text("variant") == "dark");
                    ApplyWindowChrome();
                    web.CoreWebView2.Profile.PreferredColorScheme = mode == "dark" ? CoreWebView2PreferredColorScheme.Dark : mode == "light" ? CoreWebView2PreferredColorScheme.Light : CoreWebView2PreferredColorScheme.Auto;
                    result = true; break;
                case "accountDevice":
                    if (request.Text("operation") != "status") throw new InvalidDataException("此平台暂不支持快捷登录");
                    result = new { supported = false }; break;
                case "notificationStatus":
                case "requestNotificationPermission":
                    // Balloon sounds follow Windows' own notification settings.
                    result = new { supported = true, permission = "authorized", canOpenSettings = true, sound = false }; break;
                case "showNotification":
                {
                    var notifTitle = request.Text("title");
                    var notifBody = request.Text("body");
                    var terminalID = request.Text("terminal_id");
                    var connectionID = request.Text("connection_id");
                    if (notifTitle.Length is 0 or > 200) throw new InvalidDataException("通知标题无效");
                    if (notifBody.Length > 500) throw new InvalidDataException("通知内容过长");
                    if (terminalID.Length > 0 && !System.Text.RegularExpressions.Regex.IsMatch(terminalID, "^[a-f0-9]{16}$"))
                        throw new InvalidDataException("通知目标终端无效");
                    if (connectionID.Length > 128) throw new InvalidDataException("通知连接标识无效");
                    if (pendingNotification != null && pendingNotification.Value != (terminalID, connectionID))
                        pendingNotificationAmbiguous = true;
                    pendingNotification = (terminalID, connectionID);
                    tray.ShowBalloonTip(5000, notifTitle, notifBody.Length > 0 ? notifBody : notifTitle, ToolTipIcon.None);
                    result = new { delivered = true, permission = "authorized" };
                    break;
                }
                case "openNotificationSettings":
                    System.Diagnostics.Process.Start(new System.Diagnostics.ProcessStartInfo("ms-settings:notifications") { UseShellExecute = true });
                    result = true; break;
                case "refreshSession":
                    var (exit, data) = await Backend.Json(controllerNeedsUpdate ? ["desktop", "--json", "--existing"] : ["desktop", "--json"], lifetime.Token);
                    if (exit != 0) throw new IOException("工作台会话恢复失败");
                    result = new { url = UpdatePolicy.Entry(data.Text("url")).AbsoluteUri }; break;
                case "reconnect": result = true; _ = Bootstrap(); break;
                case "quitNow": result = true; allowQuit = true; BeginInvoke(Close); break;
                default: throw new InvalidDataException("未知原生操作");
            }
            if (!web.IsDisposed) web.CoreWebView2.PostWebMessageAsJson(JsonSerializer.Serialize(new { id, result }));
        }
        catch (Exception error)
        {
            _ = Backend.Report(error.ToString());
            if (id.Length != 0 && !IsDisposed && !web.IsDisposed) web.CoreWebView2.PostWebMessageAsJson(JsonSerializer.Serialize(new { id, error = error.Message }));
        }
    }

    private const string SmokeDiagnosticsScript = """
        (() => {
          if (window !== window.top || location.protocol !== 'http:' || location.hostname !== 'localhost') return;
          const errors = [];
          Object.defineProperty(window, '__cageSmokeErrors', { value: errors });
          const ownPath = value => {
            try { const url = new URL(value, location.href); return url.origin === location.origin ? url.pathname : ''; }
            catch { return ''; }
          };
          const scrub = value => {
            let text = String(value || '');
            for (const input of document.querySelectorAll('input,textarea'))
              if (input.value) text = text.split(input.value).join('[form-value]');
            return text.replace(/https?:\/\/[^\s"'<>`]+/g, value => ownPath(value) || '[external]')
              .replace(/[?#][^\s"'<>)]*/g, '[redacted]').slice(0, 768);
          };
          const stack = error => String(error?.stack || '').split('\n').slice(1)
            .filter(line => line.includes(location.origin + '/')).slice(0, 6).map(scrub);
          const record = value => { if (errors.length < 8) errors.push(value); };
          addEventListener('error', event => {
            if (event.target instanceof HTMLScriptElement || event.target instanceof HTMLLinkElement) {
              const source = ownPath(event.target.src || event.target.href);
              if (source) record({ type: 'module-load', source });
              return;
            }
            const source = ownPath(event.filename || location.href);
            if (source) record({ type: 'error', source, message: scrub(event.message), stack: stack(event.error) });
          }, true);
          addEventListener('unhandledrejection', event => {
            const frames = stack(event.reason);
            // Primitive/cross-origin rejections are counted without exporting arbitrary values.
            record({ type: 'unhandledrejection', message: frames.length ? scrub(event.reason?.message) : 'Unhandled rejection', stack: frames });
          });
        })();
        """;

    private const string BridgeScript = """
        (() => {
          if (window !== window.top || location.protocol !== 'http:' || location.hostname !== 'localhost') return;
          window.cageNativeIMEAvailable = true;
          window.ccboxAlipayInline = true;
          const pending = new Map();
          const fileActions = new Set([
            'uploadHostFiles', 'chooseUploadFiles', 'clipboardSyncRead', 'clipboardSyncWrite',
            'saveBrowserDownload', 'browserDownloadAction', 'desktopFileAction', 'exportDiagnostics',
            'importTheme', 'exportTheme', 'shareLocalProject', 'chooseFolder', 'chooseGuestMedia', 'chooseMigrationPath',
          ]);
          chrome.webview.addEventListener('message', ({data}) => {
            const item = pending.get(data.id); if (!item) return;
            pending.delete(data.id); clearTimeout(item.timer);
            data.error ? item.reject(new Error(data.error)) : item.resolve(data.result);
          });
          const cage = {postMessage(request) { return new Promise((resolve, reject) => {
            const id = crypto.randomUUID();
            // File commands have a 30-minute backend deadline. Leave time for
            // the native file dialog and the final subprocess response.
            const timer = setTimeout(() => { pending.delete(id); reject(new Error('原生操作超时，请重试')); }, fileActions.has(request.action) ? 3600000 : 240000);
            pending.set(id, {resolve, reject, timer}); chrome.webview.postMessage({id, request});
          }); }};
          Object.defineProperty(window, 'webkit', {value: {messageHandlers: {cage}}, writable: false});
        })();
        """;
}
