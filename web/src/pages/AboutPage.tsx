import { type AppView } from "../app/useApplication";
import { VersionCard } from "../components/VersionCard";
import { VersionBadge } from "../components/ui";

export function AboutPage({ app }: { app: AppView }) {
  return (
    <div className="space-y-5">
      <div className="py-6 flex flex-col items-center text-center gap-3">
        <img
          src="/logo.png"
          alt="IPGW-Meta"
          width={192}
          height={192}
          className="h-[192px] w-[192px] object-contain drop-shadow-md"
        />
        <div className="flex items-center gap-2 pt-1">
          <h2 className="text-2xl font-bold tracking-tight">IPGW-Meta</h2>
          <VersionBadge isDev={app.isDev} isBetaVersion={app.isBetaVersion} />
        </div>
        <p className="text-xs text-muted-foreground">东北大学校园网跨平台认证与自动重连客户端</p>
      </div>
      <VersionCard app={app} />
    </div>
  );
}
