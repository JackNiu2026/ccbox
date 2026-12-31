using Cage.Windows;

#if WINDOWS
if (args is ["display-live", var sessionId])
{
    GpuHeadsTests.Live(sessionId);
    return;
}
if (args is ["display-only"])
{
    GpuHeadsTests.Run();
    Console.WriteLine("CCBox native display geometry tests passed.");
    return;
}
#endif

if (args is ["smoke-wait", var smokeRelease])
{
    File.WriteAllText(smokeRelease + ".ready", "");
    using var deadline = new CancellationTokenSource(TimeSpan.FromSeconds(10));
    while (!File.Exists(smokeRelease)) await Task.Delay(20, deadline.Token);
    return;
}

if (args is ["app-update", "check" or "download"])
{
    File.AppendAllText(Path.Combine(Backend.Root, "retry-invocations"), "x");
    Console.WriteLine(System.Text.Json.JsonSerializer.Serialize(new { phase = "failed", message = "limited", retryable = true, retryAt = Environment.GetEnvironmentVariable("CAGE_UPDATE_RETRY_AT") }));
    Environment.Exit(1);
}

// The recovery integration tests launch a copy of this executable through the
// same subprocess/JSON boundary used by the shipped updater.
if (args is ["prepare-update", "--json", "--stop"])
{
    File.WriteAllText(Path.Combine(AppContext.BaseDirectory, "controller-invoked"), Environment.ProcessId.ToString());
    File.WriteAllText(Path.Combine(AppContext.BaseDirectory, "profile-invoked"), Environment.GetEnvironmentVariable("CCBOX_CONFIG") ?? "missing");
    if (File.Exists(Path.Combine(AppContext.BaseDirectory, "broken-backend")))
    {
        Console.WriteLine("{\"status\":\"failed\"}"); Environment.Exit(7);
    }
    Console.WriteLine(File.Exists(Path.Combine(AppContext.BaseDirectory, "running-environment"))
        ? "{\"status\":\"stop_required\"}" : "{\"status\":\"prepared\"}");
    return;
}

#if WINDOWS
NativeInputTests.Run();
await WebViewRuntimeTests.Run();
var caller = Environment.CurrentManagedThreadId;
var capture = ClipboardReader.Run(() => (Environment.CurrentManagedThreadId,Thread.CurrentThread.GetApartmentState()),CancellationToken.None).GetAwaiter().GetResult();
if (capture.Item1 == caller || capture.Item2 != ApartmentState.STA) throw new Exception("Clipboard read did not use an independent STA");
using (var cancelled = new CancellationTokenSource()) {
    cancelled.Cancel();
    try { ClipboardReader.Run(() => true, cancelled.Token).GetAwaiter().GetResult(); throw new Exception("Cancelled read started"); }
    catch (OperationCanceledException) { }
}
Console.WriteLine("Clipboard reader: isolated STA and cancellation passed.");
#endif

var assertions = 0;
void Check(bool condition, string message) { assertions++; if (!condition) throw new Exception(message); }
void Reject(Action action, string message)
{
    assertions++;
    try { action(); } catch (InvalidDataException) { return; }
    throw new Exception(message);
}
foreach (var (work, dpi) in new[] {
    (new System.Drawing.Rectangle(0, 0, 3840, 2080), 96),
    (new System.Drawing.Rectangle(0, 0, 3840, 2080), 192),
    (new System.Drawing.Rectangle(0, 0, 1920, 1040), 144),
    (new System.Drawing.Rectangle(0, 0, 1366, 728), 96),
    (new System.Drawing.Rectangle(-1920, 0, 1920, 1040), 96),
    (new System.Drawing.Rectangle(0, 0, 1280, 680), 192),
})
{
    var bounds = WindowLayout.Bounds(work, dpi, null);
    Check(work.Contains(bounds), "initial window extends beyond the monitor work area");
    Check(bounds.Width >= WindowLayout.Minimum(work, dpi).Width, "initial window is below its DPI-aware minimum");
    var restored = WindowLayout.Bounds(work, dpi, new WindowPlacement(5000, 3000, 5000, 4000, 96, false));
    Check(work.Contains(restored), "saved window is inaccessible after a monitor or DPI change");
}
Check(WindowLayout.Bounds(new(0, 0, 3840, 2080), 96, null) == new System.Drawing.Rectangle(1280, 615, 1280, 850),
    "large monitors must keep the original centered workbench size");
