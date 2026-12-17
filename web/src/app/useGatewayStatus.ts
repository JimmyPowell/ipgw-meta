import { useCallback, useLayoutEffect, useRef, useState } from "react";
import { api, type GatewayStatus, type ProfileItem } from "../lib/api";

type Probe = { profile?: string; source: "startup" | "manual" | "kick" };

export function useGatewayStatus(
  authenticated: boolean,
  selectedProfile: string,
  currentProfile: ProfileItem | null,
  notify: (tone: "error", message: string) => void,
) {
  const [status, storeStatus] = useState<GatewayStatus | null>(null);
  const [statusError, setStatusError] = useState("");
  const [refreshing, setRefreshing] = useState(false);
  const pending = useRef<Probe | null>(null);

  // Login, logout and independent status events supersede an in-flight probe.
  const setStatus = useCallback((next: GatewayStatus | null) => {
    pending.current = null;
    setRefreshing(false);
    storeStatus(next);
  }, []);

  useLayoutEffect(() => {
    const probe = pending.current;
    // A manual selection starts its new probe in the same event as the profile change.
    if (probe && (!authenticated || probe.source === "kick" || (probe.profile && probe.profile !== selectedProfile))) {
      pending.current = null;
      setRefreshing(false);
    }
  }, [authenticated, selectedProfile, currentProfile?.username, currentProfile?.bind_ip]);

  const probeStatus = useCallback(async (source: Probe["source"], profile?: string) => {
    const probe = { source, profile };
    pending.current = probe;
    setRefreshing(source === "manual");
    try {
      const next = await api.status(profile);
      if (pending.current !== probe) return;
      setStatus(next);
      setStatusError("");
    } catch (e) {
      if (pending.current !== probe) return;
      const message = e instanceof Error ? e.message : "状态查询失败";
      setStatus(null);
      setStatusError(message);
      if (source === "manual") notify("error", `状态探测失败：${message}`);
    }
  }, [notify, setStatus]);

  const refreshStatus = useCallback(
    (profile?: string) => probeStatus("manual", profile ?? (selectedProfile || undefined)),
    [probeStatus, selectedProfile],
  );

  return { status, setStatus, statusError, setStatusError, refreshing, probeStatus, refreshStatus };
}
