import { useEffect, useRef, useState } from 'react';
import { Search, X, ChevronLeft, Terminal, ArrowUpRight, Download, MonitorPlay, CornerDownLeft, ChevronRight, CircleHelp } from 'lucide-react';
import { suggestions, commands, demos, matches, type Item, type Level, installChoices, docResults, navigate, restoreHighlight } from './catalog';
import './palette.css';

type Step = { level: Level; query: string; index: number };
const start: Step = { level: 'search', query: '', index: 0 };

export default function Palette() {
  const dialog = useRef<HTMLDialogElement>(null);
  const field = useRef<HTMLInputElement>(null);
  const [open, setOpen] = useState(false);
  const [stack, setStack] = useState<Step[]>([start]);
  const [back, setBack] = useState(false);
  const [hits, setHits] = useState<Item[]>([]);
  const [message, setMessage] = useState('');
  const [pending, setPending] = useState(false);
  const [warning, setWarning] = useState('');
  const [composing, setComposing] = useState(false);
  const awaitingResult = useRef(false);
  const { level, query, index } = stack[stack.length - 1];
  const text = query.trim();
  const plain = level === 'search';
  const onTouch = () => matchMedia('(pointer: coarse)').matches;

  function close() {
    awaitingResult.current = false;
    dialog.current?.close();
    setOpen(false);
  }
  function show() {
    window.dispatchEvent(new Event('ipgw:close-nav'));
    setStack([start]); setBack(false); setMessage(''); setOpen(true);
    dialog.current?.showModal();
    field.current?.focus({ preventScroll: true });
  }
  function change(patch: Partial<Step>) {
    setStack(previous => [...previous.slice(0,-1), { ...previous[previous.length - 1], ...patch }]);
  }
  function next(target: Level, initial = '') {
    awaitingResult.current = false;
    setBack(false); setMessage('');
    setStack(previous => [...previous, { level: target, query: initial, index: 0 }]);
    if (onTouch() && target !== 'commands') field.current?.blur();
    else field.current?.focus({ preventScroll: true });
  }
  function pop() {
    if (stack.length === 1) return close();
    setBack(true); setMessage('');
    setStack(previous => previous.slice(0,-1));
    field.current?.focus({ preventScroll: true });
  }

  useEffect(() => {
    const button = document.querySelector('[data-open-modal]');
    function shortcut(event: KeyboardEvent) {
      if (event.defaultPrevented || event.isComposing || event.altKey || event.shiftKey ||
          !(event.ctrlKey || event.metaKey) || event.key.toLowerCase() !== 'k') return;
      if (!dialog.current?.open && (document.querySelector('dialog[open],.simulator[data-expanded=true],iframe[data-rule-dialog]') ||
          (event.target instanceof Element && event.target.closest('input,textarea,select,[contenteditable=true],.terminal-window')))) return;
      event.preventDefault();
      if (dialog.current?.open) field.current?.focus();
      else show();
    }
    button?.dispatchEvent(new Event('ipgw:palette-ready'));
    button?.addEventListener('click', show);
    document.addEventListener('keydown', shortcut);
    restoreHighlight();
    if (button?.getAttribute('aria-busy') === 'true') {
      button.removeAttribute('aria-busy');
      show();
    }
    return () => { button?.removeEventListener('click', show); document.removeEventListener('keydown', shortcut); };
  }, []);
  useEffect(() => {
    if (!open || !window.visualViewport) return;
    const viewport = window.visualViewport;
    const sync = () => dialog.current?.style.setProperty('--panel-height', viewport.height + 'px');
    sync();
    viewport.addEventListener('resize', sync);
    return () => viewport.removeEventListener('resize', sync);
  }, [open]);
  useEffect(() => {
    setHits([]); setWarning('');
    if (!open || !plain || !text || composing) { setPending(false); return; }
    let active = true;
    setPending(true);
    const timer = window.setTimeout(() => {
      docResults(text).then(rows => {
        if (!active) return;
        setHits(rows);
        if (awaitingResult.current) {
          awaitingResult.current = false;
          run(suggestions(text, rows).rows[0]);
        }
      }).catch(() => {
        if (active) setWarning('全文索引暂时不可用，可使用下方入口或重新搜索。');
      }).finally(() => { if (active) setPending(false); });
    }, 80);
    return () => { active = false; clearTimeout(timer); };
  }, [open, plain, text, composing]);
  useEffect(() => {
    if (!open) return;
    dialog.current?.querySelector('[aria-selected=true]')?.scrollIntoView({ block: 'nearest' });
  }, [open, index, level, hits]);
  useEffect(() => {
    if (!message) return;
    const timer = setTimeout(() => setMessage(''), 2300);
    return () => clearTimeout(timer);
  }, [message]);

  const options = open ? (plain ? suggestions(text, hits) : level === 'commands' ?
    { title: '常用命令', rows: commands().filter(item => matches(item,text)) } : installChoices(level,text)) : {title:'',rows:[]};
  const { title, rows } = options;
  const selected = Math.max(0, Math.min(index, rows.length - 1));
  function run(item?: Item) {
    if (!item || composing) return;
    if (item.next) return next(item.next);
    if (item.copy) {
      navigator.clipboard?.writeText(item.copy).then(() => setMessage('已复制'), () => setMessage('请手动复制'))
        ?? setMessage('请手动复制');
      return;
    }
    close();
    if (item.href) navigate(item, plain ? text : '');
    else item.run?.();
  }
  function update(value: string) {
    awaitingResult.current = false;
    if (plain && value.startsWith('>')) { next('commands', value.slice(1).trimStart()); return; }
    setMessage(''); setHits([]);
    change({ query: value, index: 0 });
  }
  const preview = 'preview' in options ? options.preview : undefined;
  return <dialog ref={dialog} className="ipgw-palette" aria-label="搜索与命令"
    onCancel={event => { event.preventDefault(); if (!composing) pop(); }}
    onClick={event => { if (event.target === dialog.current) close(); }}
    onKeyDown={event => {
      if (composing || event.nativeEvent.isComposing) return;
      // Repeated native dialog cancels may be non-cancelable. Handle the
      // keyboard here and keep onCancel for platform back gestures.
      if (event.key === 'Escape') {
        event.preventDefault();
        event.stopPropagation();
        if (!event.repeat) pop();
        return;
      }
      if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
        event.preventDefault();
        if (rows.length) change({ index: (selected + (event.key === 'ArrowDown' ? 1 : -1) + rows.length) % rows.length });
        field.current?.focus({ preventScroll: true });
      }
      if (event.target !== field.current) return;
      if (event.key === 'Enter') {
        event.preventDefault();
        if (pending && !rows.length) awaitingResult.current = true;
        else run(rows[selected]);
      }
      if (event.key === 'Backspace' && !query && !plain) { event.preventDefault(); pop(); }
    }}>
    <div className="palette-body">
      <div className="palette-input">
        {plain ? <Search/> : <button aria-label="返回上一级" onClick={pop}><ChevronLeft/></button>}
        {!plain && <span className="palette-prefix">{level === 'commands' ? '>' : title}</span>}
        <input type="text" ref={field} role="combobox" aria-label={plain ? '搜索文档和功能' : '筛选命令'}
          aria-expanded={open} aria-controls="palette-list" aria-activedescendant={rows.length ? 'choice-' + selected : undefined}
          autoComplete="off" autoCorrect="off" spellCheck={false} value={query} enterKeyHint="search"
          placeholder={plain ? '搜索文档和功能' : level === 'commands' ? '输入命令' : '筛选'}
          onCompositionStart={() => setComposing(true)} onCompositionEnd={() => setComposing(false)}
          onChange={event => update(event.target.value)} />
        <button aria-label="关闭搜索" onClick={close}><kbd>Esc</kbd><X/></button>
      </div>
      {plain && !text && <div className="palette-shortcuts">
        <button onClick={() => next('commands')}><Terminal/>命令</button>
        <button onClick={() => next('install')}><Download/>下载与安装</button>
        <button onClick={() => run(demos[0])}><MonitorPlay/>在线体验</button>
      </div>}
      <div className="palette-scroll" key={String(level)} data-back={back}>
        {preview && <div className="palette-preview"><b>{preview.title}</b><span>{preview.note}</span><code>{preview.code}</code></div>}
        <div className="palette-label" role="status">{warning || (plain && text ? pending ? '正在搜索…' : '找到 ' + rows.length + ' 个结果' : title)}</div>
        <div id="palette-list" role="listbox" aria-label={title || '搜索结果'}>
          {rows.map((item, i) => {
            const Icon = item.icon || ArrowUpRight;
            const content = <><Icon/><span><b>{item.label}</b>{item.excerpt && <small>{item.excerpt}</small>}</span>
              <em>{item.kind}</em>{item.next ? <ChevronRight/> : <CornerDownLeft/>}</>;
            const props = {
              id: 'choice-' + i, role: 'option', tabIndex: -1, 'aria-selected': selected === i,
              onPointerMove: (e: React.PointerEvent) => { if (e.pointerType === 'mouse' && i !== selected) change({ index: i }); },
              onClick: (e: React.MouseEvent) => {
                if (item.href && (e.ctrlKey || e.metaKey || e.shiftKey || e.altKey)) return;
                e.preventDefault(); run(item);
              }
            };
            return item.href ? <a key={i} {...props} href={item.href}>{content}</a> :
              <button key={i} {...props}>{content}</button>;
          })}
        </div>
        {!rows.length && !pending && <div className="palette-empty">没有匹配项，试试更短的关键词。</div>}
      </div>
      <div className="palette-footer">
        <span aria-live="polite">{message}</span>
        {!message && <><span><kbd>↑</kbd><kbd>↓</kbd> 选择</span><span><kbd>↵</kbd> 打开</span></>}
        {plain ? <button onClick={() => next('commands')}><kbd>&gt;</kbd> 命令</button> :
          <button onClick={pop}>上一步</button>}
        <button aria-label="搜索帮助" onClick={() => level === 'help' ? pop() : next('help')}><CircleHelp/>帮助</button>
      </div>
    </div>
  </dialog>;
}
