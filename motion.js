'use strict';
/* How the page moves. Everything here only decorates a change that has already been made, so a click never waits for it.
   With the system's Reduce Motion setting on, every change simply happens. */
const $ = id => document.getElementById(id);

/* ---- The person's language: LANGUAGE and SAID come from /words.js ---- */
const RTL = ['ar', 'fa', 'he', 'ur'].includes(LANGUAGE);
document.documentElement.lang = LANGUAGE;
document.documentElement.dir = RTL ? 'rtl' : 'ltr';
const NUMBERS = `${LANGUAGE}-u-nu-latn`, DATES = LANGUAGE === 'en' ? 'en-GB' : NUMBERS;
const kinds = new Intl.PluralRules(LANGUAGE);
const number = (n, more) => n.toLocaleString(NUMBERS, more);
// Says an English text of ours in that language; {0}, {1} stand for the parts. The first part, if a number, chooses the form.
function say(text, ...parts) {
  let words = SAID[text] ?? text;
  if (typeof words === 'object') words = words[kinds.select(parts[0])] ?? words.other;
  return words.replace(/\{(\d)\}/g, (_, i) => typeof parts[i] === 'number' ? number(parts[i]) : parts[i]);
}
for (const node of document.querySelectorAll('[data-say]')) node.textContent = say(node.textContent);
for (const node of document.querySelectorAll('[aria-label]')) node.setAttribute('aria-label', say(node.getAttribute('aria-label')));
const POINT = (1.5).toLocaleString(NUMBERS).replace(/\d/g, '');
const calm = matchMedia('(prefers-reduced-motion: reduce)');
const OUT = 'cubic-bezier(.23,1,.32,1)', GLIDE = 'cubic-bezier(.2,.8,.2,1)';

function play(node, steps, duration, more) {
  return node && !calm.matches ? node.animate(steps, { duration, easing: OUT, ...more }) : null;
}

/* ---- One state glides into the next ----
   `named(after)` lists [element, name] pairs; an element and the one that has its name after the change become one moving shape. */
let settled = Promise.resolve(), moving = null, marked = [];
function mark(pairs) {
  for (const node of marked) { node.style.viewTransitionName = ''; node.style.viewTransitionClass = ''; }
  const used = new Set();
  marked = pairs.filter(([, name]) => !used.has(name) && used.add(name)).map(([node, name]) => {
    node.style.viewTransitionName = name; node.style.viewTransitionClass = 'piece';
    return node;
  });
}
function smooth(change, named) {
  if (calm.matches || document.hidden || !document.startViewTransition) return change();
  moving?.skipTransition();
  document.documentElement.classList.remove('wiping');
  mark(named(false));
  const mine = moving = document.startViewTransition(() => { change(); if (moving === mine) mark(named(true)); });
  settled = mine.updateCallbackDone.catch(console.error);
  mine.ready.catch(() => {}); // skipped by a newer change
  mine.finished.catch(() => {}).finally(() => { if (moving === mine) { mark([]); moving = null; } });
}
/* Light and dark: the new one spreads as a circle from the control that was pressed until it covers the window. */
function wipe(change, from) {
  if (calm.matches || document.hidden || !document.startViewTransition) return change();
  moving?.skipTransition();
  mark([]);
  const root = document.documentElement, r = from.getBoundingClientRect(), x = r.left + r.width / 2, y = r.top + r.height / 2;
  const far = Math.hypot(Math.max(x, innerWidth - x), Math.max(y, innerHeight - y));
  root.classList.add('wiping'); // one picture of the whole page, with nothing in it moving on its own
  const mine = moving = document.startViewTransition(change);
  mine.ready.then(() => root.animate({ clipPath: [`circle(0px at ${x}px ${y}px)`, `circle(${far}px at ${x}px ${y}px)`] },
    { duration: 450, easing: 'cubic-bezier(.4,0,.2,1)', pseudoElement: '::view-transition-new(root)' })).catch(() => {});
  mine.finished.catch(() => {}).finally(() => { if (moving === mine) moving = null; if (!moving?.wipe) root.classList.remove('wiping'); });
  mine.wipe = true;
}
const names = new Map();
const nameOf = key => { if (!names.has(key)) names.set(key, `p${names.size}`); return names.get(key); };
const inSight = node => { const r = node.getBoundingClientRect(); return r.bottom > 0 && r.top < innerHeight && r.width > 0; };
// The cards and project tiles in sight, by what they are about.
function pieces() {
  return [...document.querySelectorAll('#view section, #view .tile')].filter(inSight)
    .map(n => [n, nameOf(n.dataset.key || n.querySelector('h2')?.textContent || n.className)]);
}
// The row that leads to a page: the one just clicked, or else the first in sight.
let clicked = null;
addEventListener('click', e => { clicked = e.target.closest?.('a'); }, true);
function rowOf(href) {
  const all = [...document.querySelectorAll('#view a')].filter(a => a.getAttribute('href') === href && inSight(a));
  const a = all.includes(clicked) ? clicked : all[0];
  return a && (a.closest('.ask, .stuck-row, li') || a);
}

