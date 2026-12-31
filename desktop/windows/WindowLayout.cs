using System.Drawing;

namespace Cage.Windows;

internal sealed record WindowPlacement(int X, int Y, int Width, int Height, int Dpi, bool Maximized, int LayoutVersion = 0);

internal static class WindowLayout
{
    // V3 saved every close, including maximized windows. V4 saves only a user resize.
    public const int CurrentVersion = 4;
    public static WindowPlacement? ForStartup(WindowPlacement? saved) =>
        saved is { LayoutVersion: >= 3, Maximized: false } ? saved : null;

    public static Size Minimum(Rectangle work, int dpi) => new(
        Math.Min(work.Width * 95 / 100, (int)Math.Round(820 * dpi / 96.0)),
        Math.Min(work.Height * 95 / 100, (int)Math.Round(580 * dpi / 96.0)));

    public static Rectangle Bounds(Rectangle work, int dpi, WindowPlacement? saved)
    {
        var minimum = Minimum(work, dpi);
        // The old 85% window was also saved after a move, or re-saved
        // by a v1 build. The dimensions identify it even off center.
        var oldScale = Math.Min(work.Width * .85 / 1280, work.Height * .85 / 850);
        var automatic = saved is { LayoutVersion: < 2 } && saved.Dpi == dpi &&
            oldScale > dpi / 96.0 &&
            saved.Width == (int)Math.Round(1280 * oldScale) &&
            saved.Height == (int)Math.Round(850 * oldScale);
        var scale = Math.Min(dpi / 96.0, oldScale);
        int width = (int)Math.Round(1280 * scale), height = (int)Math.Round(850 * scale);
        if (!automatic && saved is { Width: > 0, Height: > 0, Dpi: > 0 })
        {
            var w = Math.Round(saved.Width * (double)dpi / saved.Dpi);
            var h = Math.Round(saved.Height * (double)dpi / saved.Dpi);
            if (w <= work.Width && h <= work.Height && (w < work.Width || h < work.Height))
            {
                width = (int)w;
                height = (int)h;
            }
        }
        width = Math.Clamp(width, minimum.Width, work.Width);
        height = Math.Clamp(height, minimum.Height, work.Height);
        return new Rectangle(work.Left + (work.Width - width) / 2,
            work.Top + (work.Height - height) / 2, width, height);
    }
}
