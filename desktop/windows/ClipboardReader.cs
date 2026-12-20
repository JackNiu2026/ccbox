using System.Runtime.InteropServices;

namespace Cage.Windows;

internal static class ClipboardReader
{
    // Delayed rendering may block indefinitely in another process. Allow only
    // one outstanding STA, even if the caller has already stopped waiting.
    private static readonly SemaphoreSlim gate = new(1, 1);
    internal static async Task<T> Run<T>(Func<T> read, CancellationToken token)
    {
        await gate.WaitAsync(token).ConfigureAwait(false);
        var completion = new TaskCompletionSource<T>(TaskCreationOptions.RunContinuationsAsynchronously);
        try
        {
            var thread = new Thread(() =>
            {
                try { token.ThrowIfCancellationRequested(); completion.TrySetResult(read()); }
                catch (Exception error) { completion.TrySetException(error); }
                finally { gate.Release(); }
            }) { IsBackground = true, Name = "CCBox clipboard reader" };
            thread.SetApartmentState(ApartmentState.STA);
            thread.Start();
        }
        catch { gate.Release(); throw; }
        return await completion.Task.WaitAsync(token).ConfigureAwait(false);
    }

    [DllImport("user32.dll")]
    private static extern int CountClipboardFormats();
    [DllImport("user32.dll")]
    private static extern IntPtr GetOpenClipboardWindow();

    internal sealed record Selection(string? Text = null, string[]? Files = null, string? Png = null);

    internal static async Task<Selection?> Capture(CancellationToken token, bool filesOnly = false, bool textOnly = false)
    {
        using var timeout = CancellationTokenSource.CreateLinkedTokenSource(token);
        timeout.CancelAfter(TimeSpan.FromSeconds(5));
        try { return await Run(() => Snapshot(filesOnly, textOnly), timeout.Token); }
        catch (OperationCanceledException) when (!token.IsCancellationRequested) { return null; }
        catch (ExternalException e) when (e.HResult == unchecked((int)0x800401D0)) { return null; }
    }

    private static Selection? Snapshot(bool filesOnly, bool textOnly)
    {
        var data = Clipboard.GetDataObject();
        if (data == null)
            return CountClipboardFormats() == 0 && GetOpenClipboardWindow() == IntPtr.Zero ? new Selection("") : null;
        if (!textOnly && data.GetDataPresent(DataFormats.FileDrop))
            return data.TryGetData<string[]>(DataFormats.FileDrop, true, out var files) && files.Length > 0
                ? new Selection(Files: files) : null;
        if (filesOnly) return new Selection();
        // Office apps publish RTF and a picture together. Prefer their text.
        string? text = null;
        if (data.GetDataPresent(DataFormats.UnicodeText) &&
            !data.TryGetData<string>(DataFormats.UnicodeText, true, out text)) return null;
        if (textOnly || (!string.IsNullOrEmpty(text) && data.GetDataPresent(DataFormats.Rtf)))
            return new Selection(text ?? "");
        if (!data.GetDataPresent(DataFormats.Bitmap)) return new Selection(text ?? "");
        using var image = Clipboard.GetImage();
        if (image == null) return null;
        if ((long)image.Width * image.Height > 40_000_000) throw new IOException("图片不能超过 4000 万像素");
        using var output = new MemoryStream();
        image.Save(output, System.Drawing.Imaging.ImageFormat.Png);
        if (output.Length > 20 * 1024 * 1024) throw new IOException("图片不能超过 20 MB");
        return new Selection(Png: Convert.ToBase64String(output.ToArray()));
    }
}
