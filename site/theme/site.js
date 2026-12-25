import { spring, still } from './spring.js'

const $ = (s, el = document) => el.querySelector(s)
const root = document.documentElement
const mac = /Mac|iPhone|iPad/.test(navigator.platform)

// light or dark: follows the device until you choose
$('.theme').addEventListener('click', () => {
  const dark = root.dataset.theme ? root.dataset.theme === 'dark' : matchMedia('(prefers-color-scheme:dark)').matches
  const next = dark ? 'light' : 'dark'
  root.dataset.theme = next
  // the same as the device again: go back to following it
  try { next === (matchMedia('(prefers-color-scheme:dark)').matches ? 'dark' : 'light') ? localStorage.removeItem('playtrail-docs-theme') : localStorage.setItem('playtrail-docs-theme', next) } catch {}
})

// menu on a phone
const menu = $('.menu'), side = $('.side')
const setMenu = open => {
  if (open === root.classList.contains('nav-open')) return
  root.classList.toggle('nav-open', open); menu.setAttribute('aria-expanded', open)
  $('main').inert = open
  if (open) marks.forEach(m => m.place())
  if (open) $('a[aria-current=page]', side)?.scrollIntoView({ block: 'nearest' })
}
menu.addEventListener('click', () => setMenu(menu.getAttribute('aria-expanded') !== 'true'))
matchMedia('(max-width:860px)').addEventListener('change', () => setMenu(false))
addEventListener('pageshow', e => { if (e.persisted) { setMenu(false); pal.close() } })
document.addEventListener('click', e => { if (e.target.closest('.toc-m a')) e.target.closest('.toc-m').open = false })

// copy
document.addEventListener('click', async e => {
  const b = e.target.closest('.copy'); if (!b) return
  const text = $('code', b.parentElement).textContent
  try { await navigator.clipboard.writeText(text) } catch {
    const r = document.createRange(); r.selectNodeContents($('code', b.parentElement)); const s = getSelection(); s.removeAllRanges(); s.addRange(r)
    if (!document.execCommand('copy')) return
    s.removeAllRanges()
  }
  b.classList.add('ok'); b.setAttribute('aria-label', 'Copied')
  clearTimeout(b.t); b.t = setTimeout(() => { b.classList.remove('ok'); b.setAttribute('aria-label', 'Copy code') }, 1600)
})

// the mark under the open page and version: one element that keeps its place and speed, so quick clicks just bend its way
const bounce = (way, most) => { const f = Math.log(Math.min(.04, most / (Math.abs(way) || 1))); return { response: .38, damping: -f / Math.hypot(Math.PI, f) } } // as seg.js in the app
const mark = (box, axis, most) => {
  const el = $('.thumb', box); let run, at
  const set = v => { at = v; el.style.transform = `translate${axis}(${v}px)` }
  const spot = a => axis === 'X' ? a.offsetLeft : a.offsetTop // not getBoundingClientRect: the menu on a phone opens with a scale
  return { box, place(glide) {
    const a = $('a[aria-current]', box); if (!a?.offsetWidth) { el.style.opacity = 0; return }
    const to = spot(a); el.style.opacity = 1
    axis === 'X' ? el.style.width = a.offsetWidth + 'px' : el.style.height = a.offsetHeight + 'px'
    const speed = run?.live ? run.velocity : 0; run?.stop()
    if (!glide || at == null || still() || Math.abs(to - at) < .5) { set(to); return }
    run = spring({ ...bounce(to - at, most), from: at, to, velocity: speed, onUpdate: set })
  } }
}
const marks = [mark($('.pages'), 'Y', 4), mark($('.seg'), 'X', 2.5)]
const rest = () => marks.forEach(m => m.place())
rest(); root.classList.add('glide')
addEventListener('resize', rest); document.fonts.addEventListener('loadingdone', rest)

// on this page: the red part of the line follows what you read
let toc, items = [], on, wait
const read = () => {
  wait = 0; if (!items.length) return
  const end = innerHeight + scrollY >= root.scrollHeight - 4 && scrollY > 0
  const cur = end ? items.at(-1) : items.findLast(x => x.h.getBoundingClientRect().top < 120) ?? items[0]
  if (cur === on) return
  on?.a.classList.remove('on'); on?.a.removeAttribute('aria-current'); on = cur
  on.a.classList.add('on'); on.a.setAttribute('aria-current', 'location')
  toc.style.setProperty('--y', on.a.offsetTop + 'px'); toc.style.setProperty('--h', on.a.offsetHeight + 'px')
}
const wireToc = () => {
  toc = $('.toc ul'); on = null
  items = toc ? [...toc.querySelectorAll('a')].map(a => ({ a, h: document.getElementById(decodeURIComponent(a.hash.slice(1))) })) : []
  read()
}
addEventListener('scroll', () => { wait ||= requestAnimationFrame(read) }, { passive: true })
addEventListener('resize', () => { on?.a.classList.remove('on'); on = null; read() })
wireToc()

