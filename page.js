'use strict';
const DAY = 86400, NAMES = { claude: 'Claude', codex: 'Codex' };
const ICONS = {
  open: 'M7 17L17 7M9 7h8v8', tick: 'M5 12.5l4.5 4.5L19 7.5', alarm: 'M12 4L2.5 20h19zM12 10v4M12 17v.5',
  globe: 'M12 22a10 10 0 1 0 0-20 10 10 0 0 0 0 20zM2 12h20M12 2a15.3 15.3 0 0 1 4 10 15.3 15.3 0 0 1-4 10 15.3 15.3 0 0 1-4-10 15.3 15.3 0 0 1 4-10z',
  sun: 'M12 17a5 5 0 1 0 0-10 5 5 0 0 0 0 10zM12 1v2M12 21v2M4.22 4.22l1.42 1.42M18.36 18.36l1.42 1.42M1 12h2M21 12h2M4.22 19.78l1.42-1.42M18.36 5.64l1.42-1.42', moon: 'M21 12.79A9 9 0 1 1 11.21 3 7 7 0 0 0 21 12.79z',
  pen: 'M12 20h9M16.5 3.5a2.12 2.12 0 0 1 3 3L7 19l-4 1 1-4z',
  github: 'M9 19c-5 1.5-5-2.5-7-3m14 6v-3.87a3.37 3.37 0 0 0-.94-2.61c3.14-.35 6.44-1.54 6.44-7A5.44 5.44 0 0 0 20 4.77 5.07 5.07 0 0 0 19.91 1S18.73.65 16 2.48a13.38 13.38 0 0 0-7 0C6.27.65 5.09 1 5.09 1A5.07 5.07 0 0 0 5 4.77a5.44 5.44 0 0 0-1.5 3.78c0 5.42 3.3 6.61 6.44 7A3.37 3.37 0 0 0 9 18.13V22',
  linkedin: 'M16 8a6 6 0 0 1 6 6v7h-4v-7a2 2 0 0 0-4 0v7h-4v-7a6 6 0 0 1 6-6zM2 9h4v12H2zM4 6a2 2 0 1 0 0-4 2 2 0 0 0 0 4z',
};
if (navigator.userAgent.includes('AIPulseMac')) document.documentElement.classList.add('mac');

function el(tag, cls, ...kids) {
  const node = document.createElement(tag);
  if (cls) node.className = cls;
  node.append(...kids.filter(k => k !== null && k !== undefined && k !== ''));
  return node;
}
function icon(name) {
  const NS = 'http://www.w3.org/2000/svg', svg = document.createElementNS(NS, 'svg'), path = document.createElementNS(NS, 'path');
  svg.setAttribute('viewBox', '0 0 24 24'); svg.setAttribute('aria-hidden', 'true');
  path.setAttribute('d', ICONS[name]); svg.append(path);
  return svg;
}
function to(href, cls, ...kids) { const a = el('a', cls, ...kids); a.href = href; return a; }
function put(node, text) { if (node.textContent !== text) node.textContent = text; }
function sized(node, side, share) { node.style[side] = `${Math.round(share * 1000) / 10}%`; return node; }
const big = (n, word, cls = '') => el('div', `big ${cls}`, typeof n === 'number' ? number(n) : n, el('span', '', word));
const card = (cls, title, ...kids) => el('section', cls, title ? el('h2', '', title) : null, ...kids);
const soft = (...kids) => el('div', 'soft', ...kids);
function fold(key, label, body) { const box = el('details', '', el('summary', '', label), body); box.dataset.key = key; return box; }

/* ---- Light and dark: the person's choice, or else the computer's ---- */
const night = matchMedia('(prefers-color-scheme: dark)');
function dress() {
  const theme = THEME || (night.matches ? 'dark' : 'light'), dark = theme === 'dark';
  document.documentElement.dataset.theme = theme;
  $('theme').setAttribute('aria-checked', String(dark));
  $('theme').querySelector('path').setAttribute('d', ICONS[dark ? 'sun' : 'moon']);
  for (const b of document.querySelectorAll('.trio button')) b.setAttribute('aria-pressed', String(b.dataset.wear === THEME));
  window.webkit?.messageHandlers.allowAlerts?.postMessage(theme); // the window around the page follows
  window.darkWindow?.(dark);
}
function wear(theme, from) { THEME = theme; wipe(dress, from); tell(`/settings?theme=${theme}`); }
night.addEventListener('change', dress);
$('theme').onclick = () => wear(document.documentElement.dataset.theme === 'dark' ? 'light' : 'dark', $('theme'));
dress();

