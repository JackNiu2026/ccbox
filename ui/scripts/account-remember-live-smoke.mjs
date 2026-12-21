// Production UI + real local controller. Uses only a freshly created profile;
// never opens or starts a VM, and stores OS trust under its temporary HOME.
import assert from "node:assert/strict";
import { randomBytes } from "node:crypto";
import fs from "node:fs/promises";
import os from "node:os";
import path from "node:path";
import { execFile } from "node:child_process";
import { promisify } from "node:util";
import { createRequire } from "node:module";

const cage = process.argv[2];
assert.ok(path.isAbsolute(cage || ""), "Supply an absolute CCBox helper path");
const run = promisify(execFile);
const root = await fs.mkdtemp(path.join(os.tmpdir(), "cage-remember-live-"));
const home=path.join(root,"home");
await fs.mkdir(home);
const env={...process.env,HOME:home,USERPROFILE:home,LOCALAPPDATA:path.join(home,"AppData","Local"),APPDATA:path.join(home,"AppData","Roaming"),XDG_CONFIG_HOME:path.join(home,".config"),CCBOX_CONFIG:path.join(root,"profile","config.json")};
const require = createRequire(import.meta.url);
const { chromium, webkit } = require(process.env.CAGE_PLAYWRIGHT_MODULE || "playwright");
const engine = process.env.CAGE_TEST_BROWSER === "webkit" ? webkit : chromium;
const browser = await engine.launch({ headless: true, executablePath: process.env.CAGE_TEST_BROWSER_PATH });
let context, page;
const errors = [];
const command = async (...args) => JSON.parse((await run(cage, args, { env, timeout: 60000 })).stdout);
const account = () => page.evaluate(async () => {
  const context = await (await fetch("/api/client/context")).json();
  return (await fetch("/api/account", { headers: { "X-Cage-Connection": context.connection_id } })).json();
});
const settings = () => page.getByRole("button", { name: "设置", exact: true });
const remember = () => page.getByRole("checkbox", { name: /^记住我/ });
const password = randomBytes(24).toString("base64url");
const restart = async () => {
  await context?.close();
  await command("prepare-update", "--json");
  const entry = await command("desktop", "--json");
  context = await browser.newContext();
  page = await context.newPage();
  page.on("pageerror", e => errors.push(e.message));
  await page.goto(entry.url);
};
const unlock = async (enabled) => {
  await remember().setChecked(enabled);
  await page.getByLabel("账户密码", { exact: true }).fill(password);
  const response = page.waitForResponse(r => r.url().endsWith("/api/client/trusted-login"));
  await page.getByRole("button", { name: "解锁 CCBox", exact: true }).click();
  assert.equal((await response).status(), 200);
  await settings().waitFor();
};
try {
  await restart();
  await settings().waitFor();
  assert.equal((await account()).trusted_local,true);
  assert.equal(await page.getByRole("heading",{name:"注册 CCBox 账户"}).count(),0);
  await restart();
  await settings().waitFor();
  assert.equal((await account()).unlocked,true);
  await settings().click();
  await page.getByRole("navigation", {name:"设置分组"}).getByRole("button",{name:"账户",exact:true}).click();
  await page.getByLabel("新密码",{exact:true}).fill(password);
  await page.getByLabel("确认新密码",{exact:true}).fill(password);
  const protectedLogin = page.waitForResponse(r => r.url().endsWith("/api/client/trusted-login"));
  await page.getByRole("button",{name:"设置本地密码",exact:true}).click();
  assert.equal((await protectedLogin).status(),200);
  await page.getByLabel("当前密码",{exact:true}).waitFor();
  assert.equal(Boolean((await account()).trusted_login), false);

  await restart();
  await remember().waitFor();
  assert.equal(await remember().isChecked(), false);
  await unlock(true);
  assert.equal((await account()).trusted_login, true);
  const record = JSON.parse(await fs.readFile(path.join(root, "profile", "account.json"), "utf8"));
  assert.equal(record.devices?.automatic, undefined);
  assert.equal(record.trusted_unlock.sealed_key.length > 0, true);

  await restart();
  await settings().waitFor();
  assert.equal((await account()).unlocked, true);
  // Opt out through the desktop trust settings. The simple sidebar has no manual lock.
  await settings().click();
  const accountSection = () => page.getByRole("navigation", { name: "设置分组" }).getByRole("button", { name: "账户", exact: true });
  await accountSection().click();
  await page.getByRole("button", { name: "关闭记住我" }).click();
  await page.getByLabel("验证账户密码", { exact: true }).waitFor();
  assert.equal(Boolean((await account()).trusted_login), false);
  await restart();
  await remember().waitFor();
  assert.equal(await remember().isChecked(), false);
  assert.equal((await account()).unlocked, false);
  await unlock(true);
  await settings().click();
  await accountSection().click();
  await page.getByRole("button", { name: "退出账户", exact: true }).click();
  await page.getByRole("dialog").getByRole("button", { name: "停止环境并退出账户", exact: true }).click();
  await page.getByRole("region", { name: "解锁 CCBox", exact: true }).waitFor();
  assert.equal(Boolean((await account()).trusted_login), false);
  const final = JSON.parse(await fs.readFile(path.join(root, "profile", "account.json"), "utf8"));
  assert.equal(final.sealed_key, record.sealed_key, "workspace password-wrapped key changed");
  assert.deepEqual(errors, []);
  console.log("PASS: real production UI/controller, isolated OS trust, passwordless first run, trusted resume, password protection, password opt-in, controller restart, remembered login, settings opt-out, restart, logout revocation and unchanged workspace key");
} finally {
  await browser.close();
  await command("prepare-update", "--json");
  await fs.rm(root, { recursive: true, force: true });
}
