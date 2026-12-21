import {
  ArrowUpRight, BookOpen, CalendarDays, CircleHelp, Copy, Download, FileSearch, Github,
  Hash, Laptop, Monitor, Moon, PanelBottom, RefreshCw, Smartphone, Sun, Terminal, Wifi,
  type LucideIcon,
} from 'lucide-react';
import { products, platforms, installation } from '../landing/installation';
import { repository } from '../../releases';

export type Level = 'search' | 'commands' | 'help' | 'install' | `product:${number}` | `package:${number}:${number}`;
export type Item = {
  label: string; kind?: string; icon?: LucideIcon; aliases?: string; excerpt?: string;
  href?: string; run?: () => void; next?: Level; copy?: string; scene?: string;
};
type Choices = { title: string; rows: Item[]; preview?: { title: string; note: string; code: string } };

const guides: Item[] = [
  { label: '首次登录校园网', icon: Wifi, href: '/getting-started/desktop-gui/#第一次登录', kind: '快速开始', aliases: '桌面 GUI' },
  { label: '配置自动重连', icon: RefreshCw, href: '/guides/network-and-reconnect/#按网卡和账号配置自动重连', kind: '使用指南', aliases: '多网卡 保活' },
  { label: '在线设备与账单', icon: CalendarDays, href: '/guides/devices-and-billing/', kind: '使用指南' },
  { label: '看懂全年流量与结算趋势', href: '/guides/devices-and-billing/#看懂全年流量与结算趋势', aliases: '热力图 流量统计' },
  { label: '用 Docker Compose 部署', href: '/getting-started/web-docker/#用-docker-compose-部署', aliases: 'docker 容器' },
  { label: '命令行客户端', href: '/getting-started/cli/', aliases: 'CLI 终端 命令行' },
  { label: '命令速查', href: '/cli/commands/', aliases: 'CLI 命令行手册' },
  { label: '开发者参考', href: '/developer/overview/', aliases: 'API SDK JSON' },
  { label: 'WebUI HTTP API', href: '/developer/http/' },
  { label: 'SSE 实时事件', href: '/developer/events/' },
  { label: '认证方式', href: '/guides/auth-methods/', aliases: '扫码 登录 认证' },
  { label: '换机与旧版迁移', href: '/getting-started/migration/' },
  { label: '常见问题', href: '/faq/', aliases: 'FAQ' },
  { label: '更新日志', href: '/changelog/', aliases:'更新概览' },
  { label: '桌面端与 WebUI 更新日志', href: '/changelog/ui/' },
  { label: 'CLI 与 Go SDK 更新日志', href: '/changelog/cli/' },
  { label: '官网更新日志', href: '/changelog/site/', aliases: '网站 周版本' },
];