const midnight = days => { const d = new Date(); return new Date(d.getFullYear(), d.getMonth(), d.getDate() - days); };
const isoDay = d => `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
const clock = seconds => ({ hour: '2-digit', minute: '2-digit', hourCycle: 'h23', ...(seconds && { second: '2-digit' }) });
function when(at, seconds) {
  const date = new Date(at * 1000);
  if (date >= midnight(0)) return date.toLocaleTimeString(DATES, clock(seconds));
  return date.toLocaleDateString(DATES, date >= midnight(6) ? { weekday: 'short' } : { day: 'numeric', month: 'short' });
}
const since = new Intl.RelativeTimeFormat(NUMBERS, { numeric: 'auto' });
function ago(at, now) {
  const minutes = Math.max(0, Math.round((now - at) / 60));
  if (minutes < 1) return since.format(0, 'second');
  const [n, unit] = minutes < 60 ? [minutes, 'minute'] : minutes < 1440 ? [Math.floor(minutes / 60), 'hour'] : [Math.floor(minutes / 1440), 'day'];
  return number(n, { style: 'unit', unit, unitDisplay: 'short' });
}
// A large number as [figures, word], such as ['1.2', 'billion'], in the language's own steps.
const long = new Intl.NumberFormat(NUMBERS, { notation: 'compact', compactDisplay: 'long', maximumFractionDigits: 1 });
function millions(n) {
  const parts = long.formatToParts(n), text = keep => parts.filter(p => (p.type === 'compact') === keep && p.type !== 'literal').map(p => p.value).join('');
  return [text(false), text(true)];
}
const short = n => number(n, { notation: 'compact', maximumFractionDigits: 1 });

/* ---- Remembered on this computer ---- */
function recall(key, otherwise) { try { return JSON.parse(localStorage.getItem(key)) ?? otherwise; } catch { return otherwise; } }
function remember(key, value) { try { localStorage.setItem(key, JSON.stringify(value)); } catch { /* still works until the page is refreshed */ } }
let only = recall('tool', '');
if (!NAMES[only]) only = '';
const opened = new Set(recall('open-projects', []));

// Asks the engine to do something; other websites can't send this header.
const tell = path => fetch(path, { method: 'POST', headers: { 'X-AI-Pulse': '1' } }).then(reply => reply.ok, () => false);

/* ---- Shared pieces ---- */
const pageOf = s => `#${s.tool}/${s.id}`;
const isStuck = s => s.state === 'working' && !!s.stuck;
const stateOf = s => s.state === 'waiting' ? 'waiting' : isStuck(s) ? 'stuck' : s.state === 'working' ? 'working' : 'stopped';
const WORDS = { waiting: say('Waiting for you'), stuck: say('Stuck'), working: say('Working'), stopped: say('Stopped') };
const COUNTED = { waiting: n => say('waiting', n), stuck: n => say('stuck', n), working: n => say('working', n), stopped: n => say('stopped', n) }; // after a number
const pill = (state, text = WORDS[state]) => { const p = el('span', `pill ${state}`, text); p.title = text; return p; };
const APPS = /^(claude|codex):/; // these open by their link; a session in an editor needs its window found first
function leap(s, cls, ...kids) {
  const a = to(s.link, cls, ...kids);
  if (!APPS.test(s.link)) a.dataset.editor = new URLSearchParams({ tool: s.tool, id: s.id });
  return a;
}
function jump(s) {
  return s.link ? leap(s, 'open', say('Open session'), icon('open')) : el('span', 'where', s.open ? s.where : say('Closed'));
}
function jumpIcon(s) {
  if (!s.link) return null;
  const a = leap(s, 'round', icon('open')), app = a.dataset.editor ? s.where : NAMES[s.tool];
  a.title = say('Open in {0}', app);
  a.setAttribute('aria-label', `${a.title}: ${s.title}`);
  return a;
}
function meter(done, left) {
  const bar = el('div', 'meter');
  bar.setAttribute('role', 'img');
  bar.setAttribute('aria-label', tally(done, left));
  for (const [n, cls] of [[done, ''], [left, 'left']]) if (n) { const part = el('i', cls); part.style.flex = `${n} 1 0`; bar.append(part); }
  if (!done && !left) bar.append(el('i', 'none'));
  return bar;
}
function tally(done, left) { return [done && say('{0} done', done), left && say('{0} queued', left)].filter(Boolean).join(' · ') || say('No step list'); }
function chart(rows) {
  const days = [...Array(7)].map((_, i) => midnight(6 - i)), sum = days.map(d => rows.filter(r => r.day === isoDay(d)).reduce((n, r) => n + cost(r), 0));
  const top = Math.max(...sum, 1), name = (d, i) => i === 6 ? say('Today') : d.toLocaleDateString(DATES, { weekday: 'short' });
  const box = el('div', 'days', ...days.map((d, i) => el('div', i === 6 ? 'today' : '', el('span', '', short(sum[i]).replace(/\s+(?=\p{L}{2})/u, '\n')),
    el('i', '', sized(el('i', sum[i] ? 'some' : ''), 'height', sum[i] / top)), el('span', '', name(d, i)))));
  box.setAttribute('role', 'img');
  box.setAttribute('aria-label', `${say('Tokens, 7 days')}: ${days.map((d, i) => `${name(d, i)} ${short(sum[i])}`).join(', ')}`);
  return box;
}
// A finished session has no page here any more, so only one that is still listed is a link.
let listed = new Set();
const entry = (i, cls, ...kids) => listed.has(`${i.tool}/${i.id}`) ? to(pageOf(i), cls, ...kids) : el('div', cls, ...kids);
const cost = r => r.new + r.written + r.made; // what is read again from the cache would hide everything else
const total = rows => rows.reduce((n, r) => n + cost(r), 0);
const reading = p => p.ready ? null : soft(say('Reading past sessions') + (p.total ? ` · ${number(p.read)} / ${number(p.total)}` : ''));

