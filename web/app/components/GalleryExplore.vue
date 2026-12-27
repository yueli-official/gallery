<script setup lang="ts">
import type { GalleryFacet, GalleryImage, GalleryImageCard, GalleryImagePage } from "~/types/gallery";
import type { GalleryCatalogRequest } from "~/utils/catalog";
import { assignedWorkValues } from "~/utils/work-choices";
import type { ViewerNavigationSession } from "~/utils/viewerSequence";

const props = defineProps<{ image: GalleryImage; facets: GalleryFacet[]; related: GalleryImageCard[] }>();
const emit = defineEmits<{
  navigate: [id: string];
  explore: [session: ViewerNavigationSession, image: GalleryImageCard];
}>();
const navigation = useGalleryViewerNavigation();
const strip = ref<HTMLElement>();
const tab = ref("group");
const colors = computed(() => nearbySwatches(props.image, [...navigation.value.candidates, ...props.related]));
type Option = { key: string; label: string; query?: Pick<GalleryCatalogRequest, "facets" | "features" | "tag" | "categories"> };
const options = computed(() => {
  const group = navigation.value.label || (navigation.value.catalog ? "图库" : "当前组");
  const result: Option[] = [{ key: "group", label: group }];
  for (const facet of props.facets) {
    const ids = props.image.facets.filter(item => item.facetId === facet.id).map(item => item.valueId);
    const assigned = facet.slug === "work" ? assignedWorkValues(facet.values, ids) : facet.values.filter(node => ids.includes(node.id));
    if (facet.slug === "image-features") assigned.splice(3);
    for (const value of assigned) {
      const key = facet.slug + ":" + value.slug;
      const query = facet.slug === "image-features" ? { features: value.slug } : { facets: key };
      result.push({ key, label: value.name, query });
    }
  }
  const seen = new Set(result.map(item => item.label));
  let added = 0;
  for (const part of props.image.annotations) {
    for (const item of part.terms) {
      if (added >= 3 || item.inferred || seen.has(item.name)) continue;
      result.push({ key: "feature:" + item.key, label: item.name, query: { features: item.key } });
      seen.add(item.name);
      added++;
    }
  }
  for (const tag of props.image.tags) result.push({ key: "#" + tag, label: "#" + tag, query: { tag } });
  if (colors.value.length) result.push({ key: "color", label: "相近色彩" });
  if (props.image.primaryCategorySlug) result.push({ key: "category", label: props.image.primaryCategory, query: { categories: props.image.primaryCategorySlug } });
  if (result.slice(1).some(option => option.label === group)) result[0]!.label = "当前组";
  return result;
});
const active = computed(() => options.value.find(item => item.key === tab.value) || options.value[0]!);
const request = computed<GalleryCatalogRequest | undefined>(() => active.value.query
  ? { sort: "newest", size: 24, page: 1, ...active.value.query } : undefined);
const { data, status, refresh } = useAsyncData("gallery-explore", async (_app, { signal }) => {
  const query = request.value;
  if (!query) return { key: tab.value, page: null };
  const key = tab.value;
  const page = await $fetch<GalleryImagePage>("/api/gallery/images", { query, signal });
  return { key, page };
}, { server: false, immediate: false });
useGalleryMediaRefresh(data, refresh);
const pending = useMinimumLoading(computed(() => !!request.value && status.value === "pending"));
const page = computed(() => data.value?.key === active.value.key ? data.value.page : null);
const items = computed(() => {
  if (active.value.key === "color") return colors.value;
  if (active.value.query) return page.value?.items.filter(item => item.id !== props.image.id) || [];
  const { sequence, candidates } = navigation.value;
  const cards = new Map(candidates.map(item => [item.id, item]));
  // Keep the window on the displayed photo while the next request is pending.
  const index = sequence.ids.indexOf(props.image.id);
  // Keep whole rows in the three-column landscape preview.
  const start = Math.max(0, Math.min(Math.floor((index - 12) / 3), Math.ceil((sequence.ids.length - 27) / 3))) * 3;
  return sequence.ids.slice(start, start + 27).flatMap(id => cards.get(id) || []);
});
watch(() => props.image.id, () => { tab.value = "group"; });
watch(tab, () => { void refresh(); });
// Preserve the selection when the preview window shifts or the phone rotates.
function reveal(row: HTMLElement, shift = 0, center = false) {
  const selected = row.querySelector<HTMLElement>('[aria-current="true"]');
  if (!selected) return;
  const style = getComputedStyle(row);
  const vertical = style.flexWrap === "wrap";
  const size = vertical ? selected.offsetHeight : selected.offsetWidth;
  const start = vertical ? selected.offsetTop : selected.offsetLeft;
  const extent = vertical ? row.clientHeight : row.clientWidth;
  const inset = parseFloat(style.paddingLeft);
  const min = start + size + inset - extent;
  const max = start - inset;
  const position = center ? start - (extent - size) / 2
    : vertical ? row.scrollTop + shift / 3 * (selected.getBoundingClientRect().height + parseFloat(style.rowGap))
    : row.scrollLeft + shift * (selected.getBoundingClientRect().width + parseFloat(style.columnGap));
  row[vertical ? "scrollTop" : "scrollLeft"] = Math.max(min, Math.min(max, position));
}
watch(strip, (row, _, onCleanup) => {
  if (!row) return;
  const observer = new ResizeObserver(() => reveal(row));
  observer.observe(row);
  onCleanup(() => observer.disconnect());
});
watch([strip, items, () => props.image.id, tab], ([row, cards, id, mode], [oldRow, oldCards, oldId, oldMode]) => {
  if (!row || mode !== "group") return;
  const sameStrip = row === oldRow && mode === oldMode;
  if (sameStrip && id === oldId && cards[0]?.id === oldCards[0]?.id) return;
  const previous = sameStrip ? oldCards.findIndex(card => card.id === id) : -1;
  reveal(row, cards.findIndex(card => card.id === id) - previous, previous < 0);
}, { flush: "post" });
function choose(card: GalleryImageCard) {
  if (active.value.key === "group") {
    if (card.id !== props.image.id) emit("navigate", card.id);
    return;
  }
  const session = request.value && page.value
    ? createCatalogViewerNavigationSession(items.value, request.value, galleryPageCount(page.value))
    : galleryGroup(active.value.label, items.value, card.id);
  session.label = active.value.label;
  session.sequence = moveViewerSequence(session.sequence, card.id);
  emit("explore", session, card);
}
function scroll(direction: number) {
  const row = strip.value;
  if (row) row.scrollBy({ left: row.clientWidth * .8 * direction });
}
</script>

