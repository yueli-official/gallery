import type { GalleryImagePage, GalleryClassificationNode } from "~/types/gallery";
import type { GalleryCatalogRequest } from "~/utils/catalog";

type Directory = Pick<GalleryImagePage, "categories" | "facets" | "tags" | "features">;

function directoryFrom({ categories, facets, tags, features }: GalleryImagePage): Directory {
  return { categories, facets, tags, features };
}

// Counts are scoped to the active query. The names and order come from the
// public catalog so that a zero-result combination can still be edited.
function withCounts(nodes: GalleryClassificationNode[], matches: GalleryClassificationNode[]) {
  const counts = new Map(matches.map(node => [node.id, node.count]));
  return nodes.map(node => ({ ...node, count: counts.get(node.id) ?? 0 }));
}

export async function useGalleryCatalogResults(request: Ref<GalleryCatalogRequest>, filtered: Ref<boolean>) {
  const fetch = useRequestFetch();
  let index: Directory | undefined;

  const results = useAsyncData(
    "gallery-catalog-results",
    async (_nuxt, { signal }) => {
      const query = request.value;
      const active = filtered.value;
      const pageRequest = fetch<GalleryImagePage>("/api/gallery/images", { query: { ...query }, signal });
      // A direct link with active filters has no unfiltered page to read from.
      const directoryRequest = active && !index
        ? fetch<GalleryImagePage>("/api/gallery/images", { query: { size: 1 }, signal }).then(directoryFrom)
        : index;
      const [page, base] = await Promise.all([pageRequest, directoryRequest]);
      return { page, base: active && base ? base : directoryFrom(page) };
    },
    { watch: [request] },
  );

  const { data: listing, status, error, refresh } = results;
  watch(listing, value => { index = value?.base; }, { immediate: true, flush: "sync" });
  const data = computed(() => listing.value?.page);
  const directory = computed<Directory>(() => {
    if (!listing.value) return { categories: [], facets: [], tags: [], features: [] };
    const { base, page } = listing.value;
    if (!filtered.value) return base;
    const features = new Map(page.features.map(term => [term.key, term.count]));
    const facets = new Map(page.facets.map(group => [group.id, group.values]));
    // Popular tags are capped. Include tags surfaced by a narrower selection.
    const tags = new Map([...base.tags, ...page.tags].map(tag => [tag.id, tag]));
    return {
      features: base.features.map(term => ({ ...term, count: features.get(term.key) ?? 0 })),
      categories: withCounts(base.categories, page.categories),
      facets: base.facets.map(group => ({
        ...group,
        values: withCounts(group.values, facets.get(group.id) ?? []),
      })),
      tags: [...tags.values()],
    };
  });
  await results;
  return { data, directory, status, error, refresh };
}