/* ---- Live ---- */
function live(data) {
  const { sessions, at } = data.status, fresh = sessions.filter(s => s.state !== 'idle' || s.lastAt > at - DAY);
  const asks = fresh.filter(s => s.waiting).sort((a, b) => b.waiting.at - a.waiting.at), stuck = fresh.filter(isStuck);
  const groups = new Map();
  for (const s of fresh) { const key = s.folder || s.project; groups.set(key, [...(groups.get(key) || []), s]); }
  const count = state => fresh.filter(s => stateOf(s) === state).length;
  const words = (s, title, under) => to(pageOf(s), 'words', el('b', 'two', title), el('span', 'soft clip', under));
  const ask = s => el('div', 'ask', words(s, s.waiting.text, `${s.title} · ${s.project} · ${ago(s.waiting.at, at)}`), jump(s));

  const score = big(asks.length, say('waiting for you', asks.length));
  const hero = card('hero', '', el('div', 'top', score,
    soft(`${say('{0} projects', groups.size)} · ${say('{0} sessions', fresh.length)}`)));
  if (fresh.length) hero.append(...strip(fresh, score, asks, ask));
  const left = el('div', 'col', hero);
  if (stuck.length) {
    left.append(card('stuck-card', '', ...stuck.map(s => el('div', 'stuck-row', el('span', 'sign', icon('alarm')),
      words(s, say('{0} looks stuck', s.title), `${s.stuck} · ${s.project}`), jump(s)))));
  }
  const order = [...groups].sort(([, a], [, b]) => a[0].project.localeCompare(b[0].project));
  left.append(groups.size ? card('', say('Projects'), el('div', 'tiles', ...order.map(([key, group]) => tile(key, group))))
    : card('', say('Projects'), soft(say('No session was used today.'))));

  const right = el('div', 'col side'), rows = data.usage.rows.filter(mine), sum = total(rows);
  const more = to('#usage', 'round', icon('open'));
  more.setAttribute('aria-label', say('Usage'));
  right.append(card('smoke', '', el('div', 'top', el('div', '', el('h2', '', say('Tokens, 7 days')), big(...millions(sum), 'small')), more), reading(data.usage) || chart(rows)));
  const { done, open } = today(data.day), last = [...done].sort((a, b) => b.at - a.at).slice(0, 3);
  right.append(card('green grow', say('Finished today'), big(done.length, say('of {0}', done.length + open.length), 'mid'), reading(data.day),
    ...last.map(i => entry(i, 'tick', icon('tick'), el('div', '', el('b', 'two', i.text), soft(`${i.project} · ${when(i.at)}`))))));
  return { title: say('Live status'), body: el('div', 'cols', left, right) };
}
/* The strip of states. A click on one opens its sessions, of every project, right under it; the next click closes them again. */
let picked = '';
function strip(fresh, score, asks, ask) {
  const of = state => fresh.filter(s => stateOf(s) === state), states = ['waiting', 'stuck', 'working', 'stopped'].filter(state => of(state).length);
  if (!states.includes(picked)) picked = '';
  const under = el('div', 'under'), bar = el('div', 'states', ...states.map(state => {
    const part = el('button', state, number(of(state).length), el('span', '', COUNTED[state](of(state).length)));
    part.type = 'button';
    part.dataset.key = `state:${state}`;
    part.style.flex = `${of(state).length} 1 0`;
    part.onclick = () => { picked = picked === state ? '' : state; smooth(show, () => [...pieces(), [bar, 'strip']]); };
    return part;
  }));
  if (states.includes('waiting')) { score.classList.add('press'); score.onclick = () => bar.querySelector('.waiting').click(); }
  function show() {
    for (const part of bar.children) part.setAttribute('aria-expanded', String(part.dataset.key === `state:${picked}`));
    bar.classList.toggle('picking', !!picked);
    under.replaceChildren(...!picked || picked === 'waiting' ? questions(picked ? asks : asks.slice(0, 3), picked ? [] : asks.slice(3), ask)
      : [el('ol', 'rows', ...of(picked).sort((a, b) => b.lastAt - a.lastAt).map(s => sessionRow(s, s.project)))]);
  }
  show();
  return [bar, under];
}
function questions(first, rest, ask) {
  return [first.length && el('div', 'asks', ...first.map(ask)), rest.length && fold('asks', say('{0} more', rest.length), el('div', 'asks', ...rest.map(ask)))].filter(Boolean);
}
function sessionRow(s, project) {
  const state = stateOf(s), under = [project, s.now[0]?.text || tally(s.done.length, s.queued.length)].filter(Boolean).join(' · ');
  return el('li', '', to(pageOf(s), 'main', el('b', 'clip', s.title), el('span', 'soft clip', under)), pill(state, state === 'stopped' ? `${WORDS.stopped} · ${when(s.lastAt)}` : undefined), jumpIcon(s));
}
// An open project takes the whole row it was in, so it stays under the pointer; the others of that row follow it.
let tiles = [];
function arrange() {
  const grid = tiles[0]?.parentElement;
  if (!grid) return;
  const columns = getComputedStyle(grid).gridTemplateColumns.split(' ').length, order = [];
  let row = [];
  for (const t of tiles) {
    if (t.classList.contains('on')) order.push(t); else row.push(t);
    if (row.length === columns) { order.push(...row); row = []; }
  }
  order.push(...row);
  if (order.every((t, i) => grid.children[i] === t)) return;
  const active = document.activeElement;
  grid.append(...order);
  if (grid.contains(active)) active.focus({ preventScroll: true });
}
addEventListener('resize', arrange);
function tile(key, group) {
  const done = group.reduce((n, s) => n + s.done.length, 0), queued = group.reduce((n, s) => n + s.queued.length + s.now.length, 0);
  const arrow = el('span', 'arrow'), head = el('button', 'head', el('span', 'name', el('span', 'clip', group[0].project), arrow), el('span', 'soft', tally(done, queued)), meter(done, queued));
  head.type = 'button';
  head.dataset.key = `project:${key}`;
  const box = el('div', 'tile', head); box.dataset.key = `tile:${key}`;
  const rank = { waiting: 0, stuck: 1, working: 2, stopped: 3 };
  const list = el('ol', 'rows', ...[...group].sort((a, b) => rank[stateOf(a)] - rank[stateOf(b)] || a.title.localeCompare(b.title)).map(s => sessionRow(s)));
  const show = () => {
    const on = opened.has(key);
    box.classList.toggle('on', on);
    head.setAttribute('aria-expanded', String(on));
    if (on) box.append(list); else list.remove();
  };
  head.onclick = () => { if (!opened.delete(key)) opened.add(key); remember('open-projects', [...opened]); smooth(() => { show(); arrange(); }, pieces); };
  show();
  return box;
}

