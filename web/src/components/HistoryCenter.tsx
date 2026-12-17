import { retentionLabel, type Memory, type ViewState } from "../lib/historyView";
import { CredentialChoice } from "./CredentialChoice";
import type { DeclarePassword } from "../lib/credentials";
import { useState } from "react";
import { RefreshCw, History, Clock3 } from "lucide-react";
import { categories, kinds, historyLabels, afterDeclaration, syncSummary, type Account, type Vault } from "../lib/vault";
import type { ProfileItem } from "../lib/api";
import { campusTime } from "../lib/history";
import { Button, Select } from "./ui";
import { Menu, Sheet } from "./Overlays";
import { StorageNotice } from "./StorageNotice";
import { HistoryView } from "./HistoryView";
const errorText = (e: unknown) => (e instanceof Error ? e.message : "操作失败，请重试");
const syncKinds = [...kinds, "daily" as const];
const header = "flex flex-wrap items-center gap-2";
type Props = {
  vault: Vault;
  profile: ProfileItem | null;
  declarePassword: DeclarePassword;
  secure: boolean;
  view: ViewState;
  change: (v: ViewState) => void;
  memory: Memory;
};
export function HistoryCenter({ vault, profile, ...rest }: Props) {
  const x = vault.list.find((a) => a.user === profile?.username);
  if (!x || !profile || x.policy.archived)
    return (
      <div className="text-sm text-muted-foreground">
        <StorageNotice vault={vault} />
        {!vault.readError &&
          (vault.loading
            ? "正在读取本地历史…"
            : x?.policy.archived
              ? "此账号已归档，可在设置中重新关联。"
              : "请选择账号配置")}
      </div>
    );
  return (
    <AccountHistory
      {...rest}
      vault={vault}
      profile={profile}
      x={x}
      key={JSON.stringify([x.id, profile.name, vault.storage, x.policy.data_revision ?? x.policy.revision])}
    />
  );
}
function AccountHistory({
  x,
  profile,
  vault,
  declarePassword,
  secure,
  view,
  change,
  memory,
}: Props & { x: Account; profile: ProfileItem }) {
  const [action, setAction] = useState<"full" | "refresh" | null>(null);
  const [scope, setScope] = useState("all");
  const [failure, setFailure] = useState<{ message: string; full: boolean; scope: string }>();
  const [busy, setBusy] = useState(false);
  const job = vault.jobs[x.id];
  const running = job?.state === "running";
  const kind = view.kind;
  const selected = syncKinds.filter((k) => scope === "all" || k === scope || (scope === "usage" && k === "daily"));
  const months = vault.storage === "temporary" ? {} : x.policy.months;
  function open(full: boolean, selected = full ? "all" : kind) {
    setFailure(undefined);
    setScope(selected);
    setAction(full ? "full" : "refresh");
  }
  async function run(password?: string, remember?: boolean) {
    setBusy(true);
    try {
      if (remember) await declarePassword(profile);
      await vault.sync(remember ? await afterDeclaration(x) : x, {
        filter: { kind: scope === "all" ? "" : scope },
        profile: profile.name,
        consent: true,
        password,
        full: action === "full",
      });
    } catch (e) {
      setFailure({ message: errorText(e), full: action === "full", scope });
    } finally {
      setBusy(false);
    }
  }
  return (
    <section className="vault space-y-4 min-w-0">
      <StorageNotice vault={vault} />
      <div className={header}>
        <div className="v-switch mr-auto" aria-label="历史类别">
          {kinds.map((k) => (
            <button key={k} aria-pressed={kind === k} onClick={() => change({ ...view, kind: k })}>
              {categories[k]}
            </button>
          ))}
        </div>
        <div className="history-actions flex flex-wrap gap-2 items-center">
          <Menu
            label="最近同步"
            button={
              <Clock3 size={15} className={job && !running && job.state !== "done" ? "text-amber-500" : ""} />
            }
          >
            {(close) => (
              <div className="p-3 max-w-64 space-y-2">
                <strong>最近同步</strong>
                <p>{job ? syncSummary(job) : "尚无同步记录"}</p>
                {job && job.kind !== "snapshots" && (
                  <p className="text-xs">处理量合计本次各类别记录，含重复和超出保留期的记录。</p>
                )}
                {job && (
                  <p className="text-xs text-muted-foreground">{campusTime(new Date(job.updated * 1000))}</p>
                )}
                {!running &&
                x.policy.backfill_status &&
                !(x.policy.backfill_status === "waiting" && x.policy.waiting_manual) ? (
                  <>
                    <p>历史未补齐，可手动继续。</p>
                    <Button
                      size="sm"
                      onClick={() => {
                        close();
                        open(true);
                      }}
                    >
                      选择范围并继续
                    </Button>
                  </>
                ) : (
                  job &&
                  !running &&
                  job.state !== "done" && (
                    <Button
                      size="sm"
                      onClick={() => {
                        close();
                        open(job.full || !!job.backfill_once);
                      }}
                    >
                      重新选择范围并重试
                    </Button>
                  )
                )}
              </div>
            )}
          </Menu>
          <button className="v-btn" disabled={busy || running} onClick={() => open(false)}>
            <RefreshCw size={14} />
            刷新近期记录
          </button>
          <button className="v-btn primary" disabled={busy || running} onClick={() => open(true)}>
            <History size={14} />
            拉取全部历史
          </button>
        </div>
      </div>
      {action && (
        <Sheet title={action === "full" ? "拉取全部历史" : "刷新近期记录"} close={() => setAction(null)}>
          <div className={header}>
            同步范围
            <Select
              ariaLabel="同步范围"
              value={scope}
              onValueChange={setScope}
              options={[
                { value: "all", label: "全部类别" },
                ...syncKinds.map((k) => ({
                  value: k,
                  label: k === "usage" ? "上网明细与每日流量" : historyLabels[k],
                })),
              ]}
            />
          </div>
          <div className="space-y-1 text-note text-muted-foreground">
            <p>
              {scope === "daily"
                ? "查询官网提供的每日流量。"
                : action === "full"
                  ? "拉取官网仍可查的历史，可能取回已清空的记录。各类仍按保存期限保留。"
                  : "从最新记录开始合并，每个分页类别最多 5 页。"}
            </p>
            {selected.map((k) => (
              <p key={k}>{historyLabels[k]} · {retentionLabel(months[k])}</p>
            ))}
            {scope !== "daily" && selected.some((k) => months[k]) && (
              <p>如需更早记录，请先延长保存期限，再选择「拉取全部历史」。</p>
            )}
          </div>
          <CredentialChoice
            profile={profile}
            secure={secure}
            busy={busy || running}
            onCancel={() => setAction(null)}
            onConfirm={(password, remember) => {
              setAction(null);
              void run(password, remember);
            }}
          />
        </Sheet>
      )}
      {failure && (
        <Sheet title="未能启动同步" close={() => setFailure(undefined)}>
          <p role="alert">{failure.message}</p>
          <Button onClick={() => open(failure.full, failure.scope)}>重试</Button>
        </Sheet>
      )}
      <HistoryView
        pull={busy || running ? undefined : () => open(true, kind)}
        key={kind}
        x={x}
        vault={vault}
        view={view}
        change={change}
        memory={memory}
      />
    </section>
  );
}
