import type { CliReply } from "../../../../web/src/demo/cli";
import {
  commandFields, configs, files, ips, isName, mappings, names, providers, references, users, validOptions, virtualPath, type CliOptions,
} from "../../../../web/src/demo/cliOptions";

export const styles = ["pixel", "shade", "ascii"] as const;
export type Style = typeof styles[number];
export type LogoStyle = Style | "all";
export const randomStyle = () => styles[Math.floor(Math.random() * styles.length)];
export const shortcuts = ["status", "login", "logout", "account", "session list", "update --check", "logo"] as const;
const auth = "[-m|--method password|qr|sms] [--qr-provider neu|wechat] [--qr-image]";
const keep = "-m|--method password|key [--interval 15..3600]";
const profileFlags = "[--network-bind-ip IPv4] [--switch refuse|logout-current] [--qr-provider neu|wechat]\n" +
  "  [--credential-provider keyring|env|file|prompt] [--credential-ref REF] [--default]\n" +
  "示例名称 demo、demo-1。演示学号 20260001 或 20260002。\n" +
  "env 引用 IPGW_PASSWORD 或 IPGW_KEY，file 引用 /demo/campus 或 /demo/key。";
export const exampleRun = "keepalive run --profile lab-nas --bind-ip 10.10.8.105 -m password --interval 15";
export const usage = {
  status: "status [--profile NAME] [--bind-ip IPv4]",
  login: "login [-m|--method password|qr|sms|key] [--qr-provider neu|wechat] [--qr-image] [-s|--switch]\n" +
    "只使用预设资料。扫码、短信和临时图片均模拟，不采集任何个人资料。\n" +
    "试用 Key 请先执行 profile add demo --username 20260002 --credential-provider env --credential-ref IPGW_KEY",
  logout: "logout [-a|--all] [-y|--yes]\n批量注销本机全部出口，不影响其他设备。JSON 模式批量操作需 --yes。",
  session: "session list\nsession kick <ID>... | -a [--yes]\n" + auth,
  "session list": "session list " + auth,
  "session kick": "session kick [<ID>...] [-a|--all] [-y|--yes] " + auth + "\n从 session list 选择设备，或用 --all 下线该账号的全部设备。",
  account: "account [summary]\naccount usage|bills|recharges [--page N]\n" + auth,
  "account summary": "account [summary] " + auth,
  "account usage": "account usage [--page N] " + auth,
  "account bills": "account bills [--page N] " + auth,
  "account recharges": "account recharges [--page N] " + auth,
  network: "network list\nnetwork scan [--scope all|bound] [--bind-ip IPv4]",
  "network list": "network list",
  "network scan": "network scan [--scope all|bound] [--bind-ip IPv4]\n例如 network scan --scope bound --bind-ip 10.10.24.108",
  profile: "profile list | show [NAME] | default NAME | add NAME ... | edit NAME ... | remove NAME\n" +
    "profile export FILE (--profile NAME | --all)\nprofile import FILE [--skip-existing] [--credential NAME=PROVIDER]... [--yes]\n" +
    "profile migrate [--yes] [--credential NAME=PROVIDER]\n使用 help profile add 查看预设名称与托管方式。",
  "profile list": "profile list [--config demo.yaml]",
  "profile show": "profile show [NAME]",
  "profile default": "profile default NAME",
  "profile add": "profile add NAME --username USER " + profileFlags,
  "profile edit": "profile edit NAME [--username USER] [--clear-bind-ip] [--clear-qr-provider] [--rotate-credential]\n  " + profileFlags,
  "profile remove": "profile remove NAME\n只移除配置，保留现有在线会话。",
  "profile migrate": "profile migrate [-y|--yes] [--credential demo-9=env:IPGW_PASSWORD]\n预览并迁移内置旧配置。JSON 模式需 --yes 和 env 或 file 映射。",
  "profile export": "profile export FILE (--profile NAME | --all)\n例如 profile export profiles.json --all\n文件只存在于演示窗口内存，重置或刷新即清空。",
  "profile import": "profile import FILE [--skip-existing] [--credential NAME=PROVIDER]... [-y|--yes]\n" +
    "先 export 或使用自带 demo.json。默认仅预览。\n例如 profile import demo.json --credential demo-1=prompt --yes",
  keepalive: "keepalive run|systemd " + keep + "\n使用 env 或 file 配置。前台保活示例\n" + exampleRun,
  "keepalive run": "keepalive run " + keep + "\n" + exampleRun + "\n立即检查，之后按设定间隔运行。按 Ctrl+C 停止，保留在线会话。",
  "keepalive systemd": "keepalive systemd " + keep + "\n使用 --profile lab-nas 预览 Linux 用户服务模板，不写入系统。",
  doctor: "doctor [--probe]\n检查配置、托管方式、绑定和模拟网卡。--probe 额外检查一次模拟网关。",
  logo: "logo [--style pixel|shade|ascii|all]\n--style 可简写为 -s，省略时随机显示一种字符画。",
  update: "update [--check] [-y|--yes]\n仅预览内置版本，不会下载或安装。",
  clear: "clear",
  help: "help [command]",
} as const;
type Topic = keyof typeof usage;
const topics = Object.keys(usage) as Topic[];
export const TAB_COMPLETIONS = [...topics, "--version", "logout -a --yes", "session kick -a --yes",
  "update --check", "doctor --probe", exampleRun, "keepalive systemd --profile lab-nas -m password",
  "network scan --scope bound --bind-ip ", "profile export profiles.json --all", "profile import demo.json",
  "profile add demo --username 20260001 --credential-provider prompt",
  ...["profile show ", "profile default "].flatMap(prefix => ["campus", "lab-nas"].map(name => prefix + name)),
  ...["--style ", "--style=", "-s "].flatMap(flag => [...styles, "all"].map(value => "logo " + flag + value))];

