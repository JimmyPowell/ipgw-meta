// A single transferable buffer keeps the first frame off the structured-clone
// path for hundreds of thousands of individual objects. RGB24 is exact in f32.
export const stride = 8;
export const warmColours = [0x87cc30, 0xc7d620, 0xffc41c, 0xff8b30, 0xff6254, 0xee5388];
export const coolColours = [0x00c1a0, 0x0cbacf, 0x188ef5, 0x6366ef, 0x9963ef, 0xd054c7];

export type Geometry = {
  width: number; height: number; left: number; top: number; size: number; dark: boolean;
};
export type Field = ReturnType<typeof populate>;
type Logo = { width: number; height: number; data: Uint8Array | Uint8ClampedArray };

// The poster, worker and fallback renderer use the same seed and logo sampling.
export function populate(image: Logo, geometry: Geometry, poster = false) {
  const { width, height, left, top, size, dark } = geometry;
  const pitch = Math.max(1.32, size / 315);
  const count = poster ? 0 : Math.min(44000, width * height / 28);
  const capacity = (Math.ceil(size / pitch) + 1) ** 2 + 2 * Math.ceil(count) + Math.ceil(count * .36);
  const values = new Float32Array(capacity * stride);
  let end = 0;
  let seed = 173;
  const random = () => (seed = Math.imul(seed, 1664525) + 1013904223 >>> 0) / 4294967296;
  const noise = () => random() + random() + random() - 1.5;
  const darkTint = (v: number) => Math.round(38 + v * .85);
  // On white, deepen the bright greens and yellows most. Scaling all three
  // channels together keeps the hue of each facet and its matching ribbon.
  const paperInk = (r: number, g: number, b: number) => {
    const gain = .97 - .12 * g / 255;
    return Math.round(r * gain) << 16 | Math.round(g * gain) << 8 | Math.round(b * gain);
  };
  const dot = (x: number, y: number, side: number, ink: number, alpha: number) => {
    if (x < 0 || x > width || y < 0 || y > height) return;
    const phase = random();
    values[end++] = x;
    values[end++] = y;
    values[end++] = side;
    values[end++] = ink;
    values[end++] = alpha;
    values[end++] = phase;
    values[end++] = .72 + .56 * (phase * 47 % 1);
    values[end++] = phase ** 1.5;
  };
  const { data: pixels } = image;
  for (let y = 0; y < size; y += pitch) {
    for (let x = 0; x < size; x += pitch) {
      const i = 4 * (Math.floor(y / size * image.height) * image.width + Math.floor(x / size * image.width));
      const r = pixels[i], g = pixels[i + 1], b = pixels[i + 2];
      if (pixels[i + 3] < 128) continue;
      if (Math.min(r, g, b) > 160) {
        // A few pale grey grains keep the white centre legible on white paper.
        const ink = random() > .18 || dark ? 0xffffff : 0xb2b2b2;
        dot(left + x + noise() * pitch, top + y + noise() * pitch,
          pitch * (.56 + random() * .66), ink, .6 + random() * .4);
        continue;
      }
      // A dense shape with a loose, dust-like edge. A few grains travel much
      // farther, carrying each facet's own colour out into the background.
      const spread = pitch + Math.pow(random(), 4) * size * .24;
      const ink = dark ? darkTint(r) << 16 | darkTint(g) << 8 | darkTint(b) : paperInk(r, g, b);
      dot(left + x + noise() * spread, top + y + noise() * spread,
        pitch * (.44 + random() * .6), ink, (.39 + random() * .6) * (1 - spread / size * 2));
    }
  }

  const markEnd = end;
  if (poster) return { values, markEnd, ribbonEnd: end, end };
  // Two currents extend the warm and cool edges of the logo to the viewport.
  // The vertical spread follows the flow so it thins out behind the title.
  const ribbon = (colours: number[]) => dark ? colours
    : colours.map(ink => paperInk(ink >> 16, ink >> 8 & 255, ink & 255));
  const warm = ribbon(warmColours);
  const cool = ribbon(coolColours);
  const ribbonOpacity = dark ? 1 : 1.16;
  const cx = (left + size / 2) / width, cy = (top + size / 2) / height;
  const scale = Math.min(1.35, Math.max(.82, width / 1580));
  const portrait = cy < .36;
  for (const palette of [warm, cool]) {
    const upper = palette === warm;
    for (let i = 0; i < count; i++) {
      const u = random();
      const band = i % 5;
      const phase = (u - cx) * (portrait ? 3.5 : 6.5);
      const path = upper
        ? cy - .10 - .108 * Math.sin(phase + .32)
        : cy + .28 + .15 * Math.sin(phase - .6);
      const fold = Math.sin(phase * 1.55 + band * .48 + (upper ? 0 : 2));
      const spread = .009 + .26 * random() ** 2;
      const v = path + fold * .058 + noise() * spread;
      const colour = Math.floor((u + .22 * noise()) * palette.length);
      const ink = palette[Math.max(0, Math.min(palette.length - 1, colour))];
      // Feather the field around the copy without cutting the curves off.
      const distance = portrait ? (v - .69) ** 2 / .055
        : ((u - .72) / .29) ** 2 + ((v - .53) / .32) ** 2;
      const fade = (.12 + .88 * Math.min(1, distance ** 2)) * Math.min(1, Math.max(0, v * 8));
      dot(u * width, v * height, scale * (.54 + random() ** 3 * 1.65), ink,
        (.18 + .66 * random()) * fade * (1 - spread * 2.1) * ribbonOpacity);
    }
  }
  const ribbonEnd = end;
  for (let i = 0; i < count * .36; i++) {
    const palette = random() > .5 ? warm : cool;
    dot(random() * width, random() * height, (.65 + random() ** 4 * 2.2) * scale,
      palette[Math.floor(random() * palette.length)], .12 + random() * .34);
  }
  return { values, markEnd, ribbonEnd, end };
}

// Rasterise subpixel squares into one frame buffer. A single upload keeps the
// cost independent of the number of canvas state changes per grain.
export function paint(frame: Pick<ImageData, "width" | "height" | "data">, x: number, y: number, side: number, ink: number, alpha: number) {
  const left = x - side / 2, top = y - side / 2;
  const right = Math.min(left + side, frame.width), bottom = Math.min(top + side, frame.height);
  const data = frame.data;
  for (let row = Math.max(0, Math.floor(top)); row < bottom; row++) {
    const coverage = alpha * (Math.min(row + 1, bottom) - Math.max(row, top));
    for (let col = Math.max(0, Math.floor(left)); col < right; col++) {
      const a = coverage * (Math.min(col + 1, right) - Math.max(col, left));
      const i = 4 * (row * frame.width + col);
      if (data[i + 3] === 0) {
        data[i] = ink >> 16;
        data[i + 1] = (ink >> 8) & 255;
        data[i + 2] = ink & 255;
        data[i + 3] = a * 255;
        continue;
      }
      const combined = a + data[i + 3] * (1 - a) / 255;
      const mix = a / combined;
      data[i] += ((ink >> 16) - data[i]) * mix;
      data[i + 1] += (((ink >> 8) & 255) - data[i + 1]) * mix;
      data[i + 2] += ((ink & 255) - data[i + 2]) * mix;
      data[i + 3] = combined * 255;
    }
  }
}
