import { useEffect } from "react";
import {
  providerLabels,
  purposeOf,
  syncSource,
  scheduleRequiresDeclaration,
  type DeclarePassword,
} from "../lib/credentials";
import { initialView } from "../lib/historyView";
import { useState, useRef } from "react";
import { type ProfileItem } from "../lib/api";
import {
  postHistory,
  afterDeclaration,
  upload,
  download,
  type Vault,
  type Retention,
  type Account,
  type HistoryKind,
  historyKinds,
  historyLabels,
} from "../lib/vault";
export type HistorySettingsProps = {
  vault: Vault;
  profiles: ProfileItem[];
  current: ProfileItem | null;
  secure: boolean;
  keyringSync: boolean;
  declarePassword: DeclarePassword;
  editProfile: (profile: ProfileItem) => void;
  id: string;
  choose: (id: string) => void;
  addedSource?: string;
  onSourceSelected?: () => void;
  addSource: (username: string) => void;
};
export const defaultMonths = (k: HistoryKind) => (k === "daily" ? 12 : 24);
export function allMonths(draft: Retention, saved: Retention): Retention {
  return Object.fromEntries(historyKinds.map((k) => [k, draft[k] ?? saved[k] ?? defaultMonths(k)]));
}
export const privacy =
  "同一账号的配置共享历史。数据保存在服务端配置目录的 history 下，实例管理员无需再次认证即可查看。";
