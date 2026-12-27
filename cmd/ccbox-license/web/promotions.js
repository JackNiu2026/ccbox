// Uses the admin shell's text-only DOM helpers and authenticated API.
const endpoint = "promotions";
const zones = 8 * 3600000;
function stamp(value) {
  return value ? new Date(value * 1000 + zones).toISOString().slice(0, 16) : "";
}
function readTime(field) {
  if (field.validity.badInput) throw new Error("请填写正确的投放时间");
  return field.value ? Date.parse(field.value + ":00+08:00") / 1000 : 0;
}
async function logoPNG(file) {
  if (!file || file.size > 1024 * 1024 || !["image/png", "image/webp"].includes(file.type))
    throw new Error("请选择 1 MB 以内的 PNG 或 WebP 图片");
  const bitmap = await createImageBitmap(file, { resizeWidth: 96, resizeHeight: 96, resizeQuality: "high" });
  try {
    const canvas = document.createElement("canvas");
    canvas.width = canvas.height = 96;
    canvas.getContext("2d").drawImage(bitmap, 0, 0);
    return canvas.toDataURL("image/png");
  } finally {
    bitmap.close();
  }
}
export async function renderPromotions(
  view,
  alive,
  { h, api, toast, route, pageHead, table, badge, openDialog, confirmAction },
) {
  const { config, stats, now } = await api(endpoint);
  if (!alive()) return;
  const items = config.items || [],
    domains = config.domains || [];
  const button = (text, onclick, style = "") => h("button", { class: "btn " + style, type: "button", onclick }, text);
  const cell = (...body) => h("td", {}, body);
  const field = (title, el, hint) =>
    h("div", { class: "field" }, h("label", { for: el.id }, title), el, hint && h("small", { class: "hint" }, hint));
  const input = (id, value, maxlength, attrs = {}) =>
    h("input", { type: "text", id: "promo-" + id, value, maxlength, ...attrs });
  const select = (id, value, options) =>
    h(
      "select",
      { id: "promo-" + id },
      options.map(([k, v]) => h("option", { value: k, selected: k === value }, v)),
    );
  const actions = (...children) => h("div", { class: "promo-actions" }, children);
  let saving = false;
  async function save(change, dialog) {
    if (saving || !alive()) return;
    saving = true;
    try {
      await api(endpoint, { ...change, version: config.version });
      dialog?.close();
      toast("推广配置已保存");
      if (alive()) route();
    } catch (e) {
      if (e.status !== 401) toast(e.message, "error");
    } finally {
      saving = false;
    }
  }
  function settings() {
    const enabled = select("enabled", config.enabled ? "yes" : "no", [
      ["no", "关闭全部推广"],
      ["yes", "开启推广"],
    ]);
    const list = h(
      "textarea",
      { id: "promo-domains", rows: 6, placeholder: "shop.example.com", spellcheck: "false" },
      domains.join("\n"),
    );
    const dialog = openDialog({
      title: "投放设置",
      description: "移除域名时，该域名下已启用的推广将一并停用。",
      body: h(
        "div",
        { class: "promo-fields" },
        field("投放总开关", enabled),
        field("允许跳转的域名", list, "每行一个完整域名。请核实平台及最终落地页，避免短链和可任意转跳的地址。"),
      ),
      footer: actions(
        button("取消", () => dialog.close()),
        button(
          "保存设置",
          async () => {
            const hosts = [...new Set(list.value.trim().toLowerCase().split(/\s+/).filter(Boolean))];
            const affected = items.filter((c) => c.status === "active" && !hosts.includes(c.domain));
            if (
              affected.length &&
              !(await confirmAction({
                title: "移除投放域名？",
                text: "将同步停用 " + affected.length + " 条推广。",
                confirm: "确认移除",
              }))
            )
              return;
            save({ action: "settings", enabled: enabled.value === "yes", domains: hosts }, dialog);
          },
          "primary",
        ),
      ),
      canClose: () => !saving,
    });
  }
  function editor(item = {}) {
    let logo = item.logo || "",
      processing = false;
    const name = input("name", item.name || "", 48),
      platform = input("platform", item.platform || "", 24);
    const title = input("title", item.title || "", 32),
      desc = input("description", item.description || "", 72);
    const url = input("url", item.url || "", 2048, {
      type: "url",
      placeholder: "https://shop.example.com/product",
      autocomplete: "off",
    });
    const label = input("button", item.button || "前往平台", 12);
    const priority = input("priority", item.priority ?? 0, null, { type: "number", min: 0, max: 999, required: true });
    const status = select("status", item.status || "draft", [
      ["draft", "草稿"],
      ["active", "启用"],
      ["paused", "停用"],
    ]);
    const start = input("start", stamp(item.start), null, { type: "datetime-local" }),
      end = input("end", stamp(item.end), null, { type: "datetime-local" });
    const file = h("input", { id: "promo-logo", type: "file", accept: "image/png,image/webp" });
    const preview = h("section", { class: "promo-preview", "aria-label": "客户端预览" });
    function draw() {
      preview.replaceChildren(
        h("div", { class: "promo-preview-label" }, "合作推荐 · 广告"),
        h(
          "div",
          { class: "promo-sample" },
          logo
            ? h("img", { src: logo, width: 42, height: 42, alt: "" })
            : h("span", { class: "promo-placeholder" }, "↗"),
          h(
            "div",
            {},
            h("strong", {}, title.value || "推广标题"),
            h("div", {}, desc.value),
            h("small", {}, (platform.value || "平台名称") + " · 第三方购买与售后"),
          ),
          h("span", { class: "promo-sample-link" }, (label.value || "前往平台") + " ↗"),
        ),
      );
    }
    [title, desc, platform, label].forEach((v) => v.addEventListener("input", draw));
    draw();
    file.onchange = async () => {
      if (!file.files.length) return;
      processing = true;
      file.disabled = true;
      try {
        logo = await logoPNG(file.files[0]);
        draw();
      } catch {
        file.value = "";
        toast("请上传 1 MB 内可读取的 PNG 或 WebP 图片", "error");
      } finally {
        processing = false;
        file.disabled = false;
      }
    };
    const body = h(
      "div",
      { class: "promo-fields" },
      preview,
      h("div", { class: "promo-pair" }, field("内部名称", name), field("第三方平台", platform)),
      h("div", { class: "promo-pair" }, field("推广标题", title), field("按钮文案", label)),
      field("简短描述（选填）", desc),
      field("购买链接", url, "仅支持 HTTPS。启用前请在投放设置中批准完整域名。"),
      field("品牌图标（选填）", file, "正方形 PNG 或 WebP，最大 1 MB。"),
      button(
        "移除图标",
        () => {
          if (!processing) {
            logo = "";
            file.value = "";
            draw();
          }
        },
        "small",
      ),
      h(
        "div",
        { class: "promo-pair" },
        field("状态", status),
        field("优先级（0–999）", priority, "数字越大越靠前，同级保持原排序。"),
      ),
      h(
        "div",
        { class: "promo-pair" },
        field("开始时间（北京时间）", start, "留空立即生效"),
        field("结束时间（北京时间）", end, "留空长期有效"),
      ),
    );
    const dialog = openDialog({
      title: item.id ? "编辑推广" : "新增推广",
      wide: true,
      body,
      canClose: () => !saving,
      footer: actions(
        button("取消", () => dialog.close()),
        button(
          "保存推广",
          () => {
            if (processing) return toast("正在处理图标，请稍候", "error");
            let domain;
            try {
              domain = new URL(url.value.trim()).hostname;
            } catch {
              return toast("请填写完整的 HTTPS 购买链接", "error");
            }
            if (
              !name.value.trim() ||
              !title.value.trim() ||
              !platform.value.trim() ||
              !label.value.trim() ||
              !priority.checkValidity()
            )
              return toast("请填写名称、标题、平台、按钮文案和优先级", "error");
            if (status.value === "active" && !domains.includes(domain))
              return toast("请先保存草稿，并在投放设置中批准 " + domain, "error");
            try {
              save(
                {
                  action: "save",
                  item: {
                    id: item.id,
                    name: name.value.trim(),
                    platform: platform.value.trim(),
                    title: title.value.trim(),
                    description: desc.value.trim(),
                    url: url.value.trim(),
                    domain,
                    button: label.value.trim(),
                    logo,
                    priority: Number(priority.value),
                    status: status.value,
                    start: readTime(start),
                    end: readTime(end),
                  },
                },
                dialog,
              );
            } catch (e) {
              toast(e.message, "error");
            }
          },
          "primary",
        ),
      ),
    });
  }
  function toggle(c) {
    const active = c.status === "active";
    if (!active && !domains.includes(c.domain)) return toast("请先在投放设置中批准 " + c.domain, "error");
    save({ action: "save", item: { ...c, status: active ? "paused" : "active" } });
  }
  let count = 0;
  function state(c) {
    if (c.status === "draft") return ["草稿", ""];
    if (c.status === "paused") return ["已停用", ""];
    if (c.end && c.end <= now) return ["已结束", ""];
    if (!config.enabled) return ["总开关关闭", ""];
    if (c.start > now) return ["待投放", "warn"];
    return ++count <= 2 ? ["投放中", "ok"] : ["候补", ""];
  }
  const rows = items.map((c) => {
    const st = stats[c.id] || { views: 0, clicks: 0, today_views: 0, today_clicks: 0 };
    return h(
      "tr",
      {},
      cell(h("strong", {}, c.name), h("div", { class: "secondary-text" }, c.domain)),
      cell(badge(state(c)), h("div", { class: "secondary-text" }, "优先级 " + c.priority)),
      cell(st.today_views + " / " + st.today_clicks),
      cell(st.views + " / " + st.clicks),
      cell(st.views ? ((st.clicks * 100) / st.views).toFixed(1) + "%" : "—"),
      cell(
        actions(
          button("编辑", () => editor(c), "small"),
          button(c.status === "active" ? "停用" : "启用", () => toggle(c), "small"),
          c.status !== "active" &&
            button(
              "删除",
              async () => {
                if (
                  await confirmAction({
                    title: "删除推广？",
                    text: "将删除「" + c.name + "」及其列表入口，历史汇总保留在数据库中。",
                    confirm: "删除",
                  })
                )
                  save({ action: "delete", item: { id: c.id } });
              },
              "small danger",
            ),
        ),
      ),
    );
  });
  view.replaceChildren(
    pageHead(
      "推广管理",
      "服务商城 · 合作推荐。仅在全部商品页展示，按优先级最多展示两条。",
      button("投放设置", settings),
      button("新增推广", () => editor(), "primary"),
      button("刷新", () => route()),
    ),
    h(
      "section",
      { class: "card promo-report" },
      badge(config.enabled ? ["投放已开启", "ok"] : ["投放已关闭", ""]),
      h("span", {}, domains.length + " 个允许域名 · " + items.length + " 条推广"),
      config.enabled &&
        button("关闭全部推广", () => save({ action: "settings", enabled: false, domains }), "small danger"),
    ),
    rows.length
      ? table(["名称 / 域名", "状态", "今日曝光 / 点击", "累计曝光 / 点击", "累计点击率", "操作"], rows)
      : h("section", { class: "card" }, "暂无推广。请先在投放设置中添加允许跳转的域名，再新增推广。"),
    h(
      "p",
      { class: "biz-note" },
      "按北京时间统计。卡片可见至少一半并持续 1 秒计曝光，确认前往且通过链接核验计点击。同次展示去重，点击会补计曝光。数据不代表成交。",
    ),
  );
}
