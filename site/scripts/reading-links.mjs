import { readdirSync, readFileSync } from 'node:fs';
import assert from 'node:assert/strict';

const root = new URL('../dist/', import.meta.url);
const pages = new Map();
for (const file of readdirSync(root,{ recursive:true })) {
  const path = '/' + file.replaceAll('\\','/');
  if (!path.endsWith('/index.html') || path.startsWith('/app-demo/')) continue;
  const markup = readFileSync(new URL(file,root),'utf8').replace(/<(script|style)\b[^>]*>[\s\S]*?<\/\1>/g,'');
  const attrs = (pattern, source = markup) => new Set(Array.from(source.matchAll(pattern), m=>decodeURIComponent(m[1])));
  const anchors = /<a\b[^>]*?\shref="([^"]*)"/g;
  const body = markup.match(/<div class="reading-body">([\s\S]*?)<nav id="chapters"/)?.[1] ?? markup;
  pages.set(path.slice(0,-10),{ids:attrs(/\sid="([^"]+)"/g),links:attrs(anchors),body:attrs(anchors, body)});
}
const moved = {
  '': ['guides/proxy/','guides/security/#登录成功的判断','developer/sdk/','guides/security/'],
  'faq/': ['guides/proxy/','guides/security/#登录成功的判断','guides/verify/#gui-与-webui','guides/verify/#cli-离线安装','guides/security/'],
  'getting-started/cli/': ['guides/verify/#旧版-windows-恢复','cli/commands/','developer/json/','developer/sdk/'],
  'getting-started/web-docker/': ['guides/web-service/#反向代理','guides/web-service/#启动参数','guides/security/'],
  'getting-started/desktop-gui/': ['guides/verify/#gui-与-webui'],
  'getting-started/migration/': ['cli/profiles/#迁移旧配置','cli/profiles/#跨机导入导出'],
  'guides/auth-methods/': ['guides/security/#认证能力'],
  'guides/network-and-reconnect/': ['guides/security/#无人值守','guides/security/'],
  'guides/devices-and-billing/': ['guides/web-service/#账单与历史'],
  'changelog/ui/': ['guides/upgrade-020/'],
  'changelog/cli/': ['developer/sdk/'],
};
let count = 0;
const problems = [];
for (const [from,{ links }] of pages) {
  for (const href of links) {
    if (!/^(?:\/[^/]|\/$|#)/.test(href)) continue;
    const [path, fragment] = href.split('#');
    if (path && !path.endsWith('/')) continue;
    const target = pages.get(path || from);
    if (!target || (fragment && !target.ids.has(fragment))) problems.push(from + ' → ' + href);
    count++;
  }
}
for (const [from,refs] of Object.entries(moved)) {
  for (const link of refs) if (!pages.get('/'+from)?.body.has('/'+link)) problems.push('Missing '+from+' → '+link);
}
assert.deepEqual(problems,[]);
console.log(pages.size+' static pages, '+count+' internal links and '+Object.values(moved).flat().length+' migrated entries verified');
