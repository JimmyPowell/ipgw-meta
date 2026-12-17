import {
  canShortenRetention,
  providerLabels,
  purposeLabels,
  purposeOf,
  pauseGuidance,
} from "../lib/credentials";
import { useState } from "react";
import { Database, ChevronDown, GitCompare } from "lucide-react";
import { categories, kinds, historyKinds, historyLabels } from "../lib/vault";
import { campusTime } from "../lib/history";
import { formatFileSize } from "../lib/utils";
import { DisclosureChevron, Switch, Select, NumberStepper } from "./ui";
import { Menu, Sheet, Help } from "./Overlays";
import { StorageNotice } from "./StorageNotice";
import {
  useHistoryEditor,
  type HistorySettingsProps,
  type AccountSettingsProps,
  privacy,
  defaultMonths,
  allMonths,
} from "./useHistoryEditor";
import { deferred } from "../app/deferred";

const HistoryView = deferred(() => import("./HistoryView").then((m) => m.HistoryView));
const SnapshotTool = deferred(
  () => import("./SnapshotTool").then((m) => m.SnapshotTool),
  (p) => p.close(),
);

const row = "flex items-center gap-2 flex-wrap";
export function HistorySettings({
  vault,
  profiles,
  current,
  secure,
  id,
  choose,
  addSource,
  addedSource,
  onSourceSelected,
  keyringSync,
  declarePassword,
  editProfile,
}: HistorySettingsProps) {
  // Policy changes intentionally remount the editor, not its disclosure state.
  const [expandedByAccount, remember] = useState<Record<string, boolean>>({});
  const x = vault.accounts[id] ?? vault.list.find((a) => a.user === current?.username) ?? vault.list[0];
  const [notice, setNotice] = useState<{ id: string; text: string }>();
  const show = (text: string) => setNotice({ id: x?.id ?? "", text });
  return (
    <section
      id="history-settings"
      tabIndex={-1}
      className="vault space-y-4 rounded-xl border border-border bg-card p-5 scroll-mt-4"
      aria-label="账单与历史"
    >
      <div className={row}>
        <Database size={16} />
        <h2 className="font-semibold text-base mr-auto">账单与历史</h2>
        <span className="text-muted-foreground">本机 {formatFileSize(vault.bytes)}</span>
        {x && (
          <Select
            ariaLabel="管理历史账号"
            value={x.id}
            onValueChange={(v) => {
              choose(v);
              show("");
            }}
            options={vault.list.map((a) => ({
              value: a.id,
              label: a.user + " · " + (a.policy.archived ? "已归档" : a.profiles?.join(" / ")),
            }))}
          />
        )}
      </div>
      <StorageNotice vault={vault} />
      {x ? (
        <AccountSettings
          key={vault.storage + x.id}
          expanded={!!expandedByAccount[x.id]}
          expand={(value) => remember((prev) => ({ ...prev, [x.id]: value }))}
          {...{
            x,
            vault,
            profiles,
            show,
            secure,
            addSource,
            addedSource,
            onSourceSelected,
            keyringSync,
            declarePassword,
            editProfile,
          }}
        />
      ) : vault.readError ? null : (
        <p>{vault.loading ? "正在读取本地历史…" : "暂无可管理的账号"}</p>
      )}
      {notice?.text && notice.id === x?.id && <p role="status">{notice.text}</p>}
    </section>
  );
}
function AccountSettings(props: AccountSettingsProps) {
  const [tool, openTool] = useState(false);
  const { x, vault, profiles, secure, declarePassword } = props;
  return (
    <>
      <Editor key={x.policy.revision} {...props} openTool={() => openTool(true)} />
      {tool && (
        <SnapshotTool {...{ x, vault, profiles, secure, declarePassword }} close={() => openTool(false)} />
      )}
    </>
  );
}

