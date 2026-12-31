// Dropping files on the page. While a file is over the page, every place that takes it shows a dark box saying so.
import { html } from './lib.js';
import { tr } from './i18n.js';
import { ic } from './ui.js';

const zones = new Set();
let inPage = false, rest;
const hasFiles = (e) => Boolean(e.dataTransfer?.types.includes('Files'));
const hasLink = (e) => Boolean(e.dataTransfer?.types.includes('text/uri-list'));
const can = (z, e) => !inPage && (hasFiles(e) || (z.links && hasLink(e))) && z.el.getClientRects().length > 0 && !z.el.closest('[inert]') && z.ready();

function show(z, over) {
  if (!z.box) {
    const t = document.createElement('template');
    t.innerHTML = html`<div class="dz" aria-hidden="true">${ic('upload')}<span></span></div>`.__raw;
    z.box = t.content.firstElementChild;
    z.mark.classList.add('dropping');
    z.mark.append(z.box);
    const edge = z.mark.matches('.sheet-card') ? 0 : 8; // a whole window is covered up to its edge
    z.fit = () => { z.box.style.top = z.mark.scrollTop + edge + 'px'; z.box.style.height = z.mark.clientHeight - 2 * edge + 'px'; }; // stays in view when the card itself scrolls
    z.mark.addEventListener('scroll', z.fit, { passive: true });
    z.fit();
    void z.box.offsetWidth; // so it fades in
    z.box.classList.add('in');
    z.mark.classList.add('blurred');
  }
  if (!z.box.isConnected) z.mark.append(z.box); // the card drew itself anew meanwhile
  const text = tr(over ? 'Let go' : z.text), s = z.box.lastElementChild;
  if (s.textContent !== text) s.textContent = text;
  z.box.classList.toggle('on', over);
}
function hide(z) {
  if (!z.box) return;
  const { box, mark, fit } = z;
  z.box = null;
  mark.removeEventListener('scroll', fit);
  box.classList.remove('in');
  mark.classList.remove('blurred');
  setTimeout(() => { box.remove(); if (!z.box) mark.classList.remove('dropping'); }, 200);
}
const end = () => { clearTimeout(rest); zones.forEach(hide); };

function over(e) {
  let taken = false;
  for (const z of zones) {
    if (!z.el.isConnected) { hide(z); zones.delete(z); continue; }
    const here = z.el.contains(e.target);
    if (!can(z, e)) { hide(z); continue; }
    show(z, here); taken ||= here;
  }
  if (taken) e.preventDefault();
  else if (hasFiles(e)) { e.preventDefault(); e.dataTransfer.dropEffect = 'none'; } // beside it nothing happens; by itself the browser would open the file
  clearTimeout(rest);
  rest = setTimeout(end, 800); // dragover keeps coming, also when the pointer rests; silence means the file left the page
}
function watch() {
  addEventListener('dragstart', () => { inPage = true; }, true); // a picture or link of the page itself is not something to add
  for (const type of ['dragend', 'pointerdown']) addEventListener(type, () => { inPage = false; end(); }, true);
  addEventListener('dragenter', over);
  addEventListener('dragover', over);
  addEventListener('dragleave', (e) => { if (!e.relatedTarget && (e.clientX <= 0 || e.clientY <= 0 || e.clientX >= innerWidth || e.clientY >= innerHeight)) end(); });
  addEventListener('drop', (e) => {
    const z = [...zones].find((x) => x.el.contains(e.target) && can(x, e));
    if (z || hasFiles(e)) e.preventDefault();
    inPage = false; end();
    z?.drop(e.dataTransfer);
  });
}

/** Drop files on `el`, or a link too with `links`. The box with `text` covers `mark`; ready() says whether it may now. */
export function dropZone(el, { mark = el, text, ready = () => true, links = false, drop, signal }) {
  if (!zones.size && !watch.done) { watch.done = true; watch(); }
  const z = { el, mark, text, ready, links, drop, box: null };
  zones.add(z);
  signal?.addEventListener('abort', () => { hide(z); zones.delete(z); });
}
