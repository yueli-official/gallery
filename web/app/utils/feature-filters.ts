import type { GalleryFeatureOption } from "../types/gallery";

export function featureGroups(terms: GalleryFeatureOption[], search: string) {
  const needle = search.trim().toLocaleLowerCase();
  const groups = new Map<string, { name: string; tier: number; items: GalleryFeatureOption[] }>();
  for (const term of terms) {
    if (needle && ![term.name, term.group, term.key, ...term.aliases ?? []]
      .some(value => value.toLocaleLowerCase().includes(needle))) continue;
    const group = groups.get(term.group) ?? { name: term.group, tier: term.tier, items: [] };
    group.items.push(term);
    groups.set(term.group, group);
  }
  return [...groups.values()];
}

export function hasAlternatives(terms: GalleryFeatureOption[], included: string[]) {
  const seen = new Set<string>();
  return terms.some(term => {
    if (!included.includes(term.key)) return false;
    if (seen.has(term.group)) return true;
    seen.add(term.group);
    return false;
  });
}

export function toggleFeatureSelection(features: string[], exclude: string[], key: string, excluding: boolean) {
  const next = (keys: string[], add: boolean) =>
    add && !keys.includes(key) ? [...keys, key] : keys.filter(item => item !== key);
  return { features: next(features, !excluding), exclude: next(exclude, excluding) };
}
