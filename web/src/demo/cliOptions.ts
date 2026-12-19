// Shared by the website command editor and the demo frame. Only these
// fictional labels can cross the bridge. No path here resolves to a real file.
export const ips = ["10.10.24.108", "10.10.32.56", "10.10.8.105"];
export const users = ["20260001", "20260002"];
export const names = ["campus", "lab-nas", "demo", "演示"];
export const configs = ["config.yaml", "demo.yaml", "test.yaml", "other.yaml", "new.yaml", "custom.yaml", "backup.yaml", "profiles.yaml"];
export const files = ["profiles.json", "backup.json", "demo.json", "campus.json", "export.json", "test.json"];
export const envRefs = ["IPGW_PASSWORD", "IPGW_KEY", "IPGW_DEMO", "DEMO_PASSWORD", "DEMO_KEY"];
export const fileRefs = ["/demo/campus", "/demo/lab", "/demo/key", "/demo/ipgw", "/demo/ipgw.password"];
export const references = [...envRefs, ...fileRefs, "demo-ref"];
export const providers = ["keyring", "env", "file", "prompt"] as const;
export const mappings = ["prompt", "keyring", ...envRefs.map(s => "env:" + s), ...fileRefs.map(s => "file:" + s)];
export const isName = (s: string) => /^(?:campus|lab-nas|demo|演示)(?:-?\d{1,3})?$/.test(s);
export const isID = (s: string) => /^900[1-4]$/.test(s);
export function virtualPath(arg: string, allowed: string[]) {
  const name = arg.replace(/^(?:\/demo\/|\.\/)/, "");
  return allowed.includes(name) ? name : undefined;
}
export interface CliOptions {
  config?: string;
  profile?: string;
  bindIP?: string;
  page?: number;
  scope?: "all" | "bound";
  ids?: string[];
  all?: boolean;
  yes?: boolean;
  probe?: boolean;
  method?: "password" | "qr" | "key" | "sms";
  provider?: "neu" | "wechat";
  image?: boolean;
  switch?: boolean;
  interval?: number;
  phase?: "tick" | "disconnect";
  username?: string;
  policy?: "refuse" | "logout-current";
  networkIP?: string;
  clearBind?: boolean;
  clearQR?: boolean;
  credentialProvider?: typeof providers[number];
  reference?: string;
  rotate?: boolean;
  setDefault?: boolean;
  file?: string;
  skip?: boolean;
  credentials?: string[];
  json?: boolean;
  check?: boolean;
  approved?: boolean;
  replace?: boolean;
}

const authFields = ["method", "provider", "image"] as const;
const profileFields = ["username", "networkIP", "policy", "provider", "credentialProvider", "reference", "setDefault"] as const;
export const commandFields = {
  status: [], login: [...authFields, "switch"], logout: ["all", "yes"], "logout all": ["all", "yes"],
  "session list": authFields, "session kick": [...authFields, "all", "yes"],
  account: authFields, "account usage": [...authFields, "page"],
  "account bills": [...authFields, "page"], "account recharges": [...authFields, "page"],
  "network list": [], "network scan": ["scope"], doctor: ["probe"],
  "profile list": [], "profile show": [], "profile default": [], "profile remove": [],
  "profile add": profileFields, "profile edit": [...profileFields, "clearBind", "clearQR", "rotate"],
  "profile export": ["all"], "profile import": ["skip", "credentials", "yes"], "profile migrate": ["credentials", "yes"],
  "keepalive run": ["method", "interval"], "keepalive systemd": ["method", "interval"],
} satisfies Record<string, readonly (keyof CliOptions)[]>;

export function isMapping(arg: string) {
  const [name, spec, extra] = arg.split("=");
  return extra === undefined && isName(name) && mappings.includes(spec);
}

// Validate even messages which did not originate in the editor. Never spread
// arbitrary message fields into a stored profile, a report or a template.
type Check = (value: unknown) => boolean;
const bool: Check = v => typeof v === "boolean";
const oneOf = (options: readonly string[]): Check => v => typeof v === "string" && options.includes(v);
const integer = (min: number, max: number): Check => v => typeof v === "number" && Number.isInteger(v) && v >= min && v <= max;
const list = (max: number, check: (s: string) => boolean): Check => v =>
  Array.isArray(v) && v.length > 0 && v.length <= max && v.every(s => typeof s === "string" && check(s))
  && new Set(v.map(s => s.split("=")[0])).size === v.length;
const checks: Record<keyof CliOptions, Check> = {
  config: oneOf(configs), profile: v => typeof v === "string" && isName(v), bindIP: oneOf(ips),
  username: oneOf(users), networkIP: oneOf(ips), scope: oneOf(["all", "bound"]),
  provider: oneOf(["neu", "wechat"]), policy: oneOf(["refuse", "logout-current"]),
  method: oneOf(["qr", "sms", "password", "key"]), phase: oneOf(["tick", "disconnect"]),
  credentialProvider: oneOf(providers), file: oneOf(files), reference: oneOf(references),
  all: bool, yes: bool, probe: bool, switch: bool, setDefault: bool, image: bool, json: bool, check: bool,
  clearBind: bool, clearQR: bool, rotate: bool, skip: bool, approved: bool, replace: bool,
  page: integer(1, 999), interval: integer(15, 3600), ids: list(4, isID), credentials: list(32, isMapping),
};
export function validOptions(msg: Record<string, unknown>): msg is Record<string, unknown> & CliOptions {
  return Object.entries(msg).every(([key, value]) =>
    key === "command" || key === "type" || (Object.hasOwn(checks, key) && checks[key as keyof CliOptions](value)));
}

type Command = keyof typeof commandFields;
function isCommand(name: unknown): name is Command {
  return typeof name === "string" && Object.hasOwn(commandFields, name);
}

export function validRequest(msg: Record<string, unknown>): msg is Record<string, unknown> & CliOptions & { command: Command } {
  const command = msg.command;
  if (!isCommand(command) || !validOptions(msg)) return false;
  const allowed = ["command", "type", "json", "config", "profile", "bindIP", ...commandFields[command]];
  if (command === "session kick") allowed.push("ids");
  if (command === "profile export" || command === "profile import") allowed.push("file");
  if (command === "profile migrate") allowed.push("replace");
  if (command === "keepalive run") allowed.push("phase");
  if (command === "login" || /^(account|session)/.test(command) || command === "profile add" || command === "profile edit")
    allowed.push("approved");
  if (Object.keys(msg).some(key => !allowed.includes(key))) return false;
  if (["profile add", "profile edit", "profile default", "profile remove"].includes(command) && !msg.profile) return false;
  if (command === "profile edit" && (msg.clearQR && msg.provider || msg.clearBind && msg.networkIP)) return false;
  if (command === "logout" && msg.all) return false;
  return true;
}
