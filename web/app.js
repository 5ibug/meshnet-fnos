// MeshNet fnOS 网页控制台（原生 JS）。数据来自 meshnet-fnos web 提供的 api/*，由它转发给 meshnet 后台服务。
// 安全约定：服务器数据一律用 textContent 写入页面；外部链接只允许 http(s)。
"use strict";

const $ = (s) => document.querySelector(s);

function h(tag, attrs, ...children) {
  const el = document.createElement(tag);
  for (const [k, v] of Object.entries(attrs || {})) {
    if (v == null || v === false) continue;
    if (k === "class") el.className = v;
    else if (k.startsWith("on")) el.addEventListener(k.slice(2), v);
    else el.setAttribute(k, v);
  }
  for (const c of children.flat()) {
    if (c == null || c === false) continue;
    el.append(c instanceof Node ? c : document.createTextNode(String(c)));
  }
  return el;
}

async function api(method, path, body) {
  const opts = { method, headers: { "X-MeshNet-Request": "1" }, credentials: "same-origin" };
  if (body !== undefined) {
    opts.headers["Content-Type"] = "application/json";
    opts.body = JSON.stringify(body);
  }
  const res = await fetch("api/" + path, opts);
  let data = null;
  try { data = await res.json(); } catch { /* 无内容 */ }
  if (!res.ok) throw new Error((data && data.error) || `请求失败（${res.status}）`);
  return data;
}

let toastTimer;
function toast(msg, isError) {
  const t = $("#toast");
  t.textContent = msg;
  t.classList.toggle("error", !!isError);
  t.classList.add("show");
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => t.classList.remove("show"), isError ? 5000 : 2000);
}

let busy = false;
async function act(fn, okMsg) {
  if (busy) return;
  busy = true;
  document.querySelectorAll("button.btn").forEach((b) => (b.disabled = true));
  try {
    await fn();
    if (okMsg) toast(okMsg);
  } catch (e) {
    toast(e.message, true);
  } finally {
    busy = false;
  }
  await refresh();
}

function safeURL(u) {
  try {
    const x = new URL(u);
    return x.protocol === "https:" || x.protocol === "http:" ? x.href : null;
  } catch { return null; }
}

const OS = { darwin: "macOS", windows: "Windows", linux: "Linux", ios: "iOS", android: "Android" };
const NAT = { none: "无（公网 IP）", easy: "锥型", hard: "对称型" };

function fmtBytes(n) {
  if (!n) return "0 B";
  const u = ["B", "KB", "MB", "GB", "TB"];
  let i = 0;
  while (n >= 1024 && i < u.length - 1) { n /= 1024; i++; }
  return (i ? n.toFixed(1) : n) + " " + u[i];
}

function validTime(t) {
  const d = new Date(t);
  return t && d.getFullYear() > 2000 ? d : null;
}

function fmtAgo(t) {
  const d = validTime(t);
  if (!d) return "";
  const s = (Date.now() - d) / 1000;
  if (s < 3600) return Math.max(1, Math.floor(s / 60)) + " 分钟前";
  if (s < 86400) return Math.floor(s / 3600) + " 小时前";
  return Math.floor(s / 86400) + " 天前";
}

function relaySummary(st) {
  if (!st.relay_connected) return "未连接（正在重连）";
  if (!st.relays || !st.relays.length) return "已连接";
  const lat = (r) => r.name + " " + (r.latency_ms > 0 ? Math.round(r.latency_ms) + "ms" : "测速中");
  const home = st.relays.find((r) => r.home);
  const others = st.relays.filter((r) => !r.home).map(lat);
  return "已连接，常驻 " + (home ? lat(home) : "") + (others.length ? "（" + others.join("，") + "）" : "");
}

// ---- 渲染 ----

let info = { admin: false, lan: [] };
let last = null;

function setPill(text, cls) {
  const p = $("#pill");
  p.textContent = text;
  p.className = "pill " + (cls || "");
}

function button(text, onclick, cls) {
  return h("button", { class: "btn " + (cls || ""), onclick, disabled: !info.admin || busy }, text);
}

function showNotice(title, text, actions) {
  $("#running").hidden = true;
  $("#notice").hidden = false;
  $("#notice-title").textContent = title;
  $("#notice-text").textContent = text || "";
  $("#notice-actions").replaceChildren(...(actions || []));
  $("#login-form").hidden = true;
  $("#auth").hidden = true;
}

const login = () => act(() => api("POST", "login", { server: $("#server").value }));
const up = () => act(() => api("POST", "up"), "正在连接…");
const down = () => act(() => api("POST", "down"), "已断开");
const logout = () => {
  if (!confirm("注销后这台 NAS 会从 MeshNet 网络中移除，需要重新登录才能再加入。确定注销吗？")) return;
  act(() => api("POST", "logout"), "已注销");
};

