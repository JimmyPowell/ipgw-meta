import { test, expect } from "./fixture.mjs";

const online = (username, bytes = 10) => ({
  network: "reachable",
  session: "online",
  username,
  online_ip: "192.0.2.1",
  summary: { traffic_bytes: bytes, duration_seconds: 60 },
});
const offline = { network: "reachable", session: "offline" };
const devices = [
  { id: "local", ip: "192.0.2.1" },
  { id: "other", ip: "192.0.2.2" },
];

const failure = (message, succeeded) => ({
  status: 502,
  error: { code: "network", message, succeeded },
});

async function openDevices({ app, page }, options = {}) {
  const profiles = ["one", "two"].map((username) => ({
    name: "campus-" + username,
    username,
    credential: { provider: "env" },
    purpose: "password",
    is_default: username === "one",
  }));
  const probes = [];
  const removals = [];
  await app.start({
    desktop: !!options.desktop,
    accounts: ["one", "two"],
    fixtures: {
      profiles: { profiles, default_profile: profiles[0].name },
      sessions: { sessions: devices },
      "sessions/kick": { succeeded: 1, failed: 0 },
    },
    failure: options.failure,
    response: async (op, req, data) => {
      if (op === "status") {
        const profile = new URL(req.url()).searchParams.get("profile");
        if (!profile) return online("one");
        probes.push({ profile, window: Number(req.headers()["x-status-window"]) });
        if (profile === "campus-two") return online("two", 42);
        return options.probe?.() ?? offline;
      }
      if (op === "sessions/kick") {
        removals.push(req.postDataJSON());
        return options.kick?.() ?? data;
      }
      if (op === "sessions" && req.method() === "GET") {
        return { sessions: devices.filter((d) => !removals.at(-1)?.ids?.includes(d.id)) };
      }
    },
  });
  await expect(page.getByText("10 B", { exact: true })).toBeVisible();
  await app.navigate("在线设备", "在线设备管理");
  await expect(page.getByRole("row").filter({ hasText: "local" })).toBeVisible();
  return { probes, removals };
}

const remove = (page, id = "local") =>
  page.getByRole("row").filter({ hasText: id }).getByRole("button", { name: "下线" }).click();

async function selectSecond(page) {
  await page.getByRole("combobox").filter({ hasText: "campus-one" }).click();
  await page.getByRole("option", { name: /campus-two/ }).click();
}

test("local removal rechecks the gateway even while list readback is blocked and fails", async ({ app, page }) => {
  const held = Promise.withResolvers();
  const { probes, removals } = await openDevices({ app, page }, {
    desktop: true,
    failure: async (op, req) => {
      if (op === "sessions" && req.method() === "GET") {
        await held.promise;
        return failure("模拟列表回读失败");
      }
    },
  });
  await remove(page);
  await app.navigate("首页", "校园网连接状态");
  await expect(page.getByText("离线", { exact: true })).toBeVisible();
  held.resolve();
  await expect(page.getByText("模拟列表回读失败")).toBeVisible();
  await expect(page.getByText("离线", { exact: true })).toBeVisible();
  expect(removals).toMatchObject([{ profile: "campus-one", ids: ["local"] }]);
  expect(probes.map((r) => r.profile)).toEqual(["campus-one"]);
});

test("removing another device uses the latest online reading", async ({ app, page }) => {
  await openDevices({ app, page }, { probe: () => online("one", 23) });
  await remove(page, "other");
  await expect(page.getByRole("row").filter({ hasText: "other" })).toHaveCount(0);
  await app.navigate("首页", "校园网连接状态");
  await expect(page.getByText("23 B", { exact: true })).toBeVisible();
  await expect(page.getByText("已在线", { exact: true })).toBeVisible();
  expect(app.operations.filter((op) => op === "status")).toHaveLength(2);
});

test("no completed removals leave the gateway alone", async ({ app, page }) => {
  await openDevices({ app, page }, { kick: () => ({ succeeded: 0, failed: 0 }) });
  await app.button("全部下线").click();
  await app.button("确认全部下线").click();
  await expect(page.getByText(/已拉取 2 台在线设备/)).toBeVisible();
  expect(app.operations.filter((op) => op === "status")).toHaveLength(1);
});