Check(WindowLayout.Bounds(new(0, 0, 3840, 2080), 144, null).Size == new System.Drawing.Size(1920, 1275),
    "default logical dimensions must scale once with DPI");
Check(WindowLayout.Bounds(new(0, 0, 2560, 1440), 96, new(358, 108, 1843, 1224, 96, false)).Size == new System.Drawing.Size(1280, 850),
    "old automatic 85% layout followed the user across upgrades");
Check(WindowLayout.Bounds(new(0, 0, 2560, 1440), 96, new(20, 10, 1700, 1100, 96, false)) == new System.Drawing.Rectangle(430, 170, 1700, 1100),
    "custom size should be centered without reusing the previous position");
Check(WindowLayout.Bounds(new(0, 0, 2560, 1392), 96, new(498, 153, 1782, 1183, 96, false, LayoutVersion: 1))
    == new System.Drawing.Rectangle(640, 271, 1280, 850), "moved automatic window remained oversized after reinstall");
Check(CheckoutPolicy.Allowed("https://cashier.alipay.com/pay"), "expected cashier rejected");
foreach (var unsafeAddress in new[] { "http://cashier.alipay.com/", "https://cashier.alipay.com.attacker.invalid/",
    "https://cashier.alipay.com:8080/", "https://user@cashier.alipay.com/", "file:///test", "http://localhost:1234/" })
    Check(!CheckoutPolicy.Allowed(unsafeAddress), "untrusted checkout navigation allowed");
Check(CheckoutPolicy.Gateway("<iframe src=\"https://openapi.alipay.com/gateway.do?method=alipay.trade.page.pay&amp;a=1\"></iframe>") ==
    "https://openapi.alipay.com/gateway.do?method=alipay.trade.page.pay&a=1", "gateway escaping changed");
Check(CheckoutPolicy.Gateway("<iframe src=\"https://other.example/\"></iframe>") == null, "foreign gateway accepted");
Check(CheckoutPolicy.Placement(100, 120, 240, 240, 1.5, 1200, 900) == new System.Drawing.Rectangle(150, 180, 360, 360),
    "inline checkout must follow page DPI");
foreach (double x in new[] { -1, 790, double.NaN, double.PositiveInfinity })
    Check(CheckoutPolicy.Placement(x, 50, 240, 240, 1.5, 1200, 900).IsEmpty, "invalid cashier placement");
Check(CheckoutPolicy.Placement(1, 1, 700, 700, 1, 1200, 900).IsEmpty, "oversized cashier");
Check(CheckoutPolicy.Placement(1, 1, 180, 240, 1, 1200, 900).IsEmpty, "cropped QR");
var previousWindow = new WindowPlacement(484, 191, 1660, 1037, 96, true, LayoutVersion: 2);
var defaultWindow = WindowLayout.ForStartup(previousWindow);
Check(defaultWindow is null && WindowLayout.Bounds(new(0, 0, 2560, 1392), 96, defaultWindow)
    == new System.Drawing.Rectangle(640, 271, 1280, 850), "first upgrade must reset the old maximized placement once");
var adjustedWindow = previousWindow with { LayoutVersion = WindowLayout.CurrentVersion };
Check(WindowLayout.ForStartup(adjustedWindow) is not { Maximized: true }, "must never reopen maximized");
Check(WindowLayout.Bounds(new(0,0,1280,680),192,null).Width < 1280, "high DPI must not force full-screen sizing");
var userWindow = adjustedWindow with { Maximized = false, X = 0, Y = 100 };
Check(WindowLayout.Bounds(new(-1920, 0, 1920, 1080), 96, WindowLayout.ForStartup(userWindow))
    == new System.Drawing.Rectangle(-1790, 21, 1660, 1037), "remember manual size and center on the current display");
