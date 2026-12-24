'use strict';
/* What AI Pulse is, who made it, and the two things to choose: the language and updates. */
const ME = [
  'I teach machines to think. Then I spend the rest of the day asking them what on earth they were thinking.',
  'Made in Pakistan, deployed to Dubai, running in production since 2010 with only the occasional restart. I speak fluent .NET, daydream in Flutter, and keep a few AI models at home, where I can watch them.',
  'Then I got ambitious: a dozen AI sessions at once. All busy, all very confident, and one of them always sitting quietly in a corner, waiting for me to say yes. I could never find which one.',
  'The sensible fix would have taken two minutes. So naturally, I built an entire app.',
];
function aboutPage(data) {
  const a = data.about, name = tag => { const word = new Intl.DisplayNames([tag], { type: 'language' }).of(tag); return word[0].toLocaleUpperCase(tag) + word.slice(1); };
  const now = async path => { await tell(path); look(); };

  const place = (cls, text, name, mark) => { const b = el('button', cls, icon(mark), text); b.type = 'button'; b.dataset.key = `place:${name}`; b.onclick = () => tell(`/place?name=${name}`); return b; };
  const product = card('product', '', $('logo').cloneNode(true), el('p', 'lead', say('Every Claude and Codex session on this computer, on one page: what waits for you, what is stuck, what is done and what comes next.')),
    el('p', 'soft', say('It only reads the files those tools keep. It uses no AI tokens, and your sessions never leave this computer.')));
  product.firstChild.removeAttribute('id');
  const free = [say('Version {0}', a.version), say('Free to use and share, not to sell')].map(text => el('span', 'where', text));
  product.append(el('div', 'facts', ...free, a.home ? place('open', 'GitHub', 'code', 'github') : null));

  const face = el('img', 'face'); face.src = '/sohail.jpg'; face.alt = '';
  const maker = card('maker', '', el('div', 'who', face, el('div', '', el('p', 'name', 'Sohail Ahmad'), el('p', 'soft', 'Senior AI developer and full stack engineer'))),
    ...ME.map((line, i) => el('p', i ? '' : 'hello', line)),
    el('div', 'facts', place('open', 'Website', 'site', 'globe'), place('open', 'Blog', 'blog', 'pen'), place('where', 'GitHub', 'github', 'github'), place('where', 'LinkedIn', 'linkedin', 'linkedin')));
  maker.lang = 'en'; maker.dir = 'ltr'; // a joke rarely survives translation

  const choice = el('select', 'choice', new Option(say('Same as this computer'), ''),
    ...a.languages.map(tag => [name(tag), tag]).sort(([x], [y]) => x.localeCompare(y, 'en')).map(([word, tag]) => new Option(word, tag)));
  choice.dataset.key = 'language';
  choice.value = a.language;
  choice.setAttribute('aria-label', say('Language'));
  choice.onchange = async () => {
    if (!await tell(`/settings?language=${choice.value}`)) return;
    window.webkit?.messageHandlers.allowAlerts?.postMessage('language');
    location.reload();
  };
  const language = card('', say('Language'), el('div', 'pick', choice, el('span', 'arrow')));

  const trio = el('div', 'trio', ...[['Automatic', ''], ['Light', 'light'], ['Dark', 'dark']].map(([word, theme]) => {
    const b = el('button', '', say(word));
    b.type = 'button'; b.dataset.wear = theme; b.dataset.key = `theme:${theme}`;
    b.setAttribute('aria-pressed', String(theme === THEME));
    b.onclick = () => { if (theme !== THEME) wear(theme, b); };
    return b;
  }));
  trio.setAttribute('role', 'group');
  trio.setAttribute('aria-label', say('Appearance'));

  const news = { off: say('Updates start with the first public release.'), newest: say('You have the newest version.'), failed: say('Could not check for updates.'),
    downloading: say('Downloading version {0}', a.next), ready: say('Version {0} is ready.', a.next) }[a.state];
  const update = card(a.state === 'ready' ? 'green' : '', say('Updates'), el('p', 'news', news || say('Version {0}', a.version)));
  if (a.state !== 'off') {
    const turn = el('button', 'switch', el('span', '', say('Update automatically')), el('i'));
    turn.type = 'button';
    turn.setAttribute('role', 'switch');
    turn.setAttribute('aria-checked', String(a.updates));
    turn.dataset.key = 'updates';
    turn.onclick = () => { turn.setAttribute('aria-checked', String(!a.updates)); now(`/settings?updates=${!a.updates}`); };
    const act = el('button', 'open', say(a.state === 'ready' ? 'Restart' : 'Check now'));
    act.type = 'button';
    act.dataset.key = 'check';
    act.disabled = a.state === 'checking' || a.state === 'downloading';
    act.onclick = () => now(a.state === 'ready' ? '/restart' : '/check');
    update.append(turn, act);
  }
  update.append(el('p', 'soft foot', say('Once a day AI Pulse asks GitHub for a newer version. It sends nothing about you or your sessions.')));
  return { title: say('About AI Pulse'), body: el('div', 'cols', el('div', 'col', product, maker), el('div', 'col side', card('', say('Appearance'), trio), language, update)) };
}