function chapters(): Item[] {
  return Array.from(document.querySelectorAll<HTMLAnchorElement>('#chapters a'), link =>
    ({ label: link.textContent!.trim(), href: link.hash, icon: Hash, kind: '本文章节' }));
}
function demo(scene: string, label: string, icon: LucideIcon, aliases: string): Item {
  return { scene, label: '体验' + label, aliases, icon, kind: '在线体验', run: () => {
    if (location.pathname !== '/' && !document.querySelector('.reading-layout')) location.assign('/#demo');
    else window.dispatchEvent(new CustomEvent('ipgw:demo', { detail: scene }));
  } };
}
export const demos = [
  demo('desktop','桌面客户端',Monitor,'桌面版 GUI 在线体验'),
  demo('cli','命令行',Terminal,'CLI 终端'),
  demo('mobile','移动 WebUI',Smartphone,'手机 移动端'),
  demo('tray','快控面板',PanelBottom,'托盘 托盘快控'),
  demo('heatmap','流量热力图',CalendarDays,'账单 统计 热力图'),
  demo('devices','在线设备',Laptop,'设备'),
  demo('reconnect','自动重连',RefreshCw,'多网卡 保活 重连规则'),
];
const find: Item = { label: '查找本文', kind: '阅读', icon: FileSearch, run: () => window.dispatchEvent(new CustomEvent('ipgw:find')) };
function theme(label: string, value: string, icon: LucideIcon): Item {
  return { label, icon, aliases:'主题 外观', kind: '外观', run: () => {
    const picker = document.querySelector<HTMLSelectElement>('starlight-theme-select select')!;
    picker.value = value;
    picker.dispatchEvent(new Event('change', { bubbles: true }));
  } };
}
export function commands(): Item[] {
  const reading = chapters();
  const current = document.querySelector<HTMLAnchorElement>('#chapters [aria-current]');
  const installation: Item = { label: '下载与安装', icon: Download, next: 'install', aliases: 'install 复制安装命令' };
  const items: Item[] = [installation, ...demos];
  if (reading.length) items.push(find, { label: '复制当前章节链接', icon: Copy, copy: current?.href || location.href, kind: '阅读' });
  return [...items,
    theme('浅色模式','light',Sun), theme('深色模式','dark',Moon), theme('跟随系统','auto',Monitor),
    { label:'GitHub 仓库', href: repository, icon: Github, kind: '项目' },
    { label:'更新日志', href:'/changelog/', icon: BookOpen, kind: '项目' },
    { label:'反馈问题', href:repository + '/issues', icon: ArrowUpRight, kind: '项目', aliases:'issue' },
    { label:'快捷键与搜索语法', icon: CircleHelp, next: 'help', aliases:'帮助 help' },
    ...reading,
  ];
}
const key = (s: string) => s.toLowerCase().replace(/\s+/g,'');
export function matches(row: Item, term: string) {
  return key(row.label + ' ' + (row.aliases || '')).includes(key(term));
}
function contextual(): Choices {
  const headings = chapters().slice(1);
  if (!headings.length) return { title:'常用指南', rows: guides.slice(0,3) };
  const scene = ({
    'devices-and-billing':'heatmap', 'network-and-reconnect':'reconnect',
    'cli':'cli', 'desktop-gui':'tray', 'auth-methods':'desktop',
  } as Record<string,string>)[location.pathname.split('/')[2]];
  const related = demos.filter(row => row.scene === scene);
  const links = scene === 'heatmap' ? headings.filter(row => row.label.includes('同步')) : headings.slice(0,2);
  return { title: '与本文相关 · ' + document.querySelector('h1')?.textContent, rows: [find, ...related, ...links] };
}

function normalize(term: string) {
  return term.replace(/^(?:请)?(?:打开|体验|试用|查看|下载|安装|进入|运行)\s*/,'').trim() || term;
}
export function suggestions(text: string, hits: Item[]): Choices {
  if (!text) return contextual();
  const term = normalize(text);
  const action = /^(请)?(打开|体验|试用|进入|运行)/.test(text);
  const install = /^(请)?(下载|安装)/.test(text);
  const tools = commands().filter(row => !row.href && matches(row,term));
  if (install) {
    const product = products.findIndex((p,i) => matches({ label:p.name, aliases:['桌面版 GUI','Web','容器','终端 命令行'][i] },term));
    if (product === 0 && text.startsWith('下载')) tools.unshift({
      label:'桌面客户端下载', icon:Download, kind:'安装区',
      run: () => {
        if (location.pathname === '/') window.dispatchEvent(new Event('ipgw:desktop-download'));
        location.assign('/#install');
      },
    });
    else if (product >= 0) tools.unshift({ label: products[product].name+'下载', next: 'product:' + product as Level, icon: Download });
    else if (!tools.some(row => row.next === 'install')) tools.unshift({ label: '下载与安装', next: 'install', icon: Download });
  }
  const docs = guides.filter(row => matches(row,term)).map(row => ({
    kind:'使用指南', icon:BookOpen, ...row,
    excerpt:hits.find(hit => decodeURI(hit.href!) === row.href)?.excerpt,
  }));
  const urls = new Set<string>();
  const unique = [...docs, ...hits].filter(row => {
    const path = decodeURI(row.href!);
    if (urls.has(path)) return false;
    urls.add(path); return true;
  });
  if (action || install) return { title:'搜索结果', rows:[...tools,...unique] };
  return { title:'搜索结果', rows:[...unique,...tools] };
}

