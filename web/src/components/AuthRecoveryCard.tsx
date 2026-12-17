import { useState } from "react";
import { api, type AuthRecovery } from "../lib/api";
import { Button, Card, ConfirmDialog } from "./ui";

type Props = {
  recovery: AuthRecovery;
  reload: () => Promise<void>;
  notify: (tone: "info" | "error", text: string) => void;
};

export function AuthRecoveryCard({ recovery, reload, notify }: Props) {
  const [confirming, confirm] = useState(false);
  const [busy, setBusy] = useState(false);
  const { state, revision } = recovery;
  const resettable = !!revision && (state === "missing" || state === "corrupt");
  async function refresh(reset: boolean) {
    confirm(false);
    setBusy(true);
    try {
      if (reset && resettable) {
        await api.resetProfilePurposes(revision);
        notify("info", "已重置本机凭据用途和授权，请逐项重新授权自动重连与账单同步。");
      }
    } catch (e) {
      notify("error", e instanceof Error ? e.message : "重置失败，请刷新后重试。");
    } finally {
      await reload();
      setBusy(false);
    }
  }
  return (
    <Card className="p-5 space-y-3">
      <h2 className="font-semibold text-base">本机凭据用途与授权</h2>
      <p role="alert" className="text-sm text-amber-700 dark:text-amber-300">
        {resettable
          ? "本机授权记录" + (state === "missing" ? "缺失" : "损坏") + "，相关自动任务已暂停。可先恢复原文件并刷新，或重置后逐项授权。"
          : "暂时无法读取本机授权记录。请检查配置目录、文件权限和客户端版本后刷新。"}
      </p>
      <div className="flex flex-wrap gap-2">
        <Button variant="outline" size="sm" disabled={busy} onClick={() => void refresh(false)}>刷新授权状态</Button>
        {resettable && (
          <Button variant="outline" size="sm" disabled={busy} onClick={() => confirm(true)}>重置本机授权</Button>
        )}
      </div>
      <ConfirmDialog
        open={confirming && resettable}
        title="重置本机凭据用途与授权？"
        description="这会清除同一配置文件下所有账号的凭据用途、自动重连和账单同步授权。账号配置、凭据、历史数据及任务启用状态会保留。相关任务暂停并保留已取得的出口，需要逐项重新授权。"
        confirmLabel="确认重置"
        destructive
        onCancel={() => confirm(false)}
        onConfirm={() => void refresh(true)}
      />
    </Card>
  );
}
