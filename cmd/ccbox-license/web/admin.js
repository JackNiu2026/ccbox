// CCBox license administration. Dependency-free and served under a strict
// CSP: every value from the server is inserted as text, never as HTML.

import {businessUI} from "./business.js";
const isOwner = () => session?.role === 'owner';
const API = "api/";
const app = document.getElementById("app");
const toasts = document.getElementById("toasts");
let session = null;
let config = { duration_days: 30, max_batch: 500, max_note: 80 };

// ---------------------------------------------------------------- DOM helpers

function h(tag, attrs, ...children) {
  const element = document.createElement(tag);
  for (const [key, value] of Object.entries(attrs || {})) {
    if (value === undefined || value === null || value === false) continue;
    if (key === "class") element.className = value;
    else if (key === "dataset") Object.assign(element.dataset, value);
    else if (key.startsWith("on")) element.addEventListener(key.slice(2), value);
    else if (key === "style") element.style.cssText = value;
    else if (value === true) element.setAttribute(key, "");
    else element.setAttribute(key, String(value));
  }
  append(element, children);
  return element;
}

function append(parent, children) {
  for (const child of children.flat(Infinity)) {
    if (child === undefined || child === null || child === false) continue;
    parent.append(child instanceof Node ? child : document.createTextNode(String(child)));
  }
  return parent;
}

const SVG = "http://www.w3.org/2000/svg";
const ICONS = {
  settings: ["M3 6h6m4 0h8M3 12h11m4 0h3M3 18h2m4 0h12","M9 4h4v4H9zM14 10h4v4h-4zM5 16h4v4H5z"],
  overview: ["M3 13h8V3H3z", "M13 21h8V11h-8z", "M3 21h8v-6H3z", "M13 3v6h8V3z"],
  codes: ["M15 7a2 2 0 0 1 2 2", "M21 9a6 6 0 0 1-7.7 5.7L11 17H9v2H7v2H3v-3.6l5.3-5.3A6 6 0 1 1 21 9z"],
  batches: ["M21 8 12 3 3 8l9 5 9-5z", "m3 13 9 5 9-5", "m3 17.5 9 5 9-5"],
  devices: ["M4 5h16v11H4z", "M8 20h8", "M12 16v4"],
  users: ["M16 21v-2a4 4 0 0 0-4-4H6a4 4 0 0 0-4 4v2", "M9 11a4 4 0 1 0 0-8 4 4 0 0 0 0 8z", "M22 21v-2a4 4 0 0 0-3-3.9", "M16 3.1a4 4 0 0 1 0 7.8"],
  audit: ["M9 5H7a2 2 0 0 0-2 2v12a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2V7a2 2 0 0 0-2-2h-2", "M9 3h6v4H9z", "M9 12h6", "M9 16h4"],
  plus: ["M12 5v14", "M5 12h14"],
  search: ["M11 18a7 7 0 1 0 0-14 7 7 0 0 0 0 14z", "m21 21-4.3-4.3"],
  copy: ["M9 9h11v11H9z", "M5 15H4V4h11v1"],
  download: ["M12 3v12", "m7 10 5 5 5-5", "M5 21h14"],
  refresh: ["M21 12a9 9 0 1 1-2.6-6.4", "M21 3v6h-6"],
  transfer: ["M7 7h13", "m16 3 4 4-4 4", "M17 17H4", "m8 21-4-4 4-4"],
  renew: ["M12 8v4l3 2", "M21 12a9 9 0 1 1-9-9", "M21 3v5h-5"],
  ban: ["M12 21a9 9 0 1 0 0-18 9 9 0 0 0 0 18z", "m5.7 5.7 12.6 12.6"],
  warn: ["M12 9v4", "M12 17h.01", "M10.3 3.9 1.8 18a2 2 0 0 0 1.7 3h17a2 2 0 0 0 1.7-3L13.7 3.9a2 2 0 0 0-3.4 0z"],
  info: ["M12 21a9 9 0 1 0 0-18 9 9 0 0 0 0 18z", "M12 16v-4", "M12 8h.01"],
  inbox: ["M22 12h-6l-2 3h-4l-2-3H2", "M5.5 5.1 2 12v6a2 2 0 0 0 2 2h16a2 2 0 0 0 2-2v-6l-3.5-6.9A2 2 0 0 0 16.7 4H7.3a2 2 0 0 0-1.8 1.1z"],
  close: ["M18 6 6 18", "m6 6 12 12"],
  lock: ["M5 11h14v10H5z", "M8 11V7a4 4 0 0 1 8 0v4"],
  eye: ["M2 12s3.5-7 10-7 10 7 10 7-3.5 7-10 7S2 12 2 12z", "M12 15a3 3 0 1 0 0-6 3 3 0 0 0 0 6z"],
};

function icon(name) {
  const svg = document.createElementNS(SVG, "svg");
  svg.setAttribute("viewBox", "0 0 24 24");
  svg.setAttribute("fill", "none");
  svg.setAttribute("stroke", "currentColor");
  svg.setAttribute("stroke-width", "2");
  svg.setAttribute("stroke-linecap", "round");
  svg.setAttribute("stroke-linejoin", "round");
  svg.setAttribute("aria-hidden", "true");
  for (const d of ICONS[name] || []) {
    const path = document.createElementNS(SVG, "path");
    path.setAttribute("d", d);
    svg.append(path);
  }
  return svg;
}

function toast(message, kind = "ok") {
  const element = h("div", { class: `toast ${kind}` }, message);
  toasts.append(element);
  setTimeout(() => element.remove(), kind === "error" ? 6000 : 3200);
}

// ------------------------------------------------------------------ formatting

const dateTime = new Intl.DateTimeFormat("zh-CN", { dateStyle: "medium", timeStyle: "short" });
const dateOnly = new Intl.DateTimeFormat("zh-CN", { dateStyle: "medium" });
const fmtTime = seconds => (seconds ? dateTime.format(new Date(seconds * 1000)) : "—");
const shortFormats = {
  current: new Intl.DateTimeFormat("zh-CN", { month: "2-digit", day: "2-digit", hour: "2-digit", minute: "2-digit", hour12: false }),
  other: new Intl.DateTimeFormat("zh-CN", { year: "numeric", month: "2-digit", day: "2-digit" }),
};
const fmtShort = seconds => {
  if (!seconds) return "—";
  const date = new Date(seconds * 1000);
  return shortFormats[date.getFullYear() === new Date().getFullYear() ? "current" : "other"].format(date);
};
const fmtDate = seconds => (seconds ? dateOnly.format(new Date(seconds * 1000)) : "—");
const fmtNumber = value => (typeof value === "string" ? value : new Intl.NumberFormat("zh-CN").format(value || 0));
const shortDevice = device => (device ? `${device.slice(0, 8)}…${device.slice(-4)}` : "—");
const nowSeconds = () => Math.floor(Date.now() / 1000);

function remaining(expires) {
  const left = expires - nowSeconds();
  if (left <= 0) return `已过期 ${Math.max(1, Math.floor(-left / 86400))} 天`;
  if (left < 86400) return `剩余 ${Math.max(1, Math.floor(left / 3600))} 小时`;
  return `剩余 ${Math.floor(left / 86400)} 天`;
}

const CODE_STATUS = {
  unused: ["未使用", "info"],
  redeemed: ["已兑换", "ok"],
  pending: ["待兑换", "warn"],
  revoked: ["已停用", "bad"],
};
function codeLabel(code) {
  if (code.kind === "code" || code.kind === "renewal") return `${code.duration_days ?? config.duration_days} 天${CODE_KIND[code.kind]}`;
  return CODE_KIND[code.kind] || code.kind;
}
const CODE_KIND = { code: "激活码", transfer: "换机码", renewal: "续期码" };
const DEVICE_STATUS = {
  active: ["有效", "ok"],
  expired: ["已到期", "bad"],
  transferred: ["已转出", ""],
};
const AUDIT_ACTION = {
  "business.sales": "登记外部订单",
  "business.refund": "登记外部退款",
  "business.reminders": "标记已跟进",
  "business.versions": "登记客户版本",
  "business.channels": "调整渠道或库存预警",
  login: "登录",
  "login.failed": "登录失败",
  logout: "退出登录",
  "updates.publish": "推送新版",
  "updates.pause": "暂停更新推送",
  "trial.settings": "调整试用时长",
  "products.update": "修改商品",
  "products.category": "管理分类",
  "products.refund": "模拟退款",
  "products.settings": "商城设置",
  "codes.issue": "生成激活码",
  "codes.revoke": "停用激活码",
  "batches.revoke": "停用批次",
  "devices.transfer": "换机",
  "devices.renew": "设备续期",
  "users.disable": "停用用户",
  "users.enable": "恢复用户",
  "users.adjust": "调整用户期限",
  "users.device-remove": "解绑用户设备",
  "users.reset": "发放重置码",
};
const USER_STATUS = {
  active: ["有效", "ok"],
  expired: ["已到期", "bad"],
  none: ["未授权", "info"],
  disabled: ["已停用", "bad"],
};
const EVENT_SOURCE = { code: "兑换激活码", legacy: "旧版设备授权转入", admin: "后台调整", shop: "商城订单" };

const badge = ([label, kind]) => h("span", { class: `badge ${kind}` }, label);

// ------------------------------------------------------------------------- API

class HttpError extends Error {
  constructor(status, message) {
    super(message);
    this.status = status;
  }
}

async function api(path, body) {
  const options = { credentials: "same-origin", headers: { Accept: "application/json" } };
  if (body !== undefined) {
    options.method = "POST";
    options.headers["Content-Type"] = "application/json";
    options.body = JSON.stringify(body);
  }
  let response;
  try {
    response = await fetch(API + path, options);
  } catch {
    throw new HttpError(0, "无法连接授权服务，请检查网络");
  }
  let data = null;
  try {
    data = await response.json();
  } catch {
    /* non-JSON error page */
  }
  if (!response.ok) {
    const error = new HttpError(response.status, data?.error || `请求失败（${response.status}）`);
    if (response.status === 401 && path !== "login") {
      session = null;
      renderLogin("登录已过期，请重新登录。");
    }
    throw error;
  }
  return data;
}

function query(params) {
  const search = new URLSearchParams();
  for (const [key, value] of Object.entries(params)) if (value !== "" && value !== undefined && value !== null) search.set(key, value);
  const text = search.toString();
  return text ? `?${text}` : "";
}

async function copyText(text, label = "已复制") {
  try {
    await navigator.clipboard.writeText(text);
    toast(label);
  } catch {
    toast("浏览器不允许自动复制，请手动选择复制", "error");
  }
}

function download(name, text, type = "text/plain") {
  const url = URL.createObjectURL(new Blob(["﻿" + text], { type: `${type};charset=utf-8` }));
  const link = h("a", { href: url, download: name });
  document.body.append(link);
  link.click();
  link.remove();
  setTimeout(() => URL.revokeObjectURL(url), 1000);
}

