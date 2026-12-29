using System.Net.Http;
using Microsoft.Web.WebView2.Core;
using Microsoft.Web.WebView2.WinForms;

namespace Cage.Windows;

// A top-level, in-private cashier. No workbench scripts, cookies or native bridge
// are installed in the provider's view. Closing it never changes the order.
internal sealed class AlipayCheckout : Form
{
    internal readonly string Ticket;
    private readonly WebView2 view = new() { Dock = DockStyle.Fill, Visible = false };
    private readonly Label notice = new() { Dock = DockStyle.Fill, TextAlign = ContentAlignment.MiddleCenter,
        Text = "正在加载支付宝收银台…" };
    private const string Unavailable = "支付宝收银台加载失败。\n请关闭此窗口，重试或手动选择“在浏览器中打开支付宝”。";

    public AlipayCheckout(string ticket)
    {
        Ticket = ticket;
        Text = "CCBox · 支付宝扫码支付";
        StartPosition = FormStartPosition.CenterParent;
        AutoScaleMode = AutoScaleMode.Dpi;
        AutoScaleDimensions = new SizeF(96, 96);
        ClientSize = new Size(380, 390);
        ShowInTaskbar = false;
        Controls.Add(view);
        Controls.Add(notice);
    }

    internal async Task<bool> OpenAsync(CoreWebView2 workbench, int port, string connection)
    {
        try
        {
            // Fetch the same local ticket as the browser UI. No redirects, proxy,
            // arbitrary origins or cookies from other localhost services.
            string local = $"http://localhost:{port}/api/account/alipay-frame/{Ticket}?connection={connection}";
            string name = $"cage_session_{port}";
            var cookies = await workbench.CookieManager.GetCookiesAsync(local);
            var session = cookies.Where(c => c.IsHttpOnly && (c.Name == name || c.Name == name + "-desktop"));
            using var client = new HttpClient(new HttpClientHandler { AllowAutoRedirect = false, UseCookies = false, UseProxy = false })
                { Timeout = TimeSpan.FromSeconds(8), MaxResponseContentBufferSize = 16384 };
            client.DefaultRequestHeaders.Add("Cookie", string.Join("; ", session.Select(c => c.Name + "=" + c.Value)));
            using var response = await client.GetAsync(local);
            if (!response.IsSuccessStatusCode || response.Content.Headers.ContentType?.MediaType != "text/html") return false;
            var target = CheckoutPolicy.Gateway(await response.Content.ReadAsStringAsync());
            if (target == null || IsDisposed) return false;
            var environment = workbench.Environment;
            var options = environment.CreateCoreWebView2ControllerOptions();
            options.ProfileName = "CCBoxCheckout";
            options.IsInPrivateModeEnabled = true;
            await view.EnsureCoreWebView2Async(environment, options);
            if (IsDisposed) return false;
            var core = view.CoreWebView2;
            core.Settings.IsWebMessageEnabled = false;
            core.Settings.AreHostObjectsAllowed = false;
            core.Settings.AreDefaultContextMenusEnabled = false;
            core.Settings.AreDevToolsEnabled = false;
            core.Settings.AreBrowserAcceleratorKeysEnabled = false;
            core.Settings.IsStatusBarEnabled = false;
            core.Settings.IsPasswordAutosaveEnabled = false;
            core.Settings.IsGeneralAutofillEnabled = false;
            core.Settings.AreDefaultScriptDialogsEnabled = false;
            core.Settings.IsBuiltInErrorPageEnabled = false;
            core.PermissionRequested += (_, e) => e.State = CoreWebView2PermissionState.Deny;
            core.NewWindowRequested += (_, e) => e.Handled = true;
            core.DownloadStarting += (_, e) => e.Cancel = true;
            core.LaunchingExternalUriScheme += (_, e) => e.Cancel = true;
            core.NavigationStarting += (_, e) => e.Cancel = !CheckoutPolicy.Allowed(e.Uri);
            core.NavigationCompleted += (_, e) => {
                if (IsDisposed) return;
                var ok = e.IsSuccess && e.HttpStatusCode is >= 200 and < 400 && CheckoutPolicy.Allowed(core.Source);
                notice.Text = Unavailable;
                notice.Visible = !ok;
                view.Visible = ok;
            };
            core.Navigate(target);
            return true;
        }
        catch (Exception) { return false; } // Never forward signed URLs or cookies to diagnostics.
    }
}
