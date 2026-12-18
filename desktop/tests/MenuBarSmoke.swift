
// Appended to a test build of CCBox.swift so the production handlers remain private.
extension CageApp {
    @MainActor func checkTray() {
        let main = CCBoxWindow(contentRect: NSRect(x: 150, y: 150, width: 640, height: 480),
                               styleMask: [.titled, .closable, .miniaturizable, .resizable],
                               backing: .buffered, defer: false)
        window = main
        installMenuBar(main)
        guard let item = menuBarItem, let menu = item.menu, let restore = menu.items.first,
              let minimize = main.standardWindowButton(.miniaturizeButton) else {
            fatalError("Tray or window controls unavailable")
        }
        precondition(item.isVisible && restore.target === self && menu.items.last?.target === NSApp)
        main.makeKeyAndOrderFront(nil)
        precondition(main.isVisible)
        minimize.performClick(nil)
        RunLoop.main.run(until: Date(timeIntervalSinceNow: 0.6))
        precondition(!main.isVisible && !main.isMiniaturized, "Minimize did not hide in menu bar")
        menu.performActionForItem(at: 0)
        precondition(window === main && main.isVisible, "Menu did not restore the same window")
        main.performMiniaturize(nil)
        precondition(!main.isVisible && !main.isMiniaturized)
        _ = applicationShouldHandleReopen(NSApp, hasVisibleWindows: false)
        precondition(window === main && main.isVisible)
        print("PASS native CCBox tray: minimize, menu restore, minimize command and Dock reopen")
    }
}
@main
struct TestCCBoxMenuBar {
    @MainActor static func main() {
        let app = NSApplication.shared
        app.setActivationPolicy(.regular)
        app.finishLaunching()
        CageApp().checkTray()
    }
}
