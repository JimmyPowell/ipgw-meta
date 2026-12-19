import { test as base, expect } from "@playwright/test";

const button = (scope, name) => scope.getByRole("button", { name, exact: true });
const test = base.extend({
  cli: async ({ page, baseURL }, use) => {
    const issues = [];
    page.on("pageerror", e => issues.push(e.name));
    page.on("download", () => issues.push("unexpected download"));
    await page.route("**/*", route => {
      const { origin, pathname } = new URL(route.request().url());
      if (origin === baseURL && !pathname.startsWith("/api/")) return route.continue();
      issues.push("unexpected network request");
      return route.abort();
    });
    await page.goto("/");
    await button(page, "命令行").click();
    await button(page, "全屏体验").click();
    const terminal = page.locator(".terminal-window");
    const input = terminal.locator("textarea.xterm-helper-textarea");
    const output = terminal.locator(".xterm-accessibility-tree");
    await expect(output).toContainText("Username");
    const click = name => button(terminal, name).click();
    const run = async (line, expected) => {
      await click("清屏");
      await input.pressSequentially(line);
      await input.press("Enter");
      if (expected) await expect(output, line).toContainText(expected);
    };
    await use({ input, output, run, click, terminal });
    expect(issues).toEqual([]);
  },
});
test.use({ viewport: { width: 1920, height: 1000 } });

test("profile lifecycle and isolated portable configuration", async ({ cli: { run } }) => {
  await run("profile add demo --username 20260002 --credential-provider env --credential-ref IPGW_KEY", "Saved profile demo");
  await run("profile edit demo --network-bind-ip 10.10.8.105 --qr-provider wechat --default", "Updated profile demo");
  await run("profile show", /Profile:\s*demo[\s\S]*wechat/);
  await run("login -m key", /logged_in[\s\S]*20260002[\s\S]*10\.10\.8\.105/);
  await run("profile export --profile demo profiles.json --json", /"exported":\s*1/);
  await run("profile import profiles.json --skip-existing --yes", /skipped=1/);
  await run("--config demo.yaml profile import profiles.json", "needs_credential");
  await run("--config demo.yaml profile import --credential demo=prompt profiles.json --yes", /Applied[\s\S]*added=1/);
  await run("profile show demo --config demo.yaml", /Provider:\s*prompt[\s\S]*Bind IP:\s*-/);
  await run("profile default campus", /Default Profile:\s*campus/);
  await run("profile remove demo", "Removed profile demo");
  await run("profile show demo --json", /"code":\s*"config"/);
  await run("profile show demo --config demo.yaml", /Profile:\s*demo/);
});

test("migration, confirmation and preset authentication never need personal data", async ({ cli: { run, click, output } }) => {
  await run("profile migrate", "迁移预览");
  await click("prompt");
  await click("确认");
  await expect(output).toContainText("Migrated demo-9");
  await run("profile migrate", "already applied");
  await run("logout -a", "确认注销");
  await click("取消");
  await expect(output).toContainText("130");
  await run("status", /Session:\s*online/);
  await run("logout --all --json", /"code":\s*"invalid_argument"/);
  await run("login -m qr --json", /interaction_required[\s\S]*terminal_qr/);
  await run("logout", "logged_out");
  await run("login -m sms", "模拟短信验证");
  await click("确认");
  await expect(output).toContainText("logged_in");
  await run("account -m qr --qr-provider wechat --qr-image", "模拟扫码");
  await click("确认");
  await expect(output).toContainText("Online Sessions");
});

const keepalive = "keepalive run --profile lab-nas --bind-ip 10.10.8.105 -m password --interval 15";
test("foreground keepalive reconnects only its own interface and can be interrupted", async ({ cli: { run, click, input, output } }) => {
  test.setTimeout(60000);
  await run("keepalive systemd -m password --profile lab-nas", /ExecStart=[\s\S]*Restart=no/);
  await run("keepalive run -m password --profile lab-nas --json", /"lock_reason":\s*"busy"/);
  await run(keepalive, "保活已启动");
  await click("模拟断线");
  await expect(output).toContainText("等待下轮检查");
  await expect(output).toContainText(/等待下轮检查[\s\S]*已重新登录/, { timeout: 22000 });
  await input.press("Control+c");
  await expect(output).toContainText("保活已停止");
  await run("network scan", /10\.10\.24\.108\s+reachable\s+online\s+20260001[\s\S]*10\.10\.32\.56\s+reachable\s+online\s+20260002[\s\S]*10\.10\.8\.105\s+reachable\s+online\s+20260002/);
  await run(keepalive + " --json");
  await click("停止保活");
  await expect(output).toContainText(/"command":\s*"keepalive.run"[\s\S]*"code":\s*"network"/);
  expect((await output.textContent()).match(/schema_version/g)).toHaveLength(1);
  await run("status --bind-ip 10.10.8.105", /Session:\s*online/);
});

test("ordinary typos stay editable and rejected lines stay out of history", async ({ cli: { input, output, click } }) => {
  await click("清屏");
  await input.pressSequentially("statuss");
  await expect(output).toContainText(/statuss\s*$/);
  await input.press("Backspace");
  await input.press("Enter");
  await expect(output).toContainText("Username");
  await input.pressSequentially("ipgw-meta whoami --verbose");
  await expect(output).toContainText(/ipgw-meta whoami --verbose\s*$/);
  await input.press("Enter");
  await expect(output).toContainText("命令或参数无效");
  await expect(output).not.toContainText("whoami");
  await input.press("ArrowUp");
  await expect(output).toContainText(/status\s*$/);
  await input.press("Control+u");
  await input.pressSequentially("login --token=status");
  await expect(output).toContainText(/--token=••••••\s*$/);
  await input.press("Control+u");
  await input.pressSequentially("login --method password --json");
  await expect(output).toContainText(/login --method password --json\s*$/);
});

test("unrecognized arguments are discarded and virtual files are reset", async ({ page, cli: { run, input, output } }) => {
  await run("profile export backup.json --all", "Exported");
  await input.pressSequentially("profile show unlisted");
  await expect(output).not.toContainText("unlisted");
  await input.press("Enter");
  await expect(output).toContainText("预设");
  await input.press("ArrowUp");
  await expect(output).toContainText(/profile export backup.json --all\s*$/);
  await button(page, "重置演示").click();
  await button(page, "命令行").click();
  await expect(output).toContainText("Username");
  await run("profile import backup.json", "没有这个虚拟文件");
});
