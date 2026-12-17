import type { SystemInfo } from "../lib/api";
import { Badge } from "./ui";

type DirectoryInfo = Pick<SystemInfo, "data_directory_state" | "data_writable">;

export function ConfigDirectoryBadge({ info }: { info: DirectoryInfo }) {
  if (info.data_directory_state === "uninitialized") {
    return <Badge tone="neutral">配置目录尚未初始化</Badge>;
  }
  if (info.data_directory_state === "invalid") {
    return <Badge tone="danger">配置目录权限异常</Badge>;
  }
  return info.data_writable ? (
    <Badge tone="success">配置目录可写</Badge>
  ) : (
    <Badge tone="danger">目录不可写</Badge>
  );
}
