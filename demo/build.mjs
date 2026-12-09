// Builds the demo website into dist/: the real pages of the app, with demo.js in place of the server.
//   node demo/build.mjs
import { cpSync, readFileSync, writeFileSync, rmSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const here = dirname(fileURLToPath(import.meta.url)), out = join(here, '../dist');
rmSync(out, { recursive: true, force: true });
cpSync(join(here, '../app/web/static'), out, { recursive: true });

/** Replaces text in a copied file and stops the build when the app has changed and it is not there any more. */
function patch(file, find, to, times = 1) {
  const p = join(out, file), src = readFileSync(p, 'utf8'), hits = src.split(find).length - 1;
  if (hits !== times) throw new Error(`${file}: expected ${times}× ${find}, found ${hits}`);
  writeFileSync(p, src.replaceAll(find, to));
}
// covers from Deezer. crossOrigin, so the app may read their colours and draw them in the "Your year" picture
patch('lib.js', '<img loading=', '<img crossorigin="anonymous" loading=');
patch('lib.js', '/img/${encodeURIComponent(image)}/${size}', '${demoImg(image, size)}');
patch('color.js', '/img/${encodeURIComponent(image)}/64', '${demoImg(image, 64)}');
patch('color.js', 'const img = new Image();', "const img = new Image(); img.crossOrigin = 'anonymous';");
patch('app.js', '/img/${encodeURIComponent(page.tint)}/640', '${demoImg(page.tint, 640)}');
patch('app.js', 'if (big) { big.src', "if (big) { big.crossOrigin = 'anonymous'; big.src");
patch('wrapped.js', '/img/${encodeURIComponent(s.img)}/600', '${demoImg(s.img, 500)}');
patch('wrapcard.js', '/img/${encodeURIComponent(ar.image)}/600', '${demoImg(ar.image, 1000)}');
patch('wrapcard.js', 'const im = new Image();', "const im = new Image(); im.crossOrigin = 'anonymous';");
// no offline copy: it would keep showing an old demo
patch('app.js', "if ('serviceWorker' in navigator) navigator.serviceWorker.register('/sw.js').catch(() => {});", '');
rmSync(join(out, 'sw.js'));
patch('index.html', '<title>Playtrail</title>', '<title>Playtrail</title>\n<meta name="referrer" content="no-referrer">');
patch('index.html', '<link rel="stylesheet" href="/themes.css">', '<link rel="stylesheet" href="/themes.css">\n<link rel="stylesheet" href="/demo.css">');
patch('index.html', '<script type="module" src="/app.js">', '<script src="/demo.js"></script>\n<script type="module" src="/app.js">');
patch('index.html', '  <header class="top">', '  <div class="demo-bar"><span>This is a demo with made-up listening.</span><a href="https://github.com/limcrfudeag51/playtrail" target="_blank" rel="noopener">Get Playtrail on GitHub</a></div>\n  <header class="top">');

writeFileSync(join(out, 'demo.js'), `const CATALOG = ${readFileSync(join(here, 'catalog.json'), 'utf8')};\n${readFileSync(join(here, 'demo.js'), 'utf8')}`);
cpSync(join(here, 'demo.css'), join(out, 'demo.css'));
// Netlify: every address is the same page, as on the real server
writeFileSync(join(out, '_redirects'), '/* /index.html 200\n');
writeFileSync(join(out, '_headers'), `/*
  Content-Security-Policy: default-src 'self'; img-src 'self' data: blob: https://cdn-images.dzcdn.net; style-src 'self' 'unsafe-inline'; object-src 'none'; base-uri 'self'; form-action 'self'; frame-ancestors 'none'
  X-Content-Type-Options: nosniff
`);
