import { Button, Card, DisclosureChevron } from "../components/ui";
import { type AppView } from "./useApplication";

export function StartupAlerts({ app }: { app: AppView }) {
  const { profileLoad, systemInfo, introError, setIntroError, loadCoreData, refreshStatus } = app;

  return (
    <>
      {introError && systemInfo?.data_directory_state !== "invalid" && (
        <Card className="p-4 text-sm space-y-2" role="alert">
          <p>无法读取或保存本机更新记录。请保留原文件，检查配置目录和 webui-state.json 后重启。</p>
          <Button size="sm" variant="outline" onClick={() => setIntroError(false)}>
            重新检查
          </Button>
        </Card>
      )}
      {systemInfo?.data_directory_state === "invalid" && (
        <Card className="p-5 space-y-3 text-sm" role="alert">
          <strong>配置目录权限异常</strong>
          <p>当前目录无法安全保存账号配置。</p>
          <details className="text-muted-foreground">
            <summary className="disclosure">
              <DisclosureChevron /> 查看修复步骤
            </summary>
            <p className="mt-2">
              先退出其他实例，保留原目录和所有文件。使用新的配置路径启动，让程序创建尚不存在的目录。也可由本机管理员检查目录归属、链接和访问权限，修复后重新启动。
            </p>
            {systemInfo.os === "windows" && (
              <p>
                在目录属性的「安全 →
                高级」中检查所有者与继承，确保目录归本人所有，禁用继承并仅允许本人完全控制。不要删除配置或凭据文件。
              </p>
            )}
            <code className="break-all">{systemInfo.config_dir}</code>
          </details>
          <Button
            size="sm"
            variant="outline"
            onClick={() => {
              void loadCoreData();
              void refreshStatus();
            }}
          >
            重新检查
          </Button>
        </Card>
      )}
      {profileLoad === "error" && systemInfo?.data_directory_state !== "invalid" && (
        <Card className="p-4 text-sm" role="alert">
          账号配置读取失败。{" "}
          <Button size="sm" onClick={() => void loadCoreData()}>
            重新检查
          </Button>
        </Card>
      )}
    </>
  );
}
