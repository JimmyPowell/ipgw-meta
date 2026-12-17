import { useState } from "react";
import type { Vault } from "../lib/vault";
import { Button } from "./ui";
import { Sheet } from "./Overlays";

export function StorageNotice({ vault }: { vault: Vault }) {
  const [confirming, confirm] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, fail] = useState("");
  const temporary = vault.storage === "temporary";
  if (!temporary && !vault.warning && !vault.readError) return null;
  async function retry() {
    confirm(false);
    fail("");
    setBusy(true);
    try {
      await vault.retryStorage();
    } catch (e) {
      fail(e instanceof Error ? e.message : "暂时无法恢复存储，请稍后重试。");
    } finally {
      setBusy(false);
    }
  }
  return (
    <div className="text-sm space-y-2">
      <div className="flex flex-wrap items-center gap-2">
        <div className="flex-1 min-w-44 space-y-1">
          {(temporary || vault.warning) && (
            <p role="status" className="text-amber-700 dark:text-amber-300">
              {vault.warning || "历史存储不可用，当前仅支持临时查询。"}
            </p>
          )}
          {vault.readError && <p role="alert" className="text-destructive">{vault.readError}</p>}
        </div>
        {vault.readError && (
          <Button variant="outline" size="sm" disabled={busy} onClick={vault.reload}>重试读取</Button>
        )}
        {temporary && (
          <Button variant="outline" size="sm" disabled={busy} onClick={() => confirm(true)}>
            {busy ? "正在检查…" : "重试存储"}
          </Button>
        )}
      </div>
      {temporary && error && <p role="alert" className="text-destructive">{error}</p>}
      {temporary && confirming && (
        <Sheet title="重试历史存储？" close={() => confirm(false)}>
          <p>恢复成功后，所有窗口未完成的临时拉取都会停止。需要时请重新拉取。</p>
          <p>已收到的记录仅留在各自窗口，不会自动保存。关闭窗口、退出会话、服务重启或记录满 24 小时后将失效。</p>
          <p>重要记录请先在各窗口的「设置与安全 → 账单与历史」中按账号导出 ZIP。</p>
          <div className="flex justify-end gap-2">
            <Button variant="outline" size="sm" onClick={() => confirm(false)}>取消</Button>
            <Button size="sm" onClick={() => void retry()}>确认重试</Button>
          </div>
        </Sheet>
      )}
    </div>
  );
}
