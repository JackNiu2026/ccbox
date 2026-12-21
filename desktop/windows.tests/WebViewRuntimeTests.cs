#if WINDOWS
using System.Net;
using System.Security.Cryptography;
using Cage.Windows;
using Result = Cage.Windows.RuntimeResult;

internal static class WebViewRuntimeTests
{
    private sealed class Downloads : HttpMessageHandler
    {
        internal readonly List<Uri> Requests = [];
        internal readonly Queue<byte[]?> Replies = [];
        protected override Task<HttpResponseMessage> SendAsync(HttpRequestMessage request, CancellationToken token)
        {
            Requests.Add(request.RequestUri!);
            var data = Replies.Dequeue();
            return Task.FromResult(data == null ? new HttpResponseMessage(HttpStatusCode.NotFound)
                : new HttpResponseMessage(HttpStatusCode.OK) { Content = new ByteArrayContent(data) });
        }
    }

    private static void Check(bool ok, string test)
    {
        if (!ok) throw new Exception($"WebView2 setup failed: {test}");
    }

    internal static async Task Run()
    {
        Check(!WebViewRuntime.ValidVersion(null) && !WebViewRuntime.ValidVersion("0.0.0.0") &&
              !WebViewRuntime.ValidVersion("invalid") && WebViewRuntime.ValidVersion("121.0.1.0"), "version detection");
        var pin = WebViewPackage.Load();
        Check(pin.Mirror.AbsoluteUri == $"https://ccbox.org/downloads/webview2/{pin.Hash}/{pin.File}", "mirror path");
        byte[] good = [1, 2, 3, 4];
        var package = pin with { Hash = Convert.ToHexStringLower(SHA256.HashData(good)), Size = good.Length };
        var mock = new Downloads();
        using var http = new HttpClient(mock);
        bool installed = true, trusted = true, register = true;
        int starts = 0, exit = 0;
        string? staged = null;
        Task<int> Install(string path)
        {
            starts++;
            staged = path;
            installed = register;
            return Task.FromResult(exit);
        }
        var setup = new WebViewRuntime(package, http, () => installed, _ => trusted, Install);
        async Task<Result> Run(string? file = null, CancellationToken token = default)
            => await setup.EnsureAsync(file, (_, _) => {}, token);
        Check(await Run() == Result.Ready && mock.Requests.Count == 0 && starts == 0, "reuse existing runtime");
        installed = false;
        mock.Replies.Enqueue(good);
        Check(await Run() == Result.Ready && mock.Requests.SequenceEqual([pin.Microsoft]) &&
              starts == 1 && !File.Exists(staged), "Microsoft only and cleanup");
        installed = false;
        mock.Requests.Clear();
        mock.Replies.Enqueue([4, 3, 2, 1]);
        mock.Replies.Enqueue(good);
        Check(await Run() == Result.Ready && mock.Requests.SequenceEqual([package.Microsoft, package.Mirror]) &&
              starts == 2, "bad digest falls back to website");
        installed = false;
        mock.Replies.Enqueue(null);
        mock.Replies.Enqueue([1]);
        Check(await Run() != Result.Ready && starts == 2, "404 and truncated mirror");
        mock.Replies.Enqueue(null);
        mock.Replies.Enqueue(good);
        Check(await Run() == Result.Ready && starts == 3, "retry with website after 404");
        installed = false;
        mock.Requests.Clear();
        mock.Replies.Enqueue(good);
        Check(await setup.EnsureAsync(null, (_, _) => {}, default, websiteOnly: true) == Result.Ready &&
              mock.Requests.SequenceEqual([package.Mirror]), "explicit mirror skips a slow Microsoft connection");
        installed = false;
        starts = 3;
        mock.Requests.Clear();
        using (var stop = new CancellationTokenSource())
        {
            mock.Replies.Enqueue(good);
            try
            {
                await setup.EnsureAsync(null, (stage, _) => {
                    if (stage == RuntimeStage.Verifying) stop.Cancel();
                }, stop.Token);
                throw new Exception("Cancelled verification continued");
            }
            catch (OperationCanceledException) { }
            Check(mock.Requests.Count == 1 && starts == 3, "cancel skips mirror and installer");
            mock.Requests.Clear();
        }
        string manual = Path.GetTempFileName();
        try
        {
            File.WriteAllBytes(manual, [0, 0, 0, 0]);
            Check(await Run(manual) != Result.Ready && starts == 3, "manual digest");
            File.WriteAllBytes(manual, good);
            trusted = false;
            Check(await Run(manual) != Result.Ready && starts == 3, "manual signature");
            trusted = true;
            Check(await Run(manual) == Result.Ready && starts == 4 && staged != manual &&
                  File.Exists(manual) && mock.Requests.Count == 0, "manual copy without network");
            installed = false;
            register = false;
            Check(await Run(manual) == Result.InstallFailed && starts == 5, "recheck registration");
            exit = 1;
            mock.Replies.Enqueue(good);
            Check(await Run() == Result.InstallFailed && starts == 6 && mock.Requests.Count == 1, "no double install");
            try { await Run(null, new CancellationToken(true)); throw new Exception("Cancellation ignored"); }
            catch (OperationCanceledException) { }
            Check(mock.Requests.Count == 1 && starts == 6, "cancel before request");
        }
        finally { File.Delete(manual); }

        if (Environment.GetEnvironmentVariable("CCBOX_TEST_WEBVIEW_FILE") is string real)
        {
            var actual = new WebViewRuntime(pin, http, () => installed, Authenticode.IsMicrosoft, Install);
            register = true;
            exit = 0;
            Check(await actual.EnsureAsync(real, (_, _) => {}, default) == Result.Ready && starts == 7, "real signed file");
        }
        // Exercise native setup without starting Edge, opening a real file picker or changing the registry.
        var completion = new TaskCompletionSource(TaskCreationOptions.RunContinuationsAsynchronously);
        var thread = new Thread(() => {
            try
            {
                installed = false;
                register = true;
                exit = 0;
                mock.Replies.Enqueue(null);
                mock.Replies.Enqueue(null);
                mock.Replies.Enqueue(good);
                using var form = new WebViewSetup("2052", package, setup) { Opacity = 0, ShowInTaskbar = false };
                using var timer = new System.Windows.Forms.Timer { Interval = 100 };
                bool retried = false;
                timer.Tick += (_, _) => {
                    var buttons = form.Controls.OfType<TableLayoutPanel>().Single().Controls
                        .OfType<FlowLayoutPanel>().Single().Controls.OfType<Button>().ToList();
                    var retry = buttons.Single(b => b.Text == "重试");
                    if (retry.Enabled && !retried && buttons.Any(b => b.Enabled && b.Text.StartsWith("导入")))
                    {
                        retried = true;
                        retry.PerformClick();
                    }
                };
                timer.Start();
                Check(form.ShowDialog() == DialogResult.OK && retried && installed, "native retry dialog");
                completion.SetResult();
            }
            catch (Exception error) { completion.SetException(error); }
        }) { IsBackground = true };
        thread.SetApartmentState(ApartmentState.STA);
        thread.Start();
        await completion.Task.WaitAsync(TimeSpan.FromSeconds(30));
        Console.WriteLine("WebView2 setup: detection, sources, trust, cancellation and installation checks passed.");
    }
}
#endif
