import { useCallback, useLayoutEffect, useRef, useState } from "react";
import { trackProgress, watchHistory } from "./historyProgress";
import { ApiError, request, requestBlob, historyWindow, renewHistoryWindow, type ProfileItem } from "./api";

export const categories = {
  usage: "上网明细",
  bills: "结算账单",
  recharges: "缴费记录",
};
export type Kind = keyof typeof categories;
export const kinds = Object.keys(categories) as Kind[];
export const historyLabels = { ...categories, snapshots: "流量快照", daily: "每日流量" };
export type HistoryKind = keyof typeof historyLabels;
export const historyKinds = Object.keys(historyLabels) as HistoryKind[];
export type Retention = Partial<Record<HistoryKind, number>>;
export type Policy = {
  backfill_status?: "waiting" | "incomplete";
  scope?: "windows_desktop";
  pause_reason?: string;
  wake_retry?: boolean;
  waiting_manual?: boolean;
  revision: string;
  data_revision?: string;
  months: Retention;
  archived: boolean;
  auto: boolean;
  hours: number;
  next?: number;
  pause?: string;
  profile?: string;
};
export type HistoryRow = {
  kind: HistoryKind;
  key: string;
  date: string;
  at: string;
  value: number;
  number?: string;
  ip?: string;
  start?: string;
  seconds?: number;
  cost?: number;
  balance?: number;
  devices?: number;
  overdue?: boolean;
  source?: string;
  observed: number;
  imported?: boolean;
  unit?: string;
  decimals?: number;
};
export type Account = {
  id: string;
  user: string;
  profiles: string[] | null;
  policy: Policy;
  count: number;
  reduced: number;
  recent?: HistoryRow;
};
export type Job = {
  account: string;
  id: string;
  state: string;
  kind: HistoryKind;
  page: number;
  count: number;
  full: boolean;
  automatic: boolean;
  backfill_once?: boolean;
  message: string;
  updated: number;
};
export function syncSummary(job: Job) {
  return (job.state === "running" ? "同步中" : job.message) +
    (job.kind === "snapshots" ? "" : " · 本次处理 " + job.count + " 条");
}

