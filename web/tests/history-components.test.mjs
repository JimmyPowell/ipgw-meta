import assert from "node:assert/strict";
import { after, test } from "node:test";
import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { createServer } from "vite";

// Exercise the real TSX modules without a browser, campus requests or a build.
const vite = await createServer({
  configFile: false,
  server: { middlewareMode: true, hmr: false, watch: null },
  optimizeDeps: { noDiscovery: true },
  esbuild: { jsx: "automatic" },
});
after(() => vite.close());
const { HistoryView } = await vite.ssrLoadModule("/src/components/HistoryView.tsx");
const historyAccount = { id: "a", policy: { months: {} } };
const { initialView, retentionLabel } = await vite.ssrLoadModule("/src/lib/historyView.ts");
const component = async (name) => (await vite.ssrLoadModule("/src/components/" + name + ".tsx"))[name];
const render = (View, props) => renderToStaticMarkup(createElement(View, props));

test("recovery requires a resettable state and an inspected revision", async () => {
  const Card = await component("AuthRecoveryCard");
  const card = (state, revision) => render(Card, { recovery: { state, revision } });
  for (const state of ["missing", "corrupt"]) {
    assert.match(card(state, "current"), /重置本机授权/);
    assert.doesNotMatch(card(state), /重置本机授权/);
  }
  const blocked = card("unavailable", "current");
  assert.match(blocked, /刷新授权状态/);
  assert.doesNotMatch(blocked, /重置/);
});

test("temporary storage is recoverable, busy reads and cleanup warnings stay distinct", async () => {
  const Notice = await component("StorageNotice");
  const notice = (vault) => render(Notice, { vault });
  assert.match(notice({ storage: "temporary" }), /重试存储/);
  const combined = notice({ storage: "temporary", readError: "存储繁忙", warning: "无法访问" });
  assert.match(combined, /无法访问<\/p><p role="alert" class="text-destructive">存储繁忙/);
  const busy = notice({ storage: "ready", readError: "存储繁忙" });
  assert.match(busy, /重试读取/);
  assert.doesNotMatch(busy, /重试存储/);
  const ready = notice({ storage: "ready", warning: "清理失败" });
  assert.match(ready, /清理失败/);
  assert.doesNotMatch(ready, /重试存储/);
});

test("history settings wait for the index and keep the account visible during a busy retry", async () => {
  const HistorySettings = await component("HistorySettings");
  const base = { accounts: {}, list: [], loading: true, bytes: 0 };
  const view = (vault) => render(HistorySettings, { vault, profiles: [] });
  assert.match(view(base), /正在读取本地历史/);
  assert.doesNotMatch(view(base), /暂无可管理的账号/);
  const account = { id: "a", user: "sample", profiles: ["profile"], count: 6, policy: { months: {}, hours: 6 } };
  const busy = view({ ...base, accounts: { a: account }, list: [account], readError: "存储繁忙" });
  assert.match(busy, /重试读取/);
  assert.match(busy, /已保存 6 条/);
  assert.match(busy, /流量对比/);
  const temporary = view({ ...base, accounts: { a: account }, list: [account], storage: "temporary" });
  assert.match(temporary, /仅当前窗口/);
  assert.match(temporary, /<button class="v-btn">导出 ZIP<\/button>/);
  assert.doesNotMatch(temporary, /管理数据|清空全部|导入 ZIP/);
  assert.match(temporary, /<button(?=[^>]*aria-label="全部持久保存")[^>]*disabled/);
  assert.match(temporary, /<button(?=[^>]*aria-label="自动同步")[^>]*disabled/);
  account.policy = { ...account.policy, auto: true, pause: "paused", pause_reason: "lock_unavailable", profile: "profile" };
  const locked = render(HistorySettings, {
    vault: { ...base, accounts: { a: account }, list: [account], storage: "ready" },
    profiles: [{ name: "profile", username: "sample", credential: { provider: "env" }, purpose: "password" }],
  });
  assert.match(locked, /自动同步未能启动/);
  assert.match(locked, /重试同步/);
});

test("payment chart keeps uncovered months empty and zeroes have no bar markers", async () => {
  const SeriesChart = await component("SeriesChart");
  const points = [7, 0, 0, 8].map((value, i) => ({
    key: String(i), date: "2026-0" + (i + 1), value, count: value ? 1 : 0, unknown: i === 2,
  }));
  const chart = (line) => render(SeriesChart, { points, money: true, line, scroll: {} });
  assert.doesNotMatch(chart(false), /<circle/);
  assert.match(chart(false), /2026-03，未覆盖/);
  assert.equal(chart(true).match(/<circle/g)?.length, 3);
});

