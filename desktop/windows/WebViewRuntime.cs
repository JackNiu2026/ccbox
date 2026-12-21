#if CCBOX_LITE
using Microsoft.Win32;
using System.Diagnostics;
using System.Security.Cryptography;
using System.Text.Json;

namespace Cage.Windows;

internal sealed record WebViewPackage(Uri Microsoft, string File, string Hash, long Size)
{
    internal Uri Mirror => new($"https://ccbox.org/downloads/webview2/{Hash}/{File}");

    internal static WebViewPackage Load()
    {
        using var stream = typeof(WebViewPackage).Assembly.GetManifestResourceStream("CCBox.Dependencies.json");
        using var doc = JsonDocument.Parse(stream!);
        var item = doc.RootElement.GetProperty("webview2");
        var pin = new WebViewPackage(new Uri(item.GetProperty("url").GetString()!),
            item.GetProperty("file").GetString()!, item.GetProperty("hash").GetString()!, item.GetProperty("size").GetInt64());
        if (pin.Microsoft.Scheme != "https" || pin.Microsoft.Host != "msedge.sf.dl.delivery.mp.microsoft.com" ||
            pin.File != "MicrosoftEdgeWebView2RuntimeInstallerX64.exe" || pin.Size <= 0 ||
            Convert.FromHexString(pin.Hash).Length != 32) throw new InvalidDataException();
        return pin;
    }
}

internal enum RuntimeStage { Microsoft, Website, Manual, Verifying, Installing }
internal enum RuntimeResult { Ready, Unavailable, Invalid, InstallFailed }

internal sealed class WebViewRuntime(WebViewPackage pin, HttpClient client, Func<bool> installed,
    Func<string, bool> trusted, Func<string, Task<int>> install)
{
    internal static bool ValidVersion(string? pv) => Version.TryParse(pv, out var v) && v > new Version(0, 0, 0, 0);

    internal static bool Present()
    {
        const string path = @"Software\Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}";
        foreach (var hive in new[] { RegistryHive.LocalMachine, RegistryHive.CurrentUser })
        {
            try
            {
                using var root = RegistryKey.OpenBaseKey(hive, hive == RegistryHive.LocalMachine ? RegistryView.Registry32 : RegistryView.Default);
                using var key = root.OpenSubKey(path);
                if (ValidVersion(key?.GetValue("pv") as string)) return true;
            }
            catch (Exception e) when (e is IOException or UnauthorizedAccessException or System.Security.SecurityException) { }
        }
        return false;
    }

    internal static async Task<int> InstallAsync(string path)
    {
        using var process = Process.Start(new ProcessStartInfo(path, "/silent /install") {
            WorkingDirectory = Path.GetDirectoryName(path)!, UseShellExecute = false
        })!;
        using var timeout = new CancellationTokenSource(TimeSpan.FromMinutes(10));
        await process.WaitForExitAsync(timeout.Token);
        return process.ExitCode;
    }

    // Run in the staging directory before the install transaction. No profile, VM or backend access.
    internal async Task<RuntimeResult> EnsureAsync(string? manual, Action<RuntimeStage, long> report, CancellationToken token, bool websiteOnly = false)
    {
        if (installed()) return RuntimeResult.Ready;
        RuntimeStage[] sources = manual != null ? [RuntimeStage.Manual] :
            websiteOnly ? [RuntimeStage.Website] : [RuntimeStage.Microsoft, RuntimeStage.Website];
        var failure = RuntimeResult.Unavailable;
        foreach (var source in sources)
        {
            token.ThrowIfCancellationRequested();
            var directory = Directory.CreateTempSubdirectory("CCBox-WebView2-");
            var path = Path.Combine(directory.FullName, pin.File);
            bool installing = false;
            try
            {
                report(source, 0);
                using var deadline = CancellationTokenSource.CreateLinkedTokenSource(token);
                deadline.CancelAfter(TimeSpan.FromMinutes(15));
                using var response = manual == null ? await client.GetAsync(
                    source == RuntimeStage.Microsoft ? pin.Microsoft : pin.Mirror,
                    HttpCompletionOption.ResponseHeadersRead, deadline.Token) : null;
                response?.EnsureSuccessStatusCode();
                if (response?.Content.Headers.ContentLength is long length && length != pin.Size)
                    throw new InvalidDataException();
                await using (Stream input = response == null ? File.OpenRead(manual!) :
                    await response.Content.ReadAsStreamAsync(deadline.Token))
                await using (var output = new FileStream(path, FileMode.CreateNew, FileAccess.Write, FileShare.None, 131072, true))
                {
                    using var idle = CancellationTokenSource.CreateLinkedTokenSource(deadline.Token);
                    var buffer = new byte[131072];
                    long total = 0, last = 0;
                    while (true)
                    {
                        idle.CancelAfter(TimeSpan.FromSeconds(30));
                        int count = await input.ReadAsync(buffer, idle.Token);
                        if (count == 0) break;
                        total += count;
                        if (total > pin.Size) throw new InvalidDataException();
                        await output.WriteAsync(buffer.AsMemory(0, count), idle.Token);
                        if (total - last >= 524288 || total == pin.Size)
                        {
                            report(source, total);
                            last = total;
                        }
                    }
                    if (total != pin.Size) throw new InvalidDataException();
                }
                report(RuntimeStage.Verifying, pin.Size);
                // Verify the exact bytes being launched. Keep the file locked against writes and deletion.
                using var locked = File.OpenRead(path);
                var digest = await SHA256.HashDataAsync(locked, token);
                if (!digest.SequenceEqual(Convert.FromHexString(pin.Hash)) || !trusted(path))
                    throw new InvalidDataException();
                token.ThrowIfCancellationRequested();
                if (installed()) return RuntimeResult.Ready;
                installing = true;
                report(RuntimeStage.Installing, pin.Size);
                token.ThrowIfCancellationRequested();
                return await install(path) == 0 && installed() ? RuntimeResult.Ready : RuntimeResult.InstallFailed;
            }
            catch (Exception e) when (e is HttpRequestException or IOException or UnauthorizedAccessException
                or System.ComponentModel.Win32Exception or OperationCanceledException or InvalidDataException or CryptographicException)
            {
                token.ThrowIfCancellationRequested();
                if (installing) return RuntimeResult.InstallFailed;
                if (manual != null || e is InvalidDataException or CryptographicException) failure = RuntimeResult.Invalid;
            }
            finally
            {
                try { File.Delete(path); directory.Delete(); }
                catch (Exception e) when (e is IOException or UnauthorizedAccessException) { }
            }
        }
        return failure;
    }
}
#endif