export interface Parsed {
  command: CliReply["command"] | "version" | "update" | "clear" | "help" | "mode.help" | "logo" | "unknown";
  json: boolean;
  request?: CliOptions;
  style?: LogoStyle;
  error?: string;
  code?: string;
  topic?: Topic;
}
const aliases: Record<string, string> = { "-m": "--method", "-y": "--yes", "-a": "--all" };
const flags = {
  "--method": "method", "--qr-provider": "provider", "--qr-image": "image", "--yes": "yes", "--all": "all",
  "--probe": "probe", "--page": "page", "--interval": "interval", "--scope": "scope", "--check": "check",
  "--username": "username", "--network-bind-ip": "networkIP", "--clear-bind-ip": "clearBind",
  "--clear-qr-provider": "clearQR", "--credential-provider": "credentialProvider", "--credential-ref": "reference",
  "--rotate-credential": "rotate", "--default": "setDefault", "--skip-existing": "skip", "--credential": "credentials",
} as const;
const switches = ["yes", "all", "probe", "check", "image", "clearBind", "clearQR", "rotate", "setDefault", "skip", "switch"];
const allowed: Partial<Record<Topic, readonly string[]>> = {
  ...commandFields, "account summary": commandFields.account, update: ["check", "yes"], logo: ["style"],
};
const demoValues = [
  ...ips, ...names, ...users, ...mappings, ...providers, ...references,
  ...[...files, ...configs].flatMap(name => [name, "./" + name, "/demo/" + name]),
];
const presetArgs = new Set([
  "--username", "--profile", "--credential", "--credential-ref", "--credential-provider",
  "--network-bind-ip", "--bind-ip", "--config", "show", "add", "edit", "default", "remove", "export", "import", "kick",
]);