test("plain LAN login explains disabled secrets and the profile form asks for fresh input", async () => {
  const Login = await component("OneTimeLoginDialog");
  const props = { open: true, mode: "password", canSaveSecret: false };
  assert.match(render(Login, props), /HTTPS 或本机回环地址/);
  const blocked = render(Login, { ...props, allowModeSwitch: true });
  assert.equal(blocked.match(/<button[^>]+disabled=""[^>]+disabled:opacity-50[^>]*>(密码|IPGW Key)<\/button>/g)?.length, 2);
  assert.match(blocked, /<input[^>]*disabled:opacity-50[^>]*disabled=""/);
  assert.doesNotMatch(render(Login, { ...props, canSaveSecret: true }), /HTTPS 或本机回环地址/);
  const Edit = await component("ProfileEditDialog");
  const form = render(Edit, { open: true, interfaces: [], profile: null, runtimeMode: "desktop", secureTransport: true });
  assert.match(form, /autocomplete="new-password"/i);
});

test("imported gateway records on mobile and desktop agree about missing duration", async () => {
  const row = {
    key: "sample", at: "2026-03-01T12:30", date: "2026-03-01", value: 0, source: "gateway", imported: true,
  };
  const view = { ...initialView, collapsed: { usage: true } };
  const usage = { details: { total: 1, records: [row] } };
  const html = render(HistoryView, { x: historyAccount, vault: {}, view, memory: { usage } });
  const article = html.match(/<article[\s\S]*?<\/article>/)?.[0];
  const table = html.match(/<tbody[\s\S]*?<\/tbody>/)?.[0];
  assert.match(article, / · 导入/);
  assert.match(article, /<span>—<\/span>/);
  assert.match(table, / · 导入/);
  assert.match(table, /<td>—<\/td>/);
});

test("reset sends only the inspected revision and explicit confirmation", async (t) => {
  const { api } = await vite.ssrLoadModule("/src/lib/api.ts");
  t.mock.method(globalThis, "fetch", async (path, options) => {
    assert.equal(path, "/api/v1/profiles/purpose/reset");
    assert.equal(options.method, "POST");
    assert.deepEqual(JSON.parse(options.body), { revision: "current", confirm: true });
    return Response.json({ ok: true, data: { reset: true } });
  });
  assert.deepEqual(await api.resetProfilePurposes("current"), { reset: true });
});

test("history downloads reuse API errors, same-origin headers and current window", async (t) => {
  const state = await vite.ssrLoadModule("/src/lib/api.ts");
  const { download } = await vite.ssrLoadModule("/src/lib/vault.ts");
  const windowID = state.historyWindow;
  t.mock.method(globalThis, "fetch", async (path, options) => {
    assert.equal(path, "/api/v1/account/history/export");
    assert.equal(options.credentials, "same-origin");
    assert.equal(options.headers["X-History-Window"], windowID);
    return Response.json({ ok: false, error: { code: "storage_busy", message: "服务繁忙", retryable: true } }, { status: 503 });
  });
  for (const action of ["archive", "csv", "redacted"]) {
    await assert.rejects(download({ id: "a" }, action), {
      code: "storage_busy", message: "服务繁忙", retryable: true, status: 503,
    });
  }
  assert.equal(state.historyWindow, windowID);
});

test("expired downloads rotate once and stale replies cannot affect a new session", async (t) => {
  const state = await vite.ssrLoadModule("/src/lib/api.ts");
  const { download } = await vite.ssrLoadModule("/src/lib/vault.ts");
  const previousWindow = globalThis.window;
  globalThis.window = new EventTarget();
  t.after(() => {
    if (previousWindow === undefined) delete globalThis.window;
    else globalThis.window = previousWindow;
  });
  let ended = 0;
  window.addEventListener("ipgw-session-ended", () => ended++);
  const unauthorized = () => Response.json({ ok: false, error: { code: "unauthorized" } }, { status: 401 });
  let respond;
  t.mock.method(globalThis, "fetch", async (url, options) => {
    if (url.endsWith("/auth/session")) {
      return Response.json({ ok: true, data: { authenticated: options.method === "POST" } });
    }
    if (url === "/late") return new Promise((resolve) => { respond = resolve; });
    return unauthorized();
  });
  const initial = state.historyWindow;
  const late = state.request("/late");
  await assert.rejects(download({ id: "a" }, "archive"), { status: 401, code: "unauthorized" });
  assert.equal(ended, 1);
  const expired = state.historyWindow;
  assert.notEqual(expired, initial);
  await state.api.loginSession("");
  const renewed = state.historyWindow;
  assert.notEqual(renewed, expired);
  respond(unauthorized());
  await assert.rejects(late, { code: "session_changed" });
  assert.equal(ended, 1);
  assert.equal(state.historyWindow, renewed);
  const staleFile = state.requestBlob("/late", {});
  await state.api.logoutSession();
  assert.notEqual(state.historyWindow, renewed);
  respond(new Response(new Blob([])));
  await assert.rejects(staleFile, { code: "session_changed" });
});

