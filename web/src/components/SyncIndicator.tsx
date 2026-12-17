import { useState } from "react";
import { ChevronUp, RefreshCw } from "lucide-react";
import { historyLabels, type Vault } from "../lib/vault";
const errorText = (e: unknown) => (e instanceof Error ? e.message : "操作失败，请重试");
const header = "flex flex-wrap items-center gap-2";
export function SyncIndicator({ vault }: { vault: Vault }) {
  const [open, setOpen] = useState(false);
  const [error, setError] = useState("");
  const active = Object.values(vault.jobs).filter((j) => j.state === "running" && vault.accounts[j.account]);
  if (!active.length) return null;
  return (
    <div className="vault fixed right-5 bottom-24 sm:bottom-6 z-30 rounded-xl border border-border bg-card shadow-lg max-w-[90vw] p-3 space-y-2">
      <button className={header} onClick={() => setOpen(!open)}>
        <RefreshCw size={14} className="animate-spin" />
        正在同步 {active.length} 个账号 · 已处理 {active.reduce((n, j) => n + j.count, 0)} 条 <ChevronUp size={14} />
      </button>
      {open &&
        active.map((j) => (
          <div key={j.id} className={header}>
            <span>
              {vault.accounts[j.account].user} · 已处理 {j.count} 条 · {historyLabels[j.kind]}
              {j.kind !== "daily" && j.kind !== "snapshots" && " · 第 " + (j.page || 1) + " 页"}
            </span>
            <button
              className="v-btn"
              onClick={() =>
                void vault
                  .sync(vault.accounts[j.account], { action: "cancel", first: j.id })
                  .catch((e) => setError(errorText(e)))
              }
            >
              取消同步
            </button>
          </div>
        ))}
      {error && <p role="alert">{error}</p>}
    </div>
  );
}