function canEcho(token: string, previous: string) {
  if (/^--?(?:pass(?:word|wd)?|pwd|token|secret|cookie|otp|phone|ticket|api-key|ipgw-key)$/i.test(previous)) return false;
  if (!presetArgs.has(previous) || token.startsWith("-")) {
    // Command names, subcommands and flags remain visible even when misspelled.
    if (/^(?:\.\/?|[-_\p{L}])[-_.\p{L}0-9]*$/u.test(token) && !/\d{4}/.test(token)) return true;
  }
  if (previous === "--interval") return /^\d{1,4}$/.test(token);
  if (previous === "--page") return /^\d{1,3}$/.test(token);
  return demoValues.some(value => value.startsWith(token)) || isName(token)
    || names.some(name => token === name + "-") || /^9(?:0(?:0[1-4]?)?)?$/.test(token);
}

// Only the parser below decides what can enter history or be sent to the demo frame.
export function previewInput(input: string) {
  let previous = "";
  return input.replace(/[^ =]+/gu, token => {
    const visible = canEcho(token, previous);
    previous = token;
    return visible ? token : "•".repeat(Array.from(token).length);
  });
}

export function parseCommand(input: string, jsonMode = false): Parsed {
  const tokens = input.trim().split(/ +/).filter(Boolean);
  const launcher = tokens[0] === "ipgw";
  if (launcher || tokens[0] === "ipgw-meta") tokens.shift();
  let json = jsonMode || tokens.includes("--json") || tokens.includes("--output=json") || /--output +json(?: |$)/.test(input);
  let topic: Topic | undefined;
  const bad = (error?: string, code = "invalid_argument"): Parsed => ({
    command: "unknown", json, topic, error: error || (topic ? "参数无效。输入 help " + topic + " 查看用法。" : "命令或参数无效。输入 help 查看用法。"), code,
  });
  if (input.length > 1024 || /[\p{Cc}\p{Cf}]/u.test(input)) return bad();
  const opts: Record<string, unknown> = {};
  const args: string[] = [];
  let help = false, end = false;
  for (let i = 0; i < tokens.length; i++) {
    const token = tokens[i];
    const [key, inline] = token.split(/=(.*)/s);
    if (token === "--") end = true;
    if (!end && token === "--json") json = true;
    else if (!end && (token === "-h" || token === "--help")) help = true;
    else if (!end && ["--output", "--profile", "--bind-ip", "--config"].includes(key)) {
      const value = inline ?? tokens[++i];
      if (!value || value.startsWith("-")) return bad();
      if (key === "--output") {
        if (value !== "json" && value !== "human") return bad();
        json = value === "json";
      } else {
        const prop = key === "--bind-ip" ? "bindIP" : key.slice(2);
        if (prop in opts) return bad();
        opts[prop] = key === "--config" ? virtualPath(value, configs) : value;
        if (!validOptions(opts)) return bad(key === "--config" ? "请使用虚拟配置，例如 --config demo.yaml。" :
          key === "--profile" ? "请使用演示名称，例如 campus、lab-nas 或 demo-1。" : "请从 network list 选择演示地址。");
      }
    } else args.push(token);
  }
  // Only preview the launcher's help. Never dispatch mode commands to the demo frame.
  if (launcher && (args[0] === "mode" || (args[0] === "help" && args[1] === "mode"))) {
    const action = tokens.join(" ").replace(/(?:^| )(?:--json|--output(?:=| )(?:json|human))(?= |$)/, "").trim();
    if (["help mode", "mode -h", "mode --help"].includes(action)) return { command: "mode.help", json };
    return bad("演示仅支持 ipgw help mode。请在本机终端查询或切换默认模式。");
  }
  if (args[0] === "help") { help = true; args.shift(); }
  if (help && !args.length) return { command: "help", json };
  const group = args.shift() ?? "status";
  if (!args.length && ["-V", "--version", "version"].includes(group)) return { command: "version", json };
  const sub = ["profile", "session", "network", "keepalive", "account"].includes(group) && args[0] && !args[0].startsWith("-")
    ? group + " " + args.shift() : group;
  topic = topics.find(t => t === sub);
  if (!topic) return bad();
  if (help || ["network", "session", "profile", "keepalive"].includes(topic))
    return args.length ? bad() : { command: "help", json, topic };
  const positional: string[] = [];
  const transfers = topic === "profile import" || topic === "profile export";
  let style: LogoStyle | undefined;
  let fields = 0;
  for (let i = 0; i < args.length; i++) {
    const arg = args[i];
    if (arg === "--" && transfers && i === args.length - 2) { positional.push(args[++i]); break; }
    if (!arg.startsWith("-")) { positional.push(arg); continue; }
    const [key, inline] = arg.split(/=(.*)/s);
    const flag = key === "-s" ? (topic === "logo" ? "--style" : "--switch") : aliases[key] ?? key;
    const field = flag === "--switch" ? (group === "profile" ? "policy" : "switch")
      : flag === "--style" ? "style" : flags[flag as keyof typeof flags];
    if (!field || !allowed[topic]?.includes(field) || (field !== "credentials" && field in opts)) return bad();
    fields++;
    if (switches.includes(field)) {
      if (inline !== undefined) return bad();
      opts[field] = true;
      continue;
    }
    const value = inline ?? args[++i];
    if (!value || value.startsWith("-")) return bad();
    if (field === "page" || field === "interval") {
      if (!/^[1-9]\d{0,3}$/.test(value)) return bad();
      opts[field] = Number(value);
    } else if (field === "credentials") {
      const credentials = (opts.credentials ??= []) as string[];
      credentials.push(value);
    } else if (field === "style") {
      if (style || !(value === "all" || value === "pixel" || value === "shade" || value === "ascii")) return bad();
      style = value;
    } else opts[field] = value;
  }
  if (topic === "session kick") {
    if (!!opts.all === !!positional.length) return bad("请选择设备编号或 --all，两者不能同时使用。");
    if (positional.length) opts.ids = positional;
  } else if (transfers) {
    if (positional.length !== 1 || !(opts.file = virtualPath(positional[0], files))) return bad("请选择一个虚拟文件，例如 profiles.json 或 demo.json。");
    if (topic === "profile export" && !!opts.all === !!opts.profile) return bad("须指定 --profile NAME 或 --all。");
  } else if (["profile add", "profile edit", "profile remove", "profile default", "profile show"].includes(topic)) {
    if (positional.length > 1 || (!positional.length && topic !== "profile show") || (positional.length && opts.profile)) return bad();
    if (positional.length) opts.profile = positional[0];
  } else if (positional.length) return bad();
  if (!validOptions(opts)) return bad("请从演示预设选择参数。输入 help " + topic + " 查看用法。");
  const request: CliOptions = { ...opts, json };
  if (topic === "profile add" && !request.username) return bad("请指定演示学号，例如 --username 20260001。");
  if (topic === "profile edit" && (!fields || request.clearQR && request.provider || request.clearBind && request.networkIP)) return bad();
  if ((request.provider || request.image) && group !== "profile" && request.method !== "qr") return bad("扫码参数需要同时指定 -m qr。");
  if (group === "keepalive" && request.method !== "password" && request.method !== "key") return bad("请指定 -m password 或 -m key。");
  if ((group === "account" || group === "session") && request.method === "key") return bad("网关 Key 不适用于自助服务。");
  if (topic === "network scan" && request.scope === "bound" && !request.bindIP) return bad("--scope bound 需要 --bind-ip 指定演示网卡。");
  if (topic === "logout" && request.bindIP && request.all) return bad("--all 与 --bind-ip 互斥。");
  if (json && !request.yes && (request.all && (group === "logout" || group === "session") || topic === "update" && !request.check))
    return bad("JSON 模式执行此操作需要 --yes。");
  if (topic === "logo") return { command: "logo", json, style: style ?? randomStyle() };
  if (topic === "clear" || topic === "update") return { command: topic, json };
  if (topic === "session" || topic === "network" || topic === "profile" || topic === "keepalive" || topic === "help") return bad();
  return { command: topic === "account summary" ? "account" : topic === "logout" && request.all ? "logout all" : topic, json, request };
}