type Index = { storage: "ready" | "temporary"; accounts: Record<string, Account>; bytes: number; warning: string };
export type Point = {
  date: string;
  key: string;
  value: number;
  count: number;
  source?: string;
  partial?: boolean;
  break?: boolean;
  unknown?: boolean;
};
export type Stats = {
  points: Point[];
  sources: Point[];
  skipped: number;
  coverage?: { complete: boolean; from: string; to: string; updated: number };
};
export type Filter = {
  kind: HistoryKind;
  from?: string;
  to?: string;
  search?: string;
  source?: string;
  sort?: string;
  asc?: boolean;
  page?: number;
  size?: number;
};
const root = "/api/v1/account/history/";
const empty: Index = { storage: "ready", accounts: {}, bytes: 0, warning: "" };
export function postHistory<T>(op: string, x: Account, payload: object = {}) {
  return request<T>(root + op, {
    method: "POST",
    body: JSON.stringify({ account: x.id, revision: x.policy.revision, ...payload }),
  });
}
export async function download(x: Account, action: string, filter: Partial<Filter> = {}) {
  const blob = await requestBlob(root + "export", {
    method: "POST",
    body: JSON.stringify({ account: x.id, action, filter }),
  });
  const a = document.createElement("a");
  a.href = URL.createObjectURL(blob);
  a.download =
    action === "archive"
      ? "ipgw-history.zip"
      : "ipgw-" + filter.kind + (action === "redacted" ? "-redacted" : "") + ".csv";
  a.click();
  setTimeout(() => URL.revokeObjectURL(a.href), 30000);
}
type Preview = {
  added: number;
  duplicates: number;
  conflicts: number;
  disabled: number;
  expired: number;
  digest: string;
};
export function upload(x: Account, file: File, apply = "") {
  return request<Preview>(
    root + "import?" + new URLSearchParams({ account: x.id, revision: x.policy.revision, apply }),
    { method: "POST", body: file, headers: { "Content-Type": "application/zip" } },
  );
}
export async function releaseHistory() {
  const closing = request(root + "release", { method: "POST", keepalive: true });
  renewHistoryWindow();
  await closing.catch(() => undefined);
}
export function useVault(
  active: boolean,
  profiles: ProfileItem[],
  notify: (tone: "info" | "error", text: string) => void,
) {
  const [index, setIndex] = useState<Index>(empty);
  const [readError, setReadError] = useState("");
  const [jobs, setJobs] = useState<Record<string, Job>>({});
  const [epoch, advance] = useState(0);
  const [loading, setLoading] = useState(true);
  const requestID = useRef(0);
  const storage = useRef(empty.storage);
  const progress = useRef(trackProgress());
  const profileID = JSON.stringify(profiles.map((p) => [p.name, p.username, p.binding, p.is_default]));
  const session = historyWindow;
  const reload = useCallback(async () => {
    if (!active || session !== historyWindow) return;
    const id = ++requestID.current;
    try {
      const result = await request<Index>(root + "accounts");
      if (id !== requestID.current || session !== historyWindow) return;
      // A local retry and another window's SSE event may both trigger a reload.
      // Announce only the first confirmed transition, whichever request wins.
      if (storage.current === "temporary" && result.storage === "ready") {
        notify("info", "历史存储已恢复。未完成的临时拉取已停止，需要时请重新拉取。");
      }
      storage.current = result.storage;
      setIndex(result);
      setReadError("");
      advance((i) => i + 1);
      return result.storage;
    } catch (e) {
      if (id === requestID.current && session === historyWindow)
        setReadError(e instanceof ApiError ? e.message : "读取历史失败，请重试");
    } finally {
      if (id === requestID.current) setLoading(false);
    }
  }, [active, session, notify]);
  useLayoutEffect(() => {
    // Only a new management session clears the previous snapshot. Profile
    // metadata can change in place while a comparison or filter is open.
    storage.current = empty.storage;
    setIndex(empty);
    setReadError("");
    setLoading(active);
    setJobs({});
    progress.current = trackProgress();
    if (!active) return;
    const close = (event: PageTransitionEvent) => {
      if (!event.persisted) void releaseHistory();
    };
    window.addEventListener("pagehide", close);
    return () => window.removeEventListener("pagehide", close);
  }, [active, session]);
  useLayoutEffect(() => {
    if (!active) return;
    const stop = watchHistory(reload, async (current, reloading) => {
      try {
        const result = await request<Record<string, Job>>(root + "sync");
        if (!current()) return 15000;
        const list = Object.values(result);
        const { changed, completed } = progress.current.observe(list);
        if (changed && !reloading) void reload();
        setJobs(result);
        for (const j of completed) {
          if (j.state !== "done" && j.state !== "canceled") {
            notify("error", j.message + "，可从「最近同步」重试");
          } else notify("info", syncSummary(j));
        }
        if (list.some((j) => j.state === "running")) return 1200;
      } catch {
        // Preserve the last snapshot until a poll succeeds.
      }
      return 15000;
    });
    return () => {
      requestID.current++;
      stop();
    };
  }, [active, profileID, reload, notify]);
  async function sync(x: Account, payload: object) {
    const job = await postHistory<Job | true>("sync", x, payload);
    if (session !== historyWindow) return;
    if (job !== true) progress.current.started(job);
    window.dispatchEvent(new Event("history-progress"));
  }
  async function retryStorage() {
    await request(root + "retry-storage", { method: "POST", body: "{}" });
    if (session !== historyWindow) return;
    window.dispatchEvent(new Event("history-progress"));
    if (await reload() === "temporary") {
      throw new Error("历史存储仍不可用，请检查服务端存储目录和权限。");
    }
  }
  return {
    ...index,
    readError,
    retryStorage,
    list: Object.values(index.accounts).sort((a, b) => a.user.localeCompare(b.user)),
    jobs,
    loading,
    epoch,
    reload,
    sync,
  };
}
export type Vault = ReturnType<typeof useVault>;

// Declaring a credential may pause an existing policy and rotate its revision.
// Never continue against a different account or silently widen a storage consent.
export async function afterDeclaration(x: Account) {
  const { accounts } = await request<Index>(root + "accounts");
  const next = accounts[x.id];
  if (!next || next.user !== x.user || next.policy.archived || next.policy.auto !== x.policy.auto ||
      next.policy.profile !== x.policy.profile || next.policy.hours !== x.policy.hours ||
      historyKinds.some((k) => next.policy.months[k] !== x.policy.months[k]) ||
      (next.policy.data_revision ?? next.policy.revision) !== (x.policy.data_revision ?? x.policy.revision))
    throw new Error("历史设置已变化，请重新确认。");
  return next;
}
export async function discardOrphan(user: string) {
  const { accounts } = await request<Index>(root + "accounts");
  const orphan = Object.values(accounts).find(
    (a) => a.user === user && a.policy.archived && !a.profiles?.length,
  );
  if (!orphan) throw new Error("配置已删除，归档状态已变化，请在设置中核对");
  await postHistory("delete", orphan);
}
