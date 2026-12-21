import ui from './content/docs/changelog/ui.md?raw';
import cli from './content/docs/changelog/cli.md?raw';
import site from './content/docs/changelog/site.md?raw';

function latest(name: string, id: string, source: string) {
  const [, version, entry] = source.split(/^### ([^\r\n]+)\r?$/m);
  const summary = entry.split(/\r?\n/).map(s => s.trim())
    .find(s => s && !/^\d{4}-\d\d-\d\d|^\[发布说明/.test(s));
  if (!version || !summary) throw new Error('Missing release entry for ' + id);
  return {
    name, version, path: '/changelog/' + id + '/',
    href: '/changelog/' + id + '/#' + version.replaceAll('.', ''),
    summary: summary.replace(/^- /, '').replace(/\[([^\]]+)\]\([^)]+\)/g, '$1').replaceAll('`','').split('。')[0] + '。',
  };
}
export const website = latest('官方网站','site',site);
export const timelines = [latest('桌面端与 WebUI','ui',ui),latest('CLI 与 Go SDK','cli',cli),website];
