using System.ComponentModel;
using System.Diagnostics;
using System.Security.Cryptography;

namespace Cage.Windows;

internal static class UpdateRecovery
{
    // Never choose the legacy backend for an incomplete new installation.
    public static string LauncherPath(string root) =>
        Path.Combine(root, IsCurrent(root) ? "CCBox.exe" : "Cage.exe");

    public static string BackendPath(string root) =>
        Path.Combine(root, "resources", IsCurrent(root) ? "ccbox-core.exe" : "cage.exe");

    private static bool IsCurrent(string root) =>
        File.Exists(Path.Combine(root, "CCBox.exe")) ||
        File.Exists(Path.Combine(root, "resources", "ccbox-core.exe"));

    public static bool CompleteManifest(HashSet<string> files)
    {
        bool launcher = files.Contains("CCBox.exe"), backend = files.Contains("resources/ccbox-core.exe");
        if (launcher || backend) return launcher && backend;
        return files.Contains("Cage.exe") && files.Contains("resources/cage.exe");
    }

    // Existing pinned shortcuts may reference the compatibility copy. Only
    // hand off to an identical image in the same directory. On failure the
    // current signed copy can still start the workbench itself.
    public static bool ForwardLegacyLaunch(string? executable, string[] arguments)
    {
        if (executable == null || !Path.GetFileName(executable).Equals("Cage.exe", StringComparison.OrdinalIgnoreCase))
            return false;
        try
        {
            var target = Path.Combine(Path.GetDirectoryName(executable)!, "CCBox.exe");
            UpdatePolicy.PlainPath(target);
            using var original = File.OpenRead(executable);
            using var current = File.OpenRead(target);
            if (original.Length != current.Length || !SHA256.HashData(original).AsSpan().SequenceEqual(SHA256.HashData(current)))
                return false;
            var start = new ProcessStartInfo(target) { UseShellExecute = false };
            foreach (var argument in arguments) start.ArgumentList.Add(argument);
            using var process = Process.Start(start);
            return process != null;
        }
        catch (Exception error) when (error is IOException or InvalidDataException or UnauthorizedAccessException or Win32Exception) { return false; }
    }

    // NSIS may reject an update or restore its original directory before it
    // exits. A started installer alone does not mean the App was replaced.
    public static bool OriginalIntact(string target, string backup)
    {
        try
        {
            if (File.Exists(target + ".ccbox-installation.json") || !Directory.Exists(target) || !Directory.Exists(backup)) return false;
            UpdatePolicy.PlainPath(target); UpdatePolicy.PlainPath(backup);
            if (!File.Exists(LauncherPath(backup)) || !File.Exists(BackendPath(backup)) ||
                !File.Exists(Path.Combine(backup, "ccBox.install-id"))) return false;
            foreach (var source in Directory.EnumerateFiles(backup, "*", SearchOption.AllDirectories))
            {
                var installed = Path.Combine(target, Path.GetRelativePath(backup, source));
                UpdatePolicy.PlainPath(source); UpdatePolicy.PlainPath(installed);
                using var before = File.OpenRead(source);
                using var after = File.OpenRead(installed);
                if (before.Length != after.Length || !SHA256.HashData(before).AsSpan().SequenceEqual(SHA256.HashData(after))) return false;
            }
            return true;
        }
        catch (IOException) { return false; }
        catch (UnauthorizedAccessException) { return false; }
    }

    // The installed candidate may be unable to start. Use the existing backup's
    // verified controller to check the shared profile and stop any new process.
    public static async Task PrepareRollback(string backup, CancellationToken cancellation = default)
    {
        var (exit, result) = await Backend.JsonAt(BackendPath(backup), ["prepare-update", "--json", "--stop"], cancellation);
        if (exit != 0 || result.Text("status") != "prepared")
            throw new IOException("旧版后台无法确认环境已停止，原应用备份已保留");
    }

    // A second start hands its window to the App already running and exits, so
    // the launched process need not be the one showing the candidate. An App
    // left running from the installation restarts the controller that rollback
    // stopped and holds program files open. Only its exact launcher path is
    // matched; other Cage installations keep running.
    public static async Task<bool> StopInstalledApps(string target)
    {
        var stopped = false;
        foreach (var launcher in new[] { Path.Combine(target, "CCBox.exe"), Path.Combine(target, "Cage.exe") })
        foreach (var process in Process.GetProcessesByName(Path.GetFileNameWithoutExtension(launcher)))
            using (process)
            {
                if (!string.Equals(ImagePath(process), launcher, StringComparison.OrdinalIgnoreCase)) continue;
                try
                {
                    process.Kill(); stopped = true;
                    await process.WaitForExitAsync().WaitAsync(TimeSpan.FromSeconds(10));
                }
                catch (Exception error) when (error is Win32Exception or InvalidOperationException or TimeoutException) { }
            }
        return stopped;
    }

    // Rollback moves the installed program folders. Windows refuses to move a
    // folder while a process runs an image inside it, which would leave the
    // candidate half detached. Wait for the stopped controller's children.
    public static async Task WaitForInstalledProcesses(string target, TimeSpan timeout)
    {
        var prefix = Path.GetFullPath(target).TrimEnd(Path.DirectorySeparatorChar) + Path.DirectorySeparatorChar;
        var deadline = DateTime.UtcNow + timeout;
        while (RunningFrom(prefix) is { } running)
        {
            if (DateTime.UtcNow >= deadline)
                throw new IOException("新版 CCBox 的 " + running + " 仍在运行，安装目录尚未改动。请退出 CCBox 后重试恢复");
            await Task.Delay(250);
        }
    }

    private static string? RunningFrom(string prefix)
    {
        foreach (var process in Process.GetProcesses())
            using (process)
                if (ImagePath(process) is { } path && path.StartsWith(prefix, StringComparison.OrdinalIgnoreCase))
                    return Path.GetFileName(path);
        return null;
    }

    private static string? ImagePath(Process process)
    {
        try { return process.MainModule?.FileName; }
        catch (Exception error) when (error is Win32Exception or InvalidOperationException or NotSupportedException) { return null; }
    }

    public static void CleanupDirectory(string? path)
    {
        if (path == null) return;
        try { Directory.Delete(path, true); }
        catch (IOException) { }
        catch (UnauthorizedAccessException) { }
    }

    // This only runs after workbench acknowledgement. Cleanup failures leave
    // files for later removal and cannot change the installation result.
    public static void CleanupAfterSuccess(string backup, string download, string marker)
    {
        CleanupDirectory(backup);
        CleanupDirectory(download);
        try { File.Delete(marker); }
        catch (IOException) { }
        catch (UnauthorizedAccessException) { }
    }
}
