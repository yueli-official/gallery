import type { GalleryFacet } from "../types/gallery";
import { workKind } from "./work-choices";

export interface GallerySubmissionMetadata {
  title: string;
  description: string;
  sourceUrl: string;
  primaryCategoryId: string;
  sceneValueIds: string[];
  tags: string;
}

export interface GallerySubmissionBatchItem extends GallerySubmissionMetadata {
  status: string;
  customized: boolean;
}

export function applyGallerySubmissionDefaults(
  item: GallerySubmissionBatchItem,
  defaults: GallerySubmissionMetadata,
  preserveTitle = false,
) {
  if (item.status === "completed") return false;
  if (!preserveTitle && defaults.title.trim())
    item.title = defaults.title.trim();
  if (defaults.description.trim()) item.description = defaults.description;
  if (defaults.sourceUrl.trim()) item.sourceUrl = defaults.sourceUrl;
  if (defaults.primaryCategoryId) item.primaryCategoryId = defaults.primaryCategoryId;
  if (defaults.sceneValueIds.length) item.sceneValueIds = [...defaults.sceneValueIds];
  if (defaults.tags.trim()) item.tags = defaults.tags;
  item.customized = false;
  return true;
}

export function mergeSubmissionFacets(
  current: Record<string, string[]>, defaults: Record<string, string[]>, facets: GalleryFacet[],
) {
  const result = { ...current };
  for (const group of facets) {
    const ids = defaults[group.id];
    if (!ids?.length) continue;
    if (group.slug !== "work") {
      result[group.id] = [...ids];
      continue;
    }
    const kinds = new Map(group.values.map(node => [node.id, workKind(node)]));
    const changed = new Set(ids.map(id => kinds.get(id)));
    const retained = (current[group.id] ?? []).filter(id => !changed.has(kinds.get(id)));
    result[group.id] = [...retained, ...ids];
    if (result[group.id]!.length > group.maxValues) return null;
  }
  return result;
}

export function gallerySubmissionMetadataValid(
  item: GallerySubmissionMetadata,
) {
  return Boolean(
    item.title.trim() && item.primaryCategoryId && item.sceneValueIds.length,
  );
}