function Editor(props: AccountSettingsProps & { openTool: () => void }) {
  const { x, vault, expanded, expand, addSource, keyringSync, editProfile, openTool } = props;
  const {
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
  } = useHistoryEditor(props);
  return (
    <>
      {p.archived ? (
        <>
          <div className={"v-panel " + row}>
            <div className="mr-auto">
              <p className="font-medium">已归档 · 自动同步已关闭</p>
              <p className="text-muted-foreground mt-1">
                {x.profiles?.length
                  ? "重新关联历史后，可单独开启自动同步。"
                  : "先添加同账号配置，再重新关联历史并授权同步。"}
              </p>
            </div>
            <button
              className="v-btn"
              disabled={locked}
              onClick={() => (x.profiles?.length ? relink() : addSource(x.user))}
            >
              {x.profiles?.length ? "重新关联" : "添加同步配置"}
            </button>
          </div>
          <div className="v-switch">
            {kinds.map((k) => (
              <button key={k} aria-pressed={view.kind === k} onClick={() => change({ ...view, kind: k })}>
                {categories[k]}
              </button>
            ))}
          </div>
          <HistoryView key={view.kind} x={x} vault={vault} view={view} change={change} />
        </>
      ) : (
        <>
          <div className="v-panel space-y-3">
            <div className="flex flex-wrap items-center gap-1">
              <span className="font-medium">自动同步</span>
              <Help label="自动同步说明" info>
                仅使用{supported}中的统一身份认证密码（CAS）。IPGW Key 无法用于自助服务。
                {keyringSync
                  ? "系统钥匙串仅由 Windows 桌面静默读取。"
                  : "当前环境不支持钥匙串自动同步，手动查询不受影响。"}
              </Help>
              <span className="ml-auto text-muted-foreground">
                {p.pause
                  ? "已暂停"
                  : p.auto && p.waiting_manual
                    ? "等待手动拉取结束"
                    : remote
                      ? "已授权"
                      : p.auto && p.next
                        ? "下次 " + campusTime(new Date(p.next * 1000))
                        : p.auto
                          ? "已开启"
                          : "已关闭"}
              </span>
              <Switch ariaLabel="自动同步" checked={p.auto} disabled={locked} onCheckedChange={schedule} />
            </div>
            {p.scope === "windows_desktop" && p.auto && (
              <p className="text-muted-foreground break-words">
                「{p.profile}」由 Windows 桌面执行 · 每 {p.hours} 小时
                {remote && "。请在 Windows 桌面修改或恢复授权。此处可关闭同步、缩减保存范围或清理记录。"}
              </p>
            )}
            {p.pause && (
              <div className={row}>
                <p role="alert" className="flex-1 min-w-44">
                  {pauseGuidance(p.pause_reason) || p.pause}
                  {p.wake_retry && "系统唤醒后最多自动重试一次。"}
                </p>
                {!remote && original && (
                  <button className="v-btn" disabled={locked} onClick={() => editProfile(original)}>
                    编辑配置
                  </button>
                )}
              </div>
            )}
            {!remote &&
              (source ? (
                <div className={row}>
                  <div className="flex items-center gap-2 whitespace-nowrap">
                    每
                    <div className="flex w-40">
                      <NumberStepper
                        value={hours}
                        onChange={setHours}
                        min={1}
                        max={168}
                        step={1}
                        unit="小时"
                      />
                    </div>
                  </div>
                  <Select
                    ariaLabel="同步配置"
                    className="min-w-0 flex-[1_1_10rem] max-w-full [&>span:first-child]:truncate"
                    value={source.name}
                    onValueChange={select}
                    options={sources.map((v) => ({
                      value: v.name,
                      label:
                        v.name +
                        " · " +
                        providerLabels[v.credential.provider] +
                        " · " +
                        purposeLabels[purposeOf(v)],
                    }))}
                  />
                  {p.auto && (
                    <button
                      className="v-btn ml-auto"
                      onClick={() => schedule(true)}
                      disabled={locked || (!p.pause && source.name === p.profile && hours === p.hours)}
                    >
                      {reauthorize ? "重新授权" : p.pause ? "重试同步" : "应用同步设置"}
                    </button>
                  )}
                </div>
              ) : (
                <div className={row}>
                  <p className="text-muted-foreground flex-1 min-w-44">
                    {accountProfiles.some((v) => v.purpose_unavailable)
                      ? "本机用途暂不可用，请检查配置目录。"
                      : !keyringSync && accountProfiles.some((v) => v.credential.provider === "keyring")
                        ? "此环境无法在后台静默读取钥匙串。请使用环境变量或受限文件中的统一身份认证密码（CAS）。"
                        : "请为同一账号添加使用" + supported + "的统一身份认证密码（CAS）配置。"}
                  </p>
                  <button className="v-btn" disabled={locked} onClick={() => openSetup(true)}>
                    {p.pause ? "重新授权" : "配置同步来源"}
                  </button>
                </div>
              ))}
          </div>
          <div className="v-panel">
            <div className={row}>
              <button
                className={row + " flex-1 text-left font-medium"}
                aria-expanded={expanded}
                onClick={() => expand(!expanded)}
              >
                持久保存
                <span className="text-muted-foreground font-normal ml-auto">
                  {selected} / {historyKinds.length}
                </span>
                <DisclosureChevron />
              </button>
              <Help info label="保存与隐私">
                {privacy}
              </Help>
              <span className="text-muted-foreground">全部</span>
              <Switch
                ariaLabel="全部持久保存"
                checked={selected === historyKinds.length}
                disabled={locked || (remote && selected !== historyKinds.length)}
                onCheckedChange={(on) => set(on ? allMonths(months, p.months) : {})}
              />
            </div>
            {expanded && (
              <div className="mt-3 divide-y divide-border">
                {historyKinds.map((k) => (
                  <div key={k} className={row + " min-h-12 py-1"}>
                    <span className="mr-auto">{historyLabels[k]}</span>
                    <Select
                      ariaLabel={historyLabels[k] + "保留期"}
                      value={String(months[k] ?? defaultMonths(k))}
                      disabled={locked || months[k] == null}
                      onValueChange={(v) => set({ ...months, [k]: Number(v) })}
                      options={[3, 6, 12, 24, 36, 48, 0]
                        .filter((n) => !remote || p.months[k] == null || canShortenRetention(p.months[k], n))
                        .map((n) => ({
                          value: String(n),
                          label: n ? n + " 个月" : "永久",
                        }))}
                    />
                    <Switch
                      ariaLabel={"保存" + historyLabels[k]}
                      checked={months[k] != null}
                      disabled={locked || (remote && p.months[k] == null)}
                      onCheckedChange={(value) => {
                        const next = { ...months };
                        if (value) next[k] = p.months[k] ?? defaultMonths(k);
                        else delete next[k];
                        set(next);
                      }}
                    />
                  </div>
                ))}
              </div>
            )}
            {(expanded || changed) && (
              <div className={row + " justify-end border-t border-border mt-2 pt-3"}>
                <button className="v-btn" disabled={!changed || locked} onClick={() => set({ ...p.months })}>
                  撤销
                </button>
                <button className="v-btn primary" disabled={!changed || locked} onClick={apply}>
                  应用更改
                </button>
              </div>
            )}
          </div>
        </>
      )}
      <div className={row}>
        <span className="text-muted-foreground mr-auto">
          {temporary ? "仅当前窗口" : `已保存 ${x.count} 条`}
          {x.reduced > 0 ? " · 旧版趋势 " + x.reduced + " 笔" : ""}
        </span>
        <button className="v-btn" onClick={openTool}>
          <GitCompare size={15} />
          流量对比
        </button>
        {temporary ? (
          <button className="v-btn" disabled={unavailable} onClick={exportArchive}>
            导出 ZIP
          </button>
        ) : (
          <Menu
            label="管理数据"
            button={
              <>
                管理数据 <ChevronDown size={14} />
              </>
            }
            disabled={locked}
          >
            {(close) => (
              <>
                <button
                  onClick={() => {
                    close();
                    exportArchive();
                  }}
                >
                  导出 ZIP
                </button>
                {!p.archived && (
                  <button
                    disabled={!saved || remote}
                    onClick={() => {
                      close();
                      input.current?.click();
                    }}
                  >
                    导入 ZIP
                  </button>
                )}
                {!p.archived &&
                  historyKinds
                    .filter((k) => p.months[k] != null || (k === "bills" && x.reduced))
                    .map((k) => (
                      <button
                        key={k}
                        onClick={() => {
                          close();
                          clear(k);
                        }}
                      >
                        清空{historyLabels[k]}
                      </button>
                    ))}
                <button
                  className="text-destructive"
                  onClick={() => {
                    close();
                    if (p.archived) update("delete", "永久删除 " + x.user + " 的归档历史？");
                    else clear();
                  }}
                >
                  {p.archived ? "删除归档" : "清空全部"}
                </button>
              </>
            )}
          </Menu>
        )}
        <input
          disabled={locked}
          ref={input}
          type="file"
          accept=".zip"
          hidden
          onChange={(e) => {
            const f = e.target.files?.[0];
            e.target.value = "";
            if (f) importFile(f);
          }}
        />
      </div>
      {setup && (
        <Sheet title={p.pause ? "重新授权自动同步" : "配置自动同步"} close={() => openSetup(false)}>
          <p>
            {accountProfiles.some((v) => v.purpose_unavailable)
              ? "本机凭据用途不可用，请先修复用途记录。"
              : !keyringSync &&
                  accountProfiles.some((v) => v.credential.provider === "keyring" && purposeOf(v) !== "key")
                ? "只有 Windows 桌面版支持钥匙串自动同步。独立 WebUI 和其他桌面环境无法在后台静默读取。"
                : accountProfiles.some((v) => purposeOf(v) === "key")
                  ? "IPGW Key 仅用于网关登录，无法查询账单。"
                  : "当前账号没有可在后台使用的配置。"}
            请添加使用{supported}的统一身份认证密码配置。
          </p>
          <p className="text-muted-foreground">
            原配置保持不变。保存后请核对同步范围，确认后才会开启。
            {!saved && "届时可一并开启推荐的全部持久保存项，也可自行选择。"}
          </p>
          <div className={row + " justify-end"}>
            <button className="v-btn" onClick={() => openSetup(false)}>
              取消
            </button>
            <button
              className="v-btn primary"
              onClick={() => {
                openSetup(false);
                addSource(x.user);
              }}
            >
              添加同步配置
            </button>
          </div>
        </Sheet>
      )}
      {confirm && (
        <Sheet title={confirm.title ?? "确认历史操作"} close={() => ask(undefined)}>
          {confirm.initial && (
            <>
              <p>
                自动同步需要至少一项持久保存。
                {!selected
                  ? "推荐开启全部 " + historyKinds.length + " 项，也可自选类别和期限。"
                  : "将开启以下保存项。"}
              </p>
              <ul className="divide-y divide-border rounded-lg border border-border px-3">
                {historyKinds.map((k) => {
                  const n = confirm.initial?.[k];
                  return n == null ? null : (
                    <li key={k} className="flex justify-between py-1.5">
                      <span>{historyLabels[k]}</span>
                      <span className="text-muted-foreground">{n ? n + " 个月" : "永久"}</span>
                    </li>
                  );
                })}
              </ul>
            </>
          )}
          <p className="whitespace-pre-line leading-relaxed">{confirm.text}</p>
          {confirm.allowBackfill && (
            <div className="space-y-2">
              <div className={row}>
                <Switch ariaLabel="仅这次补齐所选历史" checked={backfill} onCheckedChange={setBackfill} />
                仅这次补齐所选历史
                <Help info label="补齐范围">
                  在首次同步中按保存期限补齐已选的上网明细、结算账单和缴费记录。等待手动拉取完成，退出后不再自动补齐。
                </Help>
              </div>
              {backfill && <p className="text-amber-600">可能重新取得已清空的历史。中断后请手动继续。</p>}
            </div>
          )}
          {confirm.declaration && (
            <label className={row}>
              <Switch
                ariaLabel="这是统一身份认证密码（CAS）"
                checked={declared}
                onCheckedChange={checkDeclaration}
              />
              「{confirm.declaration}」这是统一身份认证密码（CAS），记住本机用途
            </label>
          )}
          <div className={row + " justify-end"}>
            {confirm.initial && (
              <button
                className="v-btn mr-auto"
                onClick={() => {
                  ask(undefined);
                  expand(true);
                }}
              >
                自定义保存项
              </button>
            )}
            <button className="v-btn" onClick={() => ask(undefined)}>
              取消
            </button>
            <button
              className="v-btn primary"
              disabled={(confirm.exportOnly ? unavailable : locked) || (!!confirm.declaration && !declared)}
              onClick={() => {
                ask(undefined);
                void run(() => confirm.run(!!confirm.allowBackfill && backfill));
              }}
            >
              {confirm.initial ? "确认保存并开启" : "确认"}
            </button>
          </div>
        </Sheet>
      )}
      {error && <p role="alert">{error}</p>}
    </>
  );
}
