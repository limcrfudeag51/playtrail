// Local preview at http://localhost:4198/playtrail/, in the same subfolder as on GitHub Pages. Everything outside it is a 404.
import http from 'node:http'
import fs from 'node:fs'
import path from 'node:path'
const root = path.resolve(import.meta.dirname, process.argv[2] ?? 'out')
const port = process.env.PORT ?? 4198
const types = { html: 'text/html; charset=utf-8', css: 'text/css', js: 'text/javascript', json: 'application/json', svg: 'image/svg+xml', png: 'image/png', webp: 'image/webp', woff2: 'font/woff2', txt: 'text/plain' }
http.createServer((q, r) => {
  let u; try { u = decodeURIComponent(new URL(q.url, 'http://x').pathname) } catch { r.writeHead(400).end(); return }
  const send = (code, f) => { r.writeHead(code, { 'Content-Type': types[f.split('.').pop()] ?? 'application/octet-stream', 'Cache-Control': 'no-cache' }); r.end(fs.readFileSync(f)) }
  if (u === '/playtrail') { r.writeHead(301, { Location: '/playtrail/' }).end(); return }
  let f = u.startsWith('/playtrail/') ? path.join(root, u.slice(11)) : ''
  if (f && f !== root && !f.startsWith(root + path.sep)) f = ''
  if (f && fs.existsSync(f) && fs.statSync(f).isDirectory()) {
    if (!u.endsWith('/')) { r.writeHead(301, { Location: u + '/' }).end(); return }
    f = path.join(f, 'index.html')
  }
  f && fs.existsSync(f) ? send(200, f) : send(404, path.join(root, '404.html'))
}).listen(port, '127.0.0.1', () => console.log(`http://localhost:${port}/playtrail/`))
