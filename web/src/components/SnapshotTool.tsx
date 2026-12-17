import { CredentialChoice } from "./CredentialChoice";
import type { DeclarePassword } from "../lib/credentials";
import { useEffect, useState } from "react";
import type { ProfileItem } from "../lib/api";
import {
  postHistory,
  afterDeclaration,
  type Account,
  type Filter,
  type HistoryRow,
  type Vault,
} from "../lib/vault";
import { formatDuration, formatBytes } from "../lib/utils";
import { ExportCSV, HistoryPager } from "./HistoryControls";
import { DatePicker } from "./DatePicker";
import { Sheet } from "./Overlays";
import { Checkbox, DisclosureChevron, Select } from "./ui";

type Props = {
  declarePassword: DeclarePassword;
  x: Account;
  profiles: ProfileItem[];
  vault: Vault;
  secure: boolean;
  close: () => void;
};
const row = "flex flex-wrap gap-2 items-center";
const sources = [
  { value: "package", label: "套餐" },
  { value: "gateway", label: "网关" },
];
const time = (r: HistoryRow) => r.at.slice(0, 19);
type Page = { records: HistoryRow[]; total: number };
export function SnapshotTool({ x, profiles, vault, secure, close, declarePassword }: Props) {
  const options = profiles.filter((p) => p.username === x.user && x.profiles?.includes(p.name));
  const [name, select] = useState(x.policy.profile || options[0]?.name);
  const profile = options.find((p) => p.name === name) ?? options[0];
  const [source, switchTo] = useState("package");
  const [busy, pending] = useState(false);
  const [asking, ask] = useState(false);
  const [message, show] = useState("");
  async function capture(password?: string, remember?: boolean) {
    if (!profile || busy) return;
    ask(false);
    pending(true);
    show("");
    try {
      if (remember) await declarePassword(profile);
      const r = await postHistory<{ saved: boolean; reading: HistoryRow }>(
        "capture",
        remember ? await afterDeclaration(x) : x,
        {
          profile: profile.name,
          source,
          consent: true,
          password,
        },
      );
      show(formatBytes(r.reading.value) + " · " + (r.saved ? "已保存" : "仅本窗口"));
      await vault.reload();
    } catch (e) {
      show(e instanceof Error ? e.message : "未取得用量，请重试");
    } finally {
      pending(false);
    }
  }
  return (
    <Sheet large title="流量对比" close={close}>
      <div className={row}>
        <strong>{x.user}</strong>
        <Select
          ariaLabel="读数来源"
          value={source}
          options={sources}
          disabled={busy}
          onValueChange={(v) => {
            switchTo(v);
            ask(false);
            show("");
          }}
        />
        {!x.policy.archived && profile && (
          <>
            {options.length > 1 && (
              <Select
                ariaLabel="采样配置"
                value={profile.name}
                disabled={busy}
                onValueChange={(v) => {
                  select(v);
                  ask(false);
                  show("");
                }}
                options={options.map((p) => ({ value: p.name, label: p.name }))}
              />
            )}
            <button
              className="v-btn primary ml-auto"
              disabled={busy || asking}
              onClick={() => (source === "gateway" ? void capture() : ask(true))}
            >
              {busy ? "正在记录…" : "记录当前用量"}
            </button>
          </>
        )}
      </div>
      {asking && profile && (
        <div className="v-panel">
          <CredentialChoice
            profile={profile}
            secure={secure}
            busy={busy}
            onConfirm={capture}
            onCancel={() => ask(false)}
          />
        </div>
      )}
      {message && <p role="status">{message}</p>}
      <Readings key={source + (x.policy.data_revision ?? "")} x={x} source={source} epoch={vault.epoch} />
    </Sheet>
  );
}

