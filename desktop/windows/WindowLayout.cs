using System.Drawing;

namespace Cage.Windows;

internal sealed record WindowPlacement(int X, int Y, int Width, int Height, int Dpi, bool Maximized, int LayoutVersion = 0);

internal static class WindowLayout
{
    // Reset only the pre-upgrade placement. Subsequent saves include this version.
    public const int CurrentVersion = 3;
    public static WindowPlacement? ForStartup(WindowPlacement? saved) =>
        saved is { LayoutVersion: >= CurrentVersion } ? saved : null;

    public static Size Minimum(Rectangle work, int dpi) => new(
        Math.Min(work.Width, (int)Math.Round(820 * dpi / 96.0)),
        Math.Min(work.Height, (int)Math.Round(580 * dpi / 96.0)));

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
        int width, height, x, y;
        if (!automatic && saved is { Width: > 0, Height: > 0, Dpi: > 0 })
        {
            width = (int)Math.Round(saved.Width * dpi / (double)saved.Dpi);
            height = (int)Math.Round(saved.Height * dpi / (double)saved.Dpi);
            x = saved.X; y = saved.Y;
        }
        else
        {
            var scale = Math.Min(dpi / 96.0, oldScale);
            width = Math.Max(minimum.Width, (int)Math.Round(1280 * scale));
            height = Math.Max(minimum.Height, (int)Math.Round(850 * scale));
            x = work.Left + (work.Width - width) / 2;
            y = work.Top + (work.Height - height) / 2;
        }
        width = Math.Clamp(width, minimum.Width, work.Width);
        height = Math.Clamp(height, minimum.Height, work.Height);
        return new Rectangle(Math.Clamp(x, work.Left, work.Right - width),
            Math.Clamp(y, work.Top, work.Bottom - height), width, height);
    }
}
