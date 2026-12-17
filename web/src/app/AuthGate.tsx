import { KeyRound } from "lucide-react";
import { Button, Card, Input } from "../components/ui";
import { type Application } from "./useApplication";

export function AuthGate({ app }: { app: Application }) {
  const { auth, tokenInput, setTokenInput, authError, handleAuthSubmit } = app;
  // Auth Gate
  if (!auth) {
    return (
      <div className="min-h-screen flex items-center justify-center p-6 text-sm text-muted-foreground">
        {authError || "正在连接 IPGW-Meta…"}
      </div>
    );
  }

  if (auth.auth_required && !auth.authenticated) {
    return (
      <div className="min-h-screen flex items-center justify-center p-4">
        <Card className="w-full max-w-sm p-6 space-y-4">
          <div className="flex items-center gap-2.5">
            <div className="h-9 w-9 rounded-lg bg-primary text-primary-foreground flex items-center justify-center">
              <KeyRound className="h-4 w-4" />
            </div>
            <div>
              <h1 className="text-base font-semibold">IPGW-Meta WebUI</h1>
              <p className="text-xs text-muted-foreground">
                请输入部署者设置的 WebUI 管理令牌，请勿填写学校密码或 IPGW Key。
              </p>
            </div>
          </div>
          <form onSubmit={handleAuthSubmit} className="space-y-3">
            <Input
              type="password"
              placeholder="WebUI 管理令牌 (IPGW_WEB_TOKEN)"
              value={tokenInput}
              onChange={(e) => setTokenInput(e.target.value)}
              autoFocus
            />
            {authError && <p className="text-xs text-destructive">{authError}</p>}
            <Button type="submit" className="w-full justify-center">
              登录控制台
            </Button>
          </form>
        </Card>
      </div>
    );
  }
  return null;
}