<template>
  <section class="explore" aria-label="关联探索">
    <div class="line">
      <div class="paths" role="group" aria-label="探索方向">
        <button v-for="option in options" :key="option.key" type="button" :aria-pressed="active.key === option.key"
          :title="option.key === 'color' ? '在当前组和相关图片里按主色查找' : option.label" @click="tab = option.key">
          <UIcon v-if="option.key === 'group'" name="i-tabler-library-photo" />
          <i v-if="option.key === 'color'" :style="{ background: image.dominantColor }" />
          {{ option.label }}
        </button>
      </div>
      <NuxtLink v-if="active.query" :to="{ path: '/images', query: active.query }" class="all">全部<UIcon name="i-tabler-arrow-up-right" /></NuxtLink>
      <span v-else-if="active.key === 'color'" class="scope">本组与相关图</span>
      <div class="arrows">
        <button type="button" aria-label="向前滚动预览" @click="scroll(-1)"><UIcon name="i-tabler-chevron-left" /></button>
        <button type="button" aria-label="向后滚动预览" @click="scroll(1)"><UIcon name="i-tabler-chevron-right" /></button>
      </div>
    </div>
    <div v-if="pending" class="strip" aria-label="正在查找图片"><USkeleton v-for="i in 12" :key="i" class="w-24 shrink-0" /></div>
    <div v-else-if="status === 'error' && request" class="notice" role="alert">关联图片加载失败<button type="button" @click="refresh()">重试</button></div>
    <div v-else-if="!items.length" class="notice">这个方向暂时没有其他图片</div>
    <div v-else ref="strip" class="strip">
      <button v-for="item in items" :key="item.id" type="button" :aria-label="'查看 · ' + item.title"
        :aria-current="item.id === image.id" :title="item.title" @click="choose(item)">
        <img v-bind="galleryImageSources(item, 'thumbnail')" :alt="item.altText || item.title" />
      </button>
    </div>
  </section>
</template>

<style scoped>
.explore { margin-inline: var(--edge); padding-bottom: .9rem; font-size: .83rem; }
.line, .paths, .paths button, .all, .arrows, .arrows button, .strip, .notice { display: flex; align-items: center; }
.line { gap: 1rem; height: 2.75rem; border-top: 1px solid var(--gallery-line); }
.paths { gap: 1.35rem; overflow-x: auto; scrollbar-width: none; margin-right: auto; }
.paths button, .all, .arrows button, .scope { flex: none; white-space: nowrap; gap: .4rem; color: var(--gallery-muted); }
.paths button { height: 2.6rem; border-bottom: 2px solid transparent; }
.paths button[aria-pressed=true] { border-color: var(--gallery-mark); color: var(--gallery-ink); font-weight: 600; }
.paths button:hover, .all:hover, .arrows button:hover { color: var(--gallery-accent); }
.paths i { width: .9rem; height: .9rem; border-radius: 50%; border: 1px solid #8886; }
.arrows button { height: 2.25rem; width: 2.25rem; justify-content: center; font-size: 1.1rem; }
.strip, .notice { --gap: .45rem; position: relative; gap: var(--gap); height: var(--strip); overflow-x: auto; padding: .25rem; scrollbar-width: none; overscroll-behavior-x: contain; }
.strip button, .strip img, .strip > div { flex: none; height: 100%; border-radius: .17rem; }
.strip button { aspect-ratio: 4 / 5; overflow: hidden; }
.strip { overflow-anchor: none; }
.strip img { width: 100%; object-fit: cover; }
.strip button[aria-current=true] { outline: 2px solid var(--gallery-mark); outline-offset: 2px; }
.strip:has([aria-current=true]) button:not(:hover,[aria-current=true]) { opacity: .72; }
.notice { justify-content: center; color: var(--gallery-muted); }
.notice button { color: var(--gallery-accent); padding: .5rem; }
.scope { font-size: .74rem; }
@media (max-width: 700px) {
  .paths { gap: 1rem; }
  .arrows { display: none; }
  .explore { font-size: .78rem; }
  .line { gap: .65rem; }
}
@media (orientation: landscape) and (max-height: 32rem) and (min-width: 35rem) {
  .explore { min-width: 0; height: calc(100svh - var(--bar)); margin: 0; padding: 0 .5rem .5rem; }
  .line { border: 0; gap: .4rem; }
  .paths { gap: .75rem; }
  .arrows { display: none; }
  .strip, .notice { height: calc(100% - 2.75rem); }
  .strip { flex-wrap: wrap; align-content: start; overflow: hidden auto; overscroll-behavior: contain; }
  .strip button, .strip > div { width: calc((100% - 2 * var(--gap)) / 3); height: auto; aspect-ratio: 4 / 5; position: relative; }
  .strip img { display: block; position: absolute; inset: 0; }
}
</style>