/* ---- Today ---- */
const mine = item => !only || item.tool === only;
function today(day) {
  const all = kind => day.projects.flatMap(p => p[kind].filter(mine).map(i => ({ ...i, project: p.project })));
  return { done: all('done'), open: all('open') };
}
function dayPage(data) {
  const { done, open } = today(data.day), stuck = new Set(data.status.sessions.filter(isStuck).map(s => `${s.tool}/${s.id}`));
  const link = i => { const a = entry(i, 'main two', i.text); a.title = i.title; return a; };
  const finished = i => el('li', '', icon('tick'), link(i), el('span', 'soft', when(i.at)));
  const still = i => {
    const state = i.state === 'working' && stuck.has(`${i.tool}/${i.id}`) ? 'stuck' : i.state === 'queued' ? 'stopped' : i.state;
    return el('li', '', el('span', 'ring'), link(i), pill(state, i.note || (state === 'stopped' ? say('Queued') : undefined)));
  };
  const cards = data.day.projects.map(p => ({ ...p, done: p.done.filter(mine).reverse(), open: p.open.filter(mine) })).filter(p => p.done.length || p.open.length).map(p => {
    const box = card('', p.project, el('ol', 'items', ...p.done.slice(0, 5).map(finished)));
    if (p.done.length > 5) box.append(fold(`done:${p.folder || p.project}`, say('{0} more', p.done.length - 5), el('ol', 'items', ...p.done.slice(5).map(finished))));
    if (p.open.length) box.append(el('ol', 'items', ...p.open.slice(0, 5).map(still)));
    if (p.open.length > 5) box.append(fold(`open:${p.folder || p.project}`, say('{0} more', p.open.length - 5), el('ol', 'items', ...p.open.slice(5).map(still))));
    return box;
  });
  return { title: say('Today'), sub: new Date().toLocaleDateString(DATES, { weekday: 'long', day: 'numeric', month: 'long' }),
    body: el('div', '', card('green sum', '', el('div', 'pair', big(done.length, say('finished', done.length), 'mid'), big(open.length, say('still open', open.length), 'mid')), reading(data.day)),
      el('div', 'cards', ...cards)) };
}