export type AccountSettingsProps = Omit<HistorySettingsProps, "current" | "id" | "choose"> & {
  x: Account;
  show: (s: string) => void;
  expanded: boolean;
  expand: (b: boolean) => void;
};
export function useHistoryEditor({
  x,
  vault,
  profiles,
  show,
  expand,
  addedSource,
  onSourceSelected,
  keyringSync,
  declarePassword,
}: AccountSettingsProps) {
  const p = x.policy;
  const [view, change] = useState(initialView);
  const remote = p.auto && p.scope === "windows_desktop" && !keyringSync;
  const accountProfiles = profiles.filter((v) => v.username === x.user && x.profiles?.includes(v.name));
  const original = accountProfiles.find((v) => v.name === p.profile);
  const sources = accountProfiles.filter(
    (v) => syncSource(v) && purposeOf(v) !== "key" && !v.purpose_unavailable,
  );
  const supported = keyringSync ? "系统钥匙串、环境变量或受限文件" : "环境变量或受限文件";
  const [months, set] = useState<Retention>({ ...p.months });
  const [hours, setHours] = useState(p.hours);
  const [chosen, select] = useState(p.profile);
  const source = sources.find((v) => v.name === chosen) ?? sources[0];
  const reauthorize =
    !!p.pause &&
    (!p.pause_reason ||
      p.pause_reason === "reauthorize" ||
      p.pause_reason === "authorization_changed" ||
      source?.name !== p.profile ||
      hours !== p.hours);
  const [declared, checkDeclaration] = useState(false);
  const [setup, openSetup] = useState(false);
  const [busy, pending] = useState(false);
  const [backfill, setBackfill] = useState(false);
  const [confirm, ask] = useState<{
    text: string;
    run: (once?: boolean) => Promise<void>;
    allowBackfill?: boolean;
    title?: string;
    initial?: Retention;
    declaration?: string;
    exportOnly?: boolean;
  }>();
  const [error, fail] = useState("");
  const selected = Object.keys(months).length;
  const input = useRef<HTMLInputElement>(null);
  const saved = Object.keys(p.months).length;
  const temporary = vault.storage === "temporary";
  const unavailable = busy || !!vault.readError;
  const locked = unavailable || temporary;
  const changed = historyKinds.some((k) => p.months[k] !== months[k]);
  const additions = historyKinds.filter((k) => p.months[k] == null && months[k] != null);
  const removed = historyKinds.filter(
    (k) =>
      p.months[k] != null &&
      (months[k] == null || (months[k] !== 0 && (p.months[k] === 0 || months[k]! < p.months[k]!))),
  );
  async function run(fn: () => Promise<void>) {
    pending(true);
    show("");
    fail("");
    try {
      await fn();
    } catch (e) {
      fail(e instanceof Error ? e.message : "操作失败，请重试");
    } finally {
      pending(false);
    }
  }
  function update(op: string, text: string, payload: object = {}, title?: string, initial?: Retention) {
    ask({
      title,
      initial,
      text,
      run: async () => {
        await postHistory(op, x, payload);
        await vault.reload();
        show("本机历史设置已更新");
      },
    });
  }
  function clear(k?: HistoryKind) {
    update(
      "clear",
      "清空 " + x.user + " 的" + (k ? historyLabels[k] : "全部历史") + "？将停止当前拉取，保留保存设置。",
      { filter: { kind: k ?? "" } },
    );
  }
  function relink() {
    update("link", "重新关联 " + x.user + " 的归档历史？将保留保存设置，自动同步保持关闭，需另行授权。");
  }
  function savedContent(items: Retention) {
    return (
      "本次手动拉取后续返回的所选记录也会保存。" +
      privacy +
      (items.daily != null ? "每日流量仅保存官方日期、用量和查询时间。" : "") +
      (items.usage != null ? "上网明细包含 IP 和上下线时间。" : "") +
      (items.bills != null || items.recharges != null ? "账单或缴费记录包含编号与金额。" : "") +
      (items.snapshots != null ? "快照可能包含套餐费用和余额。" : "")
    );
  }
  async function preview(items: Retention) {
    const counts = await postHistory<Record<string, number>>("preview", x, { months: items });
    return Object.values(counts).reduce((a, b) => a + b, 0);
  }
  function apply() {
    void run(async () => {
      const count = await preview(months);
      const last = Object.keys(months).length === 0;
      update(
        "settings",
        "确认更新 " +
          x.user +
          " 的持久保存设置？" +
          (last
            ? "将删除已保存的历史、关闭自动同步并取消该账号尚未完成的拉取。"
            : "将纳入本窗口 " +
              count +
              " 条记录。" +
              savedContent(months) +
              (removed.length
                ? "立即删除超出范围的历史（" + removed.map((k) => historyLabels[k]).join("、") + "）。"
                : "") +
              (p.auto && additions.length
                ? additions.map((k) => historyLabels[k]).join("、") + "将加入自动同步。"
                : "") +
              (p.pause ? "同步仍将暂停。" : "")),
        { action: "storage", months, consent: true },
      );
    });
  }
  function schedule(auto: boolean) {
    if (!auto) {
      void run(async () => {
        await postHistory("settings", x, { action: "schedule", auto: false, hours: p.hours });
        await vault.reload();
        show("已关闭自动同步，保留历史和手动拉取");
      });
      return;
    }
    if (remote) return;
    if (!source) {
      openSetup(true);
      return;
    }
    if (saved && changed) {
      fail("请先应用或撤销持久保存更改，再授权同步。");
      expand(true);
      return;
    }
    const declaration = scheduleRequiresDeclaration(source, p);
    const keyring = source.credential.provider === "keyring";
    const access = [
      "授权「" +
        source.name +
        "」使用" +
        providerLabels[source.credential.provider] +
        "中的统一身份认证密码（CAS），每 " +
        hours +
        " 小时同步 " +
        x.user +
        " 的已保存类别。",
      keyring ? "仅由 Windows 桌面执行。后台只静默读取，5 秒内无法读取会暂停，不会复制密码到文件。" : "",
      !p.auto || p.pause || source.name !== p.profile
        ? "授权后立即进行首次增量校验。已有手动拉取时会等待它结束。"
        : "",
      "官方每日流量、账单和缴费每天最多自动更新一次。应用退出后停止。",
    ]
      .filter(Boolean)
      .join("\n");
    void run(async () => {
      const initial = saved ? undefined : selected ? months : allMonths(months, p.months);
      const count = initial ? await preview(initial) : 0;
      checkDeclaration(false);
      setBackfill(false);
      ask({
        allowBackfill: !p.auto && ["usage", "bills", "recharges"].some((k) => k in (initial ?? p.months)),
        title: initial
          ? "开启自动同步"
          : reauthorize
            ? "重新授权自动同步"
            : p.pause
              ? "重试自动同步"
              : "确认自动同步",
        text: initial ? access + "\n\n将纳入本窗口 " + count + " 条记录。" + savedContent(initial) : access,
        initial,
        declaration: declaration ? source.name : undefined,
        run: async (once) => {
          const confirmed = declaration ? await declarePassword(source) : source;
          const target = declaration ? await afterDeclaration(x) : x;
          await postHistory("settings", target, {
            ...(initial ? { months: initial } : { action: "schedule" }),
            auto: true,
            ...(once ? { backfill_once: true } : {}),
            profile: confirmed.name,
            hours,
            binding: confirmed.binding,
            consent: true,
          });
          await vault.reload();
          show("本机历史设置已更新");
        },
      });
    });
  }
  // Returning from "添加同步配置" resumes the confirmation only. Nothing is
  // granted until the user explicitly submits it.
  const resumed = useRef("");
  useEffect(() => {
    if (!addedSource) {
      resumed.current = "";
      return;
    }
    if (addedSource === resumed.current || locked || remote || p.archived) return;
    if (!sources.some((v) => v.name === addedSource)) return;
    if (chosen !== addedSource) {
      select(addedSource);
      return;
    }
    resumed.current = addedSource;
    onSourceSelected?.();
    schedule(true);
  }, [addedSource, chosen, profiles, x.profiles, remote, p.archived, locked]);

  function exportArchive() {
    ask({
      exportOnly: true,
      text:
        (temporary ? "仅导出当前窗口中此账号的临时记录？" : "导出本机和当前窗口中此账号的完整历史？") +
        "ZIP 包包含私人信息，未加密，请妥善保管。",
      run: () => download(x, "archive"),
    });
  }
  function importFile(file: File) {
    void run(async () => {
      if (file.size > 128 * 1024 * 1024) throw new Error("压缩包超过 128 MB");
      const r = await upload(x, file);
      ask({
        text:
          "预计新增 " +
          r.added +
          " 条，重复 " +
          r.duplicates +
          " 条，冲突 " +
          r.conflicts +
          " 条（保留本机），已过期 " +
          r.expired +
          " 条，未开启保存 " +
          r.disabled +
          " 条。",
        run: async () => {
          const result = await upload(x, file, r.digest);
          await vault.reload();
          show("已导入 " + result.added + " 条");
        },
      });
    });
  }

  return {
    p,
    view,
    change,
    remote,
    accountProfiles,
    original,
    sources,
    supported,
    months,
    set,
    hours,
    setHours,
    select,
    source,
    reauthorize,
    declared,
    checkDeclaration,
    setup,
    openSetup,
    backfill,
    setBackfill,
    confirm,
    ask,
    error,
    selected,
    input,
    saved,
    temporary,
    unavailable,
    locked,
    changed,
    run,
    update,
    clear,
    relink,
    apply,
    schedule,
    exportArchive,
    importFile,
  };
}