function Readings({ x, source, epoch }: { x: Account; source: string; epoch: number }) {
  const [range, setRange] = useState({ from: "", to: "" });
  const [page, go] = useState(1);
  const [data, setData] = useState<Page>({ records: [], total: 0 });
  const [recent, setRecent] = useState<HistoryRow[]>([]);
  const [picked, pick] = useState<HistoryRow[]>();
  const [error, fail] = useState("");
  const [increase, setDelta] = useState<number | null>();
  const pair = picked ?? recent;
  const filter: Filter = { kind: "snapshots", source, ...range, page, size: 50 };
  const id = x.id,
    revision = x.policy.revision;
  useEffect(() => {
    let live = true;
    Promise.all([
      postHistory<Page>("records", x, { filter }),
      postHistory<HistoryRow[]>("snapshots", x, { filter, action: "recent" }),
    ])
      .then(([r, defaultPair]) => {
        if (live) {
          fail("");
          setData(r);
          setRecent(defaultPair);
        }
      })
      .catch(() => {
        if (live) fail("读取失败，请重新打开流量对比");
      });
    return () => {
      live = false;
    };
  }, [id, revision, epoch, source, range, page]);
  const first = pair[0]?.key,
    second = pair[1]?.key;
  useEffect(() => {
    let live = true;
    setDelta(undefined);
    if (first && second)
      void postHistory<{ increase_bytes: number }>("snapshots", x, { filter, first, second })
        .then((d) => {
          if (live) setDelta(d.increase_bytes);
        })
        .catch(() => {
          if (live) setDelta(null);
        });
    return () => {
      live = false;
    };
  }, [first, second, id, revision, epoch]);
  function toggle(r: HistoryRow, on: boolean) {
    if (!on) {
      pick(pair.filter((p) => p.key !== r.key));
      return;
    }
    pick(pair.length === 2 ? [r] : [...pair, r].sort((a, b) => a.at.localeCompare(b.at)));
  }
  const groups = new Map<string, HistoryRow[]>();
  for (const r of data.records ?? []) {
    if (!groups.has(r.date)) groups.set(r.date, []);
    groups.get(r.date)!.push(r);
  }
  return (
    <>
      <div className="v-panel space-y-2">
        <div className={row}>
          <strong className="mr-auto">{picked ? "自选读数" : "最近两次可比读数"}</strong>
          {picked && (
            <button className="v-btn" onClick={() => pick(undefined)}>
              恢复最近两次
            </button>
          )}
        </div>
        {pair.map((r) => (
          <div key={r.key} className="flex justify-between tabular-nums">
            <span>{time(r)}</span>
            <span>{formatBytes(r.value)}</span>
          </div>
        ))}
        {pair.length === 2 ? (
          <p role="status">
            {increase === null
              ? "无法比较，请选择同一计费月内、计数未回退的两条读数"
              : increase === undefined
                ? "正在比较…"
                : formatDuration(Math.floor((pair[1].observed - pair[0].observed) / 1000)) +
                  " · " +
                  (increase === 0 ? "未观察到变化" : "约增加 " + formatBytes(increase))}
          </p>
        ) : (
          <p>
            {!data.total
              ? x.policy.archived || range.from || range.to
                ? "此范围暂无读数"
                : source === "gateway"
                  ? "暂无网关读数。请在所选配置的出口在线时记录当前用量。"
                  : "暂无套餐读数。记录两次即可比较。"
              : pair.length === 1
                ? "请再选一条同月读数"
                : "请选择同一计费月的两次读数，计数回退时无法比较。"}
          </p>
        )}
      </div>
      <div className={row}>
        <strong className="mr-auto">历史读数 · {data.total} 条</strong>
        <DatePicker
          {...range}
          apply={(from, to) => {
            setRange({ from, to });
            go(1);
            pick(undefined);
          }}
        />
        <ExportCSV x={x} filter={filter} />
      </div>
      {error && <p role="alert">{error}</p>}
      <div className="divide-y divide-border">
        {Array.from(groups, ([day, list]) => (
          <details key={day}>
            <summary className="disclosure py-3">
              <DisclosureChevron />
              {day}
              <span className="text-muted-foreground">{list.length} 条</span>
            </summary>
            {list.map((r) => (
              <div key={r.key} className="py-1.5 flex items-center gap-3 tabular-nums">
                <Checkbox
                  id={"reading-" + r.key}
                  checked={pair.some((p) => p.key === r.key)}
                  onCheckedChange={(v) => toggle(r, v)}
                  label={time(r).slice(11) + (r.imported ? " · 导入" : "")}
                />
                <span className="ml-auto">{formatBytes(r.value)}</span>
              </div>
            ))}
          </details>
        ))}
      </div>
      {data.total > 50 && <HistoryPager page={page} pages={Math.ceil(data.total / 50)} onChange={go} />}
    </>
  );
}