/* ---- A page opens: title out of its mask, blocks one after another, numbers up to their value ---- */
function enter(view, title, still) {
  if (calm.matches) return;
  if (still) still.style.animation = 'none';
  view.className = 'enter';
  setTimeout(() => { if (view.className === 'enter') view.className = ''; }, 1300);
  reveal(title);
  for (const node of view.querySelectorAll('.big')) count(node.firstChild);
}
const JOINED = /[\p{Script=Arabic}\p{Script=Devanagari}\p{Script=Bengali}\p{Script=Thai}]/u; // letters that lean on each other come word by word
function reveal(node) {
  const text = node.textContent, letters = text.length <= 24 && !JOINED.test(text);
  const parts = letters ? [...new Intl.Segmenter(undefined, { granularity: 'grapheme' }).segment(text)].map(s => s.segment) : text.split(/(?<=\s)/);
  node.setAttribute('aria-label', text);
  const step = Math.min(22, 300 / parts.length), runs = [];
  node.replaceChildren(...parts.map((part, i) => {
    const mask = document.createElement('span'), inner = document.createElement('span');
    mask.className = 'mask'; inner.textContent = part; mask.append(inner);
    runs.push(play(inner, [{ transform: 'translateY(105%)' }, { transform: 'none' }], 500, { delay: i * step, fill: 'backwards' }));
    return mask;
  }));
  runs.at(-1)?.finished.then(() => {
    if (node.textContent === text) node.textContent = text; // plain text again
    node.removeAttribute('aria-label');
  }, () => {});
}
function count(text) {
  if (!text) return;
  const final = text.data, [whole, part = ''] = final.split(POINT), value = Number(`${whole.replace(/\D/g, '')}.${part}`), digits = part.length;
  if (!value) return;
  const from = performance.now();
  const tick = at => {
    const done = Math.min(1, Math.max(0, (at - from) / 900));
    text.data = done === 1 ? final : number(value * (1 - (1 - done) ** 3), { minimumFractionDigits: digits, maximumFractionDigits: digits });
    if (done < 1) if (text.isConnected) requestAnimationFrame(tick); else text.data = final;
  };
  tick(from);
}

/* ---- A page that stays open: only what is new moves ---- */
const LINES = '.act > span, .items .main, .tick b, .ask b, .stuck-row b';
const numbers = () => [...document.querySelectorAll('#view .big, #view .states div, #view .tile .head > .soft')];
function noted() {
  return { lines: new Set([...document.querySelectorAll(LINES)].map(n => n.textContent)), numbers: numbers().map(n => n.textContent) };
}
function notice(was) {
  numbers().forEach((n, i) => { if (was.numbers[i] !== undefined && was.numbers[i] !== n.textContent) play(n, [{ opacity: .35 }, {}], 250); });
  for (const n of document.querySelectorAll(LINES)) {
    if (!was.lines.has(n.textContent)) play(n.closest('li, .ask, .stuck-row, .tick'), [{ opacity: 0, transform: 'translateY(-8px)' }, {}], 300);
  }
}

/* ---- The mark behind the chosen page or tool slides to the next one ---- */
function slide(box, chosen) {
  const mark = box.querySelector('.slide'), on = box.querySelector(chosen);
  mark.hidden = !on || !on.offsetWidth;
  if (mark.hidden) { delete mark.dataset.placed; return; }
  mark.style.width = `${on.offsetWidth}px`;
  mark.style.height = `${on.offsetHeight}px`;
  mark.style.transform = `translate(${on.offsetLeft}px,${on.offsetTop}px)`;
  if (!mark.dataset.placed) { mark.style.transition = 'none'; mark.offsetWidth; mark.style.transition = ''; mark.dataset.placed = '1'; }
}
addEventListener('resize', () => {
  for (const [id, chosen] of [['pages', '[aria-current]'], ['tools', '[aria-pressed=true]']]) { delete $(id).querySelector('.slide').dataset.placed; slide($(id), chosen); }
});

