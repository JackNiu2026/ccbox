// The owner and startup file accounts can be inspected here, never edited.
export function securityUI({h, api, toast, table, pager, stat, pageHead, openDialog, fmtTime, route, session}) {
  const roles = {
    owner: ["管理员", "管理全部业务、登录安全和后台账号"],
    viewer: ["只读", "查看数据分析"],
    support: ["客服", "查询用户、授权与订单，记录到期跟进"],
    operations: ["运营", "处理客服事项，管理商品、发码、登记订单和查看数据分析"],
    publisher: ["发布", "查看、发布和暂停桌面版本更新"],
  };
  const events = {
    login: ["登录成功", "ok"], "login.failed": ["登录失败", "warn"],
    "login.blocked": ["触发登录限制", "bad"], logout: ["退出登录", ""],
    "security.revoke": ["撤销会话", "info"],
  };
  const btn = (text, onclick, kind = "") => h("button", {class: "btn " + kind, type: "button", onclick}, text);
  const badge = (text, kind) => h("span", {class: "badge " + kind}, text);
  const panel = (title, ...body) => h("section", {class: "card biz-panel"}, h("h2", {}, title), ...body);
  const row = (...cells) => h("tr", {}, cells.map(cell => h("td", {}, cell)));
  const field = (label, control, hint) => h("label", {class: "field"}, label, control, hint && h("span", {class: "hint"}, hint));
  const note = text => h("p", {class: "biz-note"}, text);

  function paged(headers, items, render) {
    const box = h("div"), size = 10;
    const draw = page => {
      const start = (page - 1) * size;
      box.replaceChildren(table(headers, items.slice(start, start + size).map(render)));
      if (items.length > size) box.append(pager({page, size, total: items.length}, draw));
    };
    draw(1);
    return box;
  }

  function edit(title, description, fields, confirm, save, danger = false) {
    const error = h("div", {class: "form-error", role: "alert"});
    const submit = h("button", {type: "submit", class: "btn " + (danger ? "danger-solid" : "primary")}, confirm);
    const body = h("form", {class: "biz-form", onsubmit: async event => {
      event.preventDefault();
      if (submit.disabled) return;
      submit.disabled = true;
      try {
        await save();
        dialog.close();
        toast("操作已完成");
        route();
      } catch (failure) {
        error.textContent = failure.message;
      } finally {
        submit.disabled = false;
      }
    }}, fields, error, h("div", {class: "head-actions"},
      btn("取消", () => { if (!submit.disabled) dialog.close(); }), submit));
    const dialog = openDialog({title, description, body, canClose: () => !submit.disabled});
  }

  function operatorDialog(action, account) {
    const create = action === "create";
    const title = {create: "新增后台账号", role: "变更角色", reset: "重置密码", disable: "停用账号", enable: "启用账号"}[action];
    const description = create ? "仅用于登录管理中心。保存后，账号名称不能修改。" :
      account.user + (action === "enable" ? " 将恢复登录权限。" : " 的所有现有会话将立即失效。");
    const fields = [];
    let user, role, password, repeat;
    if (create) {
      user = h("input", {type: "text", autocomplete: "off", required: true, maxlength: 64, spellcheck: "false"});
      fields.push(field("账号", user, "区分大小写，不能包含空格，最长 64 字节。"));
    }
    if (create || action === "role") {
      const hint = note(roles[account?.role || "viewer"][1]);
      role = h("select", {onchange: () => { hint.textContent = roles[role.value][1]; }},
        Object.keys(roles).filter(key => key !== "owner").map(key =>
          h("option", {value: key, selected: key === account?.role}, roles[key][0])));
      fields.push(field("角色", role), hint);
    }
    if (create || action === "reset") {
      const attrs = {type: "password", required: true, minlength: 12, autocomplete: "new-password"};
      password = h("input", attrs);
      repeat = h("input", attrs);
      fields.push(field("新密码", password, "至少 12 个字符，最多 1024 字节。"), field("确认新密码", repeat));
    }
    edit(title, description, fields, title, async () => {
      const payload = {action, user: create ? user.value.trim() : account.user};
      if (role) {
        if (role.value === account?.role) throw new Error("请选择不同的角色。");
        payload.role = role.value;
      }
      if (password) {
        if (password.value !== repeat.value) throw new Error("两次输入的密码不一致。");
        payload.password = password.value;
      }
      await api("operators", payload);
    }, action === "disable");
  }

  async function permissions(view, params, alive) {
    const {items} = await api("operators");
    if (!alive()) return;
    const managed = items.filter(item => item.source === "managed");
    const disabled = managed.filter(item => item.disabled).length;
    const actions = item => item.source !== "managed" ? h("span", {class: "muted"}, "服务端管理") :
      h("div", {class: "biz-actions"},
        btn("变更角色", () => operatorDialog("role", item), "small"),
        btn("重置密码", () => operatorDialog("reset", item), "small"),
        item.disabled ? btn("启用", () => operatorDialog("enable", item), "small") :
          btn("停用", () => operatorDialog("disable", item), "small danger"));
    view.append(pageHead("权限管理", "管理员和文件账号由服务端配置。变更角色、重置密码或停用账号会结束该账号的所有会话。",
      btn("刷新", route), btn("新增后台账号", () => operatorDialog("create"), "primary")),
      h("div", {class: "stats"}, stat("已启用账号", items.length - disabled, "含管理员和文件账号"),
        stat("后台创建", managed.length, "可在此管理"), stat("已停用", disabled, "无法登录管理中心")),
      panel("后台账号", paged(["账号", "角色", "来源", "状态", "在线会话", "操作"], items, item =>
        row(h("strong", {}, item.user), roles[item.role][0], {owner: "主账号", file: "配置文件", managed: "后台创建"}[item.source],
          item.disabled ? badge("已停用", "bad") : badge("已启用", "ok"), item.sessions, actions(item)))),
      panel("角色权限", h("ul", {class: "list"}, Object.values(roles).map(([name, detail]) =>
        h("li", {}, h("strong", {}, name), h("span", {class: "muted"}, detail))))));
  }

  function policyDialog(policy) {
    const number = (value, min, max) => h("input", {type: "number", required: true, value, min, max, step: 1});
    const idle = number(policy.idle_minutes || 45, 5, 240);
    const mode = h("select", {onchange: syncIdle},
      h("option", {value: "off", selected: !policy.idle_minutes}, "关闭"),
      h("option", {value: "on", selected: !!policy.idle_minutes}, "开启"));
    const minutes = field("闲置退出时间（分钟）", idle, "可设置 5 至 240 分钟。");
    function syncIdle() {
      idle.disabled = mode.value === "off";
      minutes.hidden = idle.disabled;
    }
    syncIdle();
    const limit = number(policy.max_failures, 3, 20);
    edit("调整登录策略", "适用于全部后台账号。缩短闲置时间可能使其他会话立即过期。",
      [field("闲置自动退出", mode, "关闭后不因闲置退出，单次登录最长 7 天。"), minutes,
        field("同一来源 15 分钟内的登录失败上限", limit, "可设置 3 至 20 次，达到上限后暂时限制登录。")],
      "保存策略", async () => {
        const saved = await api("security", {idle_minutes: idle.disabled ? 0 : Number(idle.value), max_failures: Number(limit.value)});
        const current = session();
        if (!current) return;
        current.idle = saved.idle_minutes * 60;
        current.max_failures = saved.max_failures;
        const label = document.querySelector(".side-foot .session-text");
        if (label) label.textContent = saved.idle_minutes ? "闲置 " + saved.idle_minutes + " 分钟后退出" : "闲置退出已关闭";
      });
  }

  async function security(view, params, alive) {
    const {policy, sessions, events: recent, read_only} = await api("security");
    if (!alive()) return;
    const revoke = item => edit("撤销会话", "将结束 " + item.user + " 在 " + item.address + " 的本次登录。",
      [note("登录时间 " + fmtTime(item.started) + " · 最近活动 " + fmtTime(item.seen))], "确认撤销",
      () => api("security/revoke", {id: item.id}), true);
    const failed = recent.filter(item => item.action === "login.failed").length;
    const blocked = recent.filter(item => item.action === "login.blocked").length;
    view.append(pageHead("安全设置", "查看后台登录记录，结束不再使用的会话。", btn("刷新", route),
      !read_only && btn("调整登录策略", () => policyDialog(policy), "primary")),
      h("div", {class: "stats"}, stat("在线会话", sessions.length, "包含当前会话"),
        stat("闲置退出", policy.idle_minutes ? policy.idle_minutes + " 分钟" : "已关闭", policy.idle_minutes ? "后台请求会续期" : "单次登录最长 7 天"),
        stat("失败上限", policy.max_failures + " 次", "同一来源 · 每 15 分钟"),
        stat("近期登录失败", failed, "触发限制 " + blocked + " 次 · 见下方记录", failed ? "var(--warn)" : undefined)),
      panel("在线会话", read_only && h("p", {class: "notice"}, "无法读取安全配置，暂用 45 分钟闲置退出策略，后台创建的账号已停用。请检查服务端配置。"),
        paged(["账号", "角色", "登录来源", "登录时间", "最近活动", "操作"], sessions, item =>
          row(item.user, roles[item.role][0], item.address, fmtTime(item.started), fmtTime(item.seen),
            item.current ? badge("当前会话", "ok") : btn("撤销", () => revoke(item), "small danger")))),
      panel("登录记录", note("从最近 500 条操作日志中显示最多 50 条登录、安全限制和退出记录。"),
        recent.length ? paged(["时间", "事件", "账号", "来源", "撤销对象"], recent, item =>
          row(fmtTime(item.time), badge(...events[item.action]), item.actor || "—", item.address || "—",
            item.action === "security.revoke" ? item.detail : "—")) : note("暂无登录记录。")));
  }

  return {permissions, security};
}
