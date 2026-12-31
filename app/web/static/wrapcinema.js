// The light field runs at low resolution, on the same clock as the story.
// Keep the CSS background when WebGL is unavailable or the device is constrained.
const limited = () =>
  matchMedia('(prefers-reduced-motion: reduce)').matches ||
  navigator.connection?.saveData ||
  navigator.deviceMemory <= 2 ||
  navigator.hardwareConcurrency <= 2;

export function atmosphere(bg) {
  if (limited() || matchMedia('(prefers-reduced-transparency:reduce)').matches) return;
  const canvas = document.createElement('canvas');
  canvas.width = 180;
  canvas.height = 320;
  canvas.className = 'wr-lightfield';
  const gl = canvas.getContext('webgl', { alpha: true, antialias: false, powerPreference: 'low-power' });
  if (!gl) return;
  const program = gl.createProgram();
  function attach(kind, code) {
    const shader = gl.createShader(kind);
    gl.shaderSource(shader, code);
    gl.compileShader(shader);
    gl.attachShader(program, shader);
    gl.deleteShader(shader);
  }
  attach(gl.VERTEX_SHADER, 'attribute vec2 p;void main(){gl_Position=vec4(p,0.,1.);}');
  attach(
    gl.FRAGMENT_SHADER,
    `precision mediump float;
    uniform float t;
    void main(){
      vec2 uv=gl_FragCoord.xy/vec2(180.,320.);
      float y=uv.y+.21*sin(uv.x*4.+t)+.09*sin(uv.x*6.-t*.7);
      float bend=.66+.22*cos(t*.62+uv.y);
      float band=exp(-abs(y-bend)*6.);
      vec3 color=mix(vec3(.25,.55,1.),vec3(1.,.24,.39),.5+.5*sin(t+uv.x*4.));
      gl_FragColor=vec4(color*band,1.);
    }`,
  );
  gl.linkProgram(program);
  if (!gl.getProgramParameter(program, gl.LINK_STATUS)) return;
  gl.useProgram(program);
  const buffer = gl.createBuffer();
  gl.bindBuffer(gl.ARRAY_BUFFER, buffer);
  gl.bufferData(gl.ARRAY_BUFFER, new Float32Array([-1, -1, 3, -1, -1, 3]), gl.STATIC_DRAW);
  const p = gl.getAttribLocation(program, 'p'),
    t = gl.getUniformLocation(program, 't');
  gl.enableVertexAttribArray(p);
  gl.vertexAttribPointer(p, 2, gl.FLOAT, false, 0, 0);
  bg.append(canvas);
  let last = 0,
    time = 0;
  return {
    paint(now) {
      if (now - last < 50) return;
      time += Math.min(now - last, 90);
      last = now;
      gl.uniform1f(t, time / 3500);
      gl.drawArrays(gl.TRIANGLES, 0, 3);
    },
    close() {
      gl.deleteBuffer(buffer);
      gl.deleteProgram(program);
      gl.getExtension('WEBGL_lose_context')?.loseContext();
    },
  };
}

const ease = 'cubic-bezier(.23,1,.32,1)';
const effect = (el, frames, duration, delay = 0) =>
  el?.animate(frames, { duration, delay, easing: ease, fill: 'backwards' });
