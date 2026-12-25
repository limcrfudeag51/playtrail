// Builds the documentation site from the Markdown in docs/, once per version. Usage: node build.mjs [versions.json]
// The Markdown stays plain GitHub Markdown: links between pages, images, <details> and > [!NOTE] work in both places.
// The build fails on a link to a page, heading or image that does not exist.
import fs from 'node:fs'
import path from 'node:path'
import { createHash } from 'node:crypto'
import MarkdownIt from 'markdown-it'

const here = import.meta.dirname
const cfgFile = path.resolve(process.argv[2] ?? path.join(here, 'versions.json'))
const cfg = JSON.parse(fs.readFileSync(cfgFile, 'utf8'))
const rel = p => path.resolve(path.dirname(cfgFile), p)
const out = rel(cfg.out)
// a normal checkout has one branch, so a preview leaves the other version out; the workflow has to have both
cfg.versions = cfg.versions.filter(v => process.env.CI || fs.existsSync(rel(v.docs)) || console.warn(`${v.label} left out: ${rel(v.docs)} is not here`))
const problems = []
const esc = s => String(s).replace(/[&<>"]/g, c => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' })[c])
const strip = h => h.replace(/<[^>]+>/g, '').replace(/&lt;/g, '<').replace(/&gt;/g, '>').replace(/&quot;/g, '"').replace(/&#39;/g, "'").replace(/&amp;/g, '&')
// the same anchors as GitHub, so a link to a heading works in both places
const slugify = s => s.trim().toLowerCase().replace(/[^\p{L}\p{N}\s_-]/gu, '').replace(/\s/g, '-')
const write = (p, s) => { fs.mkdirSync(path.dirname(p), { recursive: true }); fs.writeFileSync(p, s) }

const icon = {
  search: '<circle cx="11" cy="11" r="6.5"/><path d="m16 16 4.5 4.5"/>',
  menu: '<path d="M4 8h16M4 16h16"/>',
  close: '<path d="m6 6 12 12M18 6 6 18"/>',
  copy: '<rect x="8.5" y="8.5" width="11" height="11" rx="2.5"/><path d="M15.5 8.5V7A2.5 2.5 0 0 0 13 4.5H7A2.5 2.5 0 0 0 4.5 7v6A2.5 2.5 0 0 0 7 15.5h1.5"/>',
  check: '<path d="m5 12.5 4.5 4.5L19 7.5"/>',
  sun: '<circle cx="12" cy="12" r="4"/><path d="M12 3v1.5M12 19.5V21M3 12h1.5M19.5 12H21M5.6 5.6l1.1 1.1M17.3 17.3l1.1 1.1M5.6 18.4l1.1-1.1M17.3 6.7l1.1-1.1"/>',
  moon: '<path d="M20 14.2A8.2 8.2 0 0 1 9.8 4a8.2 8.2 0 1 0 10.2 10.2Z"/>',
  chev: '<path d="m9 5 7 7-7 7"/>'
}
const ic = n => `<svg class="i i-${n}" viewBox="0 0 24 24" aria-hidden="true">${icon[n]}</svg>`

// what a reader has to replace in an example gets a mark
const FILL = /CHANGE-THIS-PASSWORD|YOUR-SERVER|YOUR-KEY|&lt;your-playtrail-key&gt;|192\.168\.1\.100|\/path\/to\/koito\/data|\/your\/folder|Europe\/Amsterdam|music\.example\.com|192\.168\.1\.50/g
function code(src, lang) {
  const html = esc(src.replace(/\n$/, '')).split('\n').map(l => {
    const m = /^(.*?)((?:^|\s)#.*)$/.exec(l)
    const [a, b] = m && lang !== 'text' ? [m[1], m[2]] : [l, '']
    return a.replace(FILL, '<mark>$&</mark>') + (b && `<i>${b}</i>`)
  }).join('\n')
  return `<div class="code"><pre tabindex="0"><code>${html}</code></pre><button class="ibtn copy" type="button" aria-label="Copy code">${ic('copy')}${ic('check')}</button></div>\n`
}

function readVersion(v) {
  v.dir = rel(v.docs)
  v.nav = JSON.parse(fs.readFileSync(path.join(v.dir, 'nav.json'), 'utf8'))
  v.root = cfg.base + (v.path ? v.path + '/' : '')
  v.pages = v.nav.flatMap(g => g.pages.map(p => ({ ...p, group: g.title })))
  for (const p of v.pages) {
    if (p.planned) continue
    p.src = path.join(v.dir, p.file)
    p.slug = p.file === 'index.md' ? '' : p.file.replace(/\.md$/, '').toLowerCase()
    p.url = v.root + (p.slug && p.slug + '/')
  }
  v.live = v.pages.filter(p => !p.planned)
  // where the docs folder really is, for links that leave it
  v.repoDocs = v.repo ? path.join(rel(v.repo), 'docs') : v.dir
}

function render(v, p) {
  const md = new MarkdownIt({ html: true, linkify: false, typographer: false })
  const used = new Map()
  p.heads = []
  const R = md.renderer.rules

  md.core.ruler.push('playtrail', st => {
    const t = st.tokens
    for (let i = 0; i < t.length; i++) {
      if (t[i].type === 'heading_open') {
        const inline = t[i + 1]
        const text = inline.children.filter(c => c.type === 'text' || c.type === 'code_inline').map(c => c.content).join('')
        let id = slugify(text); const n = used.get(id) ?? 0; used.set(id, n + 1); if (n) id += '-' + n
        const level = +t[i].tag[1]
        t[i].attrSet('id', id); t[i].meta = { id, text, level }
        p.heads.push({ id, text, level })
      }
      // > [!NOTE] and friends, as on GitHub
      if (t[i].type === 'blockquote_open') {
        const inline = t[i + 2]; const m = inline?.type === 'inline' && /^\[!(NOTE|TIP|IMPORTANT|WARNING|CAUTION)\]\n?/.exec(inline.content)
        if (m) {
          t[i].attrSet('class', 'note ' + m[1].toLowerCase()); t[i].attrSet('role', 'note')
          const c = inline.children; c.splice(0, c[1]?.type === 'softbreak' ? 2 : 1)
          const b = new st.Token('html_inline', '', 0); b.content = `<strong class="nt">${m[1][0] + m[1].slice(1).toLowerCase()}</strong> `; c.unshift(b)
        }
      }
      // a paragraph on the start page with only links becomes the row of buttons
      if (!p.slug && t[i].type === 'paragraph_open' && t[i].level === 0) {
        const c = t[i + 1].children; let d = 0
        if (c.some(x => x.type === 'link_open') && c.every(x => x.type === 'link_open' ? ++d : x.type === 'link_close' ? d-- : d || /^[\s·]*$/.test(x.content))) {
          t[i].attrSet('class', 'actions'); c.forEach(x => { if (/^[\s·]+$/.test(x.content)) x.content = '' })
        }
      }
      // names of the columns, for wide tables on a phone
      if (t[i].type === 'table_open') {
        const names = []; let j = i
        for (; t[j].type !== 'thead_close'; j++) if (t[j].type === 'th_open') names.push(t[j + 1].content)
        t[i].meta = names.length
        if (names.length > 2) t[i].attrSet('class', 'wide')
        for (let k = 0; t[j].type !== 'table_close'; j++) { if (t[j].type === 'tr_open') k = 0; if (t[j].type === 'td_open') t[j].attrSet('data-l', names[k++]) }
      }
    }
  })

  R.heading_open = (t, i, o, e, s) => s.renderToken(t, i, o)
  R.heading_close = (t, i) => {
    const { id, text, level } = t[i - 2].meta
    if (level === 1) return `</${t[i].tag}>`
    const fresh = v.compare && p.slug && !v.compare.has(p.file + '#' + id) ? `<span class="new">New in ${v.label.split(' ')[0]}</span>` : ''
    return `${fresh}<a class="hash" href="#${id}" aria-label="Link to ${esc(text)}">#</a></${t[i].tag}>\n`
  }
  R.fence = (t, i) => code(t[i].content, t[i].info.trim())
  R.table_open = (t, i, o, e, s) => `<div class="tbl"${t[i].meta > 2 ? '' : ' tabindex="0"'}>` + s.renderToken(t, i, o)
  R.table_close = () => '</table></div>\n'
  R.link_open = (t, i, o, e, s) => {
    const to = link(v, p, t[i].attrGet('href')); t[i].attrSet('href', to)
    if (/^https?:/.test(to)) t[i].attrSet('rel', 'noopener')
    return s.renderToken(t, i, o)
  }
  R.image = (t, i) => {
    const src = asset(v, p, t[i].attrGet('src'))
    return `<img src="${src.url}" alt="${esc(t[i].content)}"${src.size} loading="${p.slug ? 'lazy' : 'eager'}" decoding="async">`
  }
  p.html = md.render(fs.readFileSync(p.src, 'utf8'))
    .replace(/<img([^>]*?)src="(?!\/|https?:)([^"]+)"/g, (_, a, s) => `<img${a}src="${asset(v, p, s).url}"`)
  p.title = p.heads.find(h => h.level === 1)?.text ?? p.nav
  const first = /<p>([\s\S]*?)<\/p>/.exec(p.html)
  p.desc = first ? strip(first[1]).replace(/\s+/g, ' ').slice(0, 180) : ''
}

const links = []
function link(v, p, href) {
  if (/^(https?:|mailto:)/.test(href)) return href
  const [file, hash] = href.split('#')
  if (!file) { links.push([p, p, hash]); return '#' + hash }
  const to = v.live.find(x => x.src === path.resolve(path.dirname(p.src), file))
  if (to) { if (hash) links.push([p, to, hash]); return to.url + (hash ? '#' + hash : '') }
  // not a page of this site: the file on GitHub
  const real = path.resolve(v.repoDocs, path.dirname(p.file), file)
  if (!fs.existsSync(real)) problems.push(`${v.id}/${p.file}: ${href} does not exist`)
  return `${cfg.github}/blob/${v.branch}/${path.relative(path.dirname(v.repoDocs), real)}${hash ? '#' + hash : ''}`
}
function asset(v, p, src) {
  if (/^https?:/.test(src)) { problems.push(`${v.id}/${p.file}: image from another site: ${src}`); return { url: src, size: '' } }
  const f = [path.dirname(p.src), path.join(v.repoDocs, path.dirname(p.file))].map(d => path.resolve(d, src)).find(f => fs.existsSync(f))
  if (!f) { problems.push(`${v.id}/${p.file}: image ${src} does not exist`); return { url: src, size: '' } }
  const b = fs.readFileSync(f); const name = createHash('sha256').update(b).digest('hex').slice(0, 8) + '-' + path.basename(f)
  write(path.join(out, 'assets/img', name), b)
  let w, h // so the page does not jump while an image loads
  if (f.endsWith('.png')) [w, h] = [b.readUInt32BE(16), b.readUInt32BE(20)]
  else if (b.toString('latin1', 12, 16) === 'VP8 ') [w, h] = [b.readUInt16LE(26) & 0x3fff, b.readUInt16LE(28) & 0x3fff]
  else if (b.toString('latin1', 12, 16) === 'VP8X') [w, h] = [b.readUIntLE(24, 3) + 1, b.readUIntLE(27, 3) + 1]
  else if (b.toString('latin1', 12, 16) === 'VP8L') { const n = b.readUInt32LE(21); [w, h] = [(n & 0x3fff) + 1, ((n >> 14) & 0x3fff) + 1] }
  return { url: `${cfg.base}assets/img/${name}`, size: w ? ` width="${w}" height="${h}"` : '' }
}

// one entry per heading, so a result opens at the right place
function searchDocs(p) {
  return p.html.split(/(?=<h[1-3] )/).map(part => {
    const h = /^<h([1-3]) id="([^"]+)">([\s\S]*?)<\/h\1>/.exec(part); if (!h) return null
    const title = strip(h[3].replace(/<(a class="hash"|span class="new")[\s\S]*?<\/(a|span)>/g, ''))
    const text = strip(part.slice(h[0].length).replace(/<(button|svg)[\s\S]*?<\/\1>/g, '').replace(/<\/(p|li|td|th|h\d|summary|pre|tr)>/g, ' ')).replace(/\s+/g, ' ').trim()
    return { url: p.url + (h[1] === '1' ? '' : '#' + h[2]), page: p.nav, title: h[1] === '1' ? p.nav : title, text }
  }).filter(Boolean)
}

function shell(v, p, body) {
  const A = cfg.base + 'assets/'
  const nav = v.nav.map(g => `<div class="grp"><p>${g.title}</p><ul>${g.pages.map(x => {
    const y = v.pages.find(z => z.file === x.file)
    return y.planned ? `<li><span class="soon">${x.nav}</span></li>` : `<li><a href="${y.url}"${y === p ? ' aria-current="page"' : ''}>${x.nav}</a></li>`
  }).join('')}</ul></div>`).join('')
  const twin = w => (w.live.find(x => x.file === p.file) ?? w.live[0]).url
  const vers = `<nav class="seg" aria-label="Version"><i class="thumb" aria-hidden="true"></i>${cfg.versions.map(w => `<a href="${w === v ? p.url ?? w.root : twin(w)}"${w === v ? ' aria-current="true"' : ''}>${w.label}</a>`).join('')}</nav>`
  const toc = (p.heads ?? []).filter(h => h.level === 2 || h.level === 3)
  const tocList = `<ul>${toc.map(h => `<li class="l${h.level}"><a href="#${h.id}">${esc(h.text)}</a></li>`).join('')}</ul>`
  const i = v.live.indexOf(p); const prev = v.live[i - 1], next = i < 0 ? null : v.live[i + 1]
  const other = cfg.versions[0]
  return `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1,viewport-fit=cover">
<title>${esc(p.slug === '' ? 'Playtrail documentation' : p.title + ' · Playtrail')}</title>
<meta name="description" content="${esc(p.desc ?? '')}">
${v.path || p.missing ? '<meta name="robots" content="noindex">' : `<link rel="canonical" href="${cfg.origin}${p.url}">`}
<meta property="og:title" content="${esc(p.title)}"><meta property="og:description" content="${esc(p.desc ?? '')}">
<meta name="theme-color" content="#ffffff" media="(prefers-color-scheme:light)"><meta name="theme-color" content="#000000" media="(prefers-color-scheme:dark)">
<link rel="icon" href="${A}favicon.svg" type="image/svg+xml"><link rel="apple-touch-icon" href="${A}icon-192.png">
<link rel="preload" href="${A}fonts/ronzino-regular.woff2" as="font" type="font/woff2" crossorigin><link rel="preload" href="${A}fonts/mattone.woff2" as="font" type="font/woff2" crossorigin>
<script>try{var t=localStorage.getItem('playtrail-docs-theme');if(t)document.documentElement.dataset.theme=t}catch{}</script>
<link rel="stylesheet" href="${A}site.css?${stamp}">
<script type="module" src="${A}site.js?${stamp}"></script>
</head>
<body class="${p.slug === '' ? 'home' : ''}" data-search="${v.root}search.json" data-base="${cfg.base}">
<a class="skip" href="#main">Skip to content</a>
<header class="top"><div class="in">
<a class="logo" href="${v.root}" aria-label="Playtrail documentation"><img class="on-light" src="${A}logo-light.svg" alt="" width="126" height="26"><img class="on-dark" src="${A}logo-dark.svg" alt="" width="126" height="26"><span>Docs</span></a>
<button class="find" type="button" data-find aria-label="Search">${ic('search')}<span>Search</span><kbd></kbd></button>
<div class="end"><a class="gh" href="${cfg.demo}" rel="noopener">Live demo</a><a class="gh" href="${cfg.github}" rel="noopener">GitHub</a>
<button class="ibtn theme" type="button" aria-label="Switch between light and dark">${ic('sun')}${ic('moon')}</button>
<button class="ibtn menu" type="button" aria-label="Menu" aria-expanded="false" aria-controls="side">${ic('menu')}${ic('close')}</button></div>
</div></header>
<div class="page">
<aside class="side" id="side">${vers}<nav class="pages" aria-label="Pages"><i class="thumb" aria-hidden="true"></i>${nav}</nav><p class="ext"><a href="${cfg.demo}" rel="noopener">Live demo</a><a href="${cfg.github}" rel="noopener">GitHub</a></p></aside>
<main id="main" tabindex="-1">
${v.path ? `<p class="beta"><span>You are reading the docs for <b>${v.label}</b>.</span> <a href="${twin(other)}">Go to stable (${other.label})</a></p>` : ''}
${toc.length > 1 && p.slug ? `<details class="toc-m"><summary>On this page${ic('chev')}</summary>${tocList}</details>` : ''}
<article>${body}</article>
${p.missing ? '' : `<footer>
<nav class="pn" aria-label="Previous and next page">${prev ? `<a class="prev" href="${prev.url}"><small>Previous</small>${prev.nav}</a>` : '<span></span>'}${next ? `<a class="next" href="${next.url}"><small>Next</small>${next.nav}</a>` : ''}</nav>
<p class="fine"><a href="${cfg.github}/edit/${v.branch}/docs/${p.file}" rel="noopener">Edit this page</a><a href="${cfg.github}/issues/new/choose" rel="noopener">Report a problem</a></p></footer>`}
</main>
${toc.length > 1 && p.slug ? `<nav class="toc" aria-label="On this page"><p>On this page</p>${tocList}</nav>` : ''}
</div>
<p class="live" aria-live="polite"></p>
<dialog class="pal" aria-label="Search the documentation"><div class="box">
<div class="q">${ic('search')}<input type="search" placeholder="Search ${v.label}" aria-label="Search" role="combobox" aria-expanded="false" aria-controls="hits" aria-autocomplete="list" autocomplete="off" autocapitalize="off" spellcheck="false" enterkeyhint="go"><button class="ibtn" type="button" data-close aria-label="Close search">${ic('close')}</button></div>
<ul id="hits" role="listbox" aria-label="Results"></ul><p class="none" aria-live="polite"></p>
</div></dialog>
</body>
</html>
`
}

// ---- build
fs.rmSync(out, { recursive: true, force: true })
const theme = path.join(here, 'theme')
const stamp = createHash('sha256').update(fs.readFileSync(path.join(theme, 'site.css'))).update(fs.readFileSync(path.join(theme, 'site.js'))).digest('hex').slice(0, 8)
fs.cpSync(theme, path.join(out, 'assets'), { recursive: true, filter: f => path.basename(f) !== '.DS_Store' })
fs.copyFileSync(path.join(here, 'node_modules/minisearch/dist/es/index.js'), path.join(out, 'assets/minisearch.js'))
fs.copyFileSync(path.join(here, 'node_modules/minisearch/LICENSE.txt'), path.join(out, 'assets/minisearch-LICENSE.txt'))
cfg.versions.forEach(readVersion)
for (const v of cfg.versions) {
  for (const p of v.live) render(v, p)
  // headings the first (stable) version does not have get "New in 0.6" in the next one
  const next = cfg.versions[cfg.versions.indexOf(v) + 1]
  if (next) next.compare = new Set(v.live.flatMap(p => p.heads.map(h => p.file + '#' + h.id)))
}
for (const [from, to, hash] of links) if (!to.heads.some(h => h.id === hash)) problems.push(`${from.file}: no heading #${hash} in ${to.file}`)
for (const v of cfg.versions) {
  for (const p of v.live) write(path.join(out, v.path ?? '', p.slug, 'index.html'), shell(v, p, p.html))
  write(path.join(out, v.path ?? '', 'search.json'), JSON.stringify(v.live.flatMap(searchDocs)))
}
write(path.join(out, '404.html'), shell(cfg.versions[0], { file: '', missing: true, title: 'Page not found' }, `<h1>This page does not exist</h1><p>It may have moved. Search the documentation, or go back to the <a href="${cfg.versions[0].root}">start page</a>.</p>`))
write(path.join(out, '.nojekyll'), '')
if (problems.length) { console.error(problems.join('\n')); process.exit(1) }
console.log(`${cfg.versions.map(v => `${v.label}: ${v.live.length} pages`).join(', ')} → ${out}`)