function render(st) {
  last = st;
  $("#readonly").hidden = info.admin;
  const panel = st.server && safeURL(st.server.replace(/\/+$/, "") + "/user/");
  $("#panel").hidden = !panel;
  if (panel) $("#panel").href = panel;
  $("#account").textContent = st.user ? `${st.user} · ${(st.server || "").replace(/^https?:\/\//, "")}` : "";

  // 新版本：fnOS 版通过安装新的应用包升级，不在这里自动安装
  const upd = st.update;
  $("#update").hidden = !upd;
  if (upd) {
    const link = safeURL(upd.page_url || (st.server || "") + "/#download");
    $("#update").replaceChildren(`MeshNet 有新版本 ${upd.version}（本机 ${st.version}）。请下载新版 fnOS 应用包，在应用中心手动安装即可升级。`,
      link ? h("a", { href: link, target: "_blank", rel: "noopener noreferrer" }, " 查看 ↗") : "");
  }

  const problems = [st.sync_error && "与服务器同步失败：" + st.sync_error, st.apply_error && "网络配置没有完全生效：" + st.apply_error].filter(Boolean);
  $("#problem").hidden = !problems.length || st.state === "service_down";
  $("#problem").textContent = problems.join("\n");

  switch (st.state) {
    case "service_down":
      setPill("后台服务未运行", "bad");
      showNotice("MeshNet 后台服务没有运行",
        (st.error || "") + "\n请在 fnOS 应用中心停止并重新启动 MeshNet；如果仍然不行，点右上角“日志”查看原因。");
      return;
    case "needs_login":
      setPill("未登录", "wait");
      showNotice("登录 MeshNet", "登录后这台 NAS 会加入你的 MeshNet 网络，其他设备可以用虚拟 IP 访问它。\n还没有账号可以在登录页面上注册。" + (st.error ? "\n\n上次失败：" + st.error : ""),
        [button("登录", login, "primary")]);
      $("#login-form").hidden = false;
      if (document.activeElement !== $("#server") && !$("#server").value) $("#server").value = st.server || "";
      $("#server").disabled = !info.admin;
      return;
    case "logging_in": {
      setPill("等待批准", "wait");
      showNotice("在浏览器中批准这台 NAS", "打开下面的授权页面，登录 MeshNet 账号后点“批准”。批准后这里会自动刷新。",
        [button("重新获取授权链接", login)]);
      const url = safeURL(st.auth_url);
      $("#auth").hidden = !url;
      if (url) {
        $("#auth-link").href = url;
        $("#auth-url").textContent = url;
        $("#auth-code").textContent = st.auth_code || "";
      }
      return;
    }
    case "stopped":
      setPill("已断开");
      showNotice("已断开连接", "这台 NAS 暂时离开了 MeshNet 网络，重新启动 NAS 后也不会自动连接，直到你点“连接”。",
        [button("连接", up, "primary"), button("注销", logout, "danger")]);
      return;
  }

  // running / starting
  const running = st.state === "running";
  setPill(running ? "已连接" : "连接中", running ? "on" : "wait");
  if (!running && !(st.self && st.self.ip)) {
    showNotice("正在连接…", st.error ? "上次失败：" + st.error + "\n客户端会自动重试。" : "", [button("断开", down)]);
    return;
  }
  $("#notice").hidden = true;
  $("#running").hidden = false;
  renderSelf(st);
  renderRoutes(st);
  renderPeers(st);
}

function renderSelf(st) {
  const self = st.self || {};
  $("#self-name").textContent = self.name || "本机";
  $("#self-ip").textContent = self.ip || "";
  $("#self-dns").textContent = st.dns_name || "";
  $("#self-actions").replaceChildren(button("断开", down), button("注销", logout, "danger"));
  const facts = [
    ["连接状态", st.state === "running" ? "已连接" : "连接中" + (st.error ? "：" + st.error : "")],
    ["中继", relaySummary(st)],
    ["NAT 类型", (NAT[st.nat] || st.nat || "检测中") + (st.ipv6 ? " · 支持 IPv6" : "")],
    ["端口映射", st.portmap || "无"],
    ["MagicDNS", st.magic_dns_error ? "未生效：" + st.magic_dns_error : (st.magic_dns || "")],
    ["上次同步", validTime(st.last_sync) ? fmtAgo(st.last_sync) : "—"],
    ["MeshNet 版本", st.version + (info.version ? ` · fnOS 应用 ${info.version}` : "")],
  ];
  $("#facts").replaceChildren(...facts.map(([k, v]) => h("div", null, h("dt", null, k), h("dd", null, v))));
}

