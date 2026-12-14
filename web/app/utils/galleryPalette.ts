import type { GalleryImageCard } from "~/types/gallery";

// OKLab distance on the published swatch. Never infer a colour from a
// placeholder, an unassigned value, or an image's category.
function lab(hex: string) {
  if (!/^#[0-9a-f]{6}$/i.test(hex)) return;
  function linear(start: number) {
    const v = parseInt(hex.slice(start, start + 2), 16) / 255;
    return v <= .04045 ? v / 12.92 : ((v + .055) / 1.055) ** 2.4;
  }
  const r = linear(1), g = linear(3), b = linear(5);
  const l = Math.cbrt(.41222147 * r + .53633254 * g + .05144599 * b);
  const m = Math.cbrt(.21190350 * r + .68069955 * g + .10739696 * b);
  const s = Math.cbrt(.08830246 * r + .28171884 * g + .62997870 * b);
  return [
    .21045426 * l + .79361779 * m - .00407205 * s,
    1.97799850 * l - 2.42859221 * m + .45059371 * s,
    .02590404 * l + .78277177 * m - .80867577 * s,
  ] as const;
}

export function nearbySwatches(source: GalleryImageCard, pool: GalleryImageCard[]) {
  const anchor = lab(source.dominantColor);
  if (!anchor) return [];
  const unique = new Map(pool.map(item => [item.id, item]));
  unique.delete(source.id);
  return [...unique.values()].flatMap(item => {
    const color = lab(item.dominantColor);
    if (!color) return [];
    const distance = Math.hypot(color[0] - anchor[0], color[1] - anchor[1], color[2] - anchor[2]);
    return distance <= .095 ? [{ item, distance }] : [];
  }).sort((a, b) => a.distance - b.distance).map(entry => entry.item);
}
