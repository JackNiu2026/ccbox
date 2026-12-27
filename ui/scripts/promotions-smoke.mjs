import assert from "node:assert/strict";

export async function checkPromotions({ admin, page, button, shot, origin }) {
  const manage = (name) => admin.getByRole("button", { name, exact: true });
  const save = async (name) => {
    const result = admin.waitForResponse((r) => r.url().endsWith("/api/promotions") && r.request().method() === "POST");
    await manage(name).click();
    const res = await result;
    assert.equal(res.status(), 200, await res.text());
  };
  await admin.getByRole("link", { name: "商品管理", exact: true }).click();
  await admin.getByRole("link", { name: "推广管理", exact: true }).click();
  await manage("投放设置").click();
  await admin.locator("#promo-enabled").selectOption("yes");
  await admin.locator("#promo-domains").fill("shop.example.com");
  await save("保存设置");
  await admin.getByText("投放已开启", { exact: true }).waitFor();
  await manage("新增推广").click();
  for (const [field, val] of Object.entries({
    name: "sandbox-referral",
    platform: "示例云",
    title: "云端开发环境",
    description: "按需配置云端工作空间",
    url: "https://shop.example.com/ccbox?ref=demo",
  })) {
    await admin.locator("#promo-" + field).fill(val);
  }
  await admin.locator("#promo-status").selectOption("active");
  await admin.locator(".promo-preview").getByText("云端开发环境").waitFor();
  await save("保存推广");
  await admin.getByText("投放中", { exact: true }).waitFor();
  await button("服务商城").click();
  await button("全部").click();
  const card = page.locator(".cc-referral");
  const view = page.waitForResponse(
    (r) => r.url().endsWith("/account/promotions") && r.request().postDataJSON().action === "view",
  );
  await card.waitFor();
  await card.scrollIntoViewIfNeeded();
  await view;
  await shot("referral");
  const narrow = page.viewportSize();
  const checkLayout = async (wide) => {
    const [plans, summary, ad] = await Promise.all(
      [".shop-plans", ".shop-summary", ".cc-referrals"].map((sel) => page.locator(sel).boundingBox()),
    );
    assert.ok(ad.y >= plans.y + plans.height - 1);
    if (wide) assert.ok(ad.x + ad.width <= summary.x + 1);
    else assert.ok(ad.y >= summary.y + summary.height - 1);
    assert.equal(await page.locator(".management-content").evaluate((el) => el.scrollWidth > el.clientWidth), false);
  };
  await checkLayout(false);
  await page.setViewportSize({ width: 1360, height: 900 });
  await page.locator(".shop-hero").scrollIntoViewIfNeeded();
  await checkLayout(true);
  const checkTint = async () => {
    const background = (sel) => page.locator(sel).first().evaluate((node) => getComputedStyle(node).backgroundColor);
    const tint = await background(".cc-referrals");
    assert.notEqual(tint, await background(".shop-summary"));
    assert.notEqual(tint, await background(".shop-plans [aria-pressed=true]"));
    return tint;
  };
  const light = await checkTint();
  await shot("referral-wide");
  await page.emulateMedia({ colorScheme: "dark" });
  await page.locator('html[data-theme="dark"]').waitFor();
  // Compare settled colors after the product cards' theme transition.
  await page.waitForFunction(() => {
    const bg = (selector) => getComputedStyle(document.querySelector(selector)).backgroundColor;
    return bg(".shop-plans [aria-pressed=true]") === bg(".shop-summary");
  });
  await checkLayout(true);
  assert.notEqual(await checkTint(), light);
  await shot("referral-dark");
  await page.emulateMedia({ colorScheme: "light" });
  await page.locator('html[data-theme="light"]').waitFor();
  await page.setViewportSize(narrow);
  const total = await page.locator(".shop-total b").textContent();
  await button("前往平台").click();
  await page
    .getByRole("dialog")
    .getByText(/shop\.example\.com/)
    .waitFor();
  await page.getByRole("dialog").getByRole("button", { name: "取消", exact: true }).click();
  await button("前往平台").click();
  const handoff = page.waitForResponse(
    (r) => r.url().endsWith("/account/promotions") && r.request().postDataJSON().action === "open",
  );
  await button("继续前往").click();
  assert.equal((await handoff).status(), 200);
  assert.equal(await page.locator(".shop-total b").textContent(), total);
  const result = await admin.request.get(origin + "/admin/license/api/promotions");
  const { config, stats } = await result.json();
  const id = config.items[0].id;
  assert.equal(stats[id].views, 1);
  assert.equal(stats[id].clicks, 1);
  await manage("刷新").click();
  await admin.getByText("100.0%", { exact: true }).waitFor();
  if (process.env.SHOP_SCREENSHOT)
    await admin.screenshot({ path: process.env.SHOP_SCREENSHOT.replace(".png", "-admin.png") });
  await button("软件授权").click();
  assert.equal(await card.count(), 0);
  await button("全部").click();
  await button("关闭推广 云端开发环境").click();
  assert.equal(await card.count(), 0);
  await button("撤销隐藏").click();
  await card.waitFor();
  await button("关闭推广 云端开发环境").click();
  await button("刷新").click();
  await page.locator(".shop-total").waitFor();
  assert.equal(await card.count(), 0);
  await save("关闭全部推广");
  await admin.getByText("投放已关闭", { exact: true }).waitFor();
  await button("我的服务").click();
  console.log("Promotion admin, visible impression, cancelled/confirmed handoff, stats and dismissal verified");
}