/* ---- Usage ---- */
function usagePage(data) {
  const rows = data.usage.rows.filter(mine), now = rows.filter(r => r.day === isoDay(new Date())), reused = rows.reduce((n, r) => n + r.cached, 0);
  const add = (list, key) => { const all = new Map(); for (const r of list) { const k = key(r); all.set(k, { row: r, n: (all.get(k)?.n || 0) + cost(r) }); } return [...all.values()].sort((a, b) => b.n - a.n); };
  const projects = add(rows, r => r.folder || r.project), top = projects[0]?.n || 1;
  const share = ({ row, n }) => el('li', 'share', el('div', '', el('span', 'clip', row.project), el('span', '', short(n))), el('i', '', sized(el('i'), 'width', n / top)));
  const by = card('', say('By project, 7 days'), projects.length ? el('ol', '', ...projects.slice(0, 6).map(share)) : soft(say('Nothing used yet.')));
  if (projects.length > 6) by.append(fold('projects', say('{0} more', projects.length - 6), el('ol', '', ...projects.slice(6).map(share))));
  const best = add(now, r => r.id).slice(0, 5);
  return { title: say('Usage'), sub: say('{0} tokens today', short(total(now))), body: el('div', 'cols',
    el('div', 'col', card('smoke tall', '', el('h2', '', say('Tokens, 7 days')), big(...millions(total(rows)), 'small'), reading(data.usage) || chart(rows),
      reused ? el('p', 'soft foot', say('Text read again from memory is not counted: {0}.', short(reused))) : null),
    card('', say('Top sessions today'), best.length ? el('ol', 'pairs', ...best.map(({ row, n }) => el('li', '', entry(row, 'two', row.title), el('b', '', short(n))))) : soft(say('Nothing used yet.')))), el('div', 'col side', by)) };
}

/* ---- History ---- */
function historyPage(data) {
  const { sessions, more } = data.search;
  const row = s => {
    const why = s.matches[0], place = listed.has(`${s.tool}/${s.id}`) ? pageOf(s) : s.link;
    const text = [s.project, why && (why.kind === 'file' ? why.text.split(/[\\/]/).pop() : why.text)].filter(Boolean).join(' · ');
    const words = [el('b', 'clip', s.title), el('span', 'soft clip', text)], main = place ? to(place, 'main', ...words) : el('div', 'main', ...words);
    main.title = why ? why.text : s.title;
    return el('li', '', main, el('span', 'soft', when(s.lastAt)), jumpIcon(s) || el('span', 'round none'));
  };
  return { title: say('History'), sub: say('Find a past session'), body: card('', '',
    sessions.length ? el('ol', 'rows', ...sessions.map(row)) : reading(data.search) || soft(say('Nothing found for “{0}”.', asked)),
    more ? el('p', 'soft foot', say('Only the newest 50 are shown. Search to find older ones.')) : null) };
}

