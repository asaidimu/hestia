function hashString(value: string): number {
  let hash = 2166136261;
  for (let i = 0; i < value.length; i++) {
    hash = Math.imul(hash ^ value.charCodeAt(i), 16777619);
  }
  return hash >>> 0;
}

/** A stable two-tone gradient per id, used when an item has no artwork. */
export function coverBackground(seed: string): string {
  const hash = hashString(seed);
  const hue = hash % 360;
  const hueShift = 40 + ((hash >>> 9) % 80);
  return `linear-gradient(140deg, hsl(${hue} 52% 40%), hsl(${(hue + hueShift) % 360} 58% 20%))`;
}

/** The hue behind a cover, for tinting page headers to match their artwork. */
export function coverHue(seed: string): number {
  return hashString(seed) % 360;
}
