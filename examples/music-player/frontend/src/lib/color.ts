import { coverHue } from "./gradient";

export type RGB = readonly [number, number, number];

const SAMPLE_SIZE = 24;
const cache = new Map<string, Promise<RGB | null>>();

function loadImage(url: string): Promise<HTMLImageElement> {
  return new Promise((resolve, reject) => {
    const image = new Image();
    // Same-origin blobs send the session cookie; cross-origin ones need CORS
    // headers, and without them this simply fails and the caller falls back.
    image.crossOrigin = "anonymous";
    image.onload = () => resolve(image);
    image.onerror = () => reject(new Error("image failed to load"));
    image.src = url;
  });
}

/** Average colour of an image, weighted towards vivid pixels and away from near-black and near-white. */
function sample(image: HTMLImageElement): RGB | null {
  const canvas = document.createElement("canvas");
  canvas.width = SAMPLE_SIZE;
  canvas.height = SAMPLE_SIZE;
  const context = canvas.getContext("2d", { willReadFrequently: true });
  if (!context) return null;
  context.drawImage(image, 0, 0, SAMPLE_SIZE, SAMPLE_SIZE);

  let pixels: Uint8ClampedArray;
  try {
    pixels = context.getImageData(0, 0, SAMPLE_SIZE, SAMPLE_SIZE).data;
  } catch {
    return null; // tainted canvas
  }

  let red = 0;
  let green = 0;
  let blue = 0;
  let total = 0;
  for (let i = 0; i < pixels.length; i += 4) {
    if (pixels[i + 3] < 200) continue;
    const max = Math.max(pixels[i], pixels[i + 1], pixels[i + 2]);
    const min = Math.min(pixels[i], pixels[i + 1], pixels[i + 2]);
    const lightness = (max + min) / 510;
    if (lightness < 0.08 || lightness > 0.94) continue;
    const saturation = max === 0 ? 0 : (max - min) / max;
    const weight = 0.15 + saturation * saturation * 3;
    red += pixels[i] * weight;
    green += pixels[i + 1] * weight;
    blue += pixels[i + 2] * weight;
    total += weight;
  }
  return total === 0 ? null : [red / total, green / total, blue / total];
}

/** Dominant colour of the image at `url`, or null if it cannot be read. Cached. */
export function dominantColor(url: string): Promise<RGB | null> {
  let pending = cache.get(url);
  if (!pending) {
    pending = loadImage(url)
      .then(sample)
      .catch(() => null);
    cache.set(url, pending);
  }
  return pending;
}

function rgbToHsl(red: number, green: number, blue: number): [number, number, number] {
  const r = red / 255;
  const g = green / 255;
  const b = blue / 255;
  const max = Math.max(r, g, b);
  const min = Math.min(r, g, b);
  const lightness = (max + min) / 2;
  if (max === min) return [0, 0, lightness];
  const delta = max - min;
  const saturation = lightness > 0.5 ? delta / (2 - max - min) : delta / (max + min);
  let hue: number;
  if (max === r) hue = (g - b) / delta + (g < b ? 6 : 0);
  else if (max === g) hue = (b - r) / delta + 2;
  else hue = (r - g) / delta + 4;
  return [hue * 60, saturation, lightness];
}

/** Tune a sampled colour for a dark interface: vivid enough to glow, never washed-out or murky. */
export function toGlow([red, green, blue]: RGB): string {
  const [hue, saturation, lightness] = rgbToHsl(red, green, blue);
  const s = Math.min(0.85, Math.max(0.4, saturation));
  const l = Math.min(0.55, Math.max(0.32, lightness));
  return `hsl(${Math.round(hue)} ${Math.round(s * 100)}% ${Math.round(l * 100)}%)`;
}

/** The glow used before (or without) artwork: a stable hue per id. */
export function fallbackGlow(seed: string): string {
  return `hsl(${coverHue(seed)} 52% 42%)`;
}