/* ---- Pictures: the newest one, the others small, any of them large on a click ---- */
let shownPictures = { key: '', card: null }, viewing = { list: [], at: 0 };
function gallery(s) {
  const list = s.pictures.map(p => ({ ...p, src: `/picture?tool=${s.tool}&id=${s.id}&key=${p.key}&v=${Math.round(p.at * 1000)}` }));
  const key = list.map(p => p.src).join();
  if (shownPictures.key === key) return shownPictures.card; // the same pictures: keep them, so they don't flicker
  const show = (p, i, cls) => {
    const img = el('img');
    img.alt = p.name;
    img.src = p.src;
    if (!i) img.onload = () => img.classList.toggle('tall', img.naturalHeight > img.naturalWidth * 2.4);
    const button = el('button', cls, img);
    button.type = 'button';
    button.dataset.key = p.key;
    button.setAttribute('aria-label', p.name);
    button.onclick = () => { viewing = { list, at: i }; view(); $('viewer').showModal(); fly(button); };
    return button;
  };
  const box = card('', say('Pictures'), soft(say('Newest from {0}. It may show unfinished work.', when(list[0].at))), show(list[0], 0, 'photo'));
  if (list.length > 1) box.append(el('div', 'thumbs', ...list.slice(1).map((p, i) => show(p, i + 1, 'thumb'))));
  shownPictures = { key, card: box };
  return box;
}
function view() {
  const { list, at } = viewing, p = list[at];
  $('viewer').classList.remove('full');
  $('big').style.width = '';
  $('stage').scrollTo(0, 0);
  $('big').src = p.src;
  $('big').alt = p.name;
  put($('which'), `${p.name} · ${when(p.at)}${list.length > 1 ? ` · ${number(at + 1)} / ${number(list.length)}` : ''}`);
  $('before').hidden = $('after').hidden = list.length < 2;
}
function turnTo(step) {
  if (viewing.list.length < 2) return;
  viewing.at = (viewing.at + step + viewing.list.length) % viewing.list.length;
  view();
  play($('big'), [{ opacity: 0, transform: `translateX(${step * 40}px)` }, {}], 260);
}
const thumbOf = p => [...document.querySelectorAll('.photo, .thumb')].find(b => b.dataset.key === p?.key);
function leave() {
  if ($('viewer').classList.contains('full')) return zoom();
  fly(thumbOf(viewing.list[viewing.at]), true).then(() => $('viewer').close());
}
$('before').onclick = () => turnTo(-1);
$('after').onclick = () => turnTo(1);
$('viewer').onclose = () => thumbOf(viewing.list[viewing.at])?.focus({ preventScroll: true });
$('viewer').oncancel = e => { e.preventDefault(); leave(); };
$('close').onclick = leave;
$('big').onclick = zoom;
$('stage').onclick = e => { if (e.target === $('stage')) leave(); };
$('viewer').onkeydown = e => { 
  if (e.key === 'ArrowLeft') turnTo(-1);
  if (e.key === 'ArrowRight') turnTo(1);
  if (e.key === 'Enter' && e.target === $('big')) zoom();
};

/* ---- One session ---- */
function sessionPage(data) {
  const s = data.status.sessions.find(s => s.tool === route.tool && s.id === route.id);
  if (!s) return { title: say('Closed'), back: true, body: card('', '', soft(say('That session is no longer open. You can find it in History.'))) };
  const step = (mark, item, note) => el('li', '', mark, el('span', 'main', item.text), el('span', 'soft side', item.note || note));
  const done = s.done.map(d => step(icon('tick'), d, when(d.at))), cut = Math.max(0, done.length - 4), left = s.now.length + s.queued.length;
  const rest = [...done.slice(cut), ...s.now.map(i => step(el('span', 'ring busy'), i, WORDS.working)), ...s.queued.map(i => step(el('span', 'ring'), i, say('Queued')))];
  const state = stateOf(s);
  const work = card('work', '', el('div', 'top', big(done.length, say('of {0} done', done.length + left), 'mid'), el('div', 'top', pill(state), jump(s))));
  if (rest.length) work.append(meter(done.length, left));
  if (cut) work.append(fold('done', say('{0} finished earlier', cut), el('ol', 'items', ...done.slice(0, cut))));
  work.append(rest.length ? el('ol', 'items', ...rest) : soft(say('No step list')));

  const right = el('div', 'col side');
  if (s.waiting) right.append(card('need', WORDS.waiting, el('p', 'lead', s.waiting.text), s.waiting.options.length ? el('p', 'soft', s.waiting.options.join('  ·  ')) : null));
  if (isStuck(s)) right.append(card('', '', el('div', 'stuck-row', el('span', 'sign', icon('alarm')), el('div', 'words', el('b', '', WORDS.stuck), soft(s.stuck)))));
  if (s.recap) right.append(card('', say('Where it stands'), el('p', 'recap', s.recap.replace(/\|(\s*:?-+:?\s*\|)+/g, '|').replace(/\s*\|[\s|]*/g, ' · '))));
  const now = card('', say(s.state === 'working' ? 'Happening now' : 'Last actions'), s.actions.length
    ? el('ol', '', ...s.actions.map(a => el('li', 'act', el('time', '', when(a.at, true)), el('span', 'two', a.text)))) : soft(say('Nothing recorded yet.')));
  if (s.repo) now.append(el('p', 'soft foot', say('Changed files in the project: {0}. Last saved step {1}: {2}', s.repo.changed, when(s.repo.at), s.repo.subject)));
  right.append(now);
  if (s.pictures?.length) right.append(gallery(s));
  return { title: s.title, sub: `${s.project} · ${NAMES[s.tool]} · ${s.open ? s.where : say('Closed')}`, back: true, body: el('div', 'cols', el('div', 'col', work), right) };
}