Check(WindowLayout.ForStartup(userWindow with {LayoutVersion=3, Maximized=true}) == null,
    "a maximized v1.4.0 window must return to the normal default");
Check(WindowLayout.Bounds(new(0,0,1920,1040),96,WindowLayout.ForStartup(userWindow with {Width=1920, Height=1040, LayoutVersion=3}))
    == WindowLayout.Bounds(new(0,0,1920,1040),96,null), "legacy screen-sized placements should not cover the desktop");
var manuallySized = new WindowPlacement(358, 108, 1843, 1224, 96, false, LayoutVersion: 2);
Check(WindowLayout.Bounds(new(0, 0, 2560, 1440), 96, manuallySized).Width == 1843,
    "the legacy size correction was applied again to a new user preference");
var legacy = System.Text.Json.JsonSerializer.Deserialize<WindowPlacement>(
    """{"X":358,"Y":108,"Width":1843,"Height":1224,"Dpi":96,"Maximized":true}""");
Check(legacy is { LayoutVersion: 0, Maximized: true } &&
    WindowLayout.Bounds(new(0, 0, 2560, 1440), 96, legacy).Width == 1280,
    "legacy placement was not migrated with its maximized flag intact");
Check(WindowLayout.Bounds(new(0, 0, 3840, 2080), 192, new(100, 100, 1000, 700, 96, false)).Width == 2000,
    "restoring a user size did not account for the new monitor DPI");
Console.WriteLine($"Windows window layout: {assertions} assertions passed.");
assertions = 0;
Check(UpdatePolicy.IsWorkbench("http://localhost:4321/", 4321), "expected local origin rejected");
foreach (var origin in new[] { "https://localhost:4321/", "http://localhost:4322/", "http://localhost.evil:4321/", "http://user@localhost:4321/", "http://127.0.0.1:4321/", "file:///C:/workbench.html" })
    Check(!UpdatePolicy.IsWorkbench(origin, 4321), "foreign native bridge origin accepted: " + origin);
Check(UpdatePolicy.Entry("http://localhost:4321/#token").Port == 4321, "entry URL rejected");
Reject(() => UpdatePolicy.Entry("http://localhost:4321/"), "entry without token accepted");
Check(UpdatePolicy.IsNewer("0.1.0-alpha.10", "0.1.0-alpha.9"), "numeric prerelease ordering");
Check(UpdatePolicy.IsNewer("0.1.0", "0.1.0-alpha.10"), "stable release ordering");
Check(UpdatePolicy.IsNewer("1.0.0-alpha.beta", "1.0.0-alpha.10"), "text prerelease ordering");
Check(!UpdatePolicy.IsNewer("0.1.0-alpha.01", "0.1.0-alpha.0"), "leading zero accepted");
Check(!UpdatePolicy.IsNewer("0.1.0-alpha.1", "0.1.0-alpha.1"), "same version accepted");
Check(!UpdatePolicy.IsNewer("0.1.0-alpha.1", "0.1.0"), "downgrade accepted");
Check(!UpdatePolicy.IsNewer("v0.2.0", "0.1.0"), "noncanonical version accepted");
Check(!UpdatePolicy.IsNewer("0.2.0+metadata", "0.1.0"), "unmatched backend version accepted");
string Organization(string subject) => UpdatePolicy.PublisherOrganization(new System.Security.Cryptography.X509Certificates.X500DistinguishedName(subject));
Check(Organization("C=CN, L=Shanghai, O=Example Publisher, CN=Example Publisher") == Organization("CN=Renewed name, O=Example Publisher, L=Beijing, C=CN"),
    "renewed certificate of the same organization rejected");
Check(Organization("C=CN, O=Example Publisher") != Organization("C=US, O=Example Publisher"), "organization of another country accepted");
Check(Organization("C=CN, O=Example Publisher") != Organization("C=CN, O=Example Publisher Ltd"), "different organization accepted");
foreach (var subject in new[] { "CN=Example Publisher", "C=CN, CN=Example Publisher", "O=Example Publisher", "C=CN, O=First, O=Second" })
    Check(Organization(subject).Length == 0, "incomplete or ambiguous publisher accepted: " + subject);
