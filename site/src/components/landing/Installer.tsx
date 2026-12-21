import { useEffect, useId, useState } from 'react';
import { ArrowUpRight, Check, ChevronDown, Copy, Download } from 'lucide-react';
import { downloadVersions, repository } from '../../releases';
import { platforms, products, installation, releaseBase } from './installation';
import './installer.css';

const desktopNotes: Record<string, string> = {
  Windows: '解压后运行 ipgw-gui.exe。请确认系统已安装 WebView2。',
  macOS: '适用于搭载 Apple 芯片的 Mac。解压后打开 IPGW-Meta.app。',
  Linux: 'Debian / Ubuntu 推荐使用 .deb 安装包。其他发行版可下载 .tar.gz。',
};

function desktopPlatform() {
  const ua = navigator.userAgent;
  if (/Mobile|Android/.test(ua)) return;
  if (/Windows NT/.test(ua)) return 0;
  if (/Macintosh/.test(ua)) return 2;
  if (/Linux/.test(ua)) return 4;
}

export function QuickDownload() {
  const [target, setTarget] = useState<number>();
  useEffect(() => {
    // Offer a labelled package, never infer CPU architecture from a browser.
    setTarget(desktopPlatform());
  }, []);
  if (target === undefined || target === 4) return <a className="primary" href="#install"><Download size={18}/>下载客户端</a>;
  const [os, arch, slug] = platforms[target];
  return <a className="primary" href={releaseBase(downloadVersions.ui) + 'ipgw-gui-' + slug + '.zip'}>
    {os === 'Windows'
      ? <svg width="16" height="16" viewBox="0 0 16 16" fill="currentColor" aria-hidden="true">
        <path d="M0 0h7.5v7.5H0zm8.5 0H16v7.5H8.5zM0 8.5h7.5V16H0zm8.5 0H16V16H8.5z"/>
      </svg> : <Download size={17}/>}
    下载 {os} {arch}
  </a>;
}

