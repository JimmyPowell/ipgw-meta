import { Container, Monitor, Server, Terminal } from 'lucide-react';
import { downloadVersions, repository } from '../../releases';

export const platforms = [
  ['Windows', 'x64', 'windows-amd64', 'zip'],
  ['Windows', 'ARM64', 'windows-arm64', 'zip'],
  ['macOS', 'Apple Silicon', 'darwin-arm64', 'tar.gz'],
  ['macOS', 'Intel', 'darwin-amd64', 'tar.gz'],
  ['Linux', 'x64', 'linux-amd64', 'tar.gz'],
  ['Linux', 'ARM64', 'linux-arm64', 'tar.gz'],
];
export const products = [
  { name: '桌面客户端', icon: Monitor, binary: 'ipgw-gui', platforms: [0, 2, 4], guide: 'desktop-gui/' },
  { name: '独立 WebUI', icon: Server, binary: 'ipgw-web', platforms: [0, 2, 4, 5], guide: 'web-docker/#直接安装纯-go-webui',
    note: '在服务器上安装，通过浏览器管理。跨设备访问前请配置管理令牌与 HTTPS。' },
  { name: 'Docker', icon: Container, binary: 'Docker', platforms: [], guide: 'web-docker/',
    note: '拉取镜像后，请按部署指南配置管理令牌、网络与数据卷。' },
  { name: '命令行 CLI', icon: Terminal, binary: 'ipgw-meta', platforms: [0, 1, 2, 3, 4, 5], guide: 'cli/',
    note: '包含 ipgw、ipgw-meta 和 ipgw-legacy。全新安装默认使用 ipgw-meta。' },
];

export function releaseBase(version: string) {
  return repository + '/releases/download/' + version + '/';
}

export function installation(product: typeof products[number], platform: number) {
  const desktop = product.binary === 'ipgw-gui';
  const cli = product.binary === 'ipgw-meta';
  const web = product.binary === 'ipgw-web';
  const docker = !product.platforms.length;
  const version = cli ? downloadVersions.cli : downloadVersions.ui;
  const base = releaseBase(version);
  const [os, arch, target, format] = platforms[platform];
  const windows = os === 'Windows';
  const pkg = product.binary + '-' + target + '.';
  const script = (cli ? 'install' : 'install-ui') + (windows ? '.ps1' : '.sh');
  const command = docker ? 'docker pull unbalancedcat/ipgw-meta:' + downloadVersions.docker : windows
    ? `& ([scriptblock]::Create((Invoke-RestMethod '${base}${script}'))) -Version ${version}` + (web ? ' -Component web' : '')
    : `script=$(curl -fsSL --proto '=https' ${base}${script}) && bash -s -- --version ${version}` +
      (web ? ' --component web' : '') +
      (cli ? ' --install-root "$HOME/.local/share/ipgw-meta" --bin-dir "$HOME/.local/bin"' : '') + ' <<< "$script"';
  const formats = docker ? [] : desktop && os === 'Linux' ? ['deb', 'tar.gz'] : [desktop ? 'zip' : format];
  const guide = '/getting-started/' + product.guide;
  return { version: docker ? downloadVersions.docker : version, os, arch, script, command, formats, base, pkg, docker, windows, guide };
}