/* ---- Keeping it live ---- */
const PAGES = { live, today: dayPage, usage: usagePage, history: historyPage, about: aboutPage, session: sessionPage };
const BACK = { live: say('Live status'), today: say('Today'), usage: say('Usage'), history: say('History'), about: say('About') };
let route = {}, came = 'live', asked = '', drawn = '', filter = '', timer = 0, turn = 0;
const kept = {}; // answers that change slowly are asked for once a minute
async function ask(path, seconds = 0) {
  const old = kept[path];
  if (seconds && old && Date.now() - old.at < (old.found.ready === false ? 2 : seconds) * 1000) return old.found;
  const reply = await fetch(path, { cache: 'no-store' });
  if (!reply.ok) throw new Error(`${path} answered ${reply.status}`);
  const found = await reply.json();
  if (seconds) kept[path] = { at: Date.now(), found };
  return found;
}
function where() {
  const [head, id] = location.hash.slice(1).split('/');
  return NAMES[head] && id ? { page: 'session', tool: head, id } : { page: head !== 'session' && PAGES[head] ? head : 'live' };
}
const keyOf = n => n.dataset.key || n.closest('details')?.dataset.key || n.getAttribute('href') || '';
function draw(data) {
  const page = data.status.tools.length || route.page === 'about' ? PAGES[route.page](data) : { title: say('Live status'), body: card('', say('No Claude or Codex here yet'),
    soft(say('Install Claude, Codex or ChatGPT on this computer, and its sessions show up here by themselves.'))) };
  const open = new Set([...document.querySelectorAll('details[open]:not([data-shut])')].map(d => d.dataset.key));
  const active = document.activeElement, focused = $('view').contains(active) ? keyOf(active) : '';
  put($('title'), page.title); put($('sub'), page.sub || '');
  document.title = page.title;
  document.querySelector('header').classList.toggle('long', !!page.back);
  $('back')?.remove();
  if (page.back) { const back = to(came === 'live' ? '#' : `#${came}`, '', `‹ ${BACK[came]}`); back.id = 'back'; $('heading').prepend(back); }
  field.placeholder = say(route.page === 'history' ? 'Search requests, projects, files' : 'Search sessions');
  $('view').replaceChildren(page.body);
  tiles = [...document.querySelectorAll('.tile')];
  arrange();
  for (const d of document.querySelectorAll('details')) d.open = open.has(d.dataset.key);
  if (focused) [...document.querySelectorAll('#view a, #view summary, #view button')].find(n => keyOf(n) === focused)?.focus({ preventScroll: true });
}

/* A page that opens grows out of what was clicked, and its blocks follow. Back returns to the page as it was left.
   While a page stays open, only what changed on it moves. */