export function installChoices(level: Level, filter: string): Choices {
  if (level === 'help') return {
    title:'帮助', preview:{ title:'搜索和命令', note:'输入功能名查阅指南，输入「打开热力图」直达演示。输入 > 查看命令，试试 > 安装。',
      code:'Ctrl / ⌘ K    全站搜索\n↑ ↓           选择项目\nEnter         打开或执行\nEsc           返回上一级或关闭\nCtrl / ⌘ F    浏览器查找' },
    rows: [{label:'下载与安装',next:'install',icon:Download}],
  };
  if (level === 'install') return { title:'选择产品', rows:products.map((p,i) => ({
    label:p.name, kind:p.binary, aliases:p.binary, icon:p.icon, next:`product:${i}` as Level,
  })).filter(row => matches(row,filter)) };
  const [stage, id, target] = level.split(':');
  const product = products[Number(id)];
  if (stage === 'product' && product.platforms.length) {
    return { title:product.name, rows:product.platforms.map(i => ({
      label:platforms[i][0]+' '+platforms[i][1], aliases:platforms[i][2], icon:Laptop,
      next:`package:${Number(id)}:${i}` as Level,
    })).filter(row => matches(row,filter)) };
  }
  const data = installation(product, Number(target || 0));
  const rows: Item[] = [
    { label:data.docker ? '复制拉取命令' : '复制安装命令', icon:Copy, copy:data.command },
    ...data.formats.map(ext => ({ label:'下载安装包 · .'+ext, kind:data.os+' '+data.arch, icon:Download, href:data.base+data.pkg+ext })),
    { label:data.docker ? 'Docker 部署指南' : '打开安装指南', href:data.guide, icon:BookOpen },
  ];
  if (!data.docker) rows.push({ label:'查看 SHA256SUMS', href:data.base+'SHA256SUMS', icon:ArrowUpRight });
  return { title:product.name, preview:{
    title:(data.docker ? 'Docker' : data.os + ' ' + data.arch) + ' · ' + data.version,
    note: data.docker ? product.note! : (data.windows ? 'PowerShell' : 'Bash')+' 在线安装 · 脚本按本机架构安装',
    code:data.command,
  }, rows:rows.filter(row => matches(row,filter)) };
}

type Section = { title:string; url:string; excerpt:string };
type Page = Section & { meta:{ title:string }; sub_results:Section[] };
type Pagefind = { search: (term:string) => Promise<{ results:Array<{ data:()=>Promise<Page> }> }> };
export async function docResults(input: string): Promise<Item[]> {
  const term = normalize(input);
  const url = '/pagefind/pagefind.js';
  const engine: Pagefind = await import(/* @vite-ignore */ url);
  const response = await engine.search(term);
  const pages = await Promise.all(response.results.map(result => result.data()));
  return pages.flatMap(page => (page.sub_results?.length ? page.sub_results : [page]).map(section => {
    // Pagefind can insert zero-width word breaks inside terms such as Fake-IP.
    const excerpt = section.excerpt.replace(/<\/?mark>|\u200b/g, '').trim();
    const label = section.title || page.meta.title;
    // Break equal text matches in favour of a specific answer over the landing page summary.
    const guide = /^\/(guides|getting-started|faq|cli|developer)\//.test(page.url);
    const anchored = page.url !== '/' && section.url.includes('#');
    const score = (key(label).includes(key(term)) ? 10 : 0) + (key(excerpt).includes(key(term)) ? 4 : 0)
      + (guide ? 2 : 0) + (anchored ? 1 : 0) + (anchored && page.url === '/faq/' ? 0.5 : 0);
    return { label, kind:page.meta.title, href:section.url, excerpt, icon:BookOpen, score };
  })).sort((a,b) => b.score-a.score);
}

// Only carry a matching fragment of public content to the next page, never a search history.
const handoff = 'ipgw:match';
export function navigate(item: Item, text: string) {
  const target = new URL(item.href!,location.href);
  const term = normalize(text);
  const publicText = [item.label, item.aliases, item.excerpt, item.kind];
  const query = publicText.some(s => s?.toLowerCase().includes(term.toLowerCase())) ? term : '';
  if (target.origin === location.origin && target.pathname === location.pathname && target.hash && chapters().length) {
    if (target.hash !== location.hash) history.pushState(null,'',target);
    window.dispatchEvent(new CustomEvent('ipgw:locate', {detail:{hash:target.hash,query}}));
    return;
  }
  if (target.origin === location.origin && target.pathname !== '/' && query) {
    try { sessionStorage.setItem(handoff, JSON.stringify({path:target.href,query,at:Date.now()})); } catch { /* Anchors work without storage. */ }
  }
  location.assign(target);
}
export function restoreHighlight() {
  const restore = () => {
    try {
      const item = JSON.parse(sessionStorage.getItem(handoff) || 'null');
      sessionStorage.removeItem(handoff);
      if (item?.path === location.href && Date.now() - item.at < 15000)
        window.dispatchEvent(new CustomEvent('ipgw:locate', {detail:{hash:location.hash,query:item.query}}));
    } catch { /* Storage disabled. */ }
  };
  if (document.readyState === 'complete') restore();
  else window.addEventListener('pageshow', restore, { once:true });
}
