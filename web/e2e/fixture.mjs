import { test as base, expect } from "@playwright/test";
import { readdirSync, readFileSync } from "node:fs";
import { gzipSync } from "node:zlib";

// No test server, campus access, stored sessions or real account fixtures.
// Intercept even non-API requests; all scripts are the actual production files.
const origin = "http://127.0.0.1:19234";
const dist = new URL("../../internal/webui/dist/", import.meta.url);
const assets = new Map(
  readdirSync(new URL("assets/", dist)).map((name) => ["/assets/" + name, new URL("assets/" + name, dist)]),
);
const sizes = new Map(
  [...assets]
    .filter(([path]) => path.endsWith(".js"))
    .map(([path, file]) => {
      const data = readFileSync(file);
      return [path, { bytes: data.length, gzip: gzipSync(data).length }];
    }),
);
const total = (paths) => [...new Set(paths)].reduce((sum, path) => sum + (sizes.get(path)?.gzip ?? 0), 0);
const baseGzip = 203109; // 9b655645, Node 24, gzipSync defaults.

export function checkBudget(files, mode) {
  const all = total(sizes.keys());
  const initial = total(files);
  console.log(mode, { initial, all });
  expect(initial).toBeGreaterThan(0);
  expect(initial).toBeLessThanOrEqual(baseGzip * 0.85);
  expect(all).toBeLessThanOrEqual(baseGzip * 1.05);
  expect(Math.max(...[...sizes.values()].map((s) => s.bytes))).toBeLessThanOrEqual(500000);
  expect(files.some((f) => /\/(history|system|LogsPage|management|SnapshotTool)-/.test(f))).toBe(false);
}

export const test = base.extend({
  app: async ({ page }, use) => {
    const files = [],
      operations = [],
      problems = [];
    const options = { mode: "read", desktop: false, accounts: [], authenticated: true };
    const button = (name) => page.getByRole("button", { name, exact: true }).first();
    const navigate = async (name, content) => {
      await button(name).click();
      await expect(page.locator("main")).toContainText(content);
    };
    page.on("pageerror", (error) => problems.push(error.name + " " + error.message.slice(0, 140)));
    await page.addInitScript(() => {
      window.streams = [];
      window.EventSource = class extends EventTarget {
        constructor() {
          super();
          window.streams.push(this);
        }
        close() {
          this.closed = true;
        }
      };
    });
    const emit = (type, data) =>
      page.evaluate(
        ([name, data]) => {
          for (const stream of window.streams)
            if (!stream.closed)
              stream.dispatchEvent(new MessageEvent(name, { data: JSON.stringify({ data }) }));
        },
        [type, data],
      );
    await page.route("**/*", async (route) => {
      const request = route.request();
      const { pathname, origin: target } = new URL(request.url());
      if (origin !== target) {
        problems.push("external request");
        return route.abort();
      }
      if (pathname === "/" || pathname === "/tray")
        return route.fulfill({ body: readFileSync(new URL("index.html", dist)), contentType: "text/html" });
      if (pathname === "/logo.png" || pathname === "/logo-offline.png") {
        return route.fulfill({ body: readFileSync(new URL(pathname.slice(1), dist)), contentType: "image/png" });
      }
      if (assets.has(pathname)) {
        if (sizes.has(pathname)) files.push(pathname);
        if (await options.block?.(pathname)) return route.abort("failed");
        return route.fulfill({
          body: readFileSync(assets.get(pathname)),
          contentType: pathname.endsWith(".js")
            ? "text/javascript"
            : pathname.endsWith(".css")
              ? "text/css"
              : "application/octet-stream",
        });
      }
      if (!pathname.startsWith("/api/v1/")) return route.fulfill({ status: 404 });
      const op = pathname.slice(8);
      operations.push(op);
      const { mode, desktop, accounts, authenticated } = options;
      const version = mode === "dev" ? "dev" : "ui-v0.2.1-beta";
      const profiles = accounts.map((user, i) => ({
        name: "campus-" + user,
        username: user,
        credential: { provider: "prompt" },
        is_default: i === 0,
      }));
      const index = Object.fromEntries(
        profiles.map((p) => [
          p.username,
          {
            id: p.username,
            user: p.username,
            profiles: [p.name],
            count: 1,
            reduced: 0,
            policy: { revision: "local", months: { usage: 12 }, archived: false, auto: false, hours: 6 },
          },
        ]),
      );
      const fixtures = {
        "auth/status": {
          authenticated,
          auth_required: !authenticated,
          desktop_mode: desktop,
          keyring_sync: desktop,
          secure_credential_transport: true,
          version,
          dev_version: "0.1.23-beta",
          core_version: "v1.9.5",
        },
        "system/info": {
          runtime_mode: desktop ? "desktop" : "local_web",
          os: "windows",
          data_directory_state: "ready",
          data_writable: true,
          version,
        },
        profiles: { profiles, default_profile: profiles[0]?.name ?? "" },
        activities: { activities: [] },
        keepalive: { rules: [], state: "disabled" },
        preferences: {
          auto_check_update: false,
          default_qr_provider: "neu",
          window_mode: options.mini ? "mini" : "full",
        },
        "system/web-config": { config: {} },
        "network/scan": { results: [] },
        "account/history/snapshots": [],
        "network/interfaces": { interfaces: [] },
        status: { session: "offline" },
        logs: { entries: [], recording: false, file_size_bytes: 0, level: "info" },
        "desktop/autostart": { available: false, enabled: false },
        "desktop/tray-mode": { mode: "auto" },
        "account/history/accounts": { storage: "ready", accounts: index, bytes: 0, warning: "" },
        "account/history/sync": {},
        "account/history/release": {},
        "account/history/statistics": { points: [], sources: [], skipped: 0 },
        "account/history/records": { records: [], total: 0 },
        "update/preview": { show: mode === "dev" },
        "update/changelog": {
          current_version: version,
          last_seen_version: mode === "upgrade" ? "ui-v0.2.0-beta" : version,
          mode,
          releases: [],
          billing_intro: mode === "fresh",
          should_show_whats_new: mode === "upgrade",
          claim: mode === "upgrade" ? "local" : undefined,
        },
        "update/changelog/seen": { last_seen_version: version },
        ...options.fixtures,
      };
      if (!(op in fixtures) || (op === "account/history/sync" && request.method() !== "GET")) {
        problems.push("unexpected API operation " + op);
        return route.abort();
      }
      const failure = await options.failure?.(op, request);
      if (failure) return route.fulfill({ status: failure.status, json: { ok: false, error: failure.error } });
      const data = (await options.response?.(op, request, fixtures[op])) ?? fixtures[op];
      return route.fulfill({ json: { ok: true, data } });
    });
    const start = async (settings = {}) => {
      Object.assign(options, settings);
      await page.goto(origin + (options.tray ? "/tray" : "/"));
      if (options.authenticated && !options.mini && !options.tray) {
        await expect(page.getByText("校园网连接状态", { exact: true })).toBeVisible();
        await expect(page.getByText("正在读取账号配置…")).toHaveCount(0);
      }
    };
    await use({ start, options, button, navigate, files, operations, emit });
    expect(problems).toEqual([]);
  },
});
export { expect };
