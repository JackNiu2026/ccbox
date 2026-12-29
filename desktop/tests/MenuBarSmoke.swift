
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
        AlipayCheckout.checkIsolation()
    }
}

private extension AlipayCheckout {
    @MainActor static func checkIsolation() {
        let ticket = String(repeating: "a", count: 64)
        precondition(token(ticket) && !token("local") && !token(ticket + "/"))
        let good = "<iframe src=\"https://openapi.alipay.com/gateway.do?a=1&amp;b=2\"></iframe>"
        precondition(gateway(good)?.query == "a=1&b=2")
        precondition(gateway(good + good) == nil)
        precondition(!allowed(URL(string: "https://cashier.alipay.com.example.org/")))
        precondition(!allowed(URL(string: "https://cashier.alipay.com@localhost/")))
        precondition(!allowed(URL(string: "http://cashier.alipay.com/")))
        let dialog = AlipayCheckout(ticket: ticket)
        precondition(!dialog.view.configuration.websiteDataStore.isPersistent)
        precondition(dialog.view.configuration.userContentController.userScripts.isEmpty)
        dialog.window.orderFront(nil)
        precondition(dialog.window.isVisible)
        dialog.close()
        precondition(!dialog.window.isVisible)
        print("PASS macOS private checkout, ticket and gateway policy, open and close")
    }
}
