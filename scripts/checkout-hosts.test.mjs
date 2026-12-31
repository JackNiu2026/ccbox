import test from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";

const read = file => readFileSync(new URL("../" + file, import.meta.url), "utf8");
for (const [platform, file, isolation] of [
  ["macOS", "desktop/CCBox.swift", "WKWebsiteDataStore.nonPersistent()"],
  ["Linux", "desktop/linux/ccbox-desktop.c", "webkit_web_context_new_ephemeral()"],
  ["Windows", "desktop/windows/MainWindow.cs", "IsInPrivateModeEnabled = true"],
]) {
  test(platform + " exposes the dedicated checkout and uses an isolated session", () => {
    const host = read(file);
    const capability = platform === "Windows" ? /window\.ccboxAlipayInline\s*=\s*true/ : /window\.ccboxAlipayWindow\s*=\s*true/;
    assert.match(host, capability, "missing checkout capability");
    assert.ok(host.includes('"alipayCheckout"'), "missing native message handler");
    const checkout = platform === "Windows" ? read("desktop/windows/AlipayCheckout.cs") :
      platform === "Linux" ? read("desktop/linux/alipay-checkout.h") : host;
    assert.ok(checkout.includes(isolation));
    assert.ok(checkout.includes("/api/account/alipay-frame/"));
    assert.ok(checkout.includes("cage_session_"));
    if (platform === "Windows") {
      assert.match(checkout, /class AlipayCheckout : Panel/);
      assert.match(checkout, /Controls\.Add\(view\)/);
      assert.doesNotMatch(checkout, /\.ShowDialog\(|\.Show\(/);
    }
  });
}

test("renewal renders the local ticket inline even on hosts with legacy checkout support", () => {
  const ui = read("ui/src/service-center.jsx");
  assert.ok(ui.includes('runtimeURL("/account/alipay-frame/" + ticket)'));
  assert.match(ui, /window\.ccboxAlipayInline\s*\?\s*<InlineAlipay key=\{frame\} ticket=\{frame\} \/>\s*:\s*<AlipayFrame ticket=\{frame\} \/>/);
  assert.match(ui, /native\("alipayCheckout", \{ ticket, operation, \.\.\.rect \}\)/);
  assert.match(ui, /send\(visible \? "place" : "hide", rect\)/);
  assert.match(ui, /send\("close"\)/);
  assert.doesNotMatch(ui, /ccboxAlipayWindow|showModal\(/);
  const mac = read("desktop/CCBox.swift");
  assert.match(mac, /targetFrame\?\.isMainFrame == false,[^{}]*AlipayCheckout\.allowed/);
  const linux = read("desktop/linux/ccbox-desktop.c");
  assert.match(linux, /checkout_allowed\(uri\) && !webkit_navigation_action_is_user_gesture/);
  assert.match(linux, /webkit_response_policy_decision_is_main_frame_main_resource\(response\) &&\s+!valid_workbench/);
});