// From page to page only the text changes; the bars and the menu stay. Without script, or when something fails, links simply load.
const base = document.body.dataset.base, pages = new Map()
let turn = 0, shown = location.pathname
history.scrollRestoration = 'manual'
const page = path => {
  if (!pages.has(path)) {
    const p = fetch(path).then(r => { if (!r.ok) throw Error(r.status); return r.text() }).then(s => new DOMParser().parseFromString(s, 'text/html'))
    pages.set(path, p); p.catch(() => pages.delete(path))
  }
  return pages.get(path)
}
const keep = () => history.replaceState({ ...history.state, y: scrollY }, '')
let later; addEventListener('scroll', () => { clearTimeout(later); later = setTimeout(keep, 120) }, { passive: true })
addEventListener('pagehide', keep)
const inside = a => a && a.origin === location.origin && a.pathname.startsWith(base) && a.pathname.endsWith('/') && !a.target && !a.hasAttribute('download')
const order = path => [...document.querySelectorAll('.pages a')].findIndex(a => a.pathname === path)
const toHash = hash => { const h = hash && document.getElementById(decodeURIComponent(hash.slice(1))); if (h) h.scrollIntoView(); else scrollTo(0, 0) }

/** The menu of the new page in the elements that are already there, so the marks have something to glide along. */
function menuOf(doc) {
  for (const sel of ['.seg', '.pages']) {
    const now = [...document.querySelectorAll(`${sel} a`)], next = [...doc.querySelectorAll(`${sel} a`)]
    if (now.length !== next.length) { const box = $(sel), thumb = $('.thumb', box); box.replaceChildren(thumb, ...[...$(sel, doc).children].slice(1)); continue }
    now.forEach((a, i) => {
      a.setAttribute('href', next[i].getAttribute('href'))
      if (a.textContent !== next[i].textContent) a.textContent = next[i].textContent
      const c = next[i].getAttribute('aria-current'); c ? a.setAttribute('aria-current', c) : a.removeAttribute('aria-current')
    })
  }
  marks.forEach(m => m.place(true))
}
/** Puts both marks on their way to the link with this address. */
function leave(path) {
  marks.forEach(m => {
    const link = [...m.box.querySelectorAll('a')].find(a => a.pathname === path); if (!link) return
    const was = $('a[aria-current]', m.box), as = was?.getAttribute('aria-current') ?? 'page'
    was?.removeAttribute('aria-current'); link.setAttribute('aria-current', as); m.place(true)
  })
}
async function visit(path, hash, y) {
  const mine = ++turn, from = order(shown), to = order(path)
  // the mark leaves at once, also when the page still has to come
  leave(path)
  let doc
  try { doc = await page(path) } catch { if (mine === turn) location.assign(path + hash); return }
  if (mine !== turn) return
  const main = $('main'), fresh = document.importNode($('main', doc), true)
  shown = path
  document.title = doc.title
  document.body.className = doc.body.className
  if (document.body.dataset.search !== doc.body.dataset.search) { document.body.dataset.search = doc.body.dataset.search; index = null; input.value = ''; list.innerHTML = none.textContent = ''; input.placeholder = $('.pal input', doc).placeholder }
  $('.logo').setAttribute('href', $('.logo', doc).getAttribute('href'))
  menuOf(doc)
  setMenu(false)
  main.replaceChildren(...fresh.childNodes)
  $('.toc')?.remove(); const t = $('.toc', doc); if (t) main.after(document.importNode(t, true))
  y == null ? toHash(hash) : scrollTo(0, y)
  wireToc()
  // the text comes from the side you go to: down the menu from below, up from above, the other version from the side
  const way = to < 0 || from < 0 ? 'translateX(' + (path.startsWith(base + 'beta/') ? 10 : -10) + 'px)' : `translateY(${Math.sign(to - from) * 10}px)`
  main.getAnimations().forEach(a => a.cancel())
  main.animate([{ opacity: 0, transform: still() ? 'none' : way }, { opacity: 1, transform: 'none' }], { duration: 220, easing: 'cubic-bezier(.16,1,.3,1)' })
  if (!document.activeElement?.closest('.side')) main.focus({ preventScroll: true })
  $('.live').textContent = doc.title
}
document.addEventListener('click', e => {
  const a = e.target.closest('a'); if (e.defaultPrevented || e.button || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey || !inside(a)) return
  clearTimeout(later); keep()
  if (a.pathname === shown && a.hash) return // a heading on this page: the browser does it
  e.preventDefault()
  if (a.pathname === location.pathname) { if (shown === a.pathname) { setMenu(false); scrollTo({ top: 0, behavior: still() ? 'auto' : 'smooth' }) } return }
  history.pushState({}, '', a.pathname + a.hash)
  visit(a.pathname, a.hash)
})
// get it ready as soon as you point at it
const ready = e => { const a = e.target.closest?.('a'); if (inside(a) && a.pathname !== shown) page(a.pathname).catch(() => {}) }
document.addEventListener('pointerover', ready, { passive: true }); document.addEventListener('focusin', ready)
addEventListener('popstate', e => {
  clearTimeout(later)
  const y = e.state?.y
  if (location.pathname === shown) { turn++; y == null ? toHash(location.hash) : scrollTo(0, y); leave(shown) }
  else visit(location.pathname, location.hash, y)
})
if (history.state?.y != null) scrollTo(0, history.state.y)