const csvCell = value => {
  const text = String(value ?? "");
  const safe = /^[=+\-@\t\r]/.test(text) ? `'${text}` : text;
  return /[",\n]/.test(safe) ? `"${safe.replaceAll('"', '""')}"` : safe;
};
const toCSV = rows => rows.map(row => row.map(csvCell).join(",")).join("\n") + "\n";
const stamp = () => new Date().toISOString().slice(0, 16).replace(/[-:T]/g, "");

// ---------------------------------------------------------------------- Login

const LOGIN_RULES = [
  ["SESSION", "连续闲置 45 分钟后需重新登录"],
  ["LIMIT", "同一来源 15 分钟内失败 8 次暂停登录"],
  ["ORIGIN", "所有写操作校验浏览器来源"],
  ["AUDIT", "登录与每次写操作写入操作日志"],
];

function renderLogin(message = "", forgetPage = false) {
  ++renderToken;
  shellMain = null;
  showLoginPath(forgetPage);
  document.title = "登录 · CCBox 管理中心";
  closeDialogs();
  const error = h("p", { class: "form-error", id: "password-error", role: "alert" }, message);
  const account = h("input", { id: "username", type: "text", autocomplete: "username", autocapitalize: "none", spellcheck: "false", required: true, maxlength: 64, "aria-describedby": "password-error" });
  const input = h("input", { id: "password", type: "password", autocomplete: "current-password", required: true, minlength: 1, "aria-describedby": "password-error" });
  const reveal = h("button", { class: "reveal", type: "button", "aria-label": "显示密码", "aria-pressed": "false", onclick: () => {
    const shown = input.type === "password";
    input.type = shown ? "text" : "password";
    reveal.setAttribute("aria-label", shown ? "隐藏密码" : "显示密码");
    reveal.setAttribute("aria-pressed", String(shown));
    input.focus();
  } }, icon("eye"));
  const field = h("div", { class: "password-field" }, input, reveal);
  const button = h("button", { class: "btn primary", type: "submit" }, "登录");
  const accountField = h("div", { class: "password-field" }, account);
  const fail = (text, target = input) => {
    error.textContent = text;
    const box = target === account ? accountField : field;
    box.classList.add("invalid");
    target.setAttribute("aria-invalid", "true");
    target.select();
  };
  const clear = () => {
    error.textContent = "";
    for (const box of [accountField, field]) box.classList.remove("invalid");
    for (const target of [account, input]) target.removeAttribute("aria-invalid");
  };
  account.addEventListener("input", clear);
  input.addEventListener("input", clear);
  const form = h("form", { class: "login-form", "aria-labelledby": "login-title", novalidate: true, onsubmit: async event => {
    event.preventDefault();
    if (!account.value.trim()) return fail("请输入管理员账号", account);
    if (!input.value) return fail("请输入管理员密码");
    button.disabled = true;
    button.textContent = "正在验证…";
    error.textContent = "";
    try {
      await api("login", { username: account.value.trim(), password: input.value });
      input.value = "";
      await boot();
    } catch (failure) {
      fail(failure.message);
    } finally {
      button.disabled = false;
      button.textContent = "登录";
    }
  } },
    h("div", {}, h("h2", { id: "login-title" }, "登录管理中心"), h("p", { class: "login-sub" }, "请使用管理员账号登录。")),
    h("div", { class: "login-fields" },
      h("div", { class: "field" }, h("label", { for: "username" }, "账号"), accountField),
      h("div", { class: "field" }, h("label", { for: "password" }, "密码"), field, error)),
    button,
    h("p", { class: "login-foot" }, "仅限获授权的工作人员访问。"),
  );
  const brand = h("section", { class: "login-brand", "aria-label": "CCBox 管理中心" },
    h("div", { class: "login-mark" }, h("img", { src: "assets/icon.svg", alt: "" }), h("strong", {}, "CCBox"), h("span", { class: "login-tag" }, "ADMIN")),
    h("div", { class: "login-pitch" },
      h("h1", {}, "管理", h("em", {}, "中心")),
      h("p", {}, "管理用户与授权，跟进销售订单，查看经营数据。"),
      h("ul", { class: "login-rules" }, LOGIN_RULES.map(([tag, text]) => h("li", {}, h("span", {}, tag), text)))),
    h("p", { class: "login-path" }, "CCBox Admin"));
  app.replaceChildren(h("main", { class: "login" }, brand, h("div", { class: "login-side" }, form)));
  account.focus();
}

// ---------------------------------------------------------------------- Shell

const business=businessUI({h,api,query,navigate,route,toast,table,pager,stat,pageHead,openDialog,userDialog,fmtTime,role:()=>session?.role});
const roleNames={owner:"管理员",support:"客服",operations:"运营",publisher:"发布",viewer:"只读"};
const rolePages={
  support:["overview","users","codes","batches","devices","search","reminders","sales"],
  operations:["overview","users","codes","batches","devices","search","reminders","sales","business","products"],
  publisher:["updates"],viewer:["business"]
};
const availableRoutes=()=>ROUTES.filter(item=>isOwner()||rolePages[session?.role]?.includes(item.id));
const ROUTES = [
  { id: "overview", path: "dashboard", label: "经营概览", icon: "overview", render: renderOverview },
  { id: "business", path: "analytics", label: "经营分析", icon: "overview", render: business.dashboard },
  { id: "sales", path: "orders", label: "销售订单", icon: "audit", render: business.orders },
  { id: "reminders", label: "到期跟进", icon: "renew", render: business.reminders },
  { id: "search", label: "全局查询", icon: "search", render: business.search },
  { id: "users", label: "用户管理", icon: "users", render: renderUsers },
  { id: "products", label: "商品管理", icon: "batches", render: renderProducts },
  { id: "codes", label: "激活码管理", icon: "codes", render: renderCodes },
  { id: "batches", label: "批次", icon: "batches", render: renderBatches },
  { id: "devices", path: "licenses", label: "授权管理", icon: "devices", render: renderDevices },
  { id: "updates", label: "版本推送", icon: "download", render: renderUpdates },
  { id: "audit", label: "操作日志", icon: "audit", render: renderAudit },
  { id: "settings", label: "系统设置", icon: "settings", render: renderSettings },
];

// Dedicated hosts serve one-level paths. Self-hosted installs can still
// mount the same bundle below /admin/license/ and keep fragment navigation.
const legacy = location.pathname.startsWith("/admin/license/");
function pagePath(page) {
  return legacy ? "#/" + page.id : "/" + (page.path || page.id);
}

function destination(pages) {
  // Old bookmarks arrive as /#/overview or /#/codes?batch=... after the redirect.
  const fragment = location.hash.match(/^#\/([a-z]+)(\?[^#]*)?$/);
  const target = fragment ? pages.find(p => p.id === fragment[1])
    : pages.find(p => pagePath(p) === location.pathname);
  if (!target) return null;
  return { id: target.id, search: fragment ? fragment[2] || "" : location.search };
}

function showLoginPath(clear) {
  if (legacy) return;
  const next = clear ? null : destination(ROUTES) || history.state?.next;
  history.replaceState({next}, "", "/login");
}

function currentRoute() {
  const pages = availableRoutes();
  const requested = location.pathname === "/login" && !location.hash
    ? history.state?.next : destination(pages);
  const matched = pages.find(p => p.id === requested?.id);
  const page = matched || pages[0];
  const params = new URLSearchParams(matched ? requested.search : "");
  const target = pagePath(page) + (params.size ? "?" + params : "");
  if (!legacy && target !== location.pathname + location.search + location.hash) {
    history.replaceState(null, "", target);
  }
  return {route: page, params};
}

function navigate(id, params = {}) {
  const page = availableRoutes().find(item => item.id === id);
  if (!page) return;
  const target = pagePath(page) + query(params);
  if (legacy) {
    location.hash = target;
    return;
  }
  if (target !== location.pathname + location.search) history.pushState(null, "", target);
  route();
}

// Keep native new-tab, copy-link, and modified-click behaviour.
document.addEventListener("click", event => {
  if (legacy || !session || event.defaultPrevented || event.button !== 0 ||
      event.ctrlKey || event.metaKey || event.shiftKey || event.altKey) return;
  const link = event.target.closest("a[href]");
  if (!link || link.target || link.hasAttribute("download") || link.origin !== location.origin) return;
  const page = availableRoutes().find(p => pagePath(p) === link.pathname);
  if (!page) return;
  event.preventDefault();
  navigate(page.id, Object.fromEntries(new URLSearchParams(link.search)));
});

function linkTo(id) {
  return pagePath(ROUTES.find(p => p.id === id));
}

let shellMain = null;
let renderToken = 0;

function renderShell() {
  const nav = h("nav", { class: "nav", "aria-label": "管理导航" },
    availableRoutes().map(route => h("a", { "aria-label":route.label, title:route.label, href: pagePath(route), dataset: { route: route.id } }, icon(route.icon), h("span", {}, route.label))));
  const idleLabel = session?.idle ? `闲置 ${session.idle / 60} 分钟后退出` : "";
  const sidebar = h("aside", { class: "sidebar" },
    h("a", { class: "brand", href: pagePath(availableRoutes()[0]) }, h("img", { src: "assets/icon.svg", alt: "" }),
      h("div", {}, h("strong", {}, "CCBox"), h("small", {}, "管理中心"))),
    nav,
    h("div", { class: "side-foot" },
      h("span", { class: "side-user" }, h("i", { "aria-hidden": "true" }, (session?.user || "?").slice(0, 1).toUpperCase()), h("span", {}, h("strong", {}, session?.user || "", " · ",roleNames[session?.role]), h("span", { class: "session-text" }, idleLabel))),
      h("button", { type: "button", onclick: logout }, "退出登录")),
  );
  shellMain = h("main", { class: "main", id: "main", tabindex: "-1" });
  app.replaceChildren(h("div", { class: "shell" }, sidebar, shellMain));
  route();
}

async function route() {
  if (!session || !shellMain) return;
  const { route: current, params } = currentRoute();
  for (const link of document.querySelectorAll(".nav a")) {
    if (link.dataset.route === current.id) link.setAttribute("aria-current", "page");
    else link.removeAttribute("aria-current");
  }
  document.title = `${current.label} · CCBox 管理中心`;
  const token = ++renderToken;
  const view = h("div", { class: "view" });
  shellMain.replaceChildren(view);
  try {
    await current.render(view, params, () => token === renderToken);
  } catch (error) {
    if (error.status === 401) return;
    if (token === renderToken) view.replaceChildren(emptyState("warn", "加载失败", error.message, h("button", { class: "btn", onclick: route }, icon("refresh"), "重试")));
  }
}

async function logout() {
  try {
    await api("logout", {});
  } catch {
    /* the session may already be gone */
  }
  session = null;
  renderLogin("已退出登录。", true);
}

function pageHead(title, description, ...actions) {
  return h("header", { class: "page-head" },
    h("div", {}, h("p", { class: "eyebrow" }, "CCBox 管理中心"), h("h1", {}, title), description && h("p", {}, description)),
    actions.length ? h("div", { class: "head-actions" }, actions) : null);
}

function emptyState(iconName, title, text, action) {
  return h("div", { class: "empty" }, icon(iconName), h("strong", {}, title), h("p", {}, text), action);
}

function deviceCell(device) {
  if (!device) return h("span", { class: "muted" }, "—");
  return h("span", { class: "device", title: device }, shortDevice(device),
    h("button", { class: "icon-btn", type: "button", "aria-label": "复制设备编号", onclick: () => copyText(device, "已复制设备编号") }, icon("copy")));
}

// A page beyond the end (after the last row on it was revoked, or an old
// link) moves to the last page that has rows instead of showing "no results".
function pastEnd(data, id, params) {
  const last = Math.max(1, Math.ceil(data.total / data.size));
  if (data.items.length || data.page <= last) return false;
  navigate(id, { ...params, page: last });
  return true;
}

function pager(data, onPage) {
  const pages = Math.max(1, Math.ceil(data.total / data.size));
  const from = data.total ? (data.page - 1) * data.size + 1 : 0;
  const to = Math.min(data.page * data.size, data.total);
  return h("div", { class: "pager" },
    h("span", {}, `第 ${from}–${to} 条，共 ${fmtNumber(data.total)} 条`),
    h("div", { class: "pages" },
      h("button", { class: "btn small", type: "button", disabled: data.page <= 1, onclick: () => onPage(data.page - 1) }, "上一页"),
      h("span", { style: "align-self:center" }, `${data.page} / ${pages}`),
      h("button", { class: "btn small", type: "button", disabled: data.page >= pages, onclick: () => onPage(data.page + 1) }, "下一页")));
}

function table(headers, rows) {
  return h("div", { class: "table-wrap" }, h("table", {},
    h("thead", {}, h("tr", {}, headers.map(header => h("th", { scope: "col", class: header === "" ? "actions" : undefined }, header)))),
    h("tbody", {}, rows)));
}

function chips(options, value, onChange, label) {
  const group = h("div", { class: "chips", role: "group", "aria-label": label });
  for (const [key, text] of options) {
    group.append(h("button", { type: "button", "aria-pressed": String(key === value), onclick: () => onChange(key) }, text));
  }
  return group;
}

function searchBox(value, placeholder, onSearch) {
  let timer;
  const input = h("input", { type: "search", value, placeholder, "aria-label": placeholder, oninput: () => {
    clearTimeout(timer);
    timer = setTimeout(() => onSearch(input.value.trim()), 300);
  }, onkeydown: event => {
    if (event.key === "Enter") {
      clearTimeout(timer);
      onSearch(input.value.trim());
    }
  } });
  return h("div", { class: "search" }, icon("search"), input);
}

// ------------------------------------------------------------------- Dialogs

function closeDialogs() {
  for (const dialog of document.querySelectorAll("dialog")) dialog.remove();
}

function openDialog({ title, description, body, footer, wide, onClose, canClose }) {
  const requestClose = () => {
    if (!canClose || canClose()) dialog.close();
  };
  const dialog = h("dialog", { class: wide ? "wide" : undefined, "aria-labelledby": "dialog-title" },
    h("div", { class: "dialog-head" },
      h("div", {}, h("h2", { id: "dialog-title" }, title), description && h("p", {}, description)),
      h("button", { class: "icon-btn", type: "button", "aria-label": "关闭", onclick: requestClose }, icon("close"))),
    h("div", { class: "dialog-body" }, body),
    footer && h("div", { class: "dialog-foot" }, footer));
  dialog.addEventListener("close", () => {
    dialog.remove();
    onClose?.();
  });
  dialog.addEventListener("cancel", event => {
    if (canClose && !canClose()) event.preventDefault();
  });
  dialog.addEventListener("click", event => {
    if (event.target === dialog) requestClose();
  });
  document.body.append(dialog);
  dialog.showModal();
  return dialog;
}

function confirmAction({ title, text, confirm = "确认", danger = true }) {
  return new Promise(resolve => {
    let accepted = false;
    const yes = h("button", { class: `btn ${danger ? "danger-solid" : "primary"}`, type: "button", onclick: () => {
      accepted = true;
      dialog.close();
    } }, confirm);
    const dialog = openDialog({
      title, body: h("p", { style: "margin:0" }, text),
      footer: [h("button", { class: "btn", type: "button", onclick: () => dialog.close() }, "取消"), yes],
      onClose: () => resolve(accepted),
    });
    yes.focus();
  });
}

function submitButton(label) {
  return h("button", { class: "btn primary", type: "submit" }, label);
}

async function busy(button, label, task) {
  const original = button.textContent;
  button.disabled = true;
  button.textContent = label;
  try {
    return await task();
  } finally {
    button.disabled = false;
    button.textContent = original;
  }
}

function durationSelect(id) {
  return h("select", { id, required: true },
    (config.code_durations ?? [config.duration_days]).map(days =>
      h("option", { value: days, selected: days === config.duration_days }, `${days} 天`)));
}

function issueDialog(onDone) {
  const count = h("input", { id: "issue-count", type: "number", min: 1, max: config.max_batch, step: 1, value: 1, required: true });
  const duration = durationSelect("issue-duration");
  const note = h("input", { id: "issue-note", type: "text", maxlength: config.max_note, placeholder: "例如：渠道 A · 11 月活动" });
  const error = h("p", { class: "form-error", role: "alert", hidden: true });
  const submit = submitButton("生成激活码");
  const form = h("form", { novalidate: true, onsubmit: async event => {
    event.preventDefault();
    error.hidden = true;
    const value = Number(count.value);
    if (!Number.isInteger(value) || value < 1 || value > config.max_batch) {
      error.textContent = `请输入 1 至 ${config.max_batch} 之间的整数。`;
      error.hidden = false;
      return;
    }
    try {
      const result = await busy(submit, "正在生成…", () => api("codes", { count: value, note: note.value, duration_days: Number(duration.value) }));
      dialog.close();
      issuedDialog(result);
      onDone?.();
    } catch (failure) {
      if (failure.status === 401) return;
      error.textContent = failure.message;
      error.hidden = false;
    }
  } },
    h("div", { class: "dialog-body" },
      h("div", { class: "row-2" },
        h("div", { class: "field" }, h("label", { for: "issue-count" }, "数量"), count),
        h("div", { class: "field" }, h("label", { for: "issue-duration" }, "授权时长"), duration)),
      h("div", { class: "field" }, h("label", { for: "issue-note" }, "批次备注（可选）"), note),
      h("p", { class: "field hint", style: "margin:0" }, `同一批次时长相同，单批最多 ${config.max_batch} 枚。兑换后开始计时，提前续期从原到期时间累加。`),
      error),
    h("div", { class: "dialog-foot" }, h("button", { class: "btn", type: "button", onclick: () => dialog.close() }, "取消"), submit));
  const dialog = h("dialog", { "aria-labelledby": "issue-title" },
    h("div", { class: "dialog-head" }, h("div", {}, h("h2", { id: "issue-title" }, "生成激活码"), h("p", {}, "生成后仅显示一次，服务端只保存哈希。")),
      h("button", { class: "icon-btn", type: "button", "aria-label": "关闭", onclick: () => dialog.close() }, icon("close"))),
    form);
  dialog.addEventListener("close", () => dialog.remove());
  document.body.append(dialog);
  dialog.showModal();
  count.select();
}

function issuedDialog(result) {
  const text = result.codes.join("\n");
  const area = h("textarea", { class: "code-out", readonly: true, wrap: "off", rows: Math.min(10, result.codes.length + 1), "aria-label": "已生成的激活码" }, text);
  const days = result.duration_days ?? config.duration_days;
  const filename = `ccbox-codes-${result.batch}-${days}d`;
  let saved = false;
  const mark = () => { saved = true; };
  openDialog({
    title: `已生成 ${result.codes.length} 枚 ${days} 天激活码`,
    description: `批次 ${result.batch}${result.note ? ` · ${result.note}` : ""}`,
    wide: true,
    canClose: () => saved || window.confirm("尚未复制或下载激活码，关闭后将无法再次查看。确定关闭？"),
    body: [
      h("div", { class: "notice" }, icon("warn"), h("span", {}, "激活码只在此显示一次。关闭前请复制或下载，之后后台只能查询状态，无法再次查看原码。")),
      area,
    ],
    footer: [
      h("button", { class: "btn left", type: "button", onclick: () => { mark(); download(`${filename}.csv`, toCSV([["激活码", "批次", "备注", "生成时间", "授权天数"], ...result.codes.map(code => [code, result.batch, result.note, fmtTime(result.created), days])]), "text/csv"); } }, icon("download"), "下载 CSV"),
      h("button", { class: "btn", type: "button", onclick: () => { mark(); download(`${filename}.txt`, text); } }, icon("download"), "下载 TXT"),
      h("button", { class: "btn primary", type: "button", onclick: () => { mark(); copyText(text, `已复制 ${result.codes.length} 枚激活码`); } }, icon("copy"), "复制全部"),
    ],
  });
  area.addEventListener("copy", mark);
  area.focus();
  area.select();
}

function singleCodeDialog({ title, description, code, details }) {
  openDialog({
    title, description,
    body: [
      h("div", { class: "code-single" }, h("span", {}, code),
        h("button", { class: "btn small", type: "button", onclick: () => copyText(code) }, icon("copy"), "复制")),
      details,
      h("div", { class: "notice info" }, icon("info"), h("span", {}, "此码只能由指定设备在「设置 → 授权」中兑换，仅显示一次。")),
    ],
    footer: [h("button", { class: "btn primary", type: "button", onclick: event => event.target.closest("dialog").close() }, "完成")],
  });
}

function deviceInput(id, label, value = "") {
  return h("div", { class: "field" }, h("label", { for: id }, label),
    h("input", { id, type: "text", value, required: true, minlength: 64, maxlength: 64, pattern: "[0-9a-fA-F]{64}", spellcheck: "false", autocomplete: "off", class: "mono", placeholder: "64 位十六进制设备编号" }));
}

function transferDialog(from = "", onDone) {
  const error = h("p", { class: "form-error", role: "alert", hidden: true });
  const submit = submitButton("生成换机码");
  const fromField = deviceInput("transfer-from", "原设备编号", from);
  const toField = deviceInput("transfer-to", "新设备编号");
  const dialog = openDialog({
    title: "换机",
    description: "保留剩余有效期，把授权迁移到新设备。",
    body: h("form", { id: "transfer-form", novalidate: true, style: "display:grid;gap:14px", onsubmit: async event => {
      event.preventDefault();
      error.hidden = true;
      try {
        const result = await busy(submit, "正在生成…", () => api("devices/transfer", {
          from: fromField.querySelector("input").value, to: toField.querySelector("input").value,
        }));
        dialog.close();
        singleCodeDialog({ title: "换机码已生成", description: "发给授权持有人，在新设备上输入。", code: result.code,
          details: h("dl", { class: "kv" }, h("dt", {}, "新设备"), h("dd", { class: "mono" }, result.device)) });
        onDone?.();
      } catch (failure) {
        if (failure.status === 401) return;
        error.textContent = failure.message;
        error.hidden = false;
      }
    } }, fromField, toField,
      h("div", { class: "notice" }, icon("warn"), h("span", {}, "要求原设备仍在有效期内、新设备当前无有效授权。原设备已保存的离线凭证会在原到期时间失效。")),
      error),
    footer: [h("button", { class: "btn", type: "button", onclick: () => dialog.close() }, "取消"), submit],
  });
  submit.setAttribute("form", "transfer-form");
  (from ? toField : fromField).querySelector("input").focus();
}

function renewDialog(device = "", onDone) {
  const error = h("p", { class: "form-error", role: "alert", hidden: true });
  const submit = submitButton("确认续期并生成续期码");
  const duration = durationSelect("renew-duration");
  const field = deviceInput("renew-device", "设备编号", device);
  const dialog = openDialog({
    title: "设备续期",
    description: "确认后立即延长设备期限。续期码仅限该设备使用，兑换时不会再次加时。线上账户请在用户页调整期限。",
    body: h("form", { id: "renew-form", novalidate: true, style: "display:grid;gap:14px", onsubmit: async event => {
      event.preventDefault();
      error.hidden = true;
      try {
        const result = await busy(submit, "正在生成…", () => api("devices/renew", { device: field.querySelector("input").value, duration_days: Number(duration.value) }));
        dialog.close();
        singleCodeDialog({ title: `${result.duration_days} 天续期码已生成`, description: "账本中的到期时间已更新，设备兑换后即可离线使用新期限。", code: result.code,
          details: h("dl", { class: "kv" }, h("dt", {}, "设备"), h("dd", { class: "mono" }, result.device), h("dt", {}, "新到期时间"), h("dd", {}, fmtTime(result.expires))) });
        onDone?.();
      } catch (failure) {
        if (failure.status === 401) return;
        error.textContent = failure.message;
        error.hidden = false;
      }
    } }, field, h("div", { class: "field" }, h("label", { for: "renew-duration" }, "续期时长"), duration), error),
    footer: [h("button", { class: "btn", type: "button", onclick: () => dialog.close() }, "取消"), submit],
  });
  submit.setAttribute("form", "renew-form");
  field.querySelector("input").focus();
}

function codeDetails(code) {
  const status = CODE_STATUS[code.status] || [code.status, ""];
  return h("dl", { class: "kv" },
    h("dt", {}, "状态"), h("dd", {}, badge(status)),
    h("dt", {}, "类型"), h("dd", {}, codeLabel(code)),
    h("dt", {}, "尾号"), h("dd", { class: "mono" }, code.hint ? `…${code.hint}` : "—"),
    h("dt", {}, "批次"), h("dd", {}, code.batch || "—"),
    h("dt", {}, "生成时间"), h("dd", {}, fmtTime(code.issued)),
    h("dt", {}, "兑换时间"), h("dd", {}, fmtTime(code.redeemed)),
    code.revoked ? [h("dt", {}, "停用时间"), h("dd", {}, fmtTime(code.revoked))] : null,
    h("dt", {}, "设备"), h("dd", { class: "mono" }, code.device || "—"),
    code.from ? [h("dt", {}, "原设备"), h("dd", { class: "mono" }, code.from)] : null,
    h("dt", {}, "授权到期"), h("dd", {}, code.expires ? `${fmtTime(code.expires)}（${remaining(code.expires)}）` : "—"));
}

function lookupDialog(onChange) {
  const input = h("input", { id: "lookup-code", type: "text", required: true, maxlength: 64, autocomplete: "off", spellcheck: "false", class: "mono", placeholder: "XXXXXXXX-XXXXXXXX-XXXXXXXX-XXXXXXXX" });
  const result = h("div");
  const submit = submitButton("查询");
  const dialog = openDialog({
    title: "查询激活码",
    description: "输入用户提供的完整激活码，查看兑换状态和绑定设备。",
    wide: true,
    body: [h("form", { id: "lookup-form", novalidate: true, style: "display:grid;gap:12px", onsubmit: async event => {
      event.preventDefault();
      result.replaceChildren();
      try {
        const code = await busy(submit, "正在查询…", () => api("codes/lookup", { code: input.value }));
        const actions = isOwner() && code.status === "unused" ? h("div", { style: "margin-top:14px" }, h("button", { class: "btn danger small", type: "button", onclick: async () => {
          if (await revoke(code)) {
            dialog.close();
            onChange?.();
          }
        } }, icon("ban"), "停用此码")) : null;
        result.replaceChildren(h("div", { class: "card", style: "padding:16px;box-shadow:none" }, codeDetails(code), actions));
      } catch (failure) {
        if (failure.status === 401) return;
        result.replaceChildren(h("p", { class: "form-error", role: "alert" }, failure.message));
      }
    } }, h("div", { class: "field" }, h("label", { for: "lookup-code" }, "激活码"), input)), result],
    footer: [h("button", { class: "btn", type: "button", onclick: () => dialog.close() }, "关闭"), submit],
  });
  submit.setAttribute("form", "lookup-form");
  input.focus();
}

async function revoke(code) {
  const ok = await confirmAction({ title: "停用激活码？", text: `停用后尾号 …${code.hint || "—"} 的激活码将无法兑换，此操作不可撤销。`, confirm: "停用" });
  if (!ok) return false;
  try {
    await api("codes/revoke", { id: code.id });
    toast("激活码已停用");
    return true;
  } catch (failure) {
    if (failure.status !== 401) toast(failure.message, "error");
    return false;
  }
}

// ------------------------------------------------------------------ Overview

function stat(label, value, sub, color) {
  return h("div", { class: "card stat", style: color ? `--dot:${color}` : undefined },
    h("div", { class: "label" }, h("i"), label),
    h("div", { class: "value" }, fmtNumber(value)),
    sub && h("div", { class: "sub" }, sub));
}

function barChart(series) {
  const narrow = window.innerWidth < 760;
  const width = narrow ? 340 : 640;
  const height = narrow ? 200 : 220;
  const pad = { top: 12, right: 8, bottom: 24, left: 30 };
  const top = Math.max(4, ...series.map(day => Math.max(day.issued, day.redeemed)));
  const nice = Math.ceil(top / 4) * 4;
  const inner = { w: width - pad.left - pad.right, h: height - pad.top - pad.bottom };
  const slot = inner.w / series.length;
  const barW = Math.max(2, slot / 2 - 1.5);
  const svg = document.createElementNS(SVG, "svg");
  svg.setAttribute("viewBox", `0 0 ${width} ${height}`);
  svg.setAttribute("class", "chart");
  svg.setAttribute("role", "img");
  const total = series.reduce((sum, day) => sum + day.redeemed, 0);
  svg.setAttribute("aria-label", `近 30 天共兑换 ${total} 枚激活码`);
  const add = (tag, attrs, text) => {
    const element = document.createElementNS(SVG, tag);
    for (const [key, value] of Object.entries(attrs)) element.setAttribute(key, value);
    if (text !== undefined) element.textContent = text;
    svg.append(element);
    return element;
  };
  for (let i = 0; i <= 4; i++) {
    const value = (nice / 4) * i;
    const y = pad.top + inner.h - (value / nice) * inner.h;
    add("line", { x1: pad.left, x2: width - pad.right, y1: y, y2: y, class: "gridline" });
    add("text", { x: pad.left - 6, y: y + 3, "text-anchor": "end", class: "axis" }, String(value));
  }
  series.forEach((day, index) => {
    const x = pad.left + index * slot + (slot - barW * 2 - 1) / 2;
    for (const [key, offset, cls] of [["issued", 0, "bar-issued"], ["redeemed", barW + 1, "bar-redeemed"]]) {
      const value = day[key];
      const barH = (value / nice) * inner.h;
      const rect = add("rect", { x: x + offset, y: pad.top + inner.h - barH, width: barW, height: Math.max(barH, value ? 1.5 : 0), rx: 1.5, class: cls });
      const title = document.createElementNS(SVG, "title");
      title.textContent = `${day.day} ${key === "issued" ? "生成" : "兑换"} ${value}`;
      rect.append(title);
    }
    if (index % (narrow ? 10 : 5) === 0 || index === series.length - 1) {
      add("text", { x: pad.left + index * slot + slot / 2, y: height - 6, "text-anchor": "middle", class: "axis" }, day.day.slice(5));
    }
  });
  return svg;
}

function trialDialog(minutes, reload) {
  const input = h("input", { id: "trial-minutes", type: "number", min: 1, max: 43200, step: 1, value: minutes, required: true });
  const submit = h("button", { class: "btn primary", form: "trial-form", type: "submit" }, "保存");
  const error = h("p", { role: "alert", hidden: true });
  const dialog = openDialog({
    title: "试用时长",
    description: "按首次成功启动时的设置计时，已开始的试用保持原到期时间。下载和安装不计时。",
    body: h("form", { id: "trial-form", onsubmit: async event => {
      event.preventDefault();
      try {
        await busy(submit, "正在保存…", () => api("trial-settings", { minutes: Number(input.value) }));
        dialog.close();
        toast("试用时长已保存");
        reload();
      } catch (failure) {
        error.textContent = failure.message;
        error.hidden = false;
      }
    } }, h("label", { for: "trial-minutes" }, "时长（分钟）"), input,
      h("p", { class: "muted" }, "可设置 1 至 43200 分钟。60 分钟为 1 小时，1440 分钟为 1 天。"), error),
    footer: [h("button", { class: "btn", type: "button", onclick: () => dialog.close() }, "取消"), submit],
  });
}

async function renderOverview(view, _params, alive) {
  const data = await api("overview");
  const businessData = business.canEdit()?await api("business").catch(()=>null):null;
  if (!alive()) return;
  const codes = data.codes || {};
  const devices = data.devices || {};
  const series = data.series || [];
  const issued30 = series.reduce((sum, day) => sum + day.issued, 0);
  const redeemed30 = series.reduce((sum, day) => sum + day.redeemed, 0);
  const rate = codes.issued ? Math.round(((codes.redeemed || 0) / codes.issued) * 100) : 0;
  const reload = () => route();
  view.replaceChildren(
    pageHead("经营概览", `数据更新于 ${fmtTime(data.generated)}`,
      isOwner() && h("button", { class: "btn", type: "button", onclick: () => trialDialog(data.trial_minutes, reload) },
        `试用时长 · ${data.trial_minutes} 分钟`),
      h("button", { class: "btn", type: "button", onclick: reload }, icon("refresh"), "刷新"),
      isOwner() && h("button", { class: "btn", type: "button", onclick: () => transferDialog("", reload) }, icon("transfer"), "换机"),
      business.canEdit() && h("button", { class: "btn primary", type: "button", onclick: () => issueDialog(reload) }, icon("plus"), "生成激活码")),
    businessData && business.signals(businessData),
    businessData ? business.top(businessData) : business.canEdit() && h("p",{role:"alert"},"经营数据读取失败，请检查销售台账。"),
    h("section", { class: "stats", "aria-label": "关键指标" },
      stat("注册用户", (data.users || {}).total, `近 30 天新增 ${fmtNumber((data.users || {}).new30)} · 有效 ${fmtNumber((data.users || {}).active)}`, "var(--brand)"),
      stat("累计发放", codes.issued, `近 30 天 ${fmtNumber(issued30)}`, "var(--muted)"),
      stat("未使用", codes.unused, "可兑换库存", "var(--info)"),
      stat("已兑换", codes.redeemed, `兑换率 ${rate}%`, "var(--ok)"),
      stat("已停用", codes.revoked, `换机 ${fmtNumber(codes.transfer)} · 续期 ${fmtNumber(codes.renewal)}`, "var(--bad)"),
      stat("有效设备", devices.active, `到期 ${fmtNumber(devices.expired)} · 转出 ${fmtNumber(devices.transferred)}`, "var(--brand)"),
      stat("7 天内到期", data.expiring_total ?? (data.expiring || []).length, "可提醒续期", "var(--warn)")),
    h("div", { class: "grid-2" },
      h("section", { class: "card" },
        h("div", { class: "card-head" }, h("h2", {}, "近 30 天"),
          h("div", { class: "legend" }, h("span", { style: "--c:var(--line-2)" }, h("i"), `生成 ${fmtNumber(issued30)}`), h("span", { style: "--c:var(--brand)" }, h("i"), `兑换 ${fmtNumber(redeemed30)}`))),
        h("div", { class: "card-body" }, barChart(series))),
      h("section", { class: "card" },
        h("div", { class: "card-head" }, h("h2", {}, "即将到期"), h("a", { href: linkTo("devices") + "?status=active" }, "全部设备")),
        h("div", { class: "card-body" }, (data.expiring || []).length ? h("ul", { class: "list" }, data.expiring.map(device =>
          h("li", {}, h("div", {}, h("div", { class: "primary-text" }, deviceCell(device.device)), h("div", { class: "secondary-text" }, `${fmtTime(device.expires)} · ${remaining(device.expires)}`)),
            isOwner() && h("button", { class: "btn small", type: "button", onclick: () => renewDialog(device.device, reload) }, "续期"))))
          : h("p", { class: "empty-mini" }, "7 天内没有到期的设备")))),
    h("div", { class: "grid-2" },
      h("section", { class: "card" },
        h("div", { class: "card-head" }, h("h2", {}, "最近批次"), h("a", { href: linkTo("batches") }, "全部批次")),
        (data.batches || []).length ? batchTable(data.batches, reload, true) : h("div", { class: "card-body" }, h("p", { class: "empty-mini" }, "还没有通过后台生成的批次"))),
      h("section", { class: "card" },
        h("div", { class: "card-head" }, h("h2", {}, "快捷操作")),
        h("div", { class: "card-body" }, h("ul", { class: "list" },
          h("li", {}, h("div", {}, h("div", { class: "primary-text" }, "查询激活码"), h("div", { class: "secondary-text" }, "核对用户反馈的码是否已被兑换")), h("button", { class: "btn small", type: "button", onclick: () => lookupDialog(reload) }, "查询")),
          isOwner() && h("li", {}, h("div", {}, h("div", { class: "primary-text" }, "设备续期"), h("div", { class: "secondary-text" }, "为指定设备选择续期时长")), h("button", { class: "btn small", type: "button", onclick: () => renewDialog("", reload) }, "续期")),
          isOwner() && h("li", {}, h("div", {}, h("div", { class: "primary-text" }, "换机"), h("div", { class: "secondary-text" }, "保留剩余期限迁移到新设备")), h("button", { class: "btn small", type: "button", onclick: () => transferDialog("", reload) }, "换机")),
          isOwner() && h("li", {}, h("div", {}, h("div", { class: "primary-text" }, "操作日志"), h("div", { class: "secondary-text" }, "登录、发码、停用与换机记录")), h("a", { class: "btn small", href: linkTo("audit") }, "查看")))))),
  );
}

// --------------------------------------------------------------------- Codes

async function fetchAll(path, params) {
  const items = [];
  for (let page = 1; ; page++) {
    const data = await api(path + query({ ...params, page, size: 200 }));
    items.push(...data.items);
    if (items.length >= data.total || !data.items.length) return items;
  }
}

async function renderCodes(view, params, alive) {
  const filters = { status: params.get("status") || "", kind: params.get("kind") || "", batch: params.get("batch") || "", q: params.get("q") || "" };
  const page = Number(params.get("page")) || 1;
  const update = changes => navigate("codes", { ...filters, page: 1, ...changes });
  const data = await api("codes" + query({ ...filters, page }));
  if (!alive() || pastEnd(data, "codes", filters)) return;
  const reload = () => route();
  const exportCSV = async event => {
    const items = await busy(event.currentTarget, "正在导出…", () => fetchAll("codes", filters));
    download(`ccbox-code-records-${stamp()}.csv`, toCSV([["记录编号", "尾号", "类型", "状态", "批次", "生成时间", "兑换时间", "停用时间", "设备", "原设备", "授权到期", "授权天数"],
      ...items.map(code => [code.id, code.hint, CODE_KIND[code.kind] || code.kind, CODE_STATUS[code.status]?.[0] || code.status, code.batch, fmtTime(code.issued), fmtTime(code.redeemed), fmtTime(code.revoked), code.device, code.from, fmtTime(code.expires), code.duration_days ?? ""])]), "text/csv");
  };
  const rows = data.items.map(code => h("tr", {},
    h("td", { class: "mono" }, code.hint ? `…${code.hint}` : h("span", { class: "muted" }, "旧记录")),
    h("td", {}, h("span", { class: "tag" }, codeLabel(code))),
    h("td", {}, badge(CODE_STATUS[code.status] || [code.status, ""])),
    h("td", {}, code.batch ? h("a", { href: linkTo("codes") + query({ batch: code.batch }) }, code.batch) : h("span", { class: "muted" }, "—")),
    h("td", { title: fmtTime(code.issued) }, fmtShort(code.issued)),
    h("td", { title: fmtTime(code.redeemed) }, fmtShort(code.redeemed)),
    h("td", {}, deviceCell(code.device)),
    h("td", {}, code.expires ? h("span", { title: remaining(code.expires) }, fmtDate(code.expires)) : h("span", { class: "muted" }, "—")),
    h("td", { class: "actions" },
      h("button", { class: "btn ghost small", type: "button", onclick: () => openDialog({ title: "激活码详情", body: codeDetails(code), wide: true }) }, "详情"),
      business.canEdit() && code.kind === "code" && code.status !== "revoked" && h("button",{class:"btn small",type:"button",onclick:()=>business.fromCode(code)},"登记销售"),
      isOwner() && code.status === "unused" && h("button", { class: "btn danger small", type: "button", onclick: async () => { if (await revoke(code)) reload(); } }, "停用"))));
  const filtered = Object.values(filters).some(Boolean);
  view.replaceChildren(
    pageHead("激活码管理", "每个码记录类型、批次、兑换设备与到期时间；原码不在服务器保存。",
      h("button", { class: "btn", type: "button", onclick: () => lookupDialog(reload) }, icon("search"), "查询完整激活码"),
      business.canEdit() && h("button", { class: "btn primary", type: "button", onclick: () => issueDialog(reload) }, icon("plus"), "生成激活码")),
    h("div", { class: "toolbar" },
      searchBox(filters.q, "尾号、设备编号或批次", q => update({ q })),
      chips([["", "全部"], ["unused", "未使用"], ["redeemed", "已兑换"], ["pending", "待兑换"], ["revoked", "已停用"]], filters.status, status => update({ status }), "状态"),
      h("select", { "aria-label": "类型", onchange: event => update({ kind: event.target.value }) },
        [["", "全部类型"], ["code", "激活码"], ["transfer", "换机码"], ["renewal", "续期码"]].map(([value, label]) => h("option", { value, selected: value === filters.kind }, label))),
      filters.batch && h("span", { class: "tag" }, `批次 ${filters.batch} `, h("button", { class: "icon-btn", type: "button", "aria-label": "清除批次筛选", onclick: () => update({ batch: "" }) }, icon("close"))),
      h("span", { class: "spacer" }),
      h("button", { class: "btn", type: "button", onclick: exportCSV, disabled: !data.total }, icon("download"), "导出 CSV")),
    h("section", { class: "card" },
      data.items.length ? [table(["尾号", "类型", "状态", "批次", "生成时间", "兑换时间", "设备", "到期", ""], rows), pager(data, next => navigate("codes", { ...filters, page: next }))]
        : filtered ? emptyState("search", "没有匹配的记录", "调整筛选条件后重试。", h("button", { class: "btn", type: "button", onclick: () => navigate("codes") }, "清除筛选"))
          : emptyState("inbox", "还没有激活码", "生成第一批激活码后，会在这里看到兑换进度。", business.canEdit() && h("button", { class: "btn primary", type: "button", onclick: () => issueDialog(reload) }, icon("plus"), "生成激活码"))),
  );
}

// ------------------------------------------------------------------- Batches

function batchTable(batches, reload, compact = false) {
  const rows = batches.map(batch => {
    const total = batch.count || batch.unused + batch.redeemed + batch.revoked || 1;
    return h("tr", {},
      h("td", {}, h("a", { class: "mono", href: linkTo("codes") + query({ batch: batch.id }) }, batch.id),
        h("div", { class: "secondary-text" }, `${batch.duration_days ?? config.duration_days} 天激活码`)),
      h("td", { class: "wrap" }, batch.note || h("span", { class: "muted" }, "—")),
      !compact && h("td", { title: fmtTime(batch.created) }, fmtShort(batch.created)),
      h("td", {}, fmtNumber(batch.count)),
      h("td", {}, h("div", { style: "display:flex;align-items:center;gap:10px" },
        h("div", { class: "progress", title: `已兑换 ${batch.redeemed} · 未使用 ${batch.unused} · 已停用 ${batch.revoked}` },
          h("span", { class: "p-ok", style: `width:${(batch.redeemed / total) * 100}%` }),
          h("span", { class: "p-off", style: `width:${(batch.revoked / total) * 100}%` })),
        h("span", { class: "muted" }, `${batch.redeemed}/${batch.count}`))),
      !compact && h("td", {}, fmtNumber(batch.unused)),
      !compact && h("td", { class: "actions" },
        h("a", { class: "btn ghost small", href: linkTo("codes") + query({ batch: batch.id }) }, "查看"),
        isOwner() && batch.unused > 0 && h("button", { class: "btn danger small", type: "button", onclick: async () => {
          const ok = await confirmAction({ title: "停用整批未使用的激活码？", text: `批次 ${batch.id} 中 ${batch.unused} 枚未使用的激活码将无法兑换，已兑换的不受影响。`, confirm: "停用未使用的码" });
          if (!ok) return;
          try {
            const result = await api("batches/revoke", { id: batch.id });
            toast(`已停用 ${result.revoked} 枚激活码`);
            reload();
          } catch (failure) {
            if (failure.status !== 401) toast(failure.message, "error");
          }
        } }, "停用未使用")));
  });
  const headers = compact ? ["批次", "备注", "数量", "兑换进度"] : ["批次", "备注", "创建时间", "数量", "兑换进度", "未使用", ""];
  return table(headers, rows);
}

async function renderBatches(view, params, alive) {
  const q = params.get("q") || "";
  const page = Number(params.get("page")) || 1;
  const data = await api("batches" + query({ q, page }));
  if (!alive() || pastEnd(data, "batches", { q })) return;
  const reload = () => route();
  view.replaceChildren(
    pageHead("批次", "按发放渠道或活动管理激活码，可一键停用整批未使用的码。",
      business.canEdit() && h("button", { class: "btn primary", type: "button", onclick: () => issueDialog(reload) }, icon("plus"), "新建批次")),
    h("div", { class: "toolbar" }, searchBox(q, "批次编号或备注", value => navigate("batches", { q: value }))),
    h("section", { class: "card" }, data.items.length
      ? [batchTable(data.items, reload), pager(data, next => navigate("batches", { q, page: next }))]
      : q ? emptyState("search", "没有匹配的批次", "换个关键词试试。")
        : emptyState("batches", "还没有批次", "在后台生成的每一批激活码都会记录为一个批次；命令行生成的码不归入批次。", business.canEdit() && h("button", { class: "btn primary", type: "button", onclick: () => issueDialog(reload) }, icon("plus"), "新建批次"))),
  );
}

// ------------------------------------------------------------------- Devices

async function renderDevices(view, params, alive) {
  const filters = { status: params.get("status") || "", q: params.get("q") || "" };
  const page = Number(params.get("page")) || 1;
  const data = await api("devices" + query({ ...filters, page }));
  if (!alive() || pastEnd(data, "devices", filters)) return;
  const reload = () => route();
  const update = changes => navigate("devices", { ...filters, ...changes });
  const exportCSV = async event => {
    const items = await busy(event.currentTarget, "正在导出…", () => fetchAll("devices", filters));
    download(`ccbox-devices-${stamp()}.csv`, toCSV([["设备编号", "状态", "到期时间", "兑换次数", "首次激活", "最近兑换"],
      ...items.map(device => [device.device, DEVICE_STATUS[device.status]?.[0] || device.status, fmtTime(device.expires), device.codes, fmtTime(device.first_seen), fmtTime(device.last_seen)])]), "text/csv");
  };
  const rows = data.items.map(device => {
    const soon = device.status === "active" && device.expires - nowSeconds() < 7 * 86400;
    return h("tr", {},
      h("td", {}, deviceCell(device.device)),
      h("td", {}, badge(soon ? ["即将到期", "warn"] : DEVICE_STATUS[device.status] || [device.status, ""])),
      h("td", { title: fmtTime(device.expires) }, fmtShort(device.expires)),
      h("td", { class: "muted" }, device.expires ? remaining(device.expires) : "—"),
      h("td", {}, fmtNumber(device.codes)),
      h("td", {}, fmtDate(device.first_seen)),
      h("td", {}, fmtDate(device.last_seen)),
      h("td", { class: "actions" },
        h("a", { class: "btn ghost small", href: linkTo("codes") + query({ q: device.device }) }, "记录"),
        device.status !== "transferred" && isOwner() && h("button", { class: "btn small", type: "button", onclick: () => renewDialog(device.device, reload) }, "续期"),
        device.status === "active" && isOwner() && h("button", { class: "btn small", type: "button", onclick: () => transferDialog(device.device, reload) }, "换机")));
  });
  const filtered = Object.values(filters).some(Boolean);
  view.replaceChildren(
    pageHead("授权管理", "设备编号来自客户端「设置 → 授权」，是产品范围内的哈希，不含原始系统标识。",
      isOwner() && h("button", { class: "btn", type: "button", onclick: () => renewDialog("", reload) }, icon("renew"), "续期"),
      isOwner() && h("button", { class: "btn primary", type: "button", onclick: () => transferDialog("", reload) }, icon("transfer"), "换机")),
    h("div", { class: "toolbar" },
      searchBox(filters.q, "设备编号前缀", q => update({ q })),
      chips([["", "全部"], ["active", "有效"], ["expired", "已到期"], ["transferred", "已转出"]], filters.status, status => update({ status }), "状态"),
      h("span", { class: "spacer" }),
      h("button", { class: "btn", type: "button", onclick: exportCSV, disabled: !data.total }, icon("download"), "导出 CSV")),
    h("section", { class: "card" }, data.items.length
      ? [table(["设备", "状态", "到期时间", "剩余", "兑换次数", "首次激活", "最近兑换", ""], rows), pager(data, next => update({ page: next }))]
      : filtered ? emptyState("search", "没有匹配的设备", "调整筛选条件后重试。", h("button", { class: "btn", type: "button", onclick: () => navigate("devices") }, "清除筛选"))
        : emptyState("devices", "还没有激活的设备", "用户兑换激活码后，设备会出现在这里。")),
  );
}

// --------------------------------------------------------------------- Users

function userExpiry(user) {
  if (!user.expires) return h("span", { class: "muted" }, "—");
  return h("span", { title: fmtTime(user.expires) }, fmtDate(user.expires), h("span", { class: "muted" }, ` · ${remaining(user.expires)}`));
}

async function renderUsers(view, params, alive) {
  const filters = { status: params.get("status") || "", q: params.get("q") || "" };
  const page = Number(params.get("page")) || 1;
  const data = await api("users" + query({ ...filters, page }));
  if (!alive() || pastEnd(data, "users", filters)) return;
  const reload = () => route();
  const update = changes => navigate("users", { ...filters, page: 1, ...changes });
  const totals = data.totals || {};
  const exportCSV = async event => {
    const items = await busy(event.currentTarget, "正在导出…", () => fetchAll("users", filters));
    download(`ccbox-users-${stamp()}.csv`, toCSV([["用户编号", "用户名", "状态", "授权到期", "设备数", "注册时间", "最近登录", "停用原因"],
      ...items.map(user => [user.id, user.username, USER_STATUS[user.status]?.[0] || user.status, fmtTime(user.expires), `${user.device_count}/${user.max_devices}`, fmtTime(user.created), fmtTime(user.last_login), user.disabled_reason])]), "text/csv");
  };
  const rows = data.items.map(user => h("tr", {},
    h("td", {}, h("div", { class: "primary-text" }, user.username), h("div", { class: "secondary-text mono" }, user.id.slice(0, 12))),
    h("td", {}, badge(USER_STATUS[user.status] || [user.status, ""])),
    h("td", {}, userExpiry(user)),
    h("td", {}, `${user.device_count} / ${user.max_devices}`),
    h("td", { title: fmtTime(user.created) }, fmtShort(user.created)),
    h("td", { title: fmtTime(user.last_login) }, fmtShort(user.last_login)),
    h("td", { class: "actions" }, h("button", { class: "btn ghost small", type: "button", onclick: () => userDialog(user.id, reload) }, "详情"))));
  const filtered = Object.values(filters).some(Boolean);
  view.replaceChildren(
    pageHead("用户管理", "线上账户与授权期限。密码只以哈希保存，后台无法查看或直接设置用户密码。"),
    h("section", { class: "stats", "aria-label": "用户统计" },
      stat("注册用户", totals.total, `近 30 天新增 ${fmtNumber(totals.new30)}`, "var(--brand)"),
      stat("授权有效", totals.active, `7 天内到期 ${fmtNumber(totals.expiring)}`, "var(--ok)"),
      stat("已到期", totals.expired, "可提醒续期", "var(--warn)"),
      stat("未授权", totals.none, "注册后尚未兑换", "var(--info)"),
      stat("已停用", totals.disabled, "停用后无法登录", "var(--bad)")),
    h("div", { class: "toolbar" },
      searchBox(filters.q, "用户名或用户编号", q => update({ q })),
      chips([["", "全部"], ["active", "有效"], ["expired", "已到期"], ["none", "未授权"], ["disabled", "已停用"]], filters.status, status => update({ status }), "状态"),
      h("span", { class: "spacer" }),
      h("button", { class: "btn", type: "button", onclick: exportCSV, disabled: !data.total }, icon("download"), "导出 CSV")),
    h("section", { class: "card" }, data.items.length
      ? [table(["用户", "状态", "授权到期", "设备", "注册时间", "最近登录", ""], rows), pager(data, next => navigate("users", { ...filters, page: next }))]
      : filtered ? emptyState("search", "没有匹配的用户", "调整筛选条件后重试。", h("button", { class: "btn", type: "button", onclick: () => navigate("users") }, "清除筛选"))
        : emptyState("users", "还没有注册用户", "用户在桌面应用中注册后会出现在这里。")),
  );
}

// A small form dialog: fields plus a required reason, posting to path.
function userActionDialog({ title, description, fields = [], reasonLabel = "原因", reasonRequired = true, confirm, danger, onSubmit }) {
  const reason = h("input", { id: "user-reason", type: "text", maxlength: 80, placeholder: "写入操作日志，例如：工单 1234" });
  const error = h("p", { class: "form-error", role: "alert", hidden: true });
  const submit = h("button", { class: `btn ${danger ? "danger-solid" : "primary"}`, type: "submit", form: "user-action-form" }, confirm);
  const dialog = openDialog({
    title, description,
    body: h("form", { id: "user-action-form", novalidate: true, style: "display:grid;gap:14px", onsubmit: async event => {
      event.preventDefault();
      error.hidden = true;
      if (reasonRequired && !reason.value.trim()) {
        error.textContent = `请填写${reasonLabel}`;
        error.hidden = false;
        return;
      }
      try {
        await busy(submit, "正在处理…", () => onSubmit(reason.value.trim()));
        dialog.close();
      } catch (failure) {
        if (failure.status === 401) return;
        error.textContent = failure.message;
        error.hidden = false;
      }
    } }, fields, h("div", { class: "field" }, h("label", { for: "user-reason" }, reasonRequired ? reasonLabel : `${reasonLabel}（可选）`), reason), error),
    footer: [h("button", { class: "btn", type: "button", onclick: () => dialog.close() }, "取消"), submit],
  });
  (fields[0]?.querySelector?.("input") || reason).focus();
}

function resetCodeDialog(result) {
  openDialog({
    title: "重置码已生成",
    description: `用户 ${result.user.username} · 有效至 ${fmtTime(result.expires)}`,
    body: [
      h("div", { class: "code-single" }, h("span", {}, result.code),
        h("button", { class: "btn small", type: "button", onclick: () => copyText(result.code) }, icon("copy"), "复制")),
      h("div", { class: "notice info" }, icon("info"), h("span", {}, "请通过可信渠道交给用户本人。用户在桌面应用登录页点击「忘记密码」，输入用户名、重置码和新密码。重置码只能使用一次，仅显示这一次。")),
    ],
    footer: [h("button", { class: "btn primary", type: "button", onclick: event => event.target.closest("dialog").close() }, "完成")],
  });
}

async function userDialog(id, onChange) {
  let data;
  try {
    data = await api("users/detail" + query({ id }));
  } catch (failure) {
    if (failure.status !== 401) toast(failure.message, "error");
    return;
  }
  const user = data.user;
  const refresh = () => {
    dialog.close();
    onChange?.();
    userDialog(id, onChange);
  };
  const devices = (user.devices || []).length
    ? table(["设备", "名称", "系统", "首次登录", "最近使用", ""], user.devices.map(device => h("tr", {},
      h("td", {}, deviceCell(device.id)),
      h("td", {}, device.name || h("span", { class: "muted" }, "—")),
      h("td", {}, device.platform || h("span", { class: "muted" }, "—")),
      h("td", { title: fmtTime(device.added) }, fmtShort(device.added)),
      h("td", { title: fmtTime(device.seen) }, fmtShort(device.seen)),
      h("td", { class: "actions" }, isOwner() && h("button", { class: "btn danger small", type: "button", onclick: () => userActionDialog({
        title: "解绑设备？", description: `设备 ${shortDevice(device.id)} 将退出登录并释放一个设备名额；已签发的离线授权最长 7 天后失效。`,
        reasonRequired: false, confirm: "解绑", danger: true,
        onSubmit: async reason => { await api("users/devices/remove", { id, device: device.id, reason }); toast("设备已解绑"); refresh(); },
      }) }, "解绑")))))
    : h("p", { class: "empty-mini" }, "当前没有登录的设备");
  const events = (user.events || []).length
    ? h("ul", { class: "list" }, user.events.map(event => h("li", {},
      h("div", {}, h("div", { class: "primary-text" }, EVENT_SOURCE[event.source] || event.source,
        event.seconds ? h("span", { class: "muted" }, ` ${event.seconds > 0 ? "+" : ""}${Math.round(event.seconds / 86400)} 天`) : null),
        h("div", { class: "secondary-text" }, `${fmtTime(event.time)} · 到期 ${fmtDate(event.expires)}${event.note ? ` · ${event.note}` : ""}${event.ref ? ` · ${event.ref}` : ""}`)))))
    : h("p", { class: "empty-mini" }, "还没有授权记录");
  const audit = (data.audit || []).length
    ? h("ul", { class: "list" }, data.audit.map(entry => h("li", {}, h("div", {},
      h("div", { class: "primary-text" }, AUDIT_ACTION[entry.action] || entry.action),
      h("div", { class: "secondary-text" }, `${fmtTime(entry.time)} · ${entry.detail || ""}`)))))
    : h("p", { class: "empty-mini" }, "没有相关的后台操作");
  const disabled = user.status === "disabled";
  const dialog = openDialog({
    title: user.username,
    description: `用户编号 ${user.id}`,
    wide: true,
    body: [
      h("dl", { class: "kv" },
        h("dt", {}, "状态"), h("dd", {}, badge(USER_STATUS[user.status] || [user.status, ""]), disabled && user.disabled_reason ? h("span", { class: "muted" }, ` ${user.disabled_reason}`) : null),
        h("dt", {}, "授权到期"), h("dd", {}, user.expires ? `${fmtTime(user.expires)}（${remaining(user.expires)}）` : "—"),
        h("dt", {}, "设备"), h("dd", {}, `${user.device_count} / ${user.max_devices} · 有效会话 ${user.sessions}`),
        h("dt", {}, "联系方式"), h("dd", {}, user.contact ? `${user.contact}（未验证）` : "未填写"),
        h("dt", {}, "注册时间"), h("dd", {}, fmtTime(user.created)),
        h("dt", {}, "最近登录"), h("dd", {}, fmtTime(user.last_login)),
        user.reset_pending ? [h("dt", {}, "重置码"), h("dd", {}, "已发放，尚未使用")] : null),
      h("h3", { class:"section-title" }, "服务与购买"),
      business.customer(data.customer),
      business.canEdit() && h("div",{class:"biz-actions"},
        h("button", {class:"btn small",type:"button",onclick:()=>{dialog.close();business.version(user.id)}}, "登记客户版本"),
        h("button", {class:"btn small",type:"button",onclick:()=>{dialog.close();business.fromCode({account:user.id})}}, "登记销售")),
      h("h3", { class: "section-title" }, "登录的设备"), devices,
      h("h3", { class: "section-title" }, "授权记录"), events,
      h("button",{class:"btn",type:"button",onclick:()=>{closeDialogs();navigate("sales",{q:id})}},"查看关联销售订单"),
      h("button",{class:"btn",type:"button",onclick:()=>copyText(id,"已复制用户 ID")},"复制用户 ID"),
      h("h3", { class: "section-title" }, "后台操作"), audit,
    ],
    footer: isOwner() && [
      h("button", { class: `btn left ${disabled ? "" : "danger"}`, type: "button", onclick: () => disabled
        ? userActionDialog({ title: "恢复此账户？", description: "恢复后用户可以重新登录。", reasonRequired: false, confirm: "恢复账户",
          onSubmit: async reason => { await api("users/enable", { id, reason }); toast("账户已恢复"); refresh(); } })
        : userActionDialog({ title: "停用此账户？", description: "所有设备立即退出登录，无法再登录或续签授权；已签发的离线授权最长 7 天后失效。", confirm: "停用账户", danger: true,
          onSubmit: async reason => { await api("users/disable", { id, reason }); toast("账户已停用"); refresh(); } }) },
        disabled ? "恢复账户" : "停用账户"),
      isOwner() && h("button", { class: "btn", type: "button", onclick: () => userActionDialog({
        title: "发放密码重置码", description: "生成一次性重置码，24 小时内有效。原密码在用户完成重置前仍然可用。", reasonRequired: false, confirm: "生成重置码",
        onSubmit: async reason => { const result = await api("users/reset", { id, reason }); resetCodeDialog(result); onChange?.(); },
      }) }, icon("lock"), "重置密码"),
      h("button", { class: "btn primary", type: "button", onclick: () => {
        const days = h("input", { id: "adjust-days", type: "number", min: -3650, max: 3650, step: 1, value: config.duration_days, required: true });
        userActionDialog({
          title: "调整授权期限", description: "正数延长、负数缩短；从当前到期时间（已到期则从现在）开始计算。",
          fields: [h("div", { class: "field" }, h("label", { for: "adjust-days" }, "天数"), days)], reasonLabel: "调整原因", confirm: "确认调整",
          onSubmit: async reason => {
            const value = Number(days.value);
            if (!Number.isInteger(value) || value === 0 || Math.abs(value) > 3650) throw new Error("天数需在 -3650 至 3650 之间且不为 0");
            await api("users/adjust", { id, days: value, reason });
            toast("授权期限已调整");
            refresh();
          },
        });
      } }, icon("renew"), "调整期限"),
    ],
  });
}

// --------------------------------------------------------------------- Audit


async function renderProducts(view, params, alive) {
  const { products, categories = [], bindings = {}, configured, recommended, paused, wechat_payments, mock_payments: sandbox } = await api("products");
  if (!alive()) return;
  const tab = params.get("tab") || "products";
  const name = p => p.name || ("CCBox · " + p.days + " 天授权");
  const type = p => ({ license: "软件授权", own: "自营商品", partner: "API 供货" }[p.kind] || "软件授权");
  const price = fen => (fen / 100).toFixed(2);
  const field = (label, control, hint) => h("div", { class: "field" }, h("label", { for: control.id }, label), control,
    hint && h("small", { class: "hint" }, hint));
  const input = (id, value, attrs) => h("input", { id, value, type: "text", ...attrs });
  const select = (id, value, list) => h("select", { id }, list.map(([key, label]) =>
    h("option", { value: key, selected: key === value }, label)));
  const button = (label, onclick, variant = "") => h("button", { type: "button", class: "btn " + variant, onclick }, label);
  function amount(el) {
    if (!/^\d{1,6}(?:\.\d{1,2})?$/.test(el.value.trim()) || Number(el.value) <= 0)
      throw new Error("请输入 0.01 至 999999.99 元，最多两位小数。");
    return Math.round(Number(el.value) * 100);
  }

  function editor(p, category = false, detail = null) {
    const source = bindings[p.id];
    const partner = p.kind === "partner";
    const title = input("shop-name", p.name || "", { maxlength: category ? 24 : 64,
      required: category || p.kind !== "license", placeholder: p.days ? name(p) : "请输入名称" });
    const rank = input("shop-rank", p.rank ?? 50, { type: "number", min: 0, max: 9999, required: true });
    const sale = select("product-sale", p.enabled ? "on" : "off", [["on", "上架"], ["off", "下架"]]);
    const group = select("shop-category", p.category || categories[0]?.id, categories.map(c => [c.id, c.name + (c.enabled ? "" : "（已隐藏）")]));
    const retail = input("product-price", p.price_fen ? price(p.price_fen) : "", { inputmode: "decimal", maxlength: 9, required: true });
    const description = h("textarea", { id: "shop-description", rows: 3, maxlength: 320 }, p.description || "");
    const selection = detail?.price_selection || {};
    const code = source?.spec.code || detail?.code;
    const race = input("shop-race", source?.spec.race || selection.race || "", { readonly: !!source });
    const sku = h("div", { class: "shop-options" });
    const quote = h("span", { role: "status" });
    const invalidate = () => { quote.textContent = ""; };
    race.oninput = invalidate;
    function option(key = "", value = "") {
      if (sku.childElementCount >= 12) return;
      const control = (label, text) => h("input", { type: "text", placeholder: label, "aria-label": label,
        maxlength: 128, required: true, value: String(text), readonly: !!source, oninput: invalidate });
      const row = h("div", {}, control("规格名", key), control("选项值", value),
        !source && button("移除", () => { row.remove(); invalidate(); }, "small"));
      sku.append(row);
      invalidate();
    }
    const initial = source?.spec.sku ?? selection.sku;
    if (initial && typeof initial === "object" && !Array.isArray(initial)) {
      for (const [key, value] of Object.entries(initial)) option(key, value);
    }
    const ceiling = input("shop-limit", source ? price(source.ceiling_fen) : "", { inputmode: "decimal", required: true });
    const spec = () => {
      const data = Object.create(null);
      for (const row of sku.children) {
        const [key, value] = Array.from(row.querySelectorAll("input"), el => el.value.trim());
        if (!key || !value || Object.hasOwn(data, key)) throw new Error("请填写规格和选项，规格名不能重复。");
        data[key] = value;
      }
      return { code, race: race.value.trim(), sku: data };
    };
    const check = button("核对库存与报价", async () => {
      quote.textContent = "";
      try {
        const result = await busy(check, "正在查询…", () => api("supplier", { action: "quote", spec: spec() }));
        quote.textContent = "库存 " + result.stock + " · 采购价 ¥" + price(result.cost_fen);
        if (!ceiling.value) ceiling.value = price(result.cost_fen);
      } catch (e) { quote.textContent = e.message; }
    });
    const error = h("p", { class: "form-error", role: "alert", hidden: true });
    const save = submitButton(category ? "保存分类" : "保存商品");
    save.setAttribute("form", "product-form");
    const form = h("form", { id: "product-form", class: "shop-editor", onsubmit: async event => {
      event.preventDefault();
      if (save.disabled) return;
      error.hidden = true;
      try {
        const payload = { id: p.id, revision: p.revision || 0, name: title.value.trim(), rank: Number(rank.value), enabled: sale.value === "on" };
        if (!category) Object.assign(payload, { kind: p.kind || "license", category: group.value, days: p.days,
          price_fen: amount(retail), description: description.value.trim().replace(/[\r\n\t]+/g, " ") });
        if (partner) payload.binding = { spec: spec(), ceiling_fen: amount(ceiling) };
        await busy(save, "保存中…", () => api(category ? "categories" : "products", payload));
        dialog.close();
        toast(category ? "分类已保存" : "商品已保存");
        if (tab === "supplier") navigate("products"); else route();
      } catch (e) { error.hidden = false; error.textContent = e.message; }
    } },
    field(category ? "分类名称" : "商品名称", title),
    !category && field("所属分类", group),
    !category && field("商品说明", description),
    partner && h("div", { class: "shop-source" }, h("strong", {}, "供货编码 · " + code),
      detail && h("details", {}, h("summary", {}, "查看上游规格与下单要求"), h("pre", {}, JSON.stringify({ config: detail.config, widget: detail.widget }, null, 2))),
      field("上游类别（无则留空）", race), sku,
      !source && h("div", { class: "field" }, button("添加规格", () => option(), "small"),
        h("small", { class: "hint" }, "例如规格名「时长」、选项值「月付」。每种规格单独建品，保存后不能更换。")),
      h("div", { class: "toolbar" }, check, quote),
      field("采购限价（元）", ceiling, "高于限价或缺货时暂停接受订单。限价不可高于售价。")),
    !category && field("售价（元）", retail),
    field("排序（数值小的靠前）", rank), field("展示状态", sale), error);
    const dialog = openDialog({ title: (p.id ? "编辑" : "新增") + (category ? "分类" : type(p)),
      description: category ? "下架分类将同时隐藏分类下全部商品。" : "售价变更仅适用于新订单，已有订单保留原价。",
      body: form, footer: [button("取消", () => dialog.close()), save], canClose: () => !save.disabled });
  }

  const actions = [];
  if (tab === "products") actions.push(button("新增自营商品", () => editor({ kind: "own" }), "primary"));
  if (tab === "categories") actions.push(button("新增分类", () => editor({}, true), "primary"));
  view.replaceChildren(pageHead("商品管理", "管理服务中心的分类、零售价与供货。在线收款暂未开放。", ...actions, button("刷新", () => route())),
    h("div", { class: "toolbar" }, chips([["products", "在库商品"], ["categories", "商品分类"], ["supplier", "API 供货"], ["orders", "商城订单"],["storefront","商城设置"]],
      tab, next => navigate("products", { tab: next }), "商城管理")));
  const cell = (...args) => h("td", {}, args);
  const sub = value => h("div", { class: "secondary-text mono" }, value);
  if (tab==="storefront") {
    const plan=select("shop-recommend",recommended||"ccbox-30d",products.filter(p=>p.kind==="license").map(p=>[p.id,name(p)]));
    const mode=select("shop-mode",paused?"off":"on",[["on",sandbox?"模拟支付与激活码":wechat_payments?"微信支付与激活码":"展示商品与激活码"],["off","暂停下单，保留激活码"]]);
    view.append(h("section",{class:"card"},field("推荐套餐",plan,"套餐下架后自动展示其他在售商品。"),
      field("营业模式",mode,wechat_payments?"微信扫码支付仅适用于 7 天和 30 天授权。暂停下单后，已生成的二维码仍可能付款，系统将继续核对。":"微信、支付宝均未启用。模拟交易仅在独立测试环境可用，不计入外部销售收入。"),
      button("保存商城设置",async()=>{try{await api("storefront",{recommended:plan.value,paused:mode.value==="off"});toast("商城设置已保存");route();}catch(e){toast(e.message,"error");}},"primary")));
    return;
  }
  if (tab === "categories") {
    view.append(table(["分类", "商品数", "排序", "状态", "操作"], categories.map(c => h("tr", {},
      cell(c.name), cell(products.filter(p => p.category === c.id).length), cell(c.rank),
      cell(badge(c.enabled ? ["展示中", "ok"] : ["已隐藏", ""])), cell(button("编辑", () => editor(c, true), "small"))))));
    return;
  }
  if (tab === "orders") {
    const q = params.get("q") || "", status = params.get("status") || "";
    const page = Math.max(1, Number(params.get("page")) || 1);
    const { orders, total, mock_payments, wechat_payments, stats } = await api("orders" + query({ q, status, offset: (page - 1) * 50 }));
    if (!alive()) return;
    const search = input("order-search", q, { type: "search", placeholder: "订单号、流水、账户 ID 或商品名", "aria-label": "查找订单" });
    if(stats && wechat_payments) view.append(h("div",{class:"stats"},
      stat("微信已收款","¥"+price(stats.sales_fen),stats.paid+" / "+stats.orders+" 笔订单"),
      stat("待核对",stats.unmatched,"含处理中与异常交易")));
    if(stats && mock_payments) view.append(h("div",{class:"stats"},
      stat("模拟成交","¥"+price(stats.sales_fen),stats.paid+" / "+stats.orders+" 笔订单"),
      stat("模拟净额","¥"+price(stats.sales_fen-stats.refund_fen),"已退 ¥"+price(stats.refund_fen)),
      stat("待审退款",stats.review,"仅限模拟订单"),stat("待核对",stats.unmatched,"含处理中与异常交易")));
    const refund = async (o,approve) => {
      if (!await confirmAction({ title: approve?"批准模拟退款？":"拒绝退款申请？", text: "申请金额 ¥"+price(o.payment.refund_fen)+"。批准后将扣回该笔剩余权益。已签发的离线授权按原期限失效。", confirm: approve?"确认退款":"确认拒绝" })) return;
      try {
        await api("orders/refund", { account: o.account, order: o.id,decision:approve?"approve":"deny" });
        toast(approve?"模拟退款已完成":"已拒绝退款");
        if (alive()) route();
      } catch (error) {
        if (error.status !== 401) toast(error.message, "error");
      }
    };
    const verify = async (o, action) => {
      const number = action === "refund" ? window.prompt("请输入商户退款单号，仅核销微信商户平台已完成的全额退款")?.trim() : "";
      if (action === "refund" && (!number || !await confirmAction({
        title: "核对已完成的全额退款？",
        text: "订单 " + o.id + "，¥" + price(o.product.price_fen) + "。核实后扣回此单未用时长，不会发起转账。已签发的离线授权按原期限失效。",
        confirm: "核实并登记"
      }))) return;
      try {
        await api("orders/verify", { account: o.account, order: o.id, action, number });
        toast(action === "refund" ? "已登记全额退款" : "已安排重新查单，请稍后刷新");
        if (alive()) route();
      } catch (error) { if (error.status !== 401) toast(error.message, "error"); }
    };
    const issueLabels = {query_failed:"对账查询失败",receipt_mismatch:"支付凭证不符",refund_check:"请核对商户退款记录",query_unresolved:"查单超时，请复核",close_unresolved:"关单超时，请复核"};
    const orderStates = { checking: ["支付核对中","warn"], discrepancy: ["对账异常","bad"], pending: ["待支付", "warn"], processing:["交付中","info"],paid: ["已支付", "ok"],review:["退款审核中","warn"],refunding:["退款中","info"],refunded: ["已退款", "info"],exception:["待人工复核","bad"], cancelled: ["已取消", ""], expired: ["已过期", ""] };
    view.append(h("form", { class: "toolbar", onsubmit: e => { e.preventDefault(); navigate("products", { tab, status, q: search.value.trim() }); } },
      h("div", { class: "search" }, icon("search"), search), submitButton("查找"),
      chips([["", "全部"], ...Object.entries(orderStates).map(([key, [label]]) => [key, label])], status, next => navigate("products", { tab, q, status: next }), "订单状态")),
      orders.length ? table(["订单号 / 创建时间", "商品", "下单金额", "账户 ID", "状态"], orders.map(o => h("tr", {},
        cell(o.id, sub(fmtTime(o.created)), o.payment && sub(o.payment.id)), cell(name(o.product)), cell("¥" + price(o.product.price_fen),
          o.payment && sub((o.payment.channel === "mock" ? "模拟支付" : o.payment.channel === "wechat" ? "微信支付" : o.payment.channel) + " · " + fmtTime(o.payment.paid_at)),
          o.payment?.refund_fen && sub("退款 ¥" + price(o.payment.refund_fen)),o.payment?.refunded_at && sub(fmtTime(o.payment.refunded_at))),
        cell(button(o.account.slice(0, 10) + "…", () => copyText(o.account, "已复制账户 ID"), "small")),
        cell(badge(orderStates[o.status] || [o.status, ""]),
          o.after_sale==="denied" && sub("退款未通过"),
          o.reconcile_issue && sub(issueLabels[o.reconcile_issue] || "请人工复核"),
          isOwner() && wechat_payments && (o.status === "checking" || (o.status === "paid" && o.payment?.channel === "wechat")) &&
            button("重新查单", () => verify(o,"recheck"), "small"),
          isOwner() && wechat_payments && o.status === "paid" && o.payment?.channel === "wechat" &&
            button("核销退款", () => verify(o,"refund"), "small"),
          isOwner() && mock_payments && o.status === "review" && o.payment?.channel === "mock" &&
            [button("批准退款", () => refund(o,true), "small"),button("拒绝",()=>refund(o,false),"small")])))) :
        emptyState("search", "暂无订单", "请检查搜索条件或稍后刷新。"),
      pager({ page, total, size: 50 }, next => navigate("products", { tab, q, status, page: next })));
    return;
  }
  if (tab === "supplier") {
    if (!configured) {
      view.append(emptyState("batches", "尚未配置供货接口", "在授权服务器配置 CCBOX_SUPPLY_APP_ID 和 CCBOX_SUPPLY_KEY_FILE，并在供货平台启用 API、添加服务器出口 IP 白名单。"));
      return;
    }
    const note = h("p", { role: "status" }, "仅查询与选品。导入不会向供应商下单。");
    const results = h("div", {});
    const connect = button("测试连接", async () => {
      try {
        const info = await busy(connect, "连接中…", () => api("supplier", { action: "connect" }));
        note.textContent = info.shopName + " · 余额 ¥" + info.balance;
      } catch (e) { note.textContent = e.message; }
    });
    const load = button("读取供货目录", async () => {
      try {
        const groups = await busy(load, "读取中…", () => api("supplier", { action: "items" }));
        const items = groups.flatMap(group => (group.children || []).map(item => ({ ...item, group: group.name }))).filter(item => item.code);
        const search = input("supply-search", "", { type: "search", placeholder: "筛选商品或编码", "aria-label": "筛选供货商品" });
        const rows = h("div", {});
        function display(page = 1) {
          const filtered = items.filter(i => [i.group, i.name, i.code].join(" ").toLowerCase().includes(search.value.trim().toLowerCase()));
          rows.replaceChildren(table(["上游分类", "商品", "对接编码", "操作"], filtered.slice((page - 1) * 50, page * 50).map(i =>
            h("tr", {}, cell(i.group), cell(i.name), cell(i.code), cell(button("选择规格", async e => {
              try {
                const d = await busy(e.currentTarget, "读取中…", () => api("supplier", { action: "detail", spec: { code: i.code } }));
                if (alive()) editor({ kind: "partner", name: d.name }, false, d);
              } catch (error) { toast(error.message, "error"); }
            }, "small"))))), pager({ page, size: 50, total: filtered.length }, display));
        }
        search.oninput = () => display();
        results.replaceChildren(h("div", { class: "toolbar" }, h("div", { class: "search" }, icon("search"), search)), rows);
        display();
      } catch (e) { note.textContent = e.message; }
    }, "primary");
    view.append(h("div", { class: "toolbar" }, load, connect, note), results);
    return;
  }
  const group = select("catalog-group", "", [["", "全部分类"], ...categories.map(c => [c.id, c.name])]);
  const search = input("product-search", "", { type: "search", placeholder: "商品名称或编码", "aria-label": "查找商品" });
  const list = h("div", {});
  function display() {
    const rows = products.filter(p => (!group.value || p.category === group.value) &&
      [name(p), p.id, bindings[p.id]?.spec.code].join(" ").toLowerCase().includes(search.value.trim().toLowerCase()));
    list.replaceChildren(table(["商品", "分类", "来源", "售价", "状态", "操作"], rows.map(p => {
      const c = categories.find(c => c.id === p.category);
      const state = !p.enabled ? ["已下架", ""] : c && !c.enabled ? ["分类已隐藏", "warn"] :
        p.kind === "partner" && !configured ? ["供货未配置", "warn"] : ["已上架", "ok"];
      return h("tr", {}, cell(h("strong", {}, name(p)), sub(p.id)), cell(c?.name || "—"), cell(type(p)),
        cell("¥" + price(p.price_fen)), cell(badge(state)), cell(button("编辑", () => editor(p), "small")));
    })));
  }
  group.onchange = search.oninput = display;
  view.append(h("div", { class: "toolbar" }, h("div", { class: "search" }, icon("search"), search), group), list);
  display();
}

async function renderUpdates(view, _params, alive) {
  view.append(pageHead("版本推送", "官网上架后，在这里选择何时通知桌面用户。"),
    h("p", { role: "status" }, "正在读取发布状态…"));
  const { publication, candidate, catalog_error: catalogError } = await api("updates");
  if (!alive()) return;

  const liveRelease = publication.release;
  const liveTag = liveRelease?.tag_name;
  const update = async (release, enabled) => {
    const tag = release.tag_name;
    const approved = await confirmAction({
      title: enabled ? `推送 CCBox ${tag}？` : `暂停 CCBox ${tag} 的推送？`,
      text: enabled ? "使用旧版本的用户会在下次检查时收到提醒，安装由用户确认。" : "暂停后，下次检查将停止提示该版本。已安装的用户不受影响。",
      confirm: enabled ? "开始推送" : "暂停推送",
      danger: !enabled,
    });
    if (!approved || !alive()) return;
    try {
      await api("updates", { enabled, version: tag.slice(1), revision: publication.revision });
      toast(enabled ? `已推送 ${tag}` : `已暂停 ${tag}`);
      if (alive()) route();
    } catch (error) {
      if (error.status !== 401) toast(error.message, "error");
      if (alive() && error.status === 409) route();
    }
  };
  const platformNames = { ".exe": "Windows x64", ".dmg": "macOS Apple Silicon", ".deb": "Linux amd64" };
  const platforms = release => release?.assets.filter(asset => asset.name !== "SHA256SUMS").map(asset => {
    const suffix = asset.name.slice(asset.name.lastIndexOf("."));
    return h("li", {}, h("span", {}, platformNames[suffix]), h("span", { class: "muted" },
      asset.manual || suffix === ".deb" ? "下载安装包" : "应用内升级"));
  });
  const currentCard = h("section", { class: "card update-panel", "aria-labelledby": "current-release-title" },
    h("h2", { id: "current-release-title" }, "客户端推送"),
    badge(publication.enabled ? ["推送中", "ok"] : ["未推送", "info"]),
    liveTag && h("p", { class: "primary-text" }, `CCBox ${liveTag}`),
    publication.changed && h("p", { class: "muted" }, `更新于 ${fmtTime(publication.changed)}`),
    publication.enabled && h("ul", { class: "list" }, platforms(liveRelease)),
    publication.enabled && h("button", { type: "button", class: "btn", onclick: () => update(liveRelease, false) }, "暂停推送"));
  const alreadyLive = publication.enabled && liveTag === candidate?.tag_name;
  const candidateCard = h("section", { class: "card update-panel", "aria-labelledby": "candidate-release-title" },
    h("h2", { id: "candidate-release-title" }, "官网最新发行"),
    candidate ? [
      h("p", { class: "primary-text" }, `CCBox ${candidate.tag_name}`),
      h("ul", { class: "list" }, platforms(candidate)),
      h("button", { type: "button", class: "btn primary", disabled: alreadyLive,
        onclick: () => update(candidate, true) }, alreadyLive ? "该版本已推送" : "推送此版本"),
    ] : h("p", { role: catalogError ? "status" : undefined }, catalogError || "官网暂未上架可推送的桌面安装包。"));
  view.replaceChildren(pageHead("版本推送", "官网上架后，在这里选择何时通知桌面用户。",
    h("button", { type: "button", class: "btn", onclick: route }, icon("refresh"), "刷新状态")),
    h("div", { class: "update-panels" }, currentCard, candidateCard));
}

async function renderSettings(view, _params, alive) {
  const data = await api("overview");
  if (!alive()) return;
  view.replaceChildren(
    pageHead("系统设置", "调整新设备试用时长，查看当前会话。"),
    h("section", {class:"card"},
      h("div", {class:"card-head"}, h("h2", {}, "新设备试用"),
        h("button", {type:"button",class:"btn",onclick:()=>trialDialog(data.trial_minutes, route)}, "调整试用时长")),
      h("div", {class:"card-body"}, h("strong", {}, data.trial_minutes + " 分钟"),
        h("p", {class:"muted"}, "仅影响之后首次启动成功的设备，已有试用的到期时间保持不变。"))),
    h("section", {class:"card"},
      h("div", {class:"card-head"}, h("h2", {}, "管理会话")),
      h("div", {class:"card-body"}, "当前账号 ", session.user,
        h("p", {class:"muted"}, "连续闲置 " + session.idle / 60 + " 分钟后需重新登录。"),
        h("a", {class:"btn",href:linkTo("audit")}, "查看操作日志"))));
}

async function renderAudit(view, params, alive) {
  const action = params.get("action") || "";
  const page = Number(params.get("page")) || 1;
  const filters=Object.fromEntries(params);
  const data = await api("audit" + query({...filters,action,page}));
  if (!alive() || pastEnd(data,"audit",filters)) return;
  const tone = { "login.failed": "bad", "codes.revoke": "bad", "batches.revoke": "bad", "codes.issue": "brand", "devices.transfer": "info", "devices.renew": "info",
    "users.disable": "bad", "users.enable": "ok", "users.adjust": "info", "users.device-remove": "warn", "users.reset": "warn" };
  const rows = data.items.map(entry => h("tr", {},
    h("td", { title: fmtTime(entry.time) }, fmtShort(entry.time)),
    h("td", {}, entry.actor || "—"),
    h("td", {}, badge([AUDIT_ACTION[entry.action] || entry.action, tone[entry.action] || ""])),
    h("td", { class: "mono wrap" }, entry.detail || h("span", { class: "muted" }, "—")),
    h("td", { class: "mono muted" }, entry.address || "—")));
  view.replaceChildren(
    pageHead("操作日志", "在最近 1 MiB 内检索最多 5000 条记录。日期按北京时间筛选，旧记录可能没有操作人。"),
    business.filterForm("audit",{},{
      actor:business.input("actor","操作人",{value:filters.actor}),
      q:business.input("q","对象或详情",{value:filters.q}),
      from:business.input("from","开始日期",{type:"date",value:filters.from}),
      to:business.input("to","结束日期",{type:"date",value:filters.to}),
      action:business.input("action","类型",{type:"hidden",value:action})
    }),
    h("div", { class: "toolbar" }, chips([["", "全部"], ["login", "登录"], ["users", "用户"], ["products", "商品"], ["codes", "激活码"], ["batches", "批次"], ["devices", "设备"], ["updates", "版本推送"],["business","经营"],["trial","试用"]], action, value => navigate("audit", { ...filters,page:1,action: value }), "操作类型")),
    h("section", { class: "card" }, data.items.length
      ? [table(["时间","操作人", "操作", "详情", "来源地址"], rows), pager(data, next => navigate("audit", { ...filters, page: next }))]
      : emptyState("audit", "暂无记录", "管理员操作会记录在这里。")),
  );
}

// ---------------------------------------------------------------------- Boot

async function boot() {
  try {
    const current = await api("session");
    if (!current.authenticated) {
      renderLogin();
      return;
    }
    session = current;
    config = { ...config, ...current };
    renderShell();
  } catch (error) {
    app.replaceChildren(h("main", { class: "login-solo" }, h("div", { class: "login-card" },
      h("h1", {}, "无法连接授权服务"), h("p", {}, error.message),
      h("button", { class: "btn primary", type: "button", onclick: boot }, "重试"))));
  }
}

window.addEventListener(legacy ? "hashchange" : "popstate", () => {
  if (session) route();
  else showLoginPath(false);
});
boot();
