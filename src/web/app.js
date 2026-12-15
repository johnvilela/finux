// Finux web dashboard. It reads /api/data one time and filters the data
// in the browser. It changes nothing in Finux.
'use strict';
(() => {
  const SVG = 'http://www.w3.org/2000/svg';
  const VIEWS = ['overview', 'transactions', 'cards', 'plans'];
  const PAGE = 200;
  const types = () => [['', msg('All')], ['expense', msg('Expenses')], ['income', msg('Incomes')], ['transfer', msg('Transfers')], ['payment', msg('Payments')]];

  const state = {
    data: null, error: '', loadedAt: 0, view: 'overview',
    language: 'en', theme: 'system', currency: '', others: false,
    period: { mode: 'month', month: '', from: '', to: '' },
    tx: newFilter(),
    allBills: {}, cardFilter: '',
  };

  function newFilter() {
    return { search: '', type: '', places: new Set(), categories: new Set(), tags: new Set(), bill: null, sort: 'date', dir: -1, shown: PAGE };
  }

  // --- Small tools -----------------------------------------------------

  const tr = (english, portuguese) => state.language === 'pt-BR' ? portuguese : english;
  const msg = (english) => tr(english, finuxPortuguese[english]);
  const $ = (id) => document.getElementById(id);

  function add(parent, kids) {
    for (const kid of kids.flat(Infinity)) {
      if (kid == null || kid === false || kid === '') continue;
      parent.append(kid.nodeType ? kid : document.createTextNode(String(kid)));
    }
    return parent;
  }

  function attrs(el, values) {
    for (const [key, value] of Object.entries(values || {})) {
      if (value == null || value === false) continue;
      if (key === 'class') el.setAttribute('class', value);
      else if (key === 'style') for (const [name, v] of Object.entries(value)) el.style.setProperty(name, v);
      else if (key.startsWith('on')) el.addEventListener(key.slice(2), value);
      else if (key === 'checked' || key === 'value' || key === 'open') el[key] = value;
      else el.setAttribute(key, value === true ? '' : value);
    }
    return el;
  }

  const h = (tag, values, ...kids) => add(attrs(document.createElement(tag), values), kids);
  const s = (tag, values, ...kids) => add(attrs(document.createElementNS(SVG, tag), values), kids);

  function replace(el, ...kids) {
    el.replaceChildren();
    return add(el, kids);
  }

  function remember() {
    try {
      localStorage.setItem('finux', JSON.stringify({ language: state.language, theme: state.theme, currency: state.currency, others: state.others }));
    } catch { /* The page works without the storage. */ }
  }

  function recall() {
    try {
      const saved = JSON.parse(localStorage.getItem('finux') || '{}');
      if (saved.language === 'pt-BR') state.language = saved.language;
      if (['system', 'light', 'dark'].includes(saved.theme)) state.theme = saved.theme;
      if (typeof saved.currency === 'string') state.currency = saved.currency;
      state.others = saved.others === true;
    } catch { /* Start with the defaults. */ }
  }

  // --- Dates -----------------------------------------------------------

  const pad = (n) => String(n).padStart(2, '0');
  const asDate = (iso) => new Date(iso + 'T00:00:00Z');
  const asISO = (date) => date.toISOString().slice(0, 10);
  const addDays = (iso, n) => { const d = asDate(iso); d.setUTCDate(d.getUTCDate() + n); return asISO(d); };
  const addMonths = (month, n) => { const d = asDate(month + '-01'); d.setUTCMonth(d.getUTCMonth() + n); return asISO(d).slice(0, 7); };
  const lastDay = (month) => asISO(new Date(Date.UTC(+month.slice(0, 4), +month.slice(5, 7), 0)));
  const daysBetween = (a, b) => Math.round((asDate(b) - asDate(a)) / 864e5);
  const dm = (iso) => iso ? iso.slice(8, 10) + '/' + iso.slice(5, 7) : '';
  const dmy = (iso) => iso ? dm(iso) + '/' + iso.slice(0, 4) : '';
  const words = (options) => new Intl.DateTimeFormat(state.language, { timeZone: 'UTC', ...options });
  const monthLong = (month) => words({ month: 'long', year: 'numeric' }).format(asDate(month + '-01'));
  const monthShort = (month) => words({ month: 'short' }).format(asDate(month + '-01'));
  const dayLong = (iso) => words({ weekday: 'short', day: 'numeric', month: 'short', year: 'numeric' }).format(asDate(iso));
  const bill = (period) => period ? period.slice(5, 7) + '/' + period.slice(0, 4) : '';
  const nouns = {
    account: ['conta', 'contas'], payment: ['pagamento', 'pagamentos'], day: ['dia', 'dias'],
    'more account': ['outra conta', 'outras contas'], category: ['categoria', 'categorias'],
    'more category': ['outra categoria', 'outras categorias'], transaction: ['transação', 'transações'],
    budget: ['orçamento', 'orçamentos'], goal: ['meta', 'metas'], time: ['vez', 'vezes'],
    'open note': ['nota em aberto', 'notas em aberto'],
  };
  function plural(n, noun) {
    const english = n === 1 ? noun : (noun + 's').replace('categorys', 'categories');
    return n + ' ' + tr(english, nouns[noun][n === 1 ? 0 : 1]);
  }

  // period returns the dates in view, and the dates before them that
  // the numbers compare with.
  function period() {
    const p = state.period, today = state.data.today;
    if (p.mode === 'range' && p.from && p.to && p.from <= p.to) {
      const days = daysBetween(p.from, p.to) + 1;
      return {
        from: p.from, to: p.to, upTo: p.to, label: dmy(p.from) + msg(' to ') + dmy(p.to),
        before: { from: addDays(p.from, -days), to: addDays(p.from, -1), label: msg('vs the ') + plural(days, 'day') + tr(' before', days === 1 ? ' anterior' : ' anteriores') },
      };
    }
    const month = p.month, previous = addMonths(month, -1);
    const result = {
      from: month + '-01', to: lastDay(month), upTo: lastDay(month), label: monthLong(month), month,
      before: { from: previous + '-01', to: lastDay(previous), label: 'vs ' + monthShort(previous) },
    };
    if (month === today.slice(0, 7)) {
      // A month in progress compares with the same days of the month before.
      const day = Math.min(+today.slice(8), +result.before.to.slice(8));
      result.upTo = today;
      result.before.to = previous + '-' + pad(day);
      result.before.label = 'vs 1-' + day + ' ' + monthShort(previous);
    }
    return result;
  }

  // --- Money -----------------------------------------------------------

  function money(minor, code, plus) {
    const layout = state.data.currencies.find((c) => c.code === code);
    if (!layout) return minor + ' ' + code;
    const digits = String(Math.abs(Math.round(minor))).padStart(layout.decimals + 1, '0');
    const whole = digits.slice(0, digits.length - layout.decimals).replace(/\B(?=(\d{3})+(?!\d))/g, layout.thousands);
    const fraction = layout.decimals ? layout.decimal + digits.slice(-layout.decimals) : '';
    const sign = minor < 0 ? '-' : plus && minor > 0 ? '+' : '';
    return sign + layout.symbol + (layout.spaced ? ' ' : '') + whole + fraction;
  }

  // short writes an amount for an axis: 1.5k, 2M.
  function short(minor, code) {
    const layout = state.data.currencies.find((c) => c.code === code);
    const units = minor / 10 ** (layout ? layout.decimals : 2);
    if (units >= 1e6) return +(units / 1e6).toFixed(1) + 'M';
    if (units >= 1e3) return +(units / 1e3).toFixed(1) + 'k';
    return String(+units.toPrecision(3));
  }

  // --- Data ------------------------------------------------------------

  // places maps the code of an account or a credit card to its record.
  function places() {
    const map = new Map();
    for (const a of state.data.accounts) map.set(a.code, { ...a, card: false });
    for (const c of state.data.credit_cards) map.set(c.code, { ...c, card: true });
    return map;
  }

  const colorOf = (name) => (state.data.colors.find((c) => c.key === name) || {}).hex || '';
  const placeOf = (t) => (t.credit_card && !t.account ? t.credit_card : t.account) || t.credit_card || '';
  const ownerOf = (t, map) => (map.get(placeOf(t)) || {}).owner || '';
  const categoryName = (code) => (state.data.categories.find((c) => c.code === code) || {}).name || code;

  function currencies() {
    const used = new Set();
    for (const a of state.data.accounts) used.add(a.currency);
    for (const c of state.data.credit_cards) used.add(c.currency);
    for (const d of state.data.debts) used.add(d.currency);
    return state.data.currencies.map((c) => c.code).filter((code) => used.has(code));
  }

  // flows adds the incomes and the expenses of transactions. A transfer
  // and a payment of a bill do not count: the money stays with the user.
  function flows(list) {
    const result = { income: 0, expenses: 0, categories: new Map() };
    for (const t of list) {
      if (t.type === 'income') result.income += t.amount.minor;
      else if (t.type === 'expense') {
        result.expenses -= t.amount.minor;
        result.categories.set(t.category, (result.categories.get(t.category) || 0) - t.amount.minor);
      }
    }
    return result;
  }

  function change(now, before, label) {
    if (!before || before <= 0) return '';
    const percent = Math.round(((now - before) / before) * 100);
    if (percent === 0) return tr('the same ' + label.replace('vs', 'as'), ('sem alteração ' + label).trim());
    return (percent > 0 ? '▲ ' : '▼ ') + Math.min(Math.abs(percent), 999) + '% ' + label;
  }

  async function load() {
    try {
      const response = await fetch('api/data' + (state.others ? '?include_others=1' : ''), { cache: 'no-store' });
      if (!response.ok) throw new Error((await response.text()).trim() || 'status ' + response.status);
      state.data = await response.json();
      state.error = '';
      state.loadedAt = Date.now();
      const codes = currencies();
      if (!codes.includes(state.currency)) {
        // Start on the currency with the most accounts, as the dashboard
        // of the terminal does.
        const count = {};
        for (const a of state.data.accounts) if (!a.owner) count[a.currency] = (count[a.currency] || 0) + 1;
        state.currency = (state.data.accounts.find((a) => !a.owner) || {}).currency || codes[0] || 'USD';
        for (const a of state.data.accounts) if (count[a.currency] > (count[state.currency] || 0)) state.currency = a.currency;
      }
      if (!state.period.month) state.period.month = state.data.today.slice(0, 7);
    } catch (error) {
      state.error = error.message;
    }
    render();
  }

  // --- Pieces ----------------------------------------------------------

  const icons = {
    overview: 'M3 3h7v7H3zM14 3h7v7h-7zM3 14h7v7H3zM14 14h7v7h-7z',
    transactions: 'M3 8h18l-4-4M21 16H3l4 4',
    cards: 'M5 5h14q2 0 2 2v10q0 2-2 2H5q-2 0-2-2V7q0-2 2-2ZM3 10h18M7 15h3',
    plans: 'M21 12a9 9 0 1 1-18 0 9 9 0 1 1 18 0ZM17 12a5 5 0 1 1-10 0 5 5 0 1 1 10 0ZM12 12h.01',
    reload: 'M20 10a8 8 0 1 0-1.5 7M20 4v6h-6',
    system: 'M21 12a9 9 0 1 1-18 0 9 9 0 1 1 18 0ZM12 3v18',
    dark: 'M20.5 14a9 9 0 0 1-10.7-11 9 9 0 1 0 10.7 11Z',
    light: 'M16 12a4 4 0 1 1-8 0 4 4 0 1 1 8 0ZM12 2v2m0 16v2M2 12h2m16 0h2M5 5l1.5 1.5m11 11L19 19M5 19l1.5-1.5m11-11L19 5',
    filters: 'M3 7h4m4 0h10M3 17h10m4 0h4M11 7a2 2 0 1 1-4 0 2 2 0 1 1 4 0ZM17 17a2 2 0 1 1-4 0 2 2 0 1 1 4 0Z',
    calendar: 'M5 5h14q2 0 2 2v12q0 2-2 2H5q-2 0-2-2V7q0-2 2-2ZM7 3v4m10-4v4M3 10h18M7 14h2m3 0h2m-7 3h2',
    bell: 'M5 10a7 7 0 0 1 14 0c0 5 2 5 2 7H3c0-2 2-2 2-7ZM10 20a2.5 2.5 0 0 0 4 0',
    wallet: 'M18 7V3L5 5q-2 .3-2 2v11q0 2 2 2h14q2 0 2-2V9q0-2-2-2H3M21 11h-4a2.5 2.5 0 0 0 0 5h4',
  };
  function icon(name) {
    return s('svg', { class: 'icon ' + name, viewBox: '0 0 24 24', 'aria-hidden': 'true' }, s('path', { d: icons[name] }));
  }

  const chip = (code, color) => h('span', { class: 'chip' }, color !== undefined && h('span', { class: 'dot', style: color ? { background: color } : null }), code);
  const pill = (text, level) => h('span', { class: 'pill ' + (level || '') }, text);
  const amount = (minor, code, plus) => h('span', { class: 'amount' + (plus && minor > 0 ? ' pos' : '') }, money(minor, code, plus));

  function meter(percent, level) {
    const width = Math.max(0, Math.min(100, percent));
    return h('div', { class: 'meter ' + (level || ''), role: 'img', 'aria-label': percent + '%' }, h('span', { style: { width: width + '%' } }));
  }

  function panel(title, note, ...body) {
    return h('section', { class: 'panel' }, h('h3', null, title, note && h('small', null, note)), h('div', { class: 'body' }, body));
  }

  function band(title, note, ...body) {
    return h('section', { class: 'band' }, h('div', { class: 'band-head' }, h('h2', null, title), note && h('span', { class: 'note' }, note)), body);
  }

  function tile(label, value, sub, negative, overdue) {
    return h('div', { class: overdue ? 'tile due-late' : 'tile' }, h('div', { class: 'label' }, label), h('div', { class: 'value' + (negative ? ' neg' : '') }, value), h('div', { class: 'sub' }, sub || ' '));
  }

  function segments(options, current, choose) {
    return h('div', { class: 'seg', role: 'group' }, options.map(([value, label]) =>
      h('button', { type: 'button', 'aria-pressed': String(value === current), onclick: () => choose(value) }, label)));
  }

  // pick is a menu of check boxes for a set of values.
  function pick(id, label, options, chosen, changed) {
    const summary = h('summary');
    const title = () => { replace(summary, label, chosen.size ? ' · ' + chosen.size : ''); menu.dataset.on = chosen.size ? '1' : ''; };
    const menu = h('details', { class: 'pick', id }, summary, h('div', { class: 'menu' },
      options.length === 0 && h('div', { class: 'none' }, msg('Nothing to choose')),
      options.map((option) => h('label', null,
        h('input', {
          type: 'checkbox', checked: chosen.has(option.value),
          onchange: (event) => { event.target.checked ? chosen.add(option.value) : chosen.delete(option.value); title(); changed(); },
        }),
        option.color !== undefined && h('span', { class: 'dot', style: option.color ? { background: option.color } : null }),
        h('span', { class: 'name' }, option.label)))));
    title();
    return menu;
  }

  function showTip(event, title, value) {
    const tip = replace($('tip'), h('b', null, value), title);
    tip.hidden = false;
    const box = tip.getBoundingClientRect();
    tip.style.left = Math.max(8, Math.min(window.innerWidth - box.width - 8, event.clientX - box.width / 2)) + 'px';
    tip.style.top = Math.max(8, event.clientY - box.height - 14) + 'px';
  }

  const hideTip = () => { $('tip').hidden = true; };

  // --- Header ----------------------------------------------------------

  function setTheme() {
    if (state.theme === 'system') document.documentElement.removeAttribute('data-theme');
    else document.documentElement.setAttribute('data-theme', state.theme);
    const name = tr('Theme: ' + state.theme, 'Tema: ' + { system: 'sistema', light: 'claro', dark: 'escuro' }[state.theme]);
    $('theme').setAttribute('aria-label', name);
    $('theme').title = name + ' · ' + msg('Change the theme');
    replace($('theme'), icon(state.theme));
  }

  function go(view) {
    if (location.hash === '#' + view) render();
    else location.hash = view;
  }

  function renderBar() {
    const p = state.period, timed = state.view === 'overview' || state.view === 'transactions';
    const step = (n) => { p.month = addMonths(p.month, n); render(); };
    const today = state.data.today;
    replace($('bar'),
      timed && p.mode === 'month' && h('div', { class: 'stepper' },
        h('button', { type: 'button', class: 'btn', 'aria-label': msg('The month before'), onclick: () => step(-1) }, '‹'),
        h('span', { class: 'label' }, monthLong(p.month)),
        h('button', { type: 'button', class: 'btn', 'aria-label': msg('The next month'), onclick: () => step(1) }, '›'),
        p.month !== today.slice(0, 7) && h('button', { type: 'button', class: 'ghost', onclick: () => { p.month = today.slice(0, 7); render(); } }, msg('Today'))),
      timed && p.mode === 'range' && h('div', { class: 'field' },
        h('input', { type: 'date', id: 'from', 'aria-label': msg('From'), value: p.from, onchange: (e) => { p.from = e.target.value; render(); } }),
        msg('to'),
        h('input', { type: 'date', id: 'to', 'aria-label': msg('To'), value: p.to, onchange: (e) => { p.to = e.target.value; render(); } })),
      timed && segments([['month', msg('Month')], ['range', msg('Dates')]], p.mode, (mode) => {
        if (mode === 'range' && !p.from) { p.from = p.month + '-01'; p.to = lastDay(p.month); }
        p.mode = mode;
        render();
      }),
      h('span', { class: 'grow' }),
      h('label', { class: 'check', title: msg('Show the accounts, the credit cards and the transactions of other persons') },
        h('input', { type: 'checkbox', id: 'others', checked: state.others, onchange: (e) => { state.others = e.target.checked; remember(); load(); } }),
        msg('Other persons')),
      currencies().length > 1 && segments(currencies().map((code) => [code, code]), state.currency, (code) => {
        state.currency = code;
        state.tx.places.clear();
        remember();
        render();
      }));
  }

  // --- Overview --------------------------------------------------------

  // buckets divides the dates in view for the chart: one bar for each
  // day, or for each month when the days are too many.
  function buckets(p) {
    const list = [];
    if (daysBetween(p.from, p.to) < 62) {
      for (let day = p.from; day <= p.to; day = addDays(day, 1)) {
        const number = +day.slice(8);
        list.push({ from: day, to: day, label: String(number), tick: number === 1 || number % 5 === 0, title: dayLong(day) });
      }
      return { list, unit: 'day' };
    }
    for (let month = p.from.slice(0, 7); month <= p.to.slice(0, 7); month = addMonths(month, 1)) {
      const from = month + '-01' < p.from ? p.from : month + '-01', to = lastDay(month) > p.to ? p.to : lastDay(month);
      list.push({ from, to, label: monthShort(month), tick: true, title: monthLong(month) });
    }
    return { list, unit: 'month' };
  }

  function niceTop(value) {
    if (value <= 0) return 1;
    const power = 10 ** Math.floor(Math.log10(value));
    for (const step of [1, 1.5, 2, 3, 4, 5, 6, 8, 10]) if (step * power >= value) return step * power;
    return 10 * power;
  }

  function chart(box, expenses, p) {
    const { list, unit } = buckets(p), code = state.currency, today = state.data.today;
    for (const b of list) b.value = 0;
    for (const t of expenses) {
      const b = list.find((b) => t.date >= b.from && t.date <= b.to);
      if (b) b.value -= t.amount.minor;
    }
    const passed = list.filter((b) => b.from <= today);
    const total = list.reduce((sum, b) => sum + Math.max(b.value, 0), 0);
    if (total <= 0) return { node: h('p', { class: 'empty' }, msg('No expenses in these dates.')), unit, note: '' };
    const average = total / Math.max(passed.length, 1);
    const top = niceTop(Math.max(...list.map((b) => b.value)));
    const W = Math.max(box.clientWidth || 640, 280), H = 232, left = 44, right = 6, up = 14, down = 22;
    const inner = W - left - right, tall = H - up - down, slot = inner / list.length;
    const wide = Math.max(2, Math.min(slot - 2, 26));
    const y = (value) => up + tall - (Math.max(value, 0) / top) * tall;
    const svg = s('svg', { viewBox: `0 0 ${W} ${H}`, role: 'img', 'aria-label': msg('Expenses of each ') + unitName(unit) + ', ' + p.label });
    for (const line of [0, top / 2, top]) {
      svg.append(s('line', { class: 'gridline', x1: left, x2: W - right, y1: y(line), y2: y(line) }),
        s('text', { x: left - 6, y: y(line) + 4, 'text-anchor': 'end' }, short(line, code)));
    }
    list.forEach((b, i) => {
      const x = left + i * slot + (slot - wide) / 2, base = up + tall, peak = b.value > 0 ? Math.min(y(b.value), base - 2) : base;
      const round = Math.min(4, wide / 2, base - peak);
      const mark = s('path', {
        class: 'mark',
        d: b.value > 0 ? `M${x},${base}V${peak + round}Q${x},${peak} ${x + round},${peak}H${x + wide - round}Q${x + wide},${peak} ${x + wide},${peak + round}V${base}Z` : '',
      });
      const hit = s('rect', {
        class: 'hit', x: left + i * slot, y: up, width: slot, height: tall, tabindex: b.value > 0 ? 0 : null,
        'aria-label': b.title + ': ' + money(b.value, code),
        onpointermove: (event) => showTip(event, b.title, money(b.value, code)),
        onpointerleave: hideTip,
        onclick: () => drill({ from: b.from, to: b.to, type: 'expense' }),
        onkeydown: (event) => { if (event.key === 'Enter') drill({ from: b.from, to: b.to, type: 'expense' }); },
      });
      svg.append(hit, mark);
      if (b.tick && (unit === 'day' || list.length <= 14 || i % Math.ceil(list.length / 12) === 0)) {
        svg.append(s('text', { x: left + i * slot + slot / 2, y: H - 6, 'text-anchor': 'middle' }, b.label));
      }
    });
    if (average < top) {
      svg.append(s('line', { class: 'avg', x1: left, x2: W - right, y1: y(average), y2: y(average) }),
        s('text', { class: 'avg-label', x: W - right, y: y(average) - 5, 'text-anchor': 'end' }, msg('average')));
    }
    const most = list.reduce((a, b) => (b.value > a.value ? b : a));
    return { node: svg, unit, note: msg('average ') + money(Math.round(average), code) + msg(' a ') + unitName(unit) + msg(' · most ') + money(most.value, code) + msg(' on ') + (unit === 'day' ? dm(most.from) : most.label) };
  }

  // drill opens the transactions with some filters.
  function drill(filter) {
    state.tx = newFilter();
    if (filter.type) state.tx.type = filter.type;
    if (filter.category) state.tx.categories.add(filter.category);
    if (filter.place) state.tx.places.add(filter.place);
    if (filter.bill) state.tx.bill = filter.bill;
    if (filter.from) Object.assign(state.period, { mode: 'range', from: filter.from, to: filter.to });
    hideTip();
    go('transactions');
  }

  function dueRow(due, places) {
    const card = due.kind === 'bill' && places.get(due.code);
    const title = due.kind === 'bill' ? due.title.replace(/^Bill /, msg('Bill ')) : due.title;
    return h('li', { class: due.owner ? 'other' : '' },
      h('time', { class: 'date', datetime: due.date }, dm(due.date)),
      h('span', { class: 'main' }, card && card.name + ' · ', title, due.owner && ' (' + due.owner + ')', due.on_card && h('span', { class: 'faint' }, msg(' · on a card'))),
      chip(due.code),
      amount(due.amount.minor, due.currency, true));
  }

  function dueGroups(dues, places) {
    // Dues arrive in date order. Show later bills separately from this month's projection.
    const groups = new Map();
    for (const due of dues) {
      const key = due.date > state.data.month_end ? due.date.slice(0, 7) : due.status;
      if (!groups.has(key)) groups.set(key, []);
      groups.get(key).push(due);
    }
    const titles = { overdue: msg('Overdue'), today: msg('Today'), upcoming: msg('Through ') + dm(state.data.month_end) };
    return Array.from(groups, ([key, rows]) => h('section', { class: 'due-group' },
      h('h4', { class: rows[0].status }, titles[key] || monthLong(key)),
      h('ul', { class: 'rows dues' }, rows.map((due) => dueRow(due, places)))));
  }

  function attention(code, dues) {
    const d = state.data, items = [];
    const late = dues.filter((due) => due.status === 'overdue' && due.amount.minor < 0);
    if (late.length) items.push([pill(msg('Late'), 'crit'), plural(late.length, 'payment'), money(-late.reduce((sum, due) => sum + due.amount.minor, 0), code)]);
    for (const a of d.accounts) if (a.currency === code && a.balance.minor < 0) items.push([pill(msg('Below zero'), 'crit'), a.name, a.balance.formatted]);
    for (const b of d.budgets) {
      if (b.currency !== code || !b.current || b.current.level === 'ok' || b.status === 'ended') continue;
      const over = b.current.level === 'over';
      items.push([pill(over ? msg('Over') : msg('Near'), over ? 'crit' : 'warn'), msg('Budget ') + b.title,
        over ? b.current.over.formatted + msg(' over') : b.current.percent + '% · ' + b.current.remaining.formatted + msg(' left')]);
    }
    for (const c of d.credit_cards) {
      const percent = c.limit.minor > 0 ? Math.round((c.used.minor / c.limit.minor) * 100) : 0;
      if (c.currency === code && percent >= 70) items.push([pill(msg('Limit'), percent >= 90 ? 'crit' : 'warn'), c.name + (c.owner ? ' (' + c.owner + ')' : ''), percent + msg('% used')]);
    }
    for (const n of d.notes) if (n.status === 'due') items.push([pill(msg('Note'), 'warn'), n.title, msg('since ') + dm(n.remind_on)]);
    if (!items.length) return h('p', { class: 'empty' }, msg('Nothing needs your attention today.'));
    return h('ul', { class: 'rows alerts' }, items.map(([mark, text, fact]) => h('li', null, mark, h('span', { class: 'main' }, text), h('span', { class: 'muted' }, fact))));
  }

  function overview() {
    const d = state.data, code = state.currency, p = period(), map = places();
    const mine = d.transactions.filter((t) => t.currency === code && !ownerOf(t, map));
    const within = (from, to) => mine.filter((t) => t.date >= from && t.date <= to);
    const inView = within(p.from, p.to), now = flows(inView), sofar = flows(within(p.from, p.upTo)), before = flows(within(p.before.from, p.before.to));
    const net = now.income - now.expenses;
    const saved = now.income > 0 && net >= 0 ? Math.round((net / now.income) * 100) + msg('% of the income saved') : net < 0 ? msg('more spent than received') : '';

    const chartBox = h('div', { class: 'chart' });
    const chartPanel = h('section', { class: 'panel' });
    const draw = () => {
      const made = chart(chartBox, inView.filter((t) => t.type === 'expense'), p);
      replace(chartBox, made.node);
      replace(chartPanel, h('h3', null, msg('Expenses of each ') + unitName(made.unit), h('small', null, made.note)), h('div', { class: 'body' }, chartBox));
    };
    draw();
    state.redraw = draw;

    const ranked = [...now.categories].sort((a, b) => b[1] - a[1]);
    const shown = ranked.slice(0, 7), rest = ranked.slice(7), most = shown.length ? shown[0][1] : 1;
    const categories = shown.map(([category, value]) => h('button', { type: 'button', class: 'cat', title: msg('Show these transactions'), onclick: () => drill({ category, type: 'expense' }) },
      h('span', { class: 'name' }, categoryName(category)),
      h('span', { class: 'num' }, money(value, code)),
      h('span', { class: 'line' },
        h('span', { class: 'bar-track' }, h('span', { style: { width: Math.max(1, (value / most) * 100) + '%' } })),
        h('span', { class: 'num' }, Math.round((value / Math.max(now.expenses, 1)) * 100) + '%'),
        h('span', null, change(sofar.categories.get(category) || 0, before.categories.get(category) || 0, '').trim()))));
    if (rest.length) {
      categories.push(h('div', { class: 'cat' }, h('span', { class: 'name muted' }, plural(rest.length, 'more category')),
        h('span', { class: 'num' }, money(rest.reduce((sum, [, value]) => sum + value, 0), code))));
    }

    const accounts = d.accounts.filter((a) => a.currency === code);
    const own = accounts.filter((a) => !a.owner);
    const balance = own.reduce((sum, a) => sum + a.balance.minor, 0);
    const dues = d.dues.filter((due) => due.currency === code);
    const counted = dues.filter((due) => !due.owner);
    const leaving = counted.filter((due) => due.amount.minor < 0 && !due.on_card);
    // The numbers on top count what is due until the month ends. The
    // list can also have a bill that is due after it.
    const total = (list) => -list.reduce((sum, due) => sum + due.amount.minor, 0);
    const toPay = total(leaving.filter((due) => due.date <= d.month_end)), listed = total(leaving);
    const toReceive = counted.filter((due) => due.amount.minor > 0).reduce((sum, due) => sum + due.amount.minor, 0);
    const late = leaving.filter((due) => due.status === 'overdue').length;
    const next = leaving.find((due) => due.status !== 'overdue');
    const free = balance - toPay, left = daysBetween(d.today, d.month_end) + 1;
    const others = d.accounts.filter((a) => a.currency !== code);

    const payments = panel([icon('calendar'), msg('Due dates')], '',
      dues.length ? dueGroups(dues, map) : h('p', { class: 'empty' }, msg('No payments due.')),
      (listed > 0 || toReceive > 0) && h('div', { class: 'due-totals' },
        h('h4', null, msg('All listed dates')),
        h('ul', { class: 'rows' },
          listed > 0 && h('li', { class: 'total' }, h('span', { class: 'main' }, msg('To pay from the accounts')), amount(-listed, code)),
          toReceive > 0 && h('li', { class: 'total' }, h('span', { class: 'main' }, msg('To receive')), amount(toReceive, code, true)))));
    const balances = panel([icon('wallet'), msg('Accounts')], others.length ? plural(others.length, 'more account') + msg(' in other currencies') : '', accounts.length ? h('ul', { class: 'rows' },
      accounts.map((a) => h('li', { class: a.owner ? 'other' : '' }, chip(a.code, colorOf(a.color)), h('span', { class: 'main' }, a.name, a.owner && ' (' + a.owner + ')'), amount(a.balance.minor, code))),
      own.length > 1 && h('li', { class: 'total' }, h('span', { class: 'main' }, 'Total ' + code), amount(balance, code))) : h('p', { class: 'empty' }, msg('No accounts in ') + code + '.'));

    return [
      band(msg('Cash position'), msg('As of ') + dayLong(d.today),
        h('div', { class: 'cash strip' },
          tile(msg('Account balance'), money(balance, code), plural(own.length, 'account'), balance < 0),
          tile(msg('Bills through ') + dm(d.month_end), money(toPay, code), late ? plural(late, 'payment') + msg(' overdue') : next ? msg('Next payment on ') + dm(next.date) : msg('No payments due'), false, late > 0),
          tile(msg('Available after bills'), money(free, code),
            free < 0 ? msg('Shortfall through ') + dm(d.month_end) : money(Math.floor(free / left), code) + msg(' per day · ') + plural(left, 'day') + tr(' left', left === 1 ? ' restante' : ' restantes'), free < 0)),
        h('div', { class: 'grid cash-details' }, payments,
          h('div', { class: 'grid cash-side' }, panel([icon('bell'), msg('Needs attention')], '', attention(code, counted)), balances))),
      band(p.label, msg('Incomes and expenses. Transfers and payments of bills do not count.'),
        h('div', { class: 'panel strip' },
          tile(msg('Income'), money(now.income, code), change(sofar.income, before.income, p.before.label)),
          tile(msg('Expenses'), money(now.expenses, code), change(sofar.expenses, before.expenses, p.before.label)),
          tile(msg('Net'), money(net, code, true), saved, net < 0)),
        h('div', { class: 'grid chart-row' },
          chartPanel,
          panel(msg('Top expenses'), ranked.length ? plural(ranked.length, 'category') : '', categories.length ? categories : h('p', { class: 'empty' }, msg('No expenses in these dates.'))))),
    ];
  }

  // --- Transactions ----------------------------------------------------

  function matches(t, map, p) {
    const f = state.tx;
    if (t.currency !== state.currency) return false;
    if (f.bill) {
      if (t.credit_card !== f.bill.card || t.bill !== f.bill.period) return false;
    } else if (t.date < p.from || t.date > p.to) return false;
    if (f.type && t.type !== f.type) return false;
    if (f.places.size && !f.places.has(t.account) && !f.places.has(t.credit_card)) return false;
    if (f.categories.size && !f.categories.has(t.category)) return false;
    if (f.tags.size && !t.tags.some((tag) => f.tags.has(tag))) return false;
    if (f.search) {
      const text = (t.title + ' ' + t.description + ' ' + t.tags.join(' ')).toLowerCase();
      if (!f.search.toLowerCase().split(/\s+/).every((word) => text.includes(word))) return false;
    }
    return true;
  }

  const SORTS = {
    date: (t) => t.date, title: (t) => t.title.toLowerCase(), category: (t) => categoryName(t.category).toLowerCase(),
    place: (t) => placeOf(t), amount: (t) => t.amount.minor,
  };

  function results(target) {
    const d = state.data, f = state.tx, code = state.currency, map = places(), p = period();
    const list = d.transactions.filter((t) => matches(t, map, p));
    const key = SORTS[f.sort];
    list.sort((a, b) => (key(a) < key(b) ? -1 : key(a) > key(b) ? 1 : b.id - a.id) * f.dir || b.id - a.id);
    const sums = flows(list);

    const active = [];
    const drop = (label, clear) => active.push(h('span', { class: 'chip' }, label, h('button', { type: 'button', 'aria-label': msg('Remove the filter ') + label, onclick: () => { clear(); render(); } }, '×')));
    if (f.bill) drop(msg('Bill ') + bill(f.bill.period) + msg(' of ') + f.bill.card, () => { f.bill = null; });
    for (const place of f.places) drop(place, () => f.places.delete(place));
    for (const category of f.categories) drop(categoryName(category), () => f.categories.delete(category));
    for (const tag of f.tags) drop(tag, () => f.tags.delete(tag));
    if (f.type) drop(types().find(([value]) => value === f.type)[1], () => { f.type = ''; });
    if (f.search) drop('"' + f.search + '"', () => { f.search = ''; });
    if (active.length) active.push(h('button', { type: 'button', class: 'link', onclick: () => { state.tx = newFilter(); render(); } }, msg('Clear the filters')));

    const row = (t) => {
      const place = map.get(placeOf(t)) || { code: placeOf(t) };
      const marks = [
        t.installments > 0 && msg('part ') + t.installment + msg(' of ') + t.installments,
        t.schedule && msg('schedule ') + t.schedule,
        t.bill && msg('bill ') + bill(t.bill),
        t.virtual && msg('virtual card'),
        t.off_limit && msg('outside the limit'),
        t.goal && msg('goal ') + t.goal,
        t.debt && msg('debt ') + t.debt,
        t.timing === 'late' && plural(t.days_late, 'day') + msg(' late'),
        t.status === 'pending' && msg('pending'),
        place.owner,
      ].filter(Boolean);
      const category = t.type === 'transfer' ? msg('Transfer') : t.type === 'payment' ? msg('Payment of a bill') : categoryName(t.category);
      const destination = t.other_account || (t.type === 'payment' && t.credit_card);
      return h('li', { class: 'entry' },
        h('div', { class: 'entry-head' },
          h('h4', null, t.title),
          h('strong', { class: 'num' + (t.type === 'income' ? ' pos' : '') }, money(t.amount.minor, code, t.type === 'income'))),
        t.description && h('p', { class: 'description' }, t.description),
        h('div', { class: 'entry-meta' },
          f.sort !== 'date' && h('time', { datetime: t.date }, dmy(t.date)),
          category && h('span', { class: 'category' }, category),
          chip(place.code, colorOf(place.color)),
          destination && h('span', null, t.other_account && t.amount.minor >= 0 ? '← ' : '→ ', destination),
          marks.length > 0 && h('span', null, marks.join(' · '))),
        t.tags.length > 0 && h('div', { class: 'entry-tags', 'aria-label': msg('Tags') },
          t.tags.map((tag) => h('span', { class: 'tag' }, tag.startsWith('#') ? tag : '#' + tag))));
    };

    const timeline = h('div', { class: 'timeline' });
    let entries, lastDate;
    for (const transaction of list.slice(0, f.shown)) {
      if (!entries || (f.sort === 'date' && transaction.date !== lastDate)) {
        entries = h('ul');
        if (f.sort === 'date') {
          timeline.append(h('h3', null, h('time', { datetime: transaction.date }, dayLong(transaction.date))));
        }
        timeline.append(entries);
        lastDate = transaction.date;
      }
      entries.append(row(transaction));
    }

    replace(target,
      active.length > 0 && h('div', { class: 'active' }, active),
      h('section', { class: 'panel' },
        h('div', { class: 'summary' },
          h('span', { class: 'count' }, plural(list.length, 'transaction'), f.bill ? '' : ' · ' + p.label),
          h('span', { class: 'muted' }, msg('Income '), h('span', { class: 'num' }, money(sums.income, code))),
          h('span', { class: 'muted' }, msg('Expenses '), h('span', { class: 'num' }, money(sums.expenses, code))),
          h('span', { class: 'muted' }, msg('Net '), h('span', { class: 'num' }, money(sums.income - sums.expenses, code, true)))),
        list.length === 0 ? h('div', { class: 'body' }, h('p', { class: 'empty' }, msg('No transactions with these filters. Change the dates or remove a filter.'))) : timeline,
        list.length > f.shown && h('div', { class: 'more' },
          h('button', { type: 'button', class: 'btn', onclick: () => { f.shown += PAGE; results(target); } }, msg('Show ') + Math.min(PAGE, list.length - f.shown) + msg(' more of ') + list.length))));
  }

  function transactions() {
    const d = state.data, f = state.tx, code = state.currency;
    const target = h('div', { class: 'band' });
    const again = () => { f.shown = PAGE; results(target); };
    const placeOptions = [...d.accounts, ...d.credit_cards].filter((x) => x.currency === code)
      .map((x) => ({ value: x.code, label: x.code + ' · ' + x.name + (x.owner ? ' (' + x.owner + ')' : ''), color: colorOf(x.color) }));
    const categoryOptions = d.categories.map((c) => ({ value: c.code, label: c.name }));
    const tags = [...new Set(d.transactions.flatMap((t) => t.tags))].sort().map((tag) => ({ value: tag, label: tag }));
    const direction = h('button', { id: 'tx-direction', type: 'button', class: 'btn', onclick: () => {
      f.dir *= -1;
      updateOrder();
    } });
    function updateOrder() {
      const descending = f.dir < 0;
      direction.textContent = descending ? '↓' : '↑';
      direction.title = descending ? msg('Descending order') : msg('Ascending order');
      direction.setAttribute('aria-label', direction.title);
      results(target);
    }
    const sort = h('select', { id: 'tx-sort', class: 'btn', onchange: (event) => {
      f.sort = event.target.value;
      f.dir = f.sort === 'date' || f.sort === 'amount' ? -1 : 1;
      updateOrder();
    } }, Object.entries({ date: 'Date', title: 'Title', category: 'Category', place: 'Account', amount: 'Amount' })
      .map(([key, name]) => h('option', { value: key }, msg(name))));
    sort.value = f.sort;
    updateOrder();
    return [
      h('div', { class: 'filters' },
        h('input', { type: 'search', id: 'search', placeholder: msg('Search a title, a note or a tag'), 'aria-label': msg('Search'), value: f.search, oninput: (e) => { f.search = e.target.value.trim(); again(); } }),
        segments(types(), f.type, (type) => { f.type = type; render(); }),
        pick('pick-places', msg('Accounts and cards'), placeOptions, f.places, again),
        pick('pick-categories', msg('Categories'), categoryOptions, f.categories, again),
        pick('pick-tags', msg('Tags'), tags, f.tags, again),
        h('div', { class: 'order-controls' }, h('label', { for: 'tx-sort' }, msg('Sort by')), sort, direction)),
      target,
    ];
  }

  // --- Cards -----------------------------------------------------------

  const BILL_LEVELS = { late: 'crit', closed: 'warn', paid: 'good' };

  function cards() {
    const d = state.data, code = state.currency;
    const list = d.credit_cards.filter((c) => c.currency === code);
    if (!list.length) return h('p', { class: 'empty' }, msg('No credit cards in ') + code + msg('. Add one with: finux cc add'));
    if (!list.some((c) => c.code === state.cardFilter)) state.cardFilter = '';
    const selector = h('select', { id: 'card-filter', class: 'btn', onchange: (event) => {
      state.cardFilter = event.target.value;
      render();
      $('card-filter').focus();
    } }, h('option', { value: '' }, msg('All cards')), list.map((c) =>
      h('option', { value: c.code }, c.name + (c.owner ? ' (' + c.owner + ')' : '') + ' · ' + c.code)));
    selector.value = state.cardFilter;
    const visible = state.cardFilter ? list.filter((c) => c.code === state.cardFilter) : list;
    return [h('label', { class: 'card-filter' }, msg('Card'), selector), visible.map((c) => {
      const percent = c.limit.minor > 0 ? Math.round((c.used.minor / c.limit.minor) * 100) : 0;
      const level = percent >= 90 ? 'crit' : percent >= 70 ? 'warn' : '';
      // The bills with a value, the newest first. A bill after the
      // current one has the parts of purchases in installments.
      const bills = c.bills.filter((b) => b.total.minor !== 0 || b.status === 'paid' || b.period === c.current_bill).reverse();
      const all = state.allBills[c.code], shown = all ? bills : bills.filter((b) => b.status !== 'paid' || b.period >= addMonths(c.current_bill, -3));
      return h('section', { class: 'panel' },
        h('div', { class: 'card-head' },
          h('span', { class: 'dot', style: { background: colorOf(c.color) || null, width: '12px', height: '12px' } }),
          h('h3', null, c.name, c.owner && ' (' + c.owner + ')'), chip(c.code),
          level && pill(percent >= 90 ? msg('Near the limit') : msg('High use'), level),
          h('span', { class: 'facts' }, msg('closes on day ') + c.closing_day + msg(' · due on day ') + c.due_day)),
        h('div', { class: 'limit' },
          meter(percent, level),
          h('div', { class: 'line' },
            h('span', null, msg('In use '), h('b', null, c.used.formatted), ' (' + percent + '%)'),
            h('span', null, msg('Available '), h('b', null, c.available.formatted)),
            h('span', null, msg('Limit '), h('b', null, c.limit.formatted)),
            c.off_limit.minor !== 0 && h('span', null, msg('Outside the limit, in the bills to come '), h('b', null, c.off_limit.formatted)))),
        shown.length === 0 ? h('div', { class: 'body' }, h('p', { class: 'empty' }, msg('No bills yet.'))) : h('div', { class: 'scroll' }, h('table', null,
          h('thead', null, h('tr', null, h('th', null, msg('Bill')), h('th', null, msg('Status')), h('th', { class: 'hide-s' }, msg('Closes')), h('th', null, msg('Due')), h('th', { class: 'r' }, 'Total'), h('th', { class: 'r hide-s' }, msg('Paid')), h('th', null, ''))),
          h('tbody', null, shown.map((b) => h('tr', null,
            h('td', { class: 'date' }, bill(b.period), b.period === c.current_bill && h('span', { class: 'faint' }, msg(' current'))),
            h('td', null, pill(b.period > c.current_bill ? msg('To come') : label(b.status), b.period > c.current_bill ? '' : BILL_LEVELS[b.status])),
            h('td', { class: 'date hide-s' }, dmy(b.closes_on)),
            h('td', { class: 'date' }, dmy(b.due_on)),
            h('td', { class: 'amount r' }, b.total.formatted),
            h('td', { class: 'amount r hide-s' }, b.paid ? b.paid.formatted + (b.remaining && b.remaining.minor > 0 ? ' · ' + b.remaining.formatted + msg(' left') : '') : ''),
            h('td', { class: 'r' }, h('button', { type: 'button', class: 'link', onclick: () => drill({ bill: { card: c.code, period: b.period } }) }, msg('Transactions')))))))),
        shown.length < bills.length && h('div', { class: 'more' }, h('button', { type: 'button', class: 'btn', onclick: () => { state.allBills[c.code] = true; render(); } }, msg('Show all ') + bills.length + msg(' bills'))));
    })];
  }

  // --- Plans -----------------------------------------------------------

  const LEVELS = { over: 'crit', near: 'warn', ok: 'good', overdue: 'crit', reached: 'good', due: 'warn' };
  const labels = {
    overview: 'Visão geral', transactions: 'Transações', cards: 'Cartões', plans: 'Planos',
    open: 'Aberta', closed: 'Fechada', late: 'Em atraso', paid: 'Paga',
    near: 'Perto do limite', over: 'Acima do limite', ok: 'Dentro do limite',
    upcoming: 'Previsto', ended: 'Encerrado', active: 'Em andamento', reached: 'Atingida',
    overdue: 'Em atraso', save: 'Poupar', payoff: 'Quitar dívida', purchase: 'Comprar',
  };
  function label(text) {
    const english = text ? text[0].toUpperCase() + text.slice(1) : '';
    return tr(english, labels[text] || english);
  }

  function unitName(unit, multiple = false) {
    const names = { day: 'dia', week: 'semana', month: 'mês', year: 'ano' };
    const name = names[unit];
    return tr(unit, multiple ? (unit === 'month' ? 'meses' : name + 's') : name);
  }

  function recurrence(text) {
    if (text === 'one time') return tr(text, 'uma vez');
    const match = /^every (?:(\d+) )?(day|week|month|year)s?$/.exec(text);
    if (!match) return text;
    const [, count, unit] = match;
    return tr(text, 'a cada ' + (count ? count + ' ' : '') + unitName(unit, Boolean(count)));
  }

  function plans() {
    const d = state.data, code = state.currency, map = places();
    const order = { over: 0, near: 1, ok: 2 };
    const budgets = d.budgets.filter((b) => b.currency === code).sort((a, b) => (order[a.status] ?? 3) - (order[b.status] ?? 3));
    const goals = d.goals.filter((g) => g.currency === code);
    const debts = d.debts.filter((x) => x.currency === code);
    const schedules = d.schedules.filter((x) => x.currency === code).sort((a, b) => ((a.due[0] || a.next || '9') < (b.due[0] || b.next || '9') ? -1 : 1));
    const notes = d.notes.slice().sort((a, b) => ((a.remind_on || '9') < (b.remind_on || '9') ? -1 : 1));

    const budget = (b) => {
      const u = b.current, names = b.categories.length ? b.categories.map(categoryName).join(', ') : msg('all categories');
      return h('div', { class: 'item' },
        h('div', { class: 'head' }, h('span', { class: 'title' }, b.title), chip(b.code), pill(label(b.status), LEVELS[b.status])),
        u && meter(u.percent, LEVELS[u.level] === 'good' ? '' : LEVELS[u.level]),
        h('div', { class: 'facts' },
          u && h('span', null, h('span', { class: 'num' }, u.spent.formatted), msg(' of '), h('span', { class: 'num' }, u.available.formatted), ' (' + u.percent + '%)'),
          u && h('span', null, u.over.minor > 0 ? u.over.formatted + msg(' over') : u.remaining.formatted + msg(' left')),
          u && h('span', null, dm(u.from) + msg(' to ') + dm(u.to)),
          h('span', null, recurrence(b.period) + (b.rollover ? msg(' · with rollover') : '')),
          h('span', null, names)));
    };
    const goal = (g) => h('div', { class: 'item' },
      h('div', { class: 'head' }, h('span', { class: 'title' }, g.title), chip(g.code), pill(label(g.status), LEVELS[g.status])),
      meter(g.percent, g.status === 'reached' ? 'good' : ''),
      h('div', { class: 'facts' },
        h('span', null, h('span', { class: 'num' }, g.progress.formatted), msg(' of '), h('span', { class: 'num' }, g.target.formatted), ' (' + g.percent + '%)'),
        g.remaining.minor > 0 && h('span', null, g.remaining.formatted + msg(' to go')),
        g.due_date && h('span', null, msg('until ') + dmy(g.due_date)),
        h('span', null, label(g.type) + ' · ' + plural(g.transactions, 'transaction'))),
      g.description && h('div', { class: 'text' }, g.description));
    const debt = (x) => {
      const fact = (name, value) => h('span', null, msg(name), ' ', h('span', { class: 'num' }, value?.formatted ?? '–'));
      const status = x.status === 'open' ? msg('Debt open') : (x.status === 'settled' ? msg('Debt settled') : label(x.status));
      return h('div', { class: 'item' },
        h('div', { class: 'head' }, h('span', { class: 'title' }, x.title), chip(x.code), pill(status, x.status === 'settled' ? 'good' : LEVELS[x.status])),
        h('div', { class: 'facts' },
          fact('Original amount', x.original), fact('Current balance', x.current), fact('Settlement offer', x.offer),
          fact('Increase', x.increase), fact('Paid', x.paid),
          x.scheduled.minor > 0 && fact('Scheduled payments', x.scheduled),
          x.settled_on && fact('Discount', x.discount),
          x.settled_on && h('span', null, msg('Settled on ') + dmy(x.settled_on)),
          x.due_date && h('span', null, msg('Due on ') + dmy(x.due_date))),
        x.description && h('div', { class: 'text' }, x.description));
    };
    const schedule = (x) => {
      const place = map.get(x.account || x.credit_card) || {}, late = x.due.length > 0;
      const value = x.type === 'income' ? Math.abs(x.value.minor) : -Math.abs(x.value.minor);
      return h('tr', null,
        h('td', { class: 'date' }, dmy(x.due[0] || x.next), late && h('div', { class: 'sub' }, pill(x.due.length > 1 ? x.due.length + msg(' wait') : msg('Waits'), x.due[0] < d.today ? 'crit' : 'warn'))),
        h('td', null, h('div', { class: 'title' }, x.title), h('div', { class: 'sub' }, h('span', null, recurrence(x.repeats)), x.automatic && h('span', null, msg('automatic')), x.times_left != null && h('span', null, plural(x.times_left, 'time') + tr(' left', x.times_left === 1 ? ' restante' : ' restantes')), place.owner && h('span', null, place.owner))),
        h('td', { class: 'hide-s' }, categoryName(x.category)),
        h('td', null, x.account || x.credit_card ? chip(x.account || x.credit_card, colorOf(place.color)) : h('span', { class: 'faint' }, msg('not decided'))),
        h('td', { class: 'amount r' + (value > 0 ? ' pos' : '') }, money(value, code, true)));
    };
    const note = (n) => h('div', { class: 'item' },
      h('div', { class: 'head' }, h('span', { class: 'title' }, n.title), n.status === 'due' && pill(msg('Reminder due'), 'warn'), n.remind_on && h('span', { class: 'muted num' }, dmy(n.remind_on))),
      n.text && h('div', { class: 'text' }, n.text),
      (n.tags.length || n.goal || n.budget || n.account || n.credit_card) ? h('div', { class: 'facts' },
        [n.goal, n.budget, n.account, n.credit_card].filter(Boolean).map((linked) => chip(linked)), n.tags.map((tag) => h('span', { class: 'tag' }, tag))) : null);

    return [
      h('div', { class: 'grid cols-2' },
        panel(msg('Budgets'), budgets.length ? plural(budgets.length, 'budget') + msg(' in ') + code : '', budgets.length ? budgets.map(budget) : h('p', { class: 'empty' }, msg('No budgets in ') + code + msg('. Add one with: finux bg add'))),
        panel(msg('Goals'), goals.length ? plural(goals.length, 'goal') + msg(' in ') + code : '', goals.length ? goals.map(goal) : h('p', { class: 'empty' }, msg('No goals in ') + code + msg('. Add one with: finux gl add')))),
      panel(msg('Debts'), '', debts.length ? debts.map(debt) : h('p', { class: 'empty' }, msg('No debts in ') + code + msg('. Add one with: finux debt add'))),
      h('section', { class: 'panel' }, h('h3', null, msg('Scheduled transactions'), h('small', null, msg('bills to pay and incomes to receive'))),
        schedules.length ? h('div', { class: 'scroll' }, h('table', null,
          h('thead', null, h('tr', null, h('th', null, msg('Next date')), h('th', null, msg('Title')), h('th', { class: 'hide-s' }, msg('Category')), h('th', null, msg('Account')), h('th', { class: 'r' }, msg('Value')))),
          h('tbody', null, schedules.map(schedule)))) : h('div', { class: 'body' }, h('p', { class: 'empty' }, msg('No schedules in ') + code + msg('. Add one with: finux sc add')))),
      panel(msg('Notes'), notes.length ? plural(notes.length, 'open note') : '', notes.length ? notes.map(note) : h('p', { class: 'empty' }, msg('No open notes. Add one with: finux nt add'))),
    ];
  }

  // --- Page ------------------------------------------------------------

  function render() {
    for (const link of $('tabs').children) {
      if (link.getAttribute('href') === '#' + state.view) link.setAttribute('aria-current', 'page');
      else link.removeAttribute('aria-current');
    }
    $('page-title').textContent = label(state.view);
    state.redraw = null;
    const view = $('view');
    const failed = state.error && h('div', { class: 'error', role: 'alert' }, h('span', null, msg('Finux gave no data: ') + state.error + msg('. Make sure that the daemon runs: finux daemon status.')), h('button', { type: 'button', class: 'btn', onclick: load }, msg('Try again')));
    if (!state.data) {
      replace(view, failed || h('p', { class: 'empty' }, msg('Reading your data…')));
      return;
    }
    renderBar();
    replace(view, failed, { overview, transactions, cards, plans }[state.view]());
    if (state.redraw) state.redraw();
    $('updated').textContent = msg('Read at ') + new Date(state.loadedAt).toLocaleTimeString(state.language, { hour: '2-digit', minute: '2-digit' });
    replace($('foot'), 'Finux ' + state.data.version + msg(' · This page only reads your data. To change it, use the finux command.'));
  }

  function route() {
    const name = location.hash.slice(1);
    state.view = VIEWS.includes(name) ? name : 'overview';
    $('page-title').textContent = label(state.view);
    document.querySelector('.view-filters').open = false;
    if (state.data) render();
    window.scrollTo(0, 0);
  }

  function applyLanguage() {
    document.documentElement.lang = state.language;
    $('language').value = state.language;
    $('language').setAttribute('aria-label', msg('Language'));
    document.querySelector('.brand').setAttribute('aria-label', msg('Finux, overview'));
    $('tabs').setAttribute('aria-label', msg('Sections'));
    for (const link of $('tabs').children) {
      const view = link.hash.slice(1);
      replace(link, icon(view), label(view));
    }
    replace($('reload'), icon('reload'));
    $('reload').setAttribute('aria-label', msg('Reload'));
    $('reload').title = msg('Read the data again');
    replace(document.querySelector('.view-filters > summary'), icon('filters'), msg('View filters'));
    hideTip();
    setTheme();
    render();
  }

  recall();
  applyLanguage();
  $('language').addEventListener('change', (event) => {
    state.language = event.target.value;
    remember();
    applyLanguage();
  });
  route();
  window.addEventListener('hashchange', route);
  $('reload').addEventListener('click', load);
  $('theme').addEventListener('click', () => {
    state.theme = { system: 'light', light: 'dark', dark: 'system' }[state.theme];
    setTheme();
    remember();
  });
  // A click outside a menu closes it, and so does Escape.
  document.addEventListener('click', (event) => {
    for (const menu of document.querySelectorAll('details.pick[open]')) if (!menu.contains(event.target)) menu.open = false;
  });
  document.addEventListener('keydown', (event) => {
    if (event.key === 'Escape') for (const menu of document.querySelectorAll('details.pick[open]')) menu.open = false;
  });
  let resized;
  window.addEventListener('resize', () => {
    clearTimeout(resized);
    resized = setTimeout(() => { if (state.redraw) state.redraw(); }, 120);
  });
  // The data of a page that stayed open is old: read it again.
  document.addEventListener('visibilitychange', () => {
    if (!document.hidden && Date.now() - state.loadedAt > 60000) load();
  });
  load();
})();
