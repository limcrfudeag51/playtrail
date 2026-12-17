// The Rewind pill: it leans a little towards the mouse with a light under the pointer, and opens up into the story.
const still = () => matchMedia('(prefers-reduced-motion:reduce)').matches;

/** Mouse only: the pill follows the pointer a few pixels and tilts a few degrees; it settles back when the mouse leaves. */
export function followPointer(root = document) {
  let raf = 0, last = null;
  root.addEventListener('pointermove', (e) => {
    if (e.pointerType !== 'mouse' || still()) return;
    const pill = e.target.closest?.('.wcta');
    if (last && last !== pill) settle(last);
    last = pill;
    if (!pill) return;
    cancelAnimationFrame(raf);
    raf = requestAnimationFrame(() => {
      const r = pill.getBoundingClientRect(), x = (e.clientX - r.left) / r.width, y = (e.clientY - r.top) / r.height; // 0..1
      pill.style.setProperty('--mx', `${(x * 100).toFixed(1)}%`);
      pill.style.setProperty('--my', `${(y * 100).toFixed(1)}%`);
      pill.style.setProperty('--tx', `${((x - 0.5) * 8).toFixed(2)}px`);
      pill.style.setProperty('--ty', `${((y - 0.5) * 6).toFixed(2)}px`);
      pill.style.setProperty('--ry', `${((x - 0.5) * 12).toFixed(2)}deg`);
      pill.style.setProperty('--rx', `${((0.5 - y) * 14).toFixed(2)}deg`);
      pill.classList.add('lean');
    });
  }, { passive: true });
  root.addEventListener('pointerout', (e) => { if (last && !last.contains(e.relatedTarget)) { settle(last); last = null; } });
}
function settle(pill) {
  pill.classList.remove('lean');
  for (const k of ['--tx', '--ty', '--rx', '--ry']) pill.style.removeProperty(k);
}

/** The story grows out of the pill (open) or, the very same motion played backwards, back into it (close). */
function morph(el, pill, back) {
  const frame = el.querySelector('.wr-frame, .wc-frame');
  frame.style.transform = ''; // a swipe down may have moved it
  const r = frame.getBoundingClientRect(), round = getComputedStyle(frame).borderRadius || '0px';
  // the whole story scales down to the pill's width (so it really shrinks, not just crops), cut to the pill's height and round shape
  const k = Math.min(1, pill.width / r.width), v = Math.max(0, (r.height - pill.height / k) / 2), h = Math.max(0, (r.width - pill.width / k) / 2);
  const dx = pill.left + pill.width / 2 - (r.left + r.width / 2), dy = pill.top + pill.height / 2 - (r.top + r.height / 2);
  const small = { transform: `translate(${dx}px,${dy}px) scale(${k})`, clipPath: `inset(${v}px ${h}px round ${pill.height / 2 / k}px)` };
  const full = { transform: 'none', clipPath: `inset(0 round ${round})` };
  // open eases out of the pill; close eases in and out (no sudden start), dissolving into the pill underneath
  const o = back ? { duration: 520, easing: 'cubic-bezier(.4,0,.2,1)', fill: 'forwards' } : { duration: 600, easing: 'cubic-bezier(.2,.8,.2,1)' };
  const way = (from, to) => (back ? [to, from] : [from, to]);
  el.animate(way({ backgroundColor: 'transparent', backdropFilter: 'blur(0px)' }, {}), o);
  el.querySelectorAll('.wr-nav, .wc-nav').forEach((b) => b.animate(way({ opacity: 0 }, {}), back ? { ...o, duration: 200 } : o));
  frame.animate(back ? [{ opacity: 1 }, { opacity: 1, offset: 0.45 }, { opacity: 0 }] : [{ opacity: 0 }, { opacity: 1, offset: 0.3 }, { opacity: 1 }], { duration: o.duration, fill: o.fill }); // linear, so it fades at a steady pace
  return frame.animate(way(small, full), o).finished;
}

/** After the story is in the page: it grows out of the pill's place. */
export function growFrom(from) {
  const el = document.querySelector('.wr, .wc');
  if (el?.querySelector('.wr-frame, .wc-frame') && !still()) morph(el, from, false);
  document.documentElement.classList.remove('wgrow'); // same frame as the first step of the morph
}

/** Closing, kept simple: the card sinks back a little and fades while the page behind clears. Resolves when done. */
export function shrinkInto(el) {
  if (still()) return Promise.resolve();
  const frame = el.querySelector('.wr-frame, .wc-frame') || el;
  const o = { duration: 380, easing: 'cubic-bezier(.33,0,.15,1)', fill: 'forwards' };
  el.animate([{}, { backgroundColor: 'transparent', backdropFilter: 'blur(0px)' }], o);
  el.querySelectorAll('.wr-nav, .wc-nav').forEach((b) => b.animate([{}, { opacity: 0 }], o));
  return frame.animate([{}, { opacity: 0, transform: 'translateY(8px) scale(.975)' }], o).finished;
}

/** While the story is open the page behind stays where it is, without hiding its scrollbar: wheel and scroll keys
 *  only move something that can scroll inside the story. The listeners go with the story's element. */
export function holdPage(el) {
  const inner = (t) => { for (let n = t; n && n !== el; n = n.parentElement) if (n.scrollHeight > n.clientHeight + 1 && /auto|scroll/.test(getComputedStyle(n).overflowY)) return true; return false; };
  el.addEventListener('wheel', (e) => { if (!inner(e.target)) e.preventDefault(); }, { passive: false });
  el.addEventListener('keydown', (e) => { if ([' ', 'PageUp', 'PageDown', 'ArrowUp', 'ArrowDown', 'Home', 'End'].includes(e.key) && !inner(e.target)) e.preventDefault(); });
}