test("profiles default to local interactive input on web and password on desktop", async () => {
  const Edit = await component("ProfileEditDialog");
  const options = {open:true,interfaces:[],profile:null,secureTransport:true,first:true};
  for (const runtimeMode of ["local_web","docker"]) {
    const form=render(Edit,{...options,runtimeMode});
    assert.match(form,/不保存密码或 Key/);
    assert.doesNotMatch(form,/autocomplete="new-password"/i);
  }
  const desktop=render(Edit,{...options,runtimeMode:"desktop"});
  assert.match(desktop,/忘记密码/);
  assert.match(desktop,/pass.neu.edu.cn/);
  const editing=render(Edit,{...options,runtimeMode:"desktop",profile:{name:"campus",username:"sample",credential:{provider:"file",reference:"private"},purpose:"key"}});
  assert.match(editing,/获取 IPGW Key/);
  assert.match(editing,/保留当前引用/);
  assert.doesNotMatch(editing,/autocomplete="new-password"/i);
});

test("history scopes distinguish temporary data, unlimited storage and natural months", () => {
  assert.equal(retentionLabel(undefined), "仅本窗口");
  assert.equal(retentionLabel(0), "永久保存");
  for (const n of [3, 6, 12, 24, 36, 48])
    assert.equal(retentionLabel(n), `最近 ${n} 个自然月（含本月）`);
});

test("partial records depend on list coverage even when charts are collapsed", async () => {
  const renderList = (coverage) => render(HistoryView, {
    x: historyAccount, vault: {}, view: {...initialView, collapsed:{usage:true}},
    memory: { usage: {details:{total:530, records:[], coverage}} }
  });
  assert.match(renderList({complete:false, updated:123}), /部分记录/);
  assert.doesNotMatch(renderList({complete:true}), /部分记录/);
  assert.doesNotMatch(renderList(undefined), /部分记录/);
});

test("history page counter stays fixed through three digits and grows for longer totals", async () => {
  const view = { ...initialView, collapsed: { usage: true } };
  const cases = [
    [1, 1, 9], [1, 5, 9], [9, 30, 9], [10, 30, 9], [99, 300, 9],
    [100, 300, 9], [999, 999, 9], [1, 1000, 11], [1000, 1000, 11],
  ];
  for (const [page, pages, width] of cases) {
    const usage = { filter: { kind: "usage", size: 10, page }, details: { total: pages * 10, records: [] } };
    const html = render(HistoryView, { x: historyAccount, vault: {}, view, memory: { usage } });
    const counter = html.match(/<span[^>]*>\d+ \/ \d+<\/span>/)?.[0] ?? "";
    assert.ok(counter.includes(">" + page + " / " + pages + "</span>"), counter);
    assert.match(counter, /tabular-nums/);
    assert.ok(counter.includes("min-width:" + width + "ch"), counter);
  }
});

test("directory badge distinguishes first use, invalid permissions and write errors", async () => {
  const Directory = await component("ConfigDirectoryBadge");
  const badge = (state, writable) => render(Directory, {
    info: { data_directory_state: state, data_writable: writable },
  });
  const firstUse = badge("uninitialized", false);
  assert.match(firstUse, /配置目录尚未初始化/);
  assert.match(firstUse, /text-muted-foreground/);
  assert.doesNotMatch(firstUse, /text-red/);
  assert.match(badge("invalid", false), /text-red[^>]*>配置目录权限异常/);
  for (const state of ["ready", undefined]) {
    assert.match(badge(state, true), /text-emerald[^>]*>配置目录可写/);
    assert.match(badge(state, false), /text-red[^>]*>目录不可写/);
  }
  assert.match(badge("unavailable", false), /text-red[^>]*>目录不可写/);
});

test("local notes use short labels and previews offer neither release pages nor history", async () => {
  const Modal = await component("WhatsNewModal");
  const view = (preview, configured = false, version = "ui-v0.2.2-beta") => render(Modal, { open: true, configured, preview,
    changelog: {mode: "existing", current_version: version, releases:[]},
    onSettings: () => {}, onLoadAll: () => {}, onClose: () => {} });
  const live = view(undefined);
  for (const item of ["本版新内容", ">改进</span>", ">修复</span>", "IPGW-Meta 官网", "ipgw-meta.unbalancedcat.cn",
    "复制网址", "自动跳转到新站", "背景粒子", "官网在线体验", "首次点击搜索", "查看历史版本", "前往设置"]) {
    assert.ok(live.includes(item), item);
  }
  assert.doesNotMatch(live, /新功能/);
  const count = live.match(/<li\b/g)?.length;
  assert.ok(count >= 4 && count <= 6);
  assert.match(live, /href="https:\/\/github.com\/UnbalancedCat\/ipgw-meta\/releases\/tag\/ui-v0\.2\.2-beta"/);
  for (const version of ["dev", "dev-local", "0.1.23-beta · dev · abcdef12", "ui-v0.2.0-dev", "ui-v0.2.0/path"]) {
    assert.doesNotMatch(view(undefined, true, version), /\/releases\/tag\//);
  }
  assert.doesNotMatch(view(undefined, true), /前往设置/);
  assert.match(view("fresh"), /校园网未连接/);
  assert.match(view("billing"), /保存和同步账单历史/);
  assert.match(view("upgrade"), /ipgw-meta\.unbalancedcat\.cn/);
  for (const mode of ["fresh","billing","upgrade","startup"]) {
    assert.doesNotMatch(view(mode), /查看历史版本|\/releases\/tag\//);
  }
});