const spots = {}; // how far each page was scrolled
function change(data, left) {
  const entering = left.page !== route.page || left.id !== route.id, out = entering && route.page === 'session', back = entering && left.page === 'session' && !out;
  const now = `${only}/${asked}`, filtered = now !== filter;
  filter = now;
  if (!entering) {
    if (filtered) return smooth(() => draw(data), pieces);
    const was = noted();
    draw(data);
    return notice(was);
  }
  const work = () => $('view').querySelector('.work'), row = r => rowOf(`#${r.tool}/${r.id}`);
  if (left.page) spots[left.page] = scrollY;
  smooth(() => {
    $('view').className = '';
    draw(data);
    scrollTo(0, back ? spots[route.page] || 0 : 0);
    if (!back) enter($('view'), $('title'), out ? work() : null);
  }, after => {
    const one = out ? (after ? work() : row(route)) : back ? (after ? row(left) : work()) : null;
    return one ? [[one, 'opened']] : [];
  });
}
function frame(sessions, tools, update) {
  $('fresh').hidden = !update;
  $('tools').hidden = route.page === 'session' || route.page === 'about' || tools.length < 2;
  $('silent').hidden = !silent || route.page !== 'live';
  for (const a of $('pages').querySelectorAll('a')) if (a.dataset.page === route.page) a.setAttribute('aria-current', 'page'); else a.removeAttribute('aria-current');
  for (const b of $('tools').querySelectorAll('button')) b.setAttribute('aria-pressed', String(b.dataset.tool === only));
  slide($('pages'), '[aria-current]');
  slide($('tools'), '[aria-pressed=true]');
  const alerts = sessions.filter(s => s.waiting || isStuck(s)).length, badge = $('bell').querySelector('span');
  if (badge.hidden && alerts) play(badge, [{ opacity: 0, transform: 'scale(.5)' }, {}], 380);
  badge.hidden = !alerts;
  put(badge, number(alerts));
  $('bell').setAttribute('aria-label', say('Alerts: {0}', alerts));
}
async function look() {
  clearTimeout(timer);
  const round = ++turn, next = where(), key = `${next.page}/${next.id || ''}`;
  try {
    const { page } = next, data = {};
    [data.status, data.usage, data.day, data.search, data.about] = await Promise.all([
      ask(`/status?tool=${next.tool || 'claude'}&id=${encodeURIComponent(next.id || '')}`),
      page === 'live' || page === 'usage' ? ask('/usage?days=7', 60) : null,
      page === 'live' || page === 'today' ? ask('/day', 20) : null,
      page === 'history' ? ask(`/search?q=${encodeURIComponent(asked)}&only=${only}`, 20) : null,
      page === 'about' ? ask('/about') : null]);
    await settled;
    if (round !== turn) return;
    const left = route;
    if (next.page === 'session' && left.page && left.page !== 'session') came = left.page;
    route = next;
    const { status } = data, every = status.sessions;
    if (!status.tools.includes(only)) only = ''; // that tool is gone
    listed = new Set(every.map(s => `${s.tool}/${s.id}`));
    if (page !== 'session') status.sessions = every.filter(mine);
    // Only what the page shows, so it isn't drawn again for nothing.
    const seen = page === 'about' ? null : page === 'session' ? every.find(s => s.tool === next.tool && s.id === next.id)
      : status.sessions.map(({ actions, lastAt, ...s }) => ({ ...s, lastAt: s.state === 'idle' ? lastAt : 0 }));
    const print = JSON.stringify([key, only, status.tools, seen, data.usage, data.day, data.search, data.about, isoDay(new Date()), page === 'live' ? Math.floor(status.at / 60) : 0]);
    frame(every, status.tools, status.update);
    if (print !== drawn) { change(data, left); drawn = print; }
    $('problem').hidden = !status.problems.length;
    put($('problem'), status.problems.length ? say('Could not read: {0}', status.problems.join(', ')) : '');
    $('battery').hidden = status.battery === null || page !== 'live';
    put($('battery'), status.battery === null ? '' : say('This computer is on battery ({0}%). Plug it in and keep it open: the work stops when it sleeps.', status.battery));
  } catch (error) {
    if (round !== turn) return;
    console.error(error);
    $('problem').hidden = false;
    put($('problem'), say('Not connected. Trying again.'));
  }
  if (!document.hidden) timer = setTimeout(look, 3000);
}
/* The app around the page says whether its notifications are off, and opens the system's settings for them. */
let silent = false;
window.alertsOff = off => { silent = off; $('silent').hidden = !silent || route.page !== 'live'; };
$('silent').querySelector('button').onclick = () => window.allowAlerts ? window.allowAlerts() : window.webkit.messageHandlers.allowAlerts.postMessage('');

const field = $('search').querySelector('input');
let typing = 0;
field.oninput = () => {
  clearTimeout(typing);
  typing = setTimeout(() => { asked = field.value.trim(); if (where().page === 'history') look(); else if (asked) location.hash = '#history'; }, 200);
};
$('tools').onclick = e => { const tool = e.target.dataset.tool; if (tool === undefined) return; only = tool; remember('tool', only); look(); };
addEventListener('hashchange', () => {
  if (where().page !== 'history') asked = field.value = '';
  if ($('viewer').open) $('viewer').close();
  look();
});
document.addEventListener('click', async e => {
  const a = e.target.closest('a[data-editor]');
  if (!a) return;
  e.preventDefault();
  a.classList.add('busy');
  const done = await tell(`/open?${a.dataset.editor}`);
  a.classList.remove('busy');
  if (!done) { $('problem').hidden = false; put($('problem'), say('That editor could not be opened.')); }
});
document.addEventListener('keydown', e => {
  if ((e.metaKey || e.ctrlKey) && !e.altKey && e.key.toLowerCase() === 'f') { e.preventDefault(); field.focus(); field.select(); }
  else if (e.key === 'Escape' && !$('viewer').open && route.page === 'session') $('back')?.click();
});
document.addEventListener('visibilitychange', () => { if (!document.hidden) look(); });
look();
