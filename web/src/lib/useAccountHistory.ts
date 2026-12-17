import { useLayoutEffect, useRef, useState } from "react";
import { api, type AccountSummary, type ProfileItem } from "./api";
import { CACHE_MS, profileKey } from "./history";

type Notice = (tone: "info" | "error", text: string) => void;

export function useAccountHistory(profile: ProfileItem | null, authenticated: boolean, notify: Notice) {
  const scope = authenticated && profile ? profileKey(profile.name, profile.username) : "";
  const [account, setAccount] = useState<AccountSummary | null>(null);
  const [busy, setBusy] = useState(false);
  const generation = useRef(0);
  const expires = useRef(0);
  useLayoutEffect(() => {
    generation.current++;
    expires.current = 0;
    setAccount(null);
    setBusy(false);
  }, [scope]);
  async function summary(password?: string, force = false, silent = false) {
    if (!scope || !profile || (!force && account && expires.current > Date.now())) return;
    const id = ++generation.current;
    setBusy(true);
    try {
      const data = await api.accountSummary(profile.name, password, silent);
      if (id !== generation.current || data.identity.username !== profile.username) return;
      expires.current = Date.now() + CACHE_MS;
      setAccount(data);
      if (force) notify("info", "账户信息已更新");
    } catch {
      if (id === generation.current && !silent) notify("error", "加载账户信息失败，请检查当前账号");
    } finally {
      if (id === generation.current) setBusy(false);
    }
  }
  return { scope, account, setAccount, busy, summary };
}
