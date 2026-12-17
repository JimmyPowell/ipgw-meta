import { suggestProfileName } from "../lib/credentials";
import { CredentialChoice } from "../components/CredentialChoice";
import { api } from "../lib/api";
import { Card, ConfirmDialog } from "../components/ui";
import { WhatsNewModal } from "../components/WhatsNewModal";
import { QrModal } from "../components/QrModal";
import { SmsModal } from "../components/SmsModal";
import { OneTimeLoginDialog } from "../components/OneTimeLoginDialog";
import { type AppView } from "./useApplication";

import { deferred } from "./deferred";

const ProfileEditDialog = deferred(
  () => import("../components/ProfileEditDialog").then((m) => m.ProfileEditDialog),
  (p) => p.onCancel(),
);
const KeepAliveRuleDialog = deferred(
  () => import("../components/KeepAliveRuleDialog").then((m) => m.KeepAliveRuleDialog),
  (p) => p.onCancel(),
);

export function GlobalDialogs({ app, compact = false }: { app: AppView; compact?: boolean }) {
  const {
    auth,
    status,
    profiles,
    selectedProfile,
    keepAlive,
    defaultImpact,
    systemInfo,
    interfaces,
    busy,
    qrOpen,
    setQrOpen,
    qrMode,
    qrProvider,
    qrTargetUser,
    qrBindIP,
    qrStatus,
    setQrStatus,
    qrPrompt,
    setQrPrompt,
    smsOpen,
    setSmsOpen,
    smsTargetUser,
    smsBindIP,
    smsStatus,
    smsCaptcha,
    oneTimeDialog,
    setOneTimeDialog,
    pendingPrompt,
    setPendingPrompt,
    pendingConfirm,
    setPendingConfirm,
    profileDialog,
    setProfileDialog,
    ruleDialog,
    setRuleDialog,
    whatsNewOpen,
    changelogLoading,
    changelog,
    preview,
    currentProfile,
    profileSelectOptions,
    notify,
    openHistorySettings,
    executeLogin,
    handleChangeQRProvider,
    handleRefreshQR,
    handleOneTimeSubmit,
    handleSaveKeepAliveRule,
    declarePassword,
    handleSaveProfileDialog,
    loadOlderReleases,
    handleCloseWhatsNew,
    historyConfigured,
  } = app;

  const credentialDialog = pendingPrompt && (
    <div className="fixed inset-0 z-50 flex items-end sm:items-center justify-center bg-black/50 p-0 sm:p-4 backdrop-blur-xs">
      <Card className="w-full sm:max-w-sm rounded-t-2xl rounded-b-none sm:rounded-xl p-5 safe-bottom-sheet max-h-[88dvh] overflow-y-auto space-y-4">
        <h3 className="text-base font-semibold">
          {pendingPrompt.login ? "本次网关登录" : pendingPrompt.purpose}
        </h3>
        <CredentialChoice
          dialog
          profile={pendingPrompt.profile}
          method={pendingPrompt.method}
          login={pendingPrompt.login}
          secure={!!auth?.secure_credential_transport}
          confirmLabel="确认继续"
          onCancel={() => setPendingPrompt(null)}
          onConfirm={async (password, remember, method) => {
            setPendingPrompt(null);
            try {
              if (pendingPrompt.login && method) {
                await executeLogin(method, false, password);
                return;
              }
              if (remember) await declarePassword(pendingPrompt.profile);
              await pendingPrompt.run(password);
            } catch (e) {
              notify("error", e instanceof Error ? e.message : "请检查凭据用途后重试。");
            }
          }}
        />
      </Card>
    </div>
  );
  return (
    <>
      <QrModal
        open={qrOpen}
        provider={qrProvider}
        targetUsername={qrMode === "login" ? qrTargetUser || currentProfile?.username : undefined}
        onEditUsername={
          !compact && qrMode === "login"
            ? () => {
                void api.cancelQR();
                setQrPrompt(null);
                setQrStatus(null);
                setQrOpen(false);
                setOneTimeDialog({ mode: "qr", bindIP: qrBindIP });
              }
            : undefined
        }
        onChangeProvider={handleChangeQRProvider}
        onRefreshQR={handleRefreshQR}
        status={qrStatus}
        prompt={qrPrompt}
        onCancel={() => {
          void api.cancelQR();
          setQrPrompt(null);
          setQrStatus(null);
          setQrOpen(false);
        }}
        onClose={() => setQrOpen(false)}
      />
      {!compact && (
        <SmsModal
          open={smsOpen}
          targetUsername={smsTargetUser || currentProfile?.username}
          onEditUsername={() => {
            void api.cancelSMSLogin();
            setSmsOpen(false);
            setOneTimeDialog({ mode: "sms", bindIP: smsBindIP });
          }}
          status={smsStatus}
          captcha={smsCaptcha}
          onSubmitCaptcha={async (phone, captchaCode) => {
            try {
              await api.submitSMSCaptcha(phone, captchaCode);
            } catch (e) {
              notify("error", e instanceof Error ? e.message : "提交验证码失败");
            }
          }}
          onSubmitCode={async (code) => {
            try {
              await api.submitSMSCode(code);
            } catch (e) {
              notify("error", e instanceof Error ? e.message : "提交短信码失败");
            }
          }}
          onCancel={() => {
            void api.cancelSMSLogin();
            setSmsOpen(false);
          }}
          onClose={() => setSmsOpen(false)}
        />
      )}
      <OneTimeLoginDialog
        open={oneTimeDialog !== null}
        mode={oneTimeDialog?.mode ?? "password"}
        bindIP={oneTimeDialog?.bindIP}
        interfaces={interfaces}
        allowModeSwitch={oneTimeDialog?.allowModeSwitch}
        desktop={!!auth.desktop_mode}
        canSaveSecret={Boolean(auth.secure_credential_transport)}
        suggestedName={suggestProfileName(profiles)}
        onlineUser={status?.session === "online" ? status.username : undefined}
        defaultUsername={currentProfile?.username || ""}
        onSubmit={(payload) => void handleOneTimeSubmit(payload)}
        onCancel={() => setOneTimeDialog(null)}
      />

      <ConfirmDialog
        open={Boolean(pendingConfirm)}
        title={pendingConfirm?.title ?? ""}
        description={pendingConfirm?.description ?? ""}
        confirmLabel={pendingConfirm?.confirmLabel}
        destructive={pendingConfirm?.destructive}
        dontAskAgainLabel={pendingConfirm?.dontAskAgainLabel}
        onCancel={() => setPendingConfirm(null)}
        successors={pendingConfirm?.successors}
        onConfirm={(dontAskAgain, successor) => {
          const action = pendingConfirm;
          setPendingConfirm(null);
          if (action) void action.run(dontAskAgain, successor);
        }}
      />

      {credentialDialog}

      {profileDialog.open && (
        <ProfileEditDialog
          open={profileDialog.open}
          profile={profileDialog.editing}
          syncUser={profileDialog.syncUser || profileDialog.reconnectUser}
          reconnect={!!profileDialog.reconnectUser}
          first={!profiles.length}
          onlineUser={!profiles.length && status?.session === "online" ? status.username : undefined}
          defaultImpact={defaultImpact}
          suggestedName={profileDialog.suggestedName || suggestProfileName(profiles)}
          keyringSync={!!auth.keyring_sync}
          interfaces={interfaces}
          runtimeMode={auth.desktop_mode ? "desktop" : systemInfo?.runtime_mode}
          secureTransport={Boolean(auth.secure_credential_transport)}
          busy={busy}
          onSave={handleSaveProfileDialog}
          onCancel={() => setProfileDialog({ open: false, editing: null })}
        />
      )}

      {ruleDialog.open && (
        <KeepAliveRuleDialog
          open={ruleDialog.open}
          editingRule={ruleDialog.editing}
          interfaces={interfaces}
          profileOptions={profileSelectOptions}
          addPassword={(username) => {
            setRuleDialog({ open: false, editing: null });
            setProfileDialog({
              open: true,
              editing: null,
              reconnectUser: username,
              suggestedName: suggestProfileName(profiles),
            });
          }}
          profiles={profiles}
          reason={keepAlive?.rules.find((item) => item.rule.id === ruleDialog.editing?.id)?.pause_reason}
          defaultProfile={selectedProfile}
          busy={busy}
          onSave={handleSaveKeepAliveRule}
          onCancel={() => setRuleDialog({ open: false, editing: null })}
        />
      )}
      {!compact && (
        <WhatsNewModal
          open={whatsNewOpen}
          preview={preview}
          configured={!preview && historyConfigured}
          onSettings={() => {
            handleCloseWhatsNew();
            openHistorySettings();
          }}
          loading={changelogLoading}
          changelog={changelog}
          onRetry={() => void loadOlderReleases()}
          onLoadAll={() => void loadOlderReleases()}
          onClose={handleCloseWhatsNew}
        />
      )}
    </>
  );
}