/* ---- Folded lists open and close by their height, from wherever they are ---- */
document.addEventListener('click', e => {
  const box = e.target.closest('summary')?.parentElement;
  if (!box || calm.matches) return;
  e.preventDefault();
  const body = box.lastElementChild, open = !box.open || 'shut' in box.dataset, from = box.open ? body.offsetHeight : 0;
  for (const a of body.getAnimations()) a.cancel();
  if (open) { delete box.dataset.shut; box.open = true; } else box.dataset.shut = '';
  const to = open ? body.offsetHeight : 0;
  body.style.overflow = 'hidden';
  play(body, [{ height: `${from}px`, opacity: from && open ? 1 : +!open }, { height: `${to}px`, opacity: +open }], open ? 300 : 200).finished.then(() => {
    body.style.overflow = '';
    if (!open) { box.open = false; delete box.dataset.shut; }
  }, () => {});
});

/* ---- The large picture grows out of the small one, and goes back into it ---- */
async function fly(thumb, home) {
  const image = $('big'), box = $('viewer');
  if (calm.matches) return;
  await image.decode?.().catch(() => {});
  const small = thumb?.querySelector('img').getBoundingClientRect(), large = image.getBoundingClientRect();
  if (!large.width) return;
  let away = { opacity: 0, transform: 'scale(.96)' };
  if (small?.width && small.bottom > 0 && small.top < innerHeight) {
    const scale = Math.max(small.width / large.width, small.height / large.height), side = (large.width - small.width / scale) / 2;
    away = { transformOrigin: '0 0', transform: `translate(${small.left - large.left - side * scale}px,${small.top - large.top}px) scale(${scale})`,
      clipPath: `inset(0 ${side}px ${Math.max(0, large.height - small.height / scale)}px ${side}px round ${12 / scale}px)` };
  }
  const there = away.clipPath ? { transformOrigin: '0 0', transform: 'none', clipPath: 'inset(0 0 0 0 round 20px)' } : { opacity: 1, transform: 'none' };
  const steps = (a, b) => home ? [b, a] : [a, b], time = home ? 260 : 420, more = { easing: GLIDE, fill: home ? 'forwards' : 'none' };
  box.classList.add('flying');
  const others = [play(box, steps({ backgroundColor: 'rgb(15 15 14/0)' }, { backgroundColor: 'rgb(15 15 14/.97)' }), time, more),
    ...[...box.querySelectorAll('.bar, #before, #after')].map(n => play(n, steps({ opacity: 0 }, { opacity: 1 }), time, more))];
  const main = play(image, steps(away, there), time, more);
  await main.finished.catch(() => {});
  box.classList.remove('flying');
  if (home) requestAnimationFrame(() => [main, ...others].forEach(a => a.cancel()));
}

/* A click on the large picture enlarges it around that point, a small one too; the next click brings it back. */
function zoom(e) {
  const image = $('big'), stage = $('stage'), was = image.getBoundingClientRect(), full = $('viewer').classList.toggle('full');
  const at = e?.clientX ? [e.clientX, e.clientY] : [was.left + was.width / 2, was.top + was.height / 2];
  const share = [(at[0] - was.left) / was.width, (at[1] - was.top) / was.height];
  const room = Math.min(stage.clientWidth, stage.clientHeight * was.width / was.height);
  image.style.width = full ? `${Math.max(was.width * 2, image.naturalWidth, room)}px` : '';
  let now = image.getBoundingClientRect();
  stage.scrollBy(now.left + share[0] * now.width - at[0], now.top + share[1] * now.height - at[1]);
  now = image.getBoundingClientRect();
  play(image, [{ transformOrigin: '0 0', transform: `translate(${was.left - now.left}px,${was.top - now.top}px) scale(${was.width / now.width})` },
    { transformOrigin: '0 0', transform: 'none' }], 360, { easing: GLIDE });
}
