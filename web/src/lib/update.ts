import type { AuthStatus, DualUpdateCheckResult } from "./api";

export const projectWebsite = "https://ipgw.unbalancedcat.cn/";

export function uiVersion(auth: AuthStatus | null) {
  const isDev = !!auth && /^(?:dev(?:-|$)|$)/.test(auth.version.trim());
  const versionText = isDev
    ? [auth.dev_version, "dev", auth.build_revision?.slice(0, 8)].filter(Boolean).join(" · ")
    : auth?.version ?? "";
  return { isDev, versionText };
}

export type UIUpdateState =
  | { kind: "error"; detail: string }
  | { kind: "no_release" }
  | { kind: "available" | "no_update"; version: string; releaseURL?: string };

export function uiUpdateState({ ui }: Pick<DualUpdateCheckResult, "ui">): UIUpdateState {
  if (ui.error) return { kind: "error", detail: ui.error };
  if (!ui.latest_version) return { kind: "no_release" };
  return {
    kind: ui.update_available ? "available" : "no_update",
    version: ui.latest_version,
    releaseURL: ui.release_url,
  };
}