// search: the index stays in this browser, nothing you type is sent anywhere
const pal = $('.pal'), input = $('input', pal), list = $('#hits'), none = $('.none')
$('.find kbd').textContent = mac ? '⌘K' : 'Ctrl K'
let index, sel = -1, hits = []
const load = () => index ??= (async () => {
  const [{ default: MiniSearch }, docs] = await Promise.all([import('./minisearch.js'), fetch(document.body.dataset.search).then(r => { if (!r.ok) throw Error(r.status); return r.json() })])
  const m = new MiniSearch({ fields: ['title', 'page', 'text'], storeFields: ['url', 'title', 'page', 'text'], searchOptions: { boost: { title: 4, page: 2 }, prefix: true, fuzzy: t => t.length > 4 ? .2 : 0, combineWith: 'AND' } })
  m.addAll(docs.map((d, id) => ({ id, ...d }))); return m
})().catch(e => { index = null; throw e })
const open = () => { if (pal.open) return; setMenu(false); pal.showModal(); input.select(); load().catch(() => {}); if (input.value) run() }
const esc = s => s.replace(/[&<>"]/g, c => `&#${c.charCodeAt()};`)
const paint = (s, terms) => {
  const re = terms.length && new RegExp(`(${terms.map(t => t.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')).join('|')})`, 'gi')
  return re ? s.split(re).map((x, i) => i % 2 ? `<mark>${esc(x)}</mark>` : esc(x)).join('') : esc(s)
}
const snippet = (text, terms) => {
  const at = Math.min(...terms.map(t => text.toLowerCase().indexOf(t)).filter(i => i >= 0))
  if (!Number.isFinite(at) || at < 60) return text.slice(0, 170)
  return '…' + text.slice(text.indexOf(' ', at - 50) + 1, at + 120)
}
const choose = i => {
  sel = i
  ;[...list.children].forEach((li, n) => li.setAttribute('aria-selected', n === i))
  i < 0 ? input.removeAttribute('aria-activedescendant') : input.setAttribute('aria-activedescendant', 'hit' + i)
  list.children[i]?.scrollIntoView({ block: 'nearest' })
}
async function run() {
  const q = input.value.trim()
  let m
  try { m = await load() } catch { list.innerHTML = ''; none.textContent = 'Search could not be loaded. Check your connection and try again.'; return }
  if (q !== input.value.trim()) return
  hits = q ? m.search(q).slice(0, 8) : []
  list.innerHTML = hits.map((h, i) => `<li role="option" id="hit${i}"><a href="${esc(h.url)}" tabindex="-1"><b>${paint(h.title, h.terms)}</b>${h.title === h.page ? '' : ` <small>${esc(h.page)}</small>`}<p>${paint(snippet(h.text, h.terms), h.terms)}</p></a></li>`).join('')
  input.setAttribute('aria-expanded', hits.length > 0)
  none.textContent = q && !hits.length ? `Nothing found for “${q}”.` : ''
  list.scrollTop = 0
  choose(hits.length ? 0 : -1)
}
input.addEventListener('input', run)
input.addEventListener('keydown', e => {
  if (e.isComposing) return
  if (e.key === 'ArrowDown' || e.key === 'ArrowUp') { e.preventDefault(); if (hits.length) choose((sel + (e.key === 'ArrowDown' ? 1 : -1) + hits.length) % hits.length) }
  if (e.key === 'Enter' && sel >= 0) { e.preventDefault(); $('a', list.children[sel]).click() }
})
list.addEventListener('pointermove', e => { const li = e.target.closest('li'); if (li) { const i = [...list.children].indexOf(li); if (i !== sel) choose(i) } })
list.addEventListener('click', e => { if (e.target.closest('a') && !e.metaKey && !e.ctrlKey) pal.close() })
pal.addEventListener('click', e => { if (e.target === pal || e.target.closest('[data-close]')) pal.close() })
$('[data-find]').addEventListener('click', open)
addEventListener('keydown', e => {
  if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'k') { e.preventDefault(); pal.open ? pal.close() : open() }
  else if (e.key === '/' && !pal.open && !e.target.closest('input,textarea')) { e.preventDefault(); open() }
  else if (e.key === 'Escape' && root.classList.contains('nav-open')) { setMenu(false); menu.focus() }
})
