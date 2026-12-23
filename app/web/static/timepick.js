// The time picker next to a date: wheels for the hour and the minute that turn like the ones on a phone.
// The browser does the scrolling and the snapping, so a flick feels the way it does everywhere on that device.
import { tr, LOC, TIME, CLOCK } from './i18n.js';
import { popIsOpen, popShut, popOpen, floatPop, reduced } from './ui.js';
import { spring, project } from './spring.js';

const two = (n) => String(n).padStart(2, '0');
const text = (h, m) => new Date(2000, 0, 1, h, m).toLocaleTimeString(LOC, TIME);
const HALF = CLOCK === '12';

/** One wheel. Long lists go round: the numbers are repeated, and once it stands still it jumps to the same number in the middle. */
function wheel(labels, name, onTurn) {
  const n = labels.length, turns = n > 2 ? 2 * Math.ceil(120 / n) + 1 : 1, mid = Math.floor(turns / 2) * n; // 120 numbers each way: more than one flick
  const el = document.createElement('div');
  el.className = 'whl'; el.tabIndex = 0;
  for (const [k, v] of Object.entries({ role: 'spinbutton', 'aria-label': name, 'aria-valuemin': 0, 'aria-valuemax': n - 1 })) el.setAttribute(k, v);
  el.innerHTML = Array.from({ length: turns }, () => labels.map((t) => `<div aria-hidden="true">${t}</div>`).join('')).join('');
  let at = 0, goal = null, rest, typed = '', typing, drag = null, roll = null;
  const row = () => el.firstElementChild.offsetHeight, mod = (i) => ((i % n) + n) % n;
  const say = () => { el.setAttribute('aria-valuenow', at); el.setAttribute('aria-valuetext', labels[at]); };
  const put = (i) => { el.scrollTop = i * row(); };
  const loose = (on) => { roll?.stop(); roll = null; el.style.scrollSnapType = on ? 'none' : ''; }; // held by the mouse it follows freely, without snapping
  const aim = (i) => { goal = Math.max(0, Math.min(i, n * turns - 1)); };
  const turn = (i) => { loose(false); aim(i); el.scrollTo({ top: goal * row(), behavior: reduced() ? 'auto' : 'smooth' }); };
  const here = () => Math.round(el.scrollTop / row());
  const by = (d) => turn((goal ?? here()) + d); // a held key counts on from where it is going
  /** The nearest place where number v stands. */
  const to = (v) => { const from = goal ?? here(); let d = v - mod(from); if (turns > 1 && Math.abs(d) > n / 2) d -= Math.sign(d) * n; turn(from + d); };
  el.addEventListener('scroll', () => {
    if (!row()) return; // closed
    const v = mod(here());
    if (v !== at) { at = v; say(); onTurn(); }
    clearTimeout(rest);
    rest = setTimeout(() => { if (drag) return; loose(false); goal = null; if (turns > 1 && row()) { const i = here(); if (Math.abs(i - mid) > n) put(mid + mod(i)); } }, 160);
  }, { passive: true });
  el.addEventListener('wheel', (e) => {
    if (e.wheelDeltaY && e.wheelDeltaY % 120 === 0) { e.preventDefault(); by(Math.sign(e.deltaY)); } // one click of a mouse wheel is one step
    else { loose(false); goal = null; }
  });
  el.addEventListener('pointerdown', (e) => {
    goal = null; if (e.pointerType !== 'mouse' || e.button) return; // a finger already scrolls by itself
    const rolling = Boolean(roll?.live); roll?.stop(); drag = { y: e.clientY, top: el.scrollTop, moved: false, rolling, last: [[e.timeStamp, e.clientY]] };
  });
  el.addEventListener('pointermove', (e) => {
    if (!drag) return;
    if (!drag.moved) { if (Math.abs(e.clientY - drag.y) < 4) return; drag.moved = true; loose(true); el.setPointerCapture(e.pointerId); el.classList.add('held'); }
    el.scrollTop = drag.top - (e.clientY - drag.y);
    drag.last = [...drag.last.filter(([t]) => e.timeStamp - t < 80), [e.timeStamp, e.clientY]];
  });
  const drop = (e) => {
    if (!drag) return;
    const { moved, rolling, last: [[t, y]] } = drag; drag = null; el.classList.remove('held');
    if (!moved && !rolling) return; // a click on a number, below
    const eat = (c) => c.stopImmediatePropagation(); // letting go is no click: not on a number, and not outside the window either, which would close it
    addEventListener('click', eat, true); setTimeout(() => removeEventListener('click', eat, true));
    if (!moved) { turn(here()); return; } // stopped while it rolled
    const speed = e.timeStamp - t > 0 ? ((y - e.clientY) / (e.timeStamp - t)) * 1000 : 0;
    aim(Math.round((el.scrollTop + project(speed, 0.994)) / row())); // let go with speed: it rolls on and stops on a number
    roll = spring({ from: el.scrollTop, to: goal * row(), velocity: speed, response: 0.45, onUpdate: (v) => { el.scrollTop = v; } });
  };
  el.addEventListener('pointerup', drop); el.addEventListener('pointercancel', drop);
  el.addEventListener('click', (e) => { const i = [...el.children].indexOf(e.target); if (i >= 0) turn(i); });
  el.addEventListener('keydown', (e) => {
    const d = { ArrowUp: -1, ArrowDown: 1, PageUp: -5, PageDown: 5 }[e.key];
    if (d) by(d);
    else if (e.key === 'Home') to(0);
    else if (e.key === 'End') to(n - 1);
    else if (e.key === 'ArrowLeft') el.previousElementSibling?.focus();
    else if (e.key === 'ArrowRight') el.nextElementSibling?.focus();
    else if (/^\d$/.test(e.key) && !e.metaKey && !e.ctrlKey && !e.altKey) {
      clearTimeout(typing); typed = (typed + e.key).slice(-2); typing = setTimeout(() => { typed = ''; }, 900);
      const find = (s) => labels.findIndex((l) => Number(l) === Number(s));
      const i = find(typed) >= 0 ? find(typed) : find(e.key); if (i >= 0) to(i);
    } else return;
    e.preventDefault();
  });
  return { el, get at() { return at; }, settle() { if (goal !== null) at = mod(goal); }, // closed while still turning: what it was turning to counts
    set(v) { at = v; goal = null; say(); put(mid + v); } };
}