let routesDirty = false;
function renderRoutes(st) {
  const approved = new Set(((st.self && st.self.routes) || []).map(String));
  const adv = st.advertise_routes || [];
  const box = $("#routes-state");
  if (!adv.length) {
    box.replaceChildren(h("span", { class: "muted" }, "没有转发任何网段。"));
  } else {
    const pending = adv.filter((r) => !approved.has(r));
    const panel = safeURL((st.server || "").replace(/\/+$/, "") + "/user/");
    box.replaceChildren(
      h("div", { class: "route-list" }, adv.map((r) => h("span", { class: "route " + (approved.has(r) ? "ok" : "wait") }, r + (approved.has(r) ? " · 已生效" : " · 等待批准")))),
      pending.length ? h("p", { class: "muted" }, "申请的网段需要在 MeshNet 网页控制台批准后才生效：",
        panel ? h("a", { href: panel, target: "_blank", rel: "noopener noreferrer" }, "去批准 ↗") : "") : "",
    );
  }
  const input = $("#routes-input");
  if (!routesDirty && document.activeElement !== input) input.value = adv.join(", ");
  if (document.activeElement !== $("#accept-routes")) $("#accept-routes").checked = !!st.accept_routes;
  input.disabled = $("#accept-routes").disabled = $("#routes-save").disabled = !info.admin;

  const lan = (info.lan || []).filter((r) => !adv.includes(r));
  $("#suggest").replaceChildren(...(lan.length && info.admin
    ? [h("span", { class: "muted" }, "这台 NAS 所在的局域网："), ...lan.map((r) => h("button", { class: "chip", title: "加入转发的网段", onclick: () => addRoute(r) }, "+ " + r))]
    : []));
}

function addRoute(r) {
  const input = $("#routes-input");
  const cur = input.value.split(/[\s,，]+/).filter(Boolean);
  if (!cur.includes(r)) cur.push(r);
  input.value = cur.join(", ");
  routesDirty = true;
}

$("#routes-input").addEventListener("input", () => (routesDirty = true));
$("#routes-save").addEventListener("click", () => {
  const routes = $("#routes-input").value.split(/[\s,，]+/).filter(Boolean);
  act(async () => {
    await api("POST", "prefs", { advertise_routes: routes, accept_routes: $("#accept-routes").checked });
    routesDirty = false;
  }, routes.length ? "已保存，等待在网页控制台批准" : "已保存");
});

function renderPeers(st) {
  const peers = st.peers || [];
  const online = peers.filter((p) => p.online).length;
  $("#peer-count").textContent = peers.length ? `${online} 台在线，共 ${peers.length} 台` : "";
  $("#peers-empty").hidden = peers.length > 0;
  $("#peers").replaceChildren(...peers.map((p) => {
    let via;
    if (!p.online) via = h("span", { class: "via" }, "离线" + (fmtAgo(p.last_seen) ? " · " + fmtAgo(p.last_seen) : ""));
    else if (p.path === "direct") via = h("span", { class: "via direct", title: p.addr || "" }, (p.idle ? "空闲 · " : "") + "直连" + (p.lan ? "（局域网）" : ""));
    else via = h("span", { class: p.idle ? "via" : "via relay" }, p.idle ? "空闲" : "中继");
    const routes = (p.routes || []).map((r) => r.prefix + (r.active ? "" : "（未使用" + (r.note ? "：" + r.note : "") + "）"));
    return h("tr", { class: p.online ? "" : "off" },
      h("td", { class: "name" }, h("div", null, p.name), h("div", { class: "dns" }, p.dns_name || ""), routes.length ? h("div", { class: "muted" }, "转发 " + routes.join("，")) : ""),
      h("td", { class: "ip" }, p.ip),
      h("td", null, OS[p.os] || p.os || ""),
      h("td", null, via),
      h("td", null, p.online && p.latency_ms > 0 ? Math.round(p.latency_ms) + " ms" : "—"),
      h("td", null, p.rx_bytes || p.tx_bytes ? `${fmtBytes(p.rx_bytes)} / ${fmtBytes(p.tx_bytes)}` : "—"),
    );
  }));
}

// ---- 日志 ----

async function loadLog() {
  try {
    const r = await api("GET", "log");
    $("#log-text").textContent = (r.lines || []).join("\n") || "（没有日志）";
    $("#log-text").scrollTop = $("#log-text").scrollHeight;
  } catch (e) {
    $("#log-text").textContent = e.message;
  }
}
$("#log-btn").addEventListener("click", () => { $("#log-dialog").showModal(); loadLog(); });
$("#log-refresh").addEventListener("click", loadLog);
$("#log-close").addEventListener("click", () => $("#log-dialog").close());

// ---- 刷新 ----

async function refresh() {
  try {
    render(await api("GET", "status"));
  } catch (e) {
    setPill("无法读取状态", "bad");
    showNotice("无法读取 MeshNet 状态", e.message);
  }
}

let timer;
function schedule() {
  clearTimeout(timer);
  const fast = last && (last.state === "logging_in" || last.state === "starting");
  timer = setTimeout(async () => {
    if (!document.hidden && !busy) await refresh();
    schedule();
  }, fast ? 1500 : 4000);
}
document.addEventListener("visibilitychange", () => { if (!document.hidden) refresh(); });

(async () => {
  try {
    info = await api("GET", "info");
  } catch (e) {
    showNotice("无法打开 MeshNet", e.message);
    return;
  }
  $("#log-btn").hidden = !info.admin;
  await refresh();
  schedule();
})();
