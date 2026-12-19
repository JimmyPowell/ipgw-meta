import type { MotionSettings } from './motionSettings';
import { paint, populate, stride, type Geometry, type Field } from './signalField';

// Preserve one canvas pixel per device pixel through UHD. A full RGBA frame
// at this limit takes about 32 MiB, independent of the display's CSS scale.
const maxFramePixels = 3840 * 2160;

function sampleLogo(logo: HTMLImageElement) {
  const sample = document.createElement('canvas');
  sample.width = logo.naturalWidth;
  sample.height = logo.naturalHeight;
  const ctx = sample.getContext('2d')!;
  ctx.drawImage(logo, 0, 0);
  return ctx.getImageData(0, 0, sample.width, sample.height);
}

export function createSignal(canvas: HTMLCanvasElement, ctx: CanvasRenderingContext2D, logo: HTMLImageElement, settings: Readonly<MotionSettings>) {
  const hero = canvas.parentElement!;
  const reduced = matchMedia('(prefers-reduced-motion: reduce)');
  let field: Field | undefined, offsets: Float32Array;
  const cursor = { x: 0, y: 0, active: false };
  let image: ImageData, buffer: ImageData | undefined;
  let width = 0, height = 0, left = 0, top = 0, size = 0, scale = 1;
  let frame = 0, last = 0, flowTime = 0, hoverTime = 0;
  let visible = false, resume = 0;

  function draw(dt = 0) {
    if (!buffer || !field) return;
    buffer.data.fill(0);
    const radius = settings.radius;
    // Widen the falloff without multiplying the original spring strength.
    const strength = Math.min(125, width * .135, radius * 2) * .48;
    const pinned = hero.hasAttribute('data-pinned') || hero.hasAttribute('data-preview-radius') || hero.hasAttribute('data-preview-hover');
    const mx = pinned ? left + size / 2 : cursor.x;
    const my = pinned ? top + size / 2 : cursor.y;
    const moving = !reduced.matches;
    const hover = radius > 0 && (pinned || cursor.active);
    const travel = Math.min(1, size / 560);
    // Integrate the original spring in steps no longer than one 60 Hz frame.
    const steps = Math.max(1, Math.ceil(dt * 60));
    const step = dt * 60 / steps, damping = .76 ** step;
    const sway = settings.sway / 100;
    // 25% reproduces the previous balance. At 0% only the background flows.
    const follow = settings.follow / 25;
    const windSway = sway * (1 - Math.exp(-settings.speed / 22));
    const localSway = sway - Math.min(1, .68 * follow) * windSway;
    const downwind = follow * windSway;
    const fadeStart = height * .76;
    const fadeLength = height * .22;
    const { values, end, markEnd, ribbonEnd } = field;
    for (let i = 0, j = 0; i < end; i += stride, j += 4) {
      let x = values[i], y = values[i + 1], side = values[i + 2], alpha = values[i + 4];
      if (moving) {
        // All grains flow to the right. Stagger their renewal so the mark
        // stays in place, with shorter paths inside its coloured facets.
        const inLogo = i < markEnd;
        const seed = values[i + 5], speed = values[i + 6], drift = values[i + 7];
        const age = (seed + flowTime * speed * (inLogo ? .44 : .29)) % 1;
        const length = travel * (inLogo ? 21 : i < ribbonEnd ? 106 : 200);
        const fade = Math.min(1.12, age * 10, (1 - age) * 10);
        alpha *= fade;
        const windPhase = x * .014 + y * .005 - flowTime * 1.6;
        x += (age - .5) * length;
        y += (inLogo ? 2.2 : 8) * travel * Math.sin(windPhase);

        const dx = x - mx, dy = y - my;
        const near = hover && dx * dx + dy * dy < radius * radius;
        if (near || offsets[j] || offsets[j + 1]) {
          let ox = offsets[j], oy = offsets[j + 1], vx = offsets[j + 2], vy = offsets[j + 3];
          let targetX = 0, targetY = 0;
          if (near) {
            const d = Math.sqrt(dx * dx + dy * dy);
            const reach = (1 - d / radius) ** 2 * strength;
            const push = reach * drift / (d + 4);
            const phase = hoverTime * (1.5 + speed * .6) + seed * 6.28;
            const force = push * (1 + .55 * localSway * Math.sin(phase));
            const turn = .66 + .68 * localSway * Math.cos(phase);
            // A shorter wave rides the same rightward current as the ribbons.
            // Extend each grain's path gradually, fading out at the hover edge.
            const gust = Math.sin(3 * windPhase + .8 * seed);
            const carry = downwind * reach * (.3 + .7 * drift) * (.22 + .45 * age + .18 * gust);
            targetX = (dx - dy * turn) * force + carry;
            targetY = (dy + dx * turn) * force;
          }
          for (let k = 0; k < steps; k++) {
            vx = (vx + (targetX - ox) * .095 * step) * damping;
            vy = (vy + (targetY - oy) * .095 * step) * damping;
            ox += vx * step;
            oy += vy * step;
          }
          if (!near && Math.abs(ox) + Math.abs(oy) + Math.abs(vx) + Math.abs(vy) < .045)
            ox = oy = vx = vy = 0;
          offsets[j] = ox;
          offsets[j + 1] = oy;
          offsets[j + 2] = vx;
          offsets[j + 3] = vy;
          const lift = Math.min(1, (Math.abs(ox) + Math.abs(oy)) * .06);
          side += lift * .72;
          alpha += lift * .15 * Math.min(1, fade);
          x += ox;
          y += oy;
        }
      }
      // Fade at the final position so even displaced grains dissolve before
      // the next section, leaving the text and scroll control untouched.
      if (y > fadeStart) {
        const t = Math.min(1, (y - fadeStart) / fadeLength);
        alpha *= 1 - t * t * (3 - 2 * t);
      }
      if (alpha > .002) paint(buffer, x * scale, y * scale, side * scale, values[i + 3], Math.min(1, alpha));
    }
    ctx.putImageData(buffer, 0, 0);
  }

  function animate(now: number) {
    frame = requestAnimationFrame(animate);
    if (now - last < 1000 / 40) return;
    const dt = Math.min(.08, (now - last) / 1000);
    last = now;
    flowTime += dt * settings.speed / 100;
    hoverTime += dt;
    draw(dt);
  }

  function sync() {
    cancelAnimationFrame(frame);
    frame = 0;
    if (!buffer || document.documentElement.hasAttribute('data-motion-off')) return;
    if (reduced.matches) {
      flowTime = hoverTime = 0;
      cursor.active = false;
      offsets.fill(0);
      draw();
      return;
    }
    if (document.hidden || !visible || resume ||
        document.querySelector('.simulator[data-expanded="true"]')) return;
    last = performance.now();
    frame = requestAnimationFrame(animate);
  }

  type Layout = { geometry: Geometry; scale: number };
  let pending: Layout | undefined, rendering: Layout | undefined;
  let worker: Worker | undefined;
  let sentLogo = false;

  function present(next: Layout, result: Field) {
    // Keep the previous frame intact while a resize or theme change is pending.
    ({ width, height, left, top, size } = next.geometry);
    scale = next.scale;
    field = result;
    offsets = new Float32Array(field.end / stride * 4);
    const pixelsX = Math.round(width * scale), pixelsY = Math.round(height * scale);
    if (!buffer || buffer.width !== pixelsX || buffer.height !== pixelsY) {
      if (canvas.width !== pixelsX) canvas.width = pixelsX;
      if (canvas.height !== pixelsY) canvas.height = pixelsY;
      buffer = ctx.createImageData(pixelsX, pixelsY);
    }
    if (!reduced.matches) draw();
    sync();
    canvas.dataset.painted = '';
  }

  function dispatch() {
    if (!pending || rendering) return;
    const next = pending;
    pending = undefined;
    if (!worker) return present(next, populate(image, next.geometry));
    rendering = next;
    worker.postMessage({ geometry: next.geometry, image: sentLogo ? undefined : image });
    sentLogo = true;
  }

  function startWorker() {
    try {
      worker = new Worker(new URL('./signal.worker.ts', import.meta.url), { type: 'module' });
    } catch {
      // A policy can disallow workers. The same renderer also runs locally.
      return;
    }
    worker.onmessage = ({ data }: MessageEvent<Field>) => {
      // Coalesce repeated ResizeObserver events while the worker is busy.
      if (!pending) present(rendering!, data);
      rendering = undefined;
      dispatch();
    };
    worker.onerror = () => {
      worker?.terminate();
      worker = undefined;
      pending ??= rendering;
      rendering = undefined;
      dispatch();
    };
  }

  function layout() {
    if (document.documentElement.hasAttribute('data-motion-off')) {
      // A paused return visit uses only the precomputed poster. Stop a worker
      // in flight too, so it cannot repaint after the visitor opted out.
      cancelAnimationFrame(frame);
      clearTimeout(resume);
      frame = resume = 0;
      cursor.active = false;
      worker?.terminate();
      worker = pending = rendering = undefined;
      sentLogo = false;
      canvas.removeAttribute('data-painted');
      // Let the large backing store and per-grain state be collected.
      if (buffer) {
        canvas.width = canvas.height = 0;
        field = buffer = undefined;
        offsets = new Float32Array(0);
      }
      return;
    }
    if (!logo.naturalWidth || !canvas.clientWidth) return;
    if (!worker && !sentLogo) startWorker();
    image ??= sampleLogo(logo);
    const bounds = canvas.getBoundingClientRect();
    const mark = logo.getBoundingClientRect();
    const { width, height } = bounds;
    const left = mark.left - bounds.left, top = mark.top - bounds.top, size = mark.width;
    hero.style.setProperty('--pin-x', (left + size / 2) + 'px');
    hero.style.setProperty('--pin-y', (top + size / 2) + 'px');
    const dark = document.documentElement.dataset.theme === 'dark';
    pending = {
      geometry: { width, height, left, top, size, dark },
      scale: Math.min(devicePixelRatio, Math.sqrt(maxFramePixels / (width * height))),
    };
    dispatch();
  }

  const release = () => { cursor.active = false; };
  hero.addEventListener('pointermove', event => {
    if (!frame || event.pointerType === 'touch') return;
    const rect = canvas.getBoundingClientRect();
    cursor.x = event.clientX - rect.left;
    cursor.y = event.clientY - rect.top;
    cursor.active = true;
  });
  hero.addEventListener('pointerleave', release);
  window.addEventListener('scroll', () => {
    release();
    // Leave animation frames free for the scroll and the demo's alignment.
    if (!frame && !resume) return;
    cancelAnimationFrame(frame);
    frame = 0;
    clearTimeout(resume);
    resume = window.setTimeout(() => { resume = 0; sync(); }, 120);
  }, { passive: true });
  window.addEventListener('blur', release);
  new ResizeObserver(layout).observe(canvas);
  // The top bar still overlaps the hero at #demo. Don't keep rendering
  // a screenful of grains for the strip hidden behind it.
  const threshold = .2;
  new IntersectionObserver(([entry]) => {
    visible = entry.intersectionRatio >= threshold;
    sync();
  }, { threshold }).observe(hero);
  new MutationObserver(layout).observe(document.documentElement, { attributeFilter: ['data-theme', 'data-motion-off'] });
  new MutationObserver(sync).observe(document.getElementById('demo')!, { subtree: true, attributeFilter: ['data-expanded'] });
  reduced.addEventListener('change', sync);
  document.addEventListener('visibilitychange', sync);
  if (!logo.complete) logo.addEventListener('load', layout, { once: true });
}