/** Hooks up a button with a .pop.clk next to it and a hidden field ("HH:MM") that a form reads. */
export function timeHook(menu, field) {
  const btn = menu.querySelector('.btn'), pop = menu.querySelector('.pop');
  const show = () => { const [h, m] = field.value.split(':').map(Number); btn.querySelector('span').textContent = text(h, m); };
  const done = () => { field.value = `${two(HALF ? (hours.at % 12) + 12 * half.at : hours.at)}:${two(minutes.at)}`; show(); };
  const turned = () => { if (popIsOpen(pop)) done(); }; // it may roll on for a moment while it closes
  const hours = wheel(Array.from({ length: HALF ? 12 : 24 }, (_, h) => (HALF ? String(h || 12) : two(h))), tr('Hour'), turned);
  const minutes = wheel(Array.from({ length: 60 }, (_, m) => two(m)), tr('Minute'), turned);
  const half = HALF ? wheel([9, 21].map((h) => text(h, 0).match(/[^\d:\s].*$/)?.[0] || (h < 12 ? 'AM' : 'PM')), 'AM/PM', turned) : null;
  pop.append(hours.el, minutes.el, ...(half ? [half.el] : []));
  const shut = () => { if (!popIsOpen(pop)) return; [hours, minutes, half].forEach((w) => w?.settle()); done(); const inside = pop.contains(document.activeElement); popShut(pop); btn.setAttribute('aria-expanded', 'false'); if (inside) btn.focus({ preventScroll: true }); };
  const place = floatPop(menu, btn, pop, shut);
  btn.addEventListener('click', (e) => {
    e.stopPropagation(); if (popIsOpen(pop)) { shut(); return; }
    const [h, m] = field.value.split(':').map(Number);
    popOpen(pop); place(); btn.setAttribute('aria-expanded', 'true');
    hours.set(HALF ? h % 12 : h); minutes.set(m); half?.set(h < 12 ? 0 : 1); // only now: a closed wheel cannot be scrolled
    hours.el.focus({ preventScroll: true });
  });
  pop.addEventListener('keydown', (e) => { if (e.key === 'Enter' || e.key === 'Escape') { e.preventDefault(); shut(); } });
  show();
}
