import { toggleFeatureSelection } from "~/utils/feature-filters";
import type {
  GalleryCatalogSort,
  GalleryCatalogState,
  GalleryCatalogView,
} from "~/utils/catalog";

export function useGalleryCatalogState() {
  const route = useRoute();
  const router = useRouter();
  const state = computed(() =>
    parseGalleryCatalogState(route.query as Record<string, unknown>),
  );
  const request = computed<ReturnType<typeof galleryCatalogRequest>>((previous) => {
    const next = galleryCatalogRequest(state.value);
    return previous && JSON.stringify(previous) === JSON.stringify(next) ? previous : next;
  });
  const searchDraft = ref("");
  const selectedCategories = ref<string[]>([]);
  const selectedFacets = ref<string[]>([]);
  const selectedTag = ref("");

  watch(
    state,
    (current) => {
      searchDraft.value = current.q;
      selectedCategories.value = [...current.categories];
      selectedFacets.value = [...current.facets];
      selectedTag.value = current.tag;
    },
    { immediate: true },
  );

  async function pushState(next: GalleryCatalogState): Promise<void> {
    const query = galleryCatalogQuery(next);
    if (route.path === "/") {
      const { seed, pick } = route.query;
      await router.push({ path: "/", query: { ...query, seed, pick } });
      return;
    }
    await router.push({ path: "/images", query });
  }

  function apply(extra: Partial<GalleryCatalogState> = {}) {
    return pushState({
      ...state.value,
      q: searchDraft.value.trim(),
      categories: [...selectedCategories.value],
      facets: [...selectedFacets.value],
      tag: selectedTag.value,
      page: 1,
      ...extra,
    });
  }

  function clear() {
    searchDraft.value = "";
    selectedCategories.value = [];
    selectedFacets.value = [];
    selectedTag.value = "";
    return pushState({
      ...state.value,
      q: "",
      categories: [],
      facets: [],
      features: [],
      exclude: [],
      grouped: undefined,
      samePerson: undefined,
      tag: "",
      orientation: undefined,
      minLongEdge: undefined,
      matchAll: undefined,
      page: 1,
    });
  }

  function toggleCategory(slug: string) {
    selectedCategories.value = selectedCategories.value.includes(slug)
      ? selectedCategories.value.filter((item) => item !== slug)
      : [...selectedCategories.value, slug];
  }

  function toggleFacet(value: string) {
    selectedFacets.value = selectedFacets.value.includes(value)
      ? selectedFacets.value.filter((item) => item !== value)
      : [...selectedFacets.value, value];
  }

  function toggleFeature(key: string, excluding: boolean) {
    const { features, exclude } = state.value;
    const next = toggleFeatureSelection(features, exclude, key, excluding);
    return apply({
      ...next,
      samePerson: next.features.length ? state.value.samePerson : undefined,
    });
  }

  function setPage(page: number) {
    return pushState({ ...state.value, page: Math.max(1, page) });
  }

  function toggleTag(value: string) {
    selectedTag.value = selectedTag.value === value ? "" : value;
  }

  function setSort(sort: GalleryCatalogSort) {
    return pushState({ ...state.value, sort, page: 1 });
  }

  function setView(view: GalleryCatalogView) {
    return pushState({ ...state.value, view });
  }

  function setTag(tag: string) {
    searchDraft.value = "";
    selectedTag.value = tag.trim();
    return pushState({
      ...state.value,
      q: "",
      tag: tag.trim(),
      page: 1,
    });
  }

  function removeSearch() {
    searchDraft.value = "";
    return apply();
  }

  function removeCategory(slug: string) {
    selectedCategories.value = selectedCategories.value.filter(
      (item) => item !== slug,
    );
    return apply();
  }

  function removeFacet(value: string) {
    selectedFacets.value = selectedFacets.value.filter(
      (item) => item !== value,
    );
    return apply({
      grouped: selectedFacets.value.some(item => item.startsWith("work:")) ? state.value.grouped : undefined,
    });
  }

  function removeTag() {
    selectedTag.value = "";
    return pushState({ ...state.value, tag: "", page: 1 });
  }

  return {
    state,
    request,
    searchDraft,
    selectedCategories,
    selectedFacets,
    selectedTag,
    hasFilters: computed(() => galleryCatalogFilterCount(state.value) > 0),
    activeFilterCount: computed(() => galleryCatalogFilterCount(state.value)),
    apply,
    clear,
    toggleCategory,
    toggleFacet,
    toggleFeature,
    toggleTag,
    setPage,
    setSort,
    setView,
    setTag,
    removeSearch,
    removeCategory,
    removeFacet,
    removeTag,
  };
}
