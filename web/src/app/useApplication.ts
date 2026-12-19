import { type AuthStatus } from "../lib/api";
import { useWindowState } from "./useWindowState";
import { useCore } from "./useCore";
import { useServiceSession } from "../hooks/useServiceSession";
import { useLoginActions } from "../hooks/useLoginActions";
import { useProfileActions } from "../hooks/useProfileActions";
import { useReconnectActions } from "../hooks/useReconnectActions";
import { useDeviceActions } from "../hooks/useDeviceActions";
import { useNetworkActions } from "../hooks/useNetworkActions";
import { useSettingsActions } from "../hooks/useSettingsActions";
import { useReleaseIntro } from "../hooks/useReleaseIntro";

// Controllers live for the window lifetime. Page mounting must never restart SSE,
// reset the history window or initiate a second authentication.
export function useApplication() {
  const state = useWindowState();
  const core = useCore(state);
  const serviceSession = useServiceSession(core);
  const loginActions = useLoginActions(core);
  const profileActions = useProfileActions(core);
  const reconnectActions = useReconnectActions(core, profileActions.declarePassword);
  const deviceActions = useDeviceActions(core);
  const networkActions = useNetworkActions(core);
  const settingsActions = useSettingsActions(core);
  const releaseIntro = useReleaseIntro(core);
  const { auth, updateCheck, isDev } = core;
  const isBetaVersion = /beta/i.test(auth?.version || "");
  const availableUpdate = !isDev && updateCheck?.kind === "available" ? updateCheck.version : "";
  const uiReleaseURL = updateCheck && "releaseURL" in updateCheck ? updateCheck.releaseURL : "";
  return {
    ...core,
    ...serviceSession,
    ...loginActions,
    ...profileActions,
    ...reconnectActions,
    ...deviceActions,
    ...networkActions,
    ...settingsActions,
    ...releaseIntro,
    isBetaVersion,
    availableUpdate,
    uiReleaseURL,
  };
}
export type Application = ReturnType<typeof useApplication>;
export type AppView = Application & {
  auth: AuthStatus;
  protectedRuleIds?: ReadonlySet<string>;
};
