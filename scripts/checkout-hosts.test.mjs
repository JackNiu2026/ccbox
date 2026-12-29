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
    assert.ok(/window\.ccboxAlipayWindow\s*=\s*true/.test(host), "missing checkout capability");
    assert.ok(host.includes('"alipayCheckout"'), "missing native message handler");
    const checkout = platform === "Windows" ? read("desktop/windows/AlipayCheckout.cs") :
      platform === "Linux" ? read("desktop/linux/alipay-checkout.h") : host;
    assert.ok(checkout.includes(isolation));
    assert.ok(checkout.includes("/api/account/alipay-frame/"));
    assert.ok(checkout.includes("cage_session_"));
  });
}
