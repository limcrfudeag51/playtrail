// Springs like iOS: no fixed duration, but damping and response time. A new target or an interruption
// keeps the speed, so there is no jolt. Units: px (or 0..1), seconds.
/** Nothing glides: asked for in the system settings. */
export const still = () => matchMedia('(prefers-reduced-motion: reduce)').matches;

/** Moves from `from` to `to`. `damping` 1 = no overshoot, ~0.8 = a little bounce. Returns a controller. */
export function spring({ from, to, velocity = 0, response = 0.4, damping = 1, onUpdate, onDone }) {
  const k = (2 * Math.PI / response) ** 2, c = 2 * damping * Math.sqrt(k); // mass = 1
  let x = from, v = velocity, target = to, raf = 0, last = 0, live = true;
  const step = (now) => {
    const dt = Math.max(0, Math.min((now - last) / 1000, 1 / 30)); last = now;
    const n = Math.max(1, Math.ceil(dt / 0.004)), h = dt / n; // small steps keep it stable
    for (let i = 0; i < n; i++) { v += (-k * (x - target) - c * v) * h; x += v * h; }
    if (Math.abs(x - target) < 0.05 && Math.abs(v) < 0.5) { x = target; live = false; onUpdate(x); onDone?.(); return; }
    onUpdate(x); raf = requestAnimationFrame(step);
  };
  const ctl = {
    get value() { return x; }, get velocity() { return v; }, get live() { return live; },
    retarget(t) { target = t; if (!live) { live = true; last = performance.now(); raf = requestAnimationFrame(step); } },
    stop() { cancelAnimationFrame(raf); live = false; },
  };
  if (still()) { x = target; live = false; onUpdate(x); onDone?.(); return ctl; }
  last = performance.now(); raf = requestAnimationFrame(step);
  return ctl;
}

/** Where a throw lands when released at `v` px/s (Apple: exponential decay). */
export const project = (v, rate = 0.998) => (v / 1000) * rate / (1 - rate);

/** Rubber band: the further past the edge, the less it follows, never more than `dim`. */
export const rubberband = (over, dim, c = 0.55) => (over * dim * c) / (dim + c * Math.abs(over));
