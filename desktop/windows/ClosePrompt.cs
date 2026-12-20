namespace Cage.Windows;

internal enum CloseChoice { Cancel, Tray, Quit }

internal static class ClosePrompt
{
    internal static CloseChoice Ask(IWin32Window owner)
    {
        var tray = new TaskDialogCommandLinkButton("最小化到系统托盘", "保持后台运行，点击任务栏右下角的 CCBox 图标恢复窗口。");
        var quit = new TaskDialogCommandLinkButton("退出 CCBox", "关闭桌面应用。如果环境正在运行，可选择是否同时停止环境。");
        var page = new TaskDialogPage
        {
            Caption = "CCBox",
            Heading = "关闭窗口时要执行哪项操作？",
            AllowCancel = true,
            Buttons = { tray, quit, TaskDialogButton.Cancel },
            DefaultButton = tray,
        };
        var selected = TaskDialog.ShowDialog(owner, page);
        return selected == tray ? CloseChoice.Tray : selected == quit ? CloseChoice.Quit : CloseChoice.Cancel;
    }
}