for (const done of [0, 1]) {
  test("batch error with " + done + " completed removals only probes after success", async ({ app, page }) => {
    await openDevices({ app, page }, {
      failure: (op) => op === "sessions/kick" && failure("模拟下线失败", done || undefined),
    });
    await app.button("全部下线").click();
    await app.button("确认全部下线").click();
    await expect(page.getByText(done ? /已下线 1 台设备/ : "模拟下线失败")).toBeVisible();
    await app.navigate("首页", "校园网连接状态");
    await expect(page.getByText(done ? "离线" : "已在线", { exact: true })).toBeVisible();
    expect(app.operations.filter((op) => op === "status")).toHaveLength(1 + done);
    expect(app.operations.filter((op) => op === "sessions")).toHaveLength(1);
  });
}

for (const unreachable of [false, true]) {
  test("unavailable probe clears stale online status, structured=" + unreachable, async ({ app, page }) => {
    await openDevices({ app, page }, {
      failure: (op, req) =>
        !unreachable && op === "status" && req.url().includes("profile=") && failure("模拟探测失败"),
      probe: () => ({ session: "unknown", network: "unreachable", local_network: "available" }),
    });
    await remove(page);
    await app.navigate("首页", "校园网连接状态");
    await expect(page.getByText(unreachable ? "网关不可达" : "探测异常", { exact: true })).toBeVisible();
    await expect(page.getByText("10 B", { exact: true })).toHaveCount(0);
  });
}

for (const newer of ["profile", "relogin"]) {
  test("late HTTP and SSE probe echo cannot overwrite " + newer, async ({ app, page }) => {
    const held = Promise.withResolvers();
    const { probes } = await openDevices({ app, page }, { probe: () => held.promise });
    await remove(page);
    await expect.poll(() => probes.length).toBe(1);
    const tag = probes[0].window;
    expect(tag).toBeGreaterThan(0);
    await app.navigate("首页", "校园网连接状态");
    if (newer === "profile") await selectSecond(page);
    else await app.emit("status", online("one", 42));
    await expect(page.getByText("42 B", { exact: true })).toBeVisible();
    const arrived = page.waitForResponse((r) => r.url().endsWith("/status?profile=campus-one"));
    held.resolve(offline);
    await (await arrived).finished();
    await app.emit("status", { ...offline, probe_window: tag });
    await app.navigate("在线设备", "在线设备管理");
    await app.navigate("首页", "校园网连接状态");
    await expect(page.getByText("42 B", { exact: true })).toBeVisible();
    await app.emit("status", { ...offline, probe_window: tag === 1 ? 2 : 1 });
    await expect(page.getByText("离线", { exact: true })).toBeVisible();
  });
}

test("changing the selected outlet rejects a late probe error", async ({ app, page }) => {
  const held = Promise.withResolvers();
  const started = Promise.withResolvers();
  await openDevices({ app, page }, {
    failure: (op, req) => {
      if (op === "status" && req.url().includes("profile=")) {
        started.resolve();
        return held.promise;
      }
    },
  });
  await remove(page);
  await started.promise;
  // The same profile can be rebound in another window without changing its name.
  app.options.fixtures.profiles.profiles[0].bind_ip = "192.0.2.2";
  await app.emit("history_changed", { profiles: true });
  await expect.poll(() => app.operations.filter((op) => op === "sessions").length).toBe(3);
  const arrived = page.waitForResponse((r) => r.url().endsWith("/status?profile=campus-one"));
  held.resolve(failure("过期的探测错误"));
  await (await arrived).finished();
  await app.navigate("首页", "校园网连接状态");
  await expect(page.getByText("过期的探测错误")).toHaveCount(0);
});

test("switching during removal does not requery the old profile", async ({ app, page }) => {
  const held = Promise.withResolvers();
  const { removals } = await openDevices({ app, page }, { kick: () => held.promise });
  await remove(page);
  await expect.poll(() => removals.length).toBe(1);
  await selectSecond(page);
  await expect.poll(() => app.operations.filter((op) => op === "sessions").length).toBe(2);
  const arrived = page.waitForResponse((r) => r.url().endsWith("/sessions/kick"));
  held.resolve({ succeeded: 1, failed: 0 });
  await (await arrived).finished();
  await app.navigate("首页", "校园网连接状态");
  expect(app.operations.filter((op) => op === "status")).toHaveLength(1);
  expect(app.operations.filter((op) => op === "sessions")).toHaveLength(2);
});