const fade = (el, delay) => effect(el, [{ opacity: 0 }, { opacity: 1 }], 540, delay);
function dust(slide, colors) {
  const title = slide.querySelector('h2');
  const box = title.getBoundingClientRect(),
    outer = slide.getBoundingClientRect();
  const layer = document.createElement('canvas');
  layer.width = Math.round(outer.width * 1.5);
  layer.height = Math.round(outer.height * 1.5);
  layer.className = 'wr-sparks';
  slide.append(layer);
  const g = layer.getContext('2d', { willReadFrequently: true });
  const style = getComputedStyle(title);
  const size = parseFloat(style.fontSize) * 1.5;
  g.font = '800 ' + size + 'px ' + style.fontFamily;
  g.textAlign = 'center';
  g.textBaseline = 'middle';
  g.fillText(title.firstChild.data, layer.width / 2, (box.top - outer.top + box.height * 0.48) * 1.5, box.width * 1.5);
  const pixels = g.getImageData(0, 0, layer.width, layer.height).data;
  const dots = [];
  const step = Math.max(2, Math.floor(size / 34));
  for (let y = 0; y < layer.height; y += step)
    for (let x = 0; x < layer.width; x += step) {
      if (pixels[(y * layer.width + x) * 4 + 3] < 120) continue;
      const a = Math.random() * Math.PI * 2;
      dots.push({
        x,
        y,
        dx: Math.sin(a) * layer.width,
        dy: Math.cos(a) * layer.height * 0.65,
        lag: Math.random() * 0.38,
        color: [colors.coral, colors.violet, colors.ice, colors.ink][dots.length % 4],
      });
    }
  fade(title, 1220);
  fade(slide.querySelector('.wr-copy .sub'), 1350);
  return (ms) => {
    if (!layer.isConnected) return;
    if (ms > 1760) {
      layer.remove();
      return;
    }
    g.clearRect(0, 0, layer.width, layer.height);
    g.globalAlpha = Math.max(0, Math.min(1, (ms - 230) / 420, (1740 - ms) / 460));
    for (const d of dots) {
      const k = Math.max(0, 1 - ms / 1120 + d.lag) ** 2;
      g.fillStyle = d.color;
      g.fillRect(d.x + k * d.dx, d.y + k * d.dy, 2.4, 2.4);
    }
  };
}
export function clock(slide, w, colors, motion) {
  const svg = slide.querySelector('.wr-art');
  const hour = w.hours.indexOf(Math.max(...w.hours));
  const group = document.createElementNS(svg.namespaceURI, 'g');
  const ticks = Array.from({ length: 24 }, (_, i) => {
    const l = 8 + (23 * w.hours[i]) / Math.max(1, ...w.hours);
    return (
      '<path transform="rotate(' +
      i * 15 +
      ' 195 140)" stroke="' +
      (i === hour ? colors.ink : colors.ice) +
      '" stroke-width="5" stroke-linecap="round" d="M195 17v' +
      l +
      '"/>'
    );
  });
  group.innerHTML =
    ticks.join('') +
    '<path stroke="' +
    colors.ink +
    '" stroke-width="5" stroke-linecap="round" d="M195 140V36"/><circle cx="195" cy="140" r="7" fill="' +
    colors.ink +
    '"/>';
  svg.querySelectorAll('[data-move=sun]').forEach((n) => n.remove());
  group.lastChild.previousSibling.setAttribute('transform', 'rotate(' + hour * 15 + ' 195 140)');
  svg.append(group);
  if (!motion) return;
  group.style.transformOrigin = 'center';
  effect(group, [{ transform: 'perspective(500px) rotateX(65deg) rotate(-260deg)' }, { transform: 'none' }], 2050);
  // the disc's own fill is a gradient, which a colour animation cannot end on: a solid copy on top runs the colours,
  // then fades away so the gradient underneath shows through, instead of snapping to it in one frame
  const disc = svg.querySelector('circle[r="82"]');
  if (disc) {
    const tint = disc.cloneNode();
    tint.removeAttribute('data-move');
    disc.after(tint);
    tint.animate(
      [
        { fill: colors.ice, opacity: 1 },
        { fill: colors.coral, opacity: 1, offset: 0.38 },
        { fill: hour >= 18 ? colors.violet : colors.soft, opacity: 1, offset: 0.62 },
        { fill: hour >= 18 ? colors.violet : colors.soft, opacity: 0 },
      ],
      { duration: 2600, easing: 'ease-in-out', fill: 'forwards' },
    ).onfinish = () => tint.remove();
  }
  // the words arrive as a slow, soft fade (out of a little blur) once the clock has nearly settled
  slide.querySelector('.wr-copy')?.animate(
    [{ opacity: 0, filter: 'var(--blur-in,blur(8px))', transform: 'translateY(8px)' }, { opacity: 1, filter: 'blur(0)', transform: 'none' }],
    { duration: 900, delay: 1150, easing: 'cubic-bezier(.4,0,.2,1)', fill: 'backwards' },
  );
}
function tunnel(slide) {
  const spot = slide.querySelector('.wr-spot'),
    tiles = slide.querySelector('.wr-tiles');
  spot.classList.add('wr-tunnel');
  const nodes = [...tiles.children].slice(0, 15);
  for (const [i, node] of nodes.entries()) {
    const angle = i * 2.4;
    const tx = Math.sin(angle) * 310,
      ty = Math.cos(angle) * 250;
    effect(
      node,
      [
        { opacity: 0, transform: 'scale(.16)' },
        { opacity: 0.96, offset: 0.29 },
        {
          opacity: 0,
          transform: 'translate(' + tx + '%,' + ty + '%) scale(2.1) rotate(' + (i % 2 ? 25 : -25) + 'deg)',
        },
      ],
      1190,
      60 * i,
    );
  }
  effect(
    spot.querySelector('.wr-hero'),
    [
      { opacity: 0, transform: 'perspective(650px) translateZ(-1050px) rotate(-12deg)' },
      { opacity: 1, transform: 'none' },
    ],
    1340,
    1030,
  );
  fade(slide.querySelector('.wr-copy'), 1720);
}
export function cinema(slide, d, w, colors) {
  const scene = slide.dataset.scene;

  if (limited()) return;
  if (scene === 'intro') {
    const mark = slide.querySelector('.wr-rewind-title img');
    const line = slide.querySelector('.wr-trace-logo path');
    line.animate(
      [
        { strokeDashoffset: 1, opacity: 1 },
        { strokeDashoffset: 0, opacity: 1, offset: 0.66 },
        { strokeDashoffset: 0, opacity: 0 },
      ],
      { duration: 1000, easing: 'linear' },
    );
    effect(mark, [{ clipPath: 'inset(0 100% 0 0)' }, { clipPath: 'inset(0 0 0 0)' }], 760, 620);
    fade(slide.querySelector('.wr-reel'), 750);
    fade(slide.querySelector('.wr-rewind-title h2'), 320);
  }
  if (scene === '6') return dust(slide, colors);
  if (scene === 'track') tunnel(slide);
  if (scene === 'list') {
    const rows = [...slide.querySelectorAll('.wr-list li')];
    const stack = rows[0].getBoundingClientRect();
    rows[0].style.cssText += ';position:relative;z-index:5';
    rows.forEach((row, i) => {
      const pic = row.querySelector('.sl,.av');
      if (!pic || !i) return;
      row.style.position = 'relative';
      row.style.zIndex = String(5 - i);
      // Free each cover from its row's entrance animation while it unfolds.
      row
        .getAnimations()
        .filter((a) => a.effect.getTiming().iterations !== Infinity)
        .forEach((a) => a.cancel());
      const r = row.getBoundingClientRect();
      effect(
        pic,
        [
          { transform: 'translateY(' + (stack.top - r.top) + 'px) rotate(' + i * 4 + 'deg) scale(1.22)' },
          { transform: 'none' },
        ],
        640,
        295 + i * 83,
      );
      for (const field of row.children) if (field !== pic) fade(field, 405 + i * 80);
    });
  }
  if (scene === '11') {
    const a = w.oldest.year,
      b = w.newest.year;
    const strip = document.createElement('span');
    strip.className = 'wr-years';
    slide.querySelector('.wr-pictures').append(strip);
    const steps = Math.min(8, b - a);
    for (let i = 0; i <= steps; i++) {
      const n = document.createElement('b');
      n.textContent = Math.round(a + ((b - a) * i) / steps);
      strip.append(n);
      n.animate(
        [
          { opacity: 0, transform: 'scale(.46)' },
          { opacity: 1, offset: 0.46 },
          { opacity: 0, transform: 'scale(1.7)' },
        ],
        { duration: Math.min(570, 2000 / steps), delay: (i * 1184) / steps, easing: 'linear' },
      );
    }
    slide.querySelectorAll('.wr-picture').forEach((el, i) => fade(el, 1320 + i * 190));
    fade(slide.querySelector('.wr-copy'), 1630);
  }
  if (scene === '2') {
    const groups = [...slide.querySelectorAll('[data-move=grow]')];
    const cols = groups.length / 3;
    groups.forEach((node, i) => effect(node, [{ opacity: 0 }, { opacity: 1 }], 280, ((i % cols) * 1460) / cols));
    const art = slide.querySelector('.wr-art');
    const line = document.createElementNS(art.namespaceURI, 'path');
    line.setAttribute('d', 'M7 140H383');
    line.setAttribute('stroke', colors.ice);
    line.setAttribute('stroke-width', 3);
    art.append(line);
    effect(
      line,
      [{ transform: 'scaleX(0)', opacity: 1 }, { transform: 'scaleX(1)', opacity: 0.95, offset: 0.8 }, { opacity: 0 }],
      1800,
    ).onfinish = () => line.remove();
  }
  if (scene === '3') fade(slide.querySelector('.wr-fact'), 970);
  if (scene === '7')
    slide.querySelectorAll('.wr-picture').forEach((item, i) => {
      effect(
        item,
        [
          { opacity: 0, scale: 0.6, translate: (i % 2 ? -1 : 1) * 65 + 'px 30px' },
          { opacity: 1, scale: 1, translate: 'none' },
        ],
        1080,
        110 * i,
      );
    });
  if (scene === 'outro') {
    const ring = slide.querySelector('.wr-signal');
    if (ring)
      for (let i = 0; i < 42; i++) {
        const ray = document.createElement('i');
        ray.className = 'wr-infall';
        ring.append(ray);
        const dir = 'rotate(' + i * 137 + 'deg) ';
        effect(
          ray,
          [
            { opacity: 0, transform: dir + 'translateY(-76cqh)' },
            { opacity: 0.84, offset: 0.47 },
            { opacity: 0, transform: dir + 'translateY(0)' },
          ],
          710,
          i * 7,
        ).onfinish = () => ray.remove();
      }
  }
  if (slide.querySelector('.wr-card')) {
    effect(
      slide.querySelector('.wr-card'),
      [
        { clipPath: 'inset(0 0 100% 0)' },
        { clipPath: 'inset(0 0 47% 0)', offset: 0.52 },
        { clipPath: 'inset(0 0 0 0)' },
      ],
      1340,
      365,
    );
    fade(slide.querySelector('.wr-act'), 1450);
  }
}