var root = Path.GetFullPath(Path.Combine(Path.GetTempPath(), "cage-update-policy-tests"));
var good = Path.Combine(root, "download-abc", "Cage-setup.exe");
Check(UpdatePolicy.DownloadPath(good, root) == good, "private download rejected");
foreach (var path in new[] { Path.Combine(root + "-other", "download-abc", "Cage-setup.exe"), Path.Combine(root, "verified-abc", "Cage-setup.exe"), Path.Combine(root, "download-abc", "nested", "Cage-setup.exe"), Path.Combine(root, "download-abc", "Cage.exe") })
    Reject(() => UpdatePolicy.DownloadPath(path, root), "untrusted download path accepted: " + path);
Console.WriteLine($"Windows update/bridge policy: {assertions} assertions passed.");

var integration = Path.Combine(OperatingSystem.IsMacOS() ? "/private/tmp" : Path.GetTempPath(), "cage-recovery-" + Guid.NewGuid());
Directory.CreateDirectory(integration);
var savedProfile = Environment.GetEnvironmentVariable("CCBOX_CONFIG");
try
{
    DeltaCacheTests.Run(integration);
    var selectedProfile = Path.Combine(integration, "selected profile", "config.json");
    Environment.SetEnvironmentVariable("CCBOX_CONFIG", Path.GetRelativePath(Environment.CurrentDirectory, selectedProfile));
    var backup = Path.Combine(integration, "old application");
    var candidate = Path.Combine(integration, "new application");
    void InstallFixture(string app, bool broken, bool legacy = false)
    {
        var resources = Path.Combine(app, "resources"); Directory.CreateDirectory(resources);
        foreach (var file in Directory.EnumerateFiles(AppContext.BaseDirectory))
            File.Copy(file, Path.Combine(resources, Path.GetFileName(file)));
        var controller = Path.Combine(resources, legacy ? "cage.exe" : "ccbox-core.exe");
        File.Copy(Environment.ProcessPath!, controller, true);
        if (!OperatingSystem.IsWindows()) File.SetUnixFileMode(controller, File.GetUnixFileMode(Environment.ProcessPath!));
        if (broken) File.WriteAllText(Path.Combine(resources, "broken-backend"), "cannot start");
    }
    InstallFixture(backup, false, legacy: true); InstallFixture(candidate, true);
    Check(Backend.Executable == Path.Combine(AppContext.BaseDirectory, "resources", "ccbox-core.exe"), "desktop should start ccbox-core.exe");
    Check(UpdateRecovery.BackendPath(backup) == Path.Combine(backup, "resources", "cage.exe"), "legacy backup lost the original controller");
    var snapshotSource = Path.Combine(integration, "snapshot source");
    var snapshotTarget = Path.Combine(integration, "snapshot target");
    Directory.CreateDirectory(Path.Combine(snapshotSource, "my-project"));
    Directory.CreateDirectory(Path.Combine(snapshotSource, "resources"));
    string[] snapshotProgram = ["Cage.exe", "resources/cage.exe", "Uninstall.exe", "program.txt"];
    foreach (var file in snapshotProgram) File.WriteAllText(Path.Combine(snapshotSource, file), "program");
    File.WriteAllText(Path.Combine(snapshotSource, "my-project", "work.txt"), "personal data");
    if (!OperatingSystem.IsWindows())
        Directory.CreateSymbolicLink(Path.Combine(snapshotSource, "external-link"), Path.Combine(snapshotSource, "my-project"));
    File.WriteAllText(Path.Combine(snapshotSource, "Cage.install-files.json"), System.Text.Json.JsonSerializer.Serialize(new {
        version = 1, files = snapshotProgram.Select(path => new { path, sha256 = new string('a', 64) }),
    }));
    UpdateInstaller.CopyTree(snapshotSource, snapshotTarget);
    foreach (var (launcher, core, valid) in new[] {
        ("CCBox.exe", "resources/ccbox-core.exe", true),
        ("CCBox.exe", "resources/cage.exe", false),
        ("Cage.exe", "resources/ccbox-core.exe", false),
    })
    {
        var source = Path.Combine(integration, Guid.NewGuid().ToString());
        Directory.CreateDirectory(Path.Combine(source, "resources"));
        string[] paths = [launcher, core, "Uninstall.exe", "ccBox.install-id"];
        foreach (var path in paths) File.WriteAllText(Path.Combine(source, path), "program");
        File.WriteAllText(Path.Combine(source, "Cage.install-files.json"), System.Text.Json.JsonSerializer.Serialize(new {
            version = 1, files = paths.Select(path => new { path, sha256 = new string('b', 64) }),
        }));
        var copy = source + "-backup";
        try { UpdateInstaller.CopyTree(source, copy); }
        catch (IOException) when (!valid) { continue; }
        Check(valid && UpdateRecovery.OriginalIntact(source, copy), "update snapshot accepted mismatched names or lost the new application");
        Check(UpdateRecovery.BackendPath(copy) == Path.Combine(copy, "resources", "ccbox-core.exe"), "rollback selected the wrong controller");
        File.WriteAllText(Path.Combine(copy, "Cage.exe"), "compatibility copy");
        File.WriteAllText(Path.Combine(copy, "resources", "cage.exe"), "compatibility copy");
        Check(UpdateRecovery.LauncherPath(copy) == Path.Combine(copy, "CCBox.exe"), "rollback selected the compatibility launcher");
        Check(UpdateRecovery.BackendPath(copy) == Path.Combine(copy, "resources", "ccbox-core.exe"), "rollback selected the compatibility controller");
    }
    Check(File.ReadAllText(Path.Combine(snapshotTarget, "program.txt")) == "program", "update snapshot missed a declared program file");
    Check(!Directory.Exists(Path.Combine(snapshotTarget, "my-project")), "update snapshot copied live user data into the program rollback snapshot");
    Check(!Directory.Exists(Path.Combine(snapshotTarget, "external-link")), "update snapshot followed a user link");
    Check(File.ReadAllText(Path.Combine(snapshotSource, "my-project", "work.txt")) == "personal data", "snapshot changed personal data");
    var nestedSnapshot = Path.Combine(snapshotSource, "updates", "backup");
    var rejectedNestedSnapshot = false;
    try { UpdateInstaller.CopyTree(snapshotSource, nestedSnapshot); }
    catch (InvalidDataException) { rejectedNestedSnapshot = true; }
    Check(rejectedNestedSnapshot, "snapshot recursively copied its own output");
    Check(!Directory.Exists(nestedSnapshot), "overlapping snapshot destination was created before validation");
    var intactApp = Path.Combine(integration, "intact application");
    var intactBackup = Path.Combine(integration, "intact backup");
    foreach (var directory in new[] { intactApp, intactBackup })
    {
        Directory.CreateDirectory(Path.Combine(directory, "resources"));
        File.WriteAllText(Path.Combine(directory, "Cage.exe"), "original launcher");
        File.WriteAllText(Path.Combine(directory, "ccBox.install-id"), "org.ccbox.desktop");
        File.WriteAllText(Path.Combine(directory, "resources", "cage.exe"), "original backend");
    }
    Directory.CreateDirectory(Path.Combine(intactApp, "my-project"));
    File.WriteAllText(Path.Combine(intactApp, "my-project", "work.txt"), "latest personal data");
    Check(UpdateRecovery.OriginalIntact(intactApp, intactBackup), "unchanged original was sent through replacement rollback");
    File.WriteAllText(Path.Combine(intactApp, "resources", "cage.exe"), "modified backend");
    Check(!UpdateRecovery.OriginalIntact(intactApp, intactBackup), "same launcher hid a changed backend");
    File.Copy(Path.Combine(intactBackup, "resources", "cage.exe"), Path.Combine(intactApp, "resources", "cage.exe"), true);
    File.WriteAllText(intactApp + ".ccbox-installation.json", "unresolved transaction");
    Check(!UpdateRecovery.OriginalIntact(intactApp, intactBackup), "unfinished personal-file transfer was treated as intact");
    File.Delete(intactApp + ".ccbox-installation.json");
    File.Delete(Path.Combine(intactApp, "Cage.exe"));
    Check(!UpdateRecovery.OriginalIntact(intactApp, intactBackup), "missing launcher was treated as intact");
    Check(File.ReadAllText(Path.Combine(intactApp, "my-project", "work.txt")) == "latest personal data", "recovery classification changed personal data");
    var ensureComplete = typeof(UpdateInstaller).GetMethod("EnsureInstallationComplete", System.Reflection.BindingFlags.NonPublic | System.Reflection.BindingFlags.Static)!;
    ensureComplete.Invoke(null, [snapshotSource]);
    var recoveryReceipt = snapshotSource + ".ccbox-installation.json";
    File.WriteAllText(recoveryReceipt, System.Text.Json.JsonSerializer.Serialize(new { stagePath = candidate, backupPath = backup }));
    string? pendingRecovery = null;
    try { ensureComplete.Invoke(null, [snapshotSource]); }
    catch (System.Reflection.TargetInvocationException error) when (error.InnerException is IOException) { pendingRecovery = error.InnerException.Message; }
    Check(pendingRecovery != null, "updater accepted a partially restored installation");
    Check(pendingRecovery!.Contains(candidate) && pendingRecovery.Contains(backup), "recovery error omitted the preserved directories");
    Check(File.Exists(recoveryReceipt), "recovery validation removed the persistent receipt");
    File.Delete(recoveryReceipt);
    var rejectedMissingInstallation = false;
    try { ensureComplete.Invoke(null, [Path.Combine(integration, "missing installation")]); }
    catch (System.Reflection.TargetInvocationException error) when (error.InnerException is IOException) { rejectedMissingInstallation = true; }
    Check(rejectedMissingInstallation, "updater accepted a missing installation and could restore a program-only snapshot");
    File.Delete(Path.Combine(snapshotSource, "Cage.install-files.json"));
    var legacySnapshot = Path.Combine(integration, "legacy snapshot");
    var rejectedLegacySnapshot = false;
    try { UpdateInstaller.CopyTree(snapshotSource, legacySnapshot); } catch (IOException) { rejectedLegacySnapshot = true; }
    Check(rejectedLegacySnapshot && !Directory.Exists(legacySnapshot), "a missing manifest allowed an unscoped snapshot");
    Check(File.ReadAllText(Path.Combine(snapshotSource, "my-project", "work.txt")) == "personal data", "snapshot refusal changed personal data");
    await UpdateRecovery.PrepareRollback(backup);
    Check(File.Exists(Path.Combine(backup, "resources", "controller-invoked")), "recovery did not execute the old backend");
    Check(!File.Exists(Path.Combine(candidate, "resources", "controller-invoked")), "recovery executed the broken candidate backend");
    Check(File.ReadAllText(Path.Combine(backup, "resources", "profile-invoked")) == selectedProfile, "recovery child switched away from the original relative profile");
    File.WriteAllText(Path.Combine(backup, "resources", "running-environment"), "still running");
    var rejected = false;
    try { await UpdateRecovery.PrepareRollback(backup); } catch (IOException) { rejected = true; }
    Check(rejected, "recovery continued without a prepared response from the old backend");
    if (OperatingSystem.IsWindows())
    {
        // The candidate App was started outside the helper and left a
        // controller child running from the installation.
        var running = Path.Combine(integration, "running application");
        InstallFixture(running, false);
        foreach (var file in Directory.EnumerateFiles(AppContext.BaseDirectory))
            File.Copy(file, Path.Combine(running, Path.GetFileName(file)));
        File.Copy(Environment.ProcessPath!, Path.Combine(running, "CCBox.exe"), true);
        var runningRelease = Path.Combine(integration, "running release");
        var compatibility = Path.Combine(running, "Cage.exe");
        File.WriteAllText(compatibility, "different executable");
        Check(!UpdateRecovery.ForwardLegacyLaunch(compatibility, []), "legacy dispatch accepted a different image");
        File.Copy(Environment.ProcessPath!, compatibility, true);
        var legacyRelease = Path.Combine(integration, "legacy launch");
        Check(UpdateRecovery.ForwardLegacyLaunch(compatibility, ["smoke-wait", legacyRelease]), "legacy launch did not start CCBox.exe");
        try
        {
            for (var retry = 0; retry < 100 && !File.Exists(legacyRelease + ".ready"); retry++) await Task.Delay(50);
            Check(File.Exists(legacyRelease + ".ready"), "new launcher did not receive legacy arguments");
        }
        finally
        {
            File.WriteAllText(legacyRelease, "release");
            await UpdateRecovery.WaitForInstalledProcesses(running, TimeSpan.FromSeconds(10));
        }
        using var runningApp = System.Diagnostics.Process.Start(Backend.StartInfo(Path.Combine(running, "CCBox.exe"), "smoke-wait", runningRelease))!;
        using var runningChild = System.Diagnostics.Process.Start(Backend.StartInfo(Path.Combine(running, "resources", "ccbox-core.exe"), "smoke-wait", runningRelease))!;
        try
        {
            Check(!await UpdateRecovery.StopInstalledApps(backup), "rollback stopped an App of another installation");
            Check(!runningApp.HasExited, "another installation's App exited");
            Check(await UpdateRecovery.StopInstalledApps(running), "rollback left the candidate App running");
            Check(runningApp.HasExited && !runningChild.HasExited, "rollback stopped more than the exact candidate launcher");
            var blocked = false;
            try { await UpdateRecovery.WaitForInstalledProcesses(running, TimeSpan.FromMilliseconds(500)); }
            catch (IOException error) when (error.Message.Contains("ccbox-core.exe")) { blocked = true; }
            Check(blocked, "rollback continued while a candidate process still ran from the installation");
            File.WriteAllText(runningRelease, "release");
            await UpdateRecovery.WaitForInstalledProcesses(running, TimeSpan.FromSeconds(10));
            Check(runningChild.HasExited, "rollback continued before the candidate process exited");
        }
        finally
        {
            File.WriteAllText(runningRelease, "release");
            foreach (var process in new[] { runningApp, runningChild })
                if (!process.WaitForExit(5000)) { process.Kill(); process.WaitForExit(); }
        }
    }

    var garbage = Path.Combine(integration, "locked backup"); Directory.CreateDirectory(garbage);
    var lockedFile = Path.Combine(garbage, "old.dll"); File.WriteAllText(lockedFile, "old version");
    var download = Path.Combine(integration, "download"); Directory.CreateDirectory(download);
    var marker = Path.Combine(integration, "ack.json"); File.WriteAllText(marker, "confirmed");
    var liveApp = Path.Combine(candidate, "CCBox.exe"); File.WriteAllText(liveApp, "healthy new application");
    FileStream? locked = null;
    if (OperatingSystem.IsWindows()) locked = new FileStream(lockedFile, FileMode.Open, FileAccess.Read, FileShare.Read);
    else File.SetUnixFileMode(garbage, UnixFileMode.UserRead | UnixFileMode.UserExecute);
    try
    {
        UpdateRecovery.CleanupAfterSuccess(garbage, download, marker);
        Check(File.ReadAllText(liveApp) == "healthy new application", "cleanup changed the confirmed new application");
        Check(File.Exists(lockedFile), "fixture did not cause the intended cleanup failure");
        Check(!Directory.Exists(download) && !File.Exists(marker), "one cleanup failure prevented independent cleanup");
    }
    finally
    {
        locked?.Dispose();
        if (!OperatingSystem.IsWindows()) File.SetUnixFileMode(garbage, UnixFileMode.UserRead | UnixFileMode.UserWrite | UnixFileMode.UserExecute);
    }
    Console.WriteLine($"Windows snapshot/recovery integration: {assertions - 22} assertions passed; actual child process and filesystem failures exercised.");

    // Exercise the production updater's streamed state and process-exit path.
    var nativeResources = Path.Combine(AppContext.BaseDirectory, "resources");
    if (Directory.Exists(nativeResources)) throw new IOException("retry fixture requires an unused test resources directory");
    Directory.CreateDirectory(nativeResources);
    var savedRetry = Environment.GetEnvironmentVariable("CAGE_UPDATE_RETRY_AT");
    try
    {
        foreach (var file in Directory.EnumerateFiles(AppContext.BaseDirectory)) File.Copy(file, Path.Combine(nativeResources, Path.GetFileName(file)));
        var executable = Path.Combine(nativeResources, "ccbox-core.exe");
        File.Copy(Environment.ProcessPath!, executable, true);
        if (!OperatingSystem.IsWindows()) File.SetUnixFileMode(executable, File.GetUnixFileMode(Environment.ProcessPath!));
        var release = Path.Combine(integration, "smoke-release");
        using (var owned = System.Diagnostics.Process.Start(Backend.StartInfo(executable, "smoke-wait", release))!)
        {
            var record = Path.Combine(Backend.Root, "control.json");
            Directory.CreateDirectory(Backend.Root);
            var controllers = new List<System.Diagnostics.Process>();
            try
            {
                File.WriteAllText(record, System.Text.Json.JsonSerializer.Serialize(new { pid = Environment.ProcessId }));
                var foreignRejected = false;
                try { Backend.CaptureSmokeControllers(); } catch (IOException) { foreignRejected = true; }
                Check(foreignRejected, "smoke captured a controller outside its application executable");
                using var startup = new CancellationTokenSource(TimeSpan.FromSeconds(5));
                while (!File.Exists(release + ".ready"))
                {
                    if (owned.HasExited)
                        throw new IOException($"Smoke controller fixture exited before startup: {owned.StandardError.ReadToEnd()}");
                    await Task.Delay(20, startup.Token);
                }
                File.WriteAllText(record, System.Text.Json.JsonSerializer.Serialize(new { pid = owned.Id }));
                controllers = Backend.CaptureSmokeControllers();
                Check(controllers.Count == 1 && !controllers[0].HasExited, "smoke did not pin its live controller");
                var exit = controllers[0].WaitForExitAsync();
                Check(!exit.IsCompleted, "smoke considered a still-running controller stopped");
                File.WriteAllText(release, "release owned child");
                await exit.WaitAsync(TimeSpan.FromSeconds(5));
                Check(controllers[0].HasExited, "smoke did not observe actual controller exit");
            }
            finally
            {
                File.WriteAllText(release, "release owned child");
                if (!owned.WaitForExit(5000)) { owned.Kill(); owned.WaitForExit(); }
                foreach (var controller in controllers) controller.Dispose();
                File.Delete(record);
            }
        }
        Console.WriteLine("Windows smoke shutdown: actual controller handle pinned, foreign executable rejected, process exit observed.");
        var retryAt = DateTimeOffset.UtcNow.AddHours(1).ToString("yyyy-MM-dd'T'HH:mm:ss'Z'");
        Directory.CreateDirectory(Backend.Root);
        Environment.SetEnvironmentVariable("CAGE_UPDATE_RETRY_AT", retryAt);
        var completion = new TaskCompletionSource(TaskCreationOptions.RunContinuationsAsynchronously);
        var failures = 0;
        using var updater = new AppUpdater(state => { if (state.GetValueOrDefault("phase") as string == "failed" && Interlocked.Increment(ref failures) == 2) completion.TrySetResult(); }, () => throw new Exception("unexpected installation"), () => {});
        updater.Handle("check");
        await completion.Task.WaitAsync(TimeSpan.FromSeconds(5));
        Check(updater.Handle("status").GetValueOrDefault("retryAt") as string == retryAt, "process-exit path lost retry deadline");
        updater.Handle("check"); updater.Handle("install");
        await Task.Delay(100);
        Check(File.ReadAllText(Path.Combine(Backend.Root, "retry-invocations")) == "x", "native check/install bypassed server cooldown");
        Console.WriteLine("Windows updater protocol: real subprocess preserved deadline; early check/install blocked.");
    }
    finally
    {
        Environment.SetEnvironmentVariable("CAGE_UPDATE_RETRY_AT", savedRetry);
        Directory.Delete(nativeResources, true);
    }
}
finally {
    Environment.SetEnvironmentVariable("CCBOX_CONFIG", savedProfile);
    Directory.Delete(integration, true);
}