// Keep the original text for copying. Let the browser wrap at token/path boundaries.
function commandTokens(value: string) {
  const parts = value.split(/(https:\/\/[^'\s)]+|\b(?:Invoke-RestMethod|Create|docker|pull|curl|bash)\b|\B--?[a-zA-Z][\w-]*|(?:ui-)?v?\d+\.\d+\.\d+(?:-beta)?)/g);
  return parts.map((part, i) => {
    if (!(i % 2)) return part;
    if (part.startsWith('https://')) {
      return <span className="cmd-url" key={i}>
        {part.match(/https:\/\/[^/]+\/|[^/]+\/?/g)?.map((segment, j) =>
          <span key={j}>{segment}</span>)}
      </span>;
    }
    const token = part.startsWith('-') ? 'arg' : part.includes('.') ? 'version' : 'name';
    return <span key={i} className={'cmd-' + token}>{part}</span>;
  });
}

function Command({ value, title, ready }: { value: string; title: string; ready: boolean }) {
  const id = useId();
  const [expanded, setExpanded] = useState(false);
  const [feedback, setFeedback] = useState('');
  async function copy() {
    try {
      await navigator.clipboard.writeText(value);
      setFeedback('已复制');
    } catch {
      setExpanded(true);
      setFeedback('请手动复制');
    }
  }
  useEffect(() => {
    if (!feedback) return;
    const timer = window.setTimeout(() => setFeedback(''), 2000);
    return () => window.clearTimeout(timer);
  }, [feedback]);
  return <div className="command">
    <div className="command-actions">
      <button type="button" disabled={!ready} className="command-copy" onClick={copy} data-copied={feedback === '已复制'}>
        {feedback === '已复制' ? <Check size={16}/> : <Copy size={16}/>}
        <span aria-live="polite">{feedback || title}</span>
      </button>
      <button type="button" disabled={!ready} aria-expanded={expanded} aria-controls={id} onClick={() => setExpanded(!expanded)}>
        {expanded ? '收起命令' : '查看命令'}<ChevronDown size={15} aria-hidden="true"/>
      </button>
    </div>
    <div className="command-reveal" id={id} aria-hidden={!expanded}>
      <div><code><span>{commandTokens(value)}</span></code></div>
    </div>
  </div>;
}

export default function Installer() {
  const [product, choose] = useState(products[0]);
  // The static fallback can paint before the browser's platform is known.
  // Do not accept a click that the first platform selection would undo.
  const [selected, setPlatform] = useState<number>();
  const ready = selected !== undefined;
  const platform = selected ?? 0;
  useEffect(() => {
    const desktop = () => { choose(products[0]); setPlatform(desktopPlatform() ?? 0); };
    desktop();
    window.addEventListener('ipgw:desktop-download', desktop);
    return () => window.removeEventListener('ipgw:desktop-download', desktop);
  }, []);
  const { version, os, arch, script, command, formats, base, pkg, docker, windows, guide } = installation(product, platform);
  const selection = product.binary + platform;
  const archives = formats.map(ext =>
    <a key={ext} className="primary" href={base + pkg + ext} aria-label={`下载 ${os} ${arch} .${ext}`}>
      <Download size={20}/><span>下载 <span className="target">{os} {arch} · </span>.{ext}</span>
    </a>);
  return <div className="installer">
    <div className="products" role="group" aria-label="安装目标">
      <span className="product-indicator" aria-hidden="true" style={{ transform: `translateX(${products.indexOf(product) * 100}%)` }}/>
      {products.map(item =>
        <button type="button" disabled={!ready} key={item.name} aria-pressed={item === product} onClick={() => {
          choose(item);
          if (item.platforms.length && !item.platforms.includes(platform)) {
            setPlatform(item.platforms.find(i => platforms[i][0] === os) ?? item.platforms[0]);
          }
        }}><item.icon size={22} aria-hidden="true"/>{item.name}</button>)}
    </div>
    <div className="install-body">
      {docker ? <p className="platforms">支持 Linux x64 和 ARM64</p> :
        <div key={product.binary} className="platforms" role="group" aria-label="系统与架构">
          {product.platforms.map(i => <button type="button" disabled={!ready} key={i} aria-pressed={i === platform}
            onClick={() => setPlatform(i)}>{platforms[i][0]} <span>{platforms[i][1]}</span></button>)}
        </div>}
      <div key={selection + "-downloads"} className="downloads">
        {docker ? <a className="primary" href={guide}>Docker 部署指南<ArrowUpRight size={20}/></a> : archives}
      </div>
      <p key={selection} className="install-info">
        {product.note ?? desktopNotes[os]}
        {!docker && <a href={guide}>安装指南<ArrowUpRight size={15}/></a>}
      </p>
      <Command key={selection + "-command"} value={command} ready={ready}
        title={docker ? '复制拉取命令' : windows ? '复制 PowerShell 安装命令' : '复制 Bash 安装命令'}/>
      <div key={selection + "-links"} className="manual">
        {docker && <span className="docker-hint">仅拉取镜像，不启动容器</span>}
        <a className="install-version" href={docker ? 'https://hub.docker.com/r/unbalancedcat/ipgw-meta/tags' : repository + '/releases/tag/' + version}>
          {docker ? 'Docker Hub · ' + downloadVersions.docker : product.binary + ' · ' + version}<ArrowUpRight size={14}/>
        </a>
        <a href={product.binary === 'ipgw-meta'
          ? '/changelog/cli/#' + downloadVersions.cli.replaceAll('.', '')
          : '/changelog/ui/#' + downloadVersions.ui.replaceAll('.', '')}>更新日志<ArrowUpRight size={14}/></a>
        {!docker && <>
          <a href={base + script}>{script}</a>
          <a href={base + 'SHA256SUMS'}>SHA256SUMS</a>
          <a href="/faq/#无法访问-github-时如何离线安装">离线安装<ArrowUpRight size={14}/></a>
        </>}
      </div>
    </div>
  </div>;
}
