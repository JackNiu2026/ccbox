import { randomBytes } from "node:crypto";
import path from "node:path";

export async function proxyState(page) {
  return page.evaluate(async () => {
    const context = await (await fetch("/api/client/context")).json();
    const response = await fetch("/api/proxy", { headers: { "X-Cage-Connection": context.connection_id } });
    if (!response.ok) throw Error("Proxy status HTTP " + response.status);
    return response.json();
  });
}

// Real, isolated controller only. The profile and VM folder are both disposable.
export async function openTestWorkspace(page, profile) {
  page.setDefaultTimeout(10000);
  async function waitFor(locator) {
    await locator.waitFor().catch(async error => {
      console.log((await page.locator("body").innerText()).slice(0, 400));
      throw error;
    });
  }
  const first = page.getByLabel("用户名", { exact: true });
  const setup = page.getByRole("button", { name: "保存并继续", exact:true });
  const settings = page.getByRole("button", { name: /^设置/ });
  await first.or(setup).or(settings).first().waitFor();
  if (await first.isVisible()) {
    const password = randomBytes(24).toString("base64url");
    await first.fill("ccbox_test");
    await page.getByLabel("设置密码", { exact:true }).fill(password);
    await page.getByLabel("确认密码", { exact:true }).fill(password);
    await page.getByRole("button", { name: "创建本地账户", exact: true }).click();
  }
  await waitFor(setup.or(settings).first());
  if (await setup.isVisible()) {
    await page.getByLabel("存储目录", { exact: true }).fill(path.join(path.dirname(profile), path.basename(profile) + "-disk"));
    await setup.click();
  }
  await waitFor(settings);
}
