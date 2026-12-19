import sharp from 'sharp';
import { paint, populate, stride } from '../components/landing/signalField';

// Built once by Astro. Only the mark needs a placeholder, the two streams
// fade in with the live field. Leave room for grains outside the PNG bounds.
export async function GET() {
  const { data, info } = await sharp('public/logo.png').ensureAlpha().raw().toBuffer({ resolveWithObject: true });
  const size = 800, padding = size / 8, width = size + padding * 2;
  const geometry = { width, height: width, size, left: padding, top: padding, dark: true };
  const { values, markEnd } = populate({ ...info, data }, geometry, true);
  const frame = { width, height: width, data: new Uint8ClampedArray(width * width * 4) };
  for (let i = 0; i < markEnd; i += stride) {
    paint(frame, values[i], values[i + 1], values[i + 2], values[i + 3], values[i + 4]);
  }
  const bytes = await sharp(frame.data, { raw: { width, height: width, channels: 4 } })
    .webp({ quality: 78, alphaQuality: 65 }).toBuffer();
  return new Response(new Uint8Array(bytes), { headers: { 'Content-Type': 'image/webp' } });
}
