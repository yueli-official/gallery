<script setup lang="ts">
import { Pagination } from "@yueli/ui/base";

import { workKind } from "~/utils/work-choices";
import { useGalleryCatalogResults } from "~/composables/useGalleryCatalogResults";
import type { GalleryCatalogSort, GalleryCatalogState } from "~/utils/catalog";
const route = useRoute();
const router = useRouter();
const catalog = useGalleryCatalogState();
const { state, request, selectedCategories, selectedFacets, selectedTag } = catalog;
const { data, directory, status, error, refresh } = await useGalleryCatalogResults(request, catalog.hasFilters);
useGalleryMediaRefresh(data, refresh);
const pending = useMinimumLoading(computed(() => status.value === "pending" || status.value === "idle"));
const navigation = useGalleryViewerNavigation();
watch([data, request], ([page, query]) => { if (page && page.page === query.page) navigation.value = createCatalogViewerNavigationSession(page.items, query, galleryPageCount(page)); }, { immediate: true });
const slots = useSlots();
const narrow = ref(false);
const drawerOpen = ref(false);
const desktopFilters = useState(`gallery-side-filters:${route.path}`, () => false);
const panelOpen = computed(() => !narrow.value && desktopFilters.value);
const filtersOpen = computed(() => panelOpen.value || drawerOpen.value);
const filterButton = useTemplateRef<HTMLButtonElement>("filterButton");
const resultCount = computed(() => data.value && !error.value ? data.value.total + " 张" : "");
const showPicks = computed(() =>
  Boolean(slots.showcase) && !panelOpen.value && !catalog.hasFilters.value && state.value.page === 1,
);

onMounted(() => {
  const media = window.matchMedia("(max-width: 960px)");
  function resize() {
    narrow.value = media.matches;
    if (!narrow.value) drawerOpen.value = false;
  }
  resize();
  media.addEventListener("change", resize);
  onBeforeUnmount(() => media.removeEventListener("change", resize));
});

function toggleFilters() {
  if (narrow.value) {
    drawerOpen.value = true;
  } else {
    desktopFilters.value = !desktopFilters.value;
  }
}
function closePanel() {
  desktopFilters.value = false;
  filterButton.value?.focus({ preventScroll: true });
}

function allCategories() {
  if (selectedCategories.value.length) void catalog.apply({ categories: [] });
}

const choices = computed(() => ({
  ...directory.value,
  selectedCategories: selectedCategories.value,
  selectedFacets: selectedFacets.value,
  selectedTag: selectedTag.value,
  matchAll: state.value.matchAll,
  included: state.value.features,
  excluded: state.value.exclude,
  samePerson: state.value.samePerson,
  orientation: state.value.orientation,
  minLongEdge: state.value.minLongEdge,
}));
const handlers = { category, facet, tag, technical, feature: catalog.toggleFeature };

// The reel position and display mode do not change the set of matches.
watch(request, () => {
  window.scrollTo({ top: 0, behavior: "instant" });
}, { flush: "post" });
const density = useState<"compact" | "regular" | "large">("gallery-density", () => "regular");
const densities = [
  { label: "紧凑", value: "compact", icon: "i-tabler-grid-dots" },
  { label: "标准", value: "regular", icon: "i-tabler-grid-3x3" },
  { label: "大图", value: "large", icon: "i-tabler-layout-grid" },
] as const;
const primaryCategories = computed(() =>
  directory.value.categories.filter(node => !node.parentId).slice(0, 8),
);
const views = [
  { label: "网格视图", icon: "i-tabler-layout-grid", value: "grid" },
  { label: "瀑布流视图", icon: "i-tabler-columns-3", value: "masonry" },
] as const;
const saveOpen = ref(Boolean(route.query.save));
const saveName = ref("");
const saving = ref(false);
const saveError = ref("");
const { canSaveToAccount, saveLocal, saveToAccount } = useGallerySavedFilters();
const destination = ref<"local" | "account">("local");
const destinations = [{ label: "此浏览器", value: "local" }, { label: "当前账号", value: "account" }];
watch(() => route.query.save, value => { if (value === "true") saveOpen.value = true; });
watch(saveOpen, open => {
  if (open) return;
  destination.value = "local";
  saveError.value = "";
  if (route.query.save) {
    const query = { ...route.query };
    delete query.save;
    void router.replace({ query });
  }
});
const sorts = [{ label:"最新收录",value:"newest" }, { label:"最早收录",value:"oldest" },{label:"标题 A–Z",value:"title_asc"}, {label:"标题 Z–A",value:"title_desc"}];
const sortModel = computed({get: () => state.value.sort, set: (value: string) => void catalog.setSort(value as GalleryCatalogSort)});
const refinements = computed(() => [
  ...state.value.categories.map(value => ({key:`category:${value}`,label:directory.value.categories.find(item => item.slug === value)?.name || value,kind:"category",value})),
  ...state.value.facets.map(value => {
    const [group, key] = value.split(":");
    const facet = directory.value.facets.find(item => item.slug === group);
    const node = facet?.values.find(item => item.slug === key);
    const label = node && group === "work" ? workKind(node) : facet?.name || group;
    return { key: `facet:${value}`, label: `${label}：${node?.name || key}`, kind: "facet", value };
  }),
  ...state.value.features.map(value => ({ key: "feature:" + value, label: featureName(value), kind: "feature", value })),
  ...state.value.exclude.map(value => ({ key: "exclude:" + value, label: "排除 " + featureName(value), kind: "exclude", value })),
  ...(state.value.samePerson ? [{ key: "samePerson", label: "同一人物", kind: "samePerson", value: "" }] : []),
  ...(state.value.q ? [{key:"q",label:state.value.q,kind:"q",value:state.value.q}] : []),
  ...(state.value.tag ? [{key:"tag",label:`#${directory.value.tags.find(item => item.slug === state.value.tag)?.name || state.value.tag}`,kind:"tag",value:state.value.tag}] : []),
  ...(state.value.orientation ? [{key:"orientation",label:({landscape:"横图",portrait:"竖图",square:"方图"} as Record<string,string>)[state.value.orientation]!,kind:"orientation",value:state.value.orientation}] : []),
  ...(state.value.minLongEdge ? [{key:"minLongEdge",label:`长边 ≥ ${state.value.minLongEdge}px`,kind:"minLongEdge",value:String(state.value.minLongEdge)}] : []),
]);
const extraFilters = computed(() => refinements.value.filter(item =>
  item.kind !== "category" || !primaryCategories.value.some(node => node.slug === item.value),
));
function category(value: string) {catalog.toggleCategory(value);void catalog.apply();}
function featureName(key: string) {
  return directory.value.features.find(item => item.key === key)?.name ?? key;
}
function facet(value: string) {
  catalog.toggleFacet(value);
  void catalog.apply(value.startsWith("work:") ? { grouped: selectedFacets.value.some(key => key.startsWith("work:")) || undefined } : {});
}
function tag(value: string) {catalog.toggleTag(value);void catalog.apply();}
function technical(value: Partial<GalleryCatalogState>) {void catalog.apply(value);}
function remove(item: {kind:string;value:string}) {
 if(item.kind === "category") void catalog.removeCategory(item.value);
 else if(item.kind === "facet") void catalog.removeFacet(item.value);
 else if(item.kind === "feature" || item.kind === "exclude") void catalog.toggleFeature(item.value, item.kind === "exclude");
 else if(item.kind === "tag") void catalog.removeTag();
 else if(item.kind === "q") void catalog.removeSearch();
 else void catalog.apply({ [item.kind]: undefined });
}
async function save() {
 const name = saveName.value.trim();
 if (!name || saving.value) return;
 saving.value=true;saveError.value="";
 const q=state.value;
 const query = { q:q.q, categories:q.categories.join(","), facets:q.facets.join(","), tag:q.tag,
   features: q.features.join(","), exclude: q.exclude.join(","), samePerson: q.samePerson, grouped: q.grouped,
   matchAll:Boolean(q.matchAll), orientation:q.orientation || "", minLongEdge:q.minLongEdge || 0 };
 const account = destination.value === "account";
 try {
  if (account) await saveToAccount(name, query);
  else if (!saveLocal(name, query)) {
    saveError.value = "这个浏览器里已有同名筛选。";
    return;
  }
  saveOpen.value=false;saveName.value="";
 } catch(reason) {
  saveError.value = account ? galleryFailureMessage(reason,"无法将筛选保存到账号。") : "无法保存，请检查浏览器是否允许站点存储。";
 }
 finally {saving.value=false;}
}
</script>
<template>
  <div class="gallery-catalog">
    <h1 class="sr-only">{{ refinements.length ? "筛选结果" : "全部图片" }}</h1>
    <div class="catalog-toolbar">
      <div class="categories" role="group" aria-label="按分类筛选">
        <button type="button" :aria-pressed="!selectedCategories.length" @click="allCategories">全部</button>
        <button v-for="node in primaryCategories" :key="node.id" type="button"
          :aria-pressed="selectedCategories.includes(node.slug)" @click="category(node.slug)">
          {{ node.name }}
        </button>
      </div>
      <div class="actions">
        <span class="total" role="status">{{ resultCount }}</span>
        <USelect v-if="!narrow" class="desktop-sort" v-model="sortModel" :items="sorts" size="sm" variant="ghost" aria-label="图片排序" />
        <UPopover :content="{ align: 'end' }">
          <button class="display" type="button" aria-label="显示设置" title="显示设置">
            <UIcon :name="state.view === 'masonry' ? 'i-tabler-columns-3' : 'i-tabler-layout-grid'" />
            <UIcon name="i-tabler-chevron-down" />
          </button>
          <template #content>
            <div class="display-options">
              <div v-if="narrow" class="sort">
                <span>图片排序</span>
                <USelect v-model="sortModel" :items="sorts" size="sm" variant="ghost" aria-label="图片排序" />
              </div>
              <div role="group" aria-label="显示方式">
                <button v-for="mode in views" :key="mode.value" type="button"
                  :aria-pressed="state.view === mode.value" @click="catalog.setView(mode.value)">
                  <UIcon :name="mode.icon" />{{ mode.label }}
                </button>
              </div>
              <div role="group" aria-label="缩略图大小">
                <button v-for="mode in densities" :key="mode.value" type="button"
                  :aria-pressed="density === mode.value" @click="density = mode.value">
                  <UIcon :name="mode.icon" />{{ mode.label }}
                </button>
              </div>
            </div>
          </template>
        </UPopover>
        <button ref="filterButton" type="button" class="filter-button" aria-label="筛选"
          :aria-expanded="filtersOpen" :aria-haspopup="narrow ? 'dialog' : undefined"
          @click="toggleFilters">
          <UIcon name="i-tabler-adjustments-horizontal" /><span>筛选</span>
          <span v-if="refinements.length" class="filter-count">{{ refinements.length }}</span>
        </button>
      </div>
    </div>

    <slot v-if="showPicks" name="showcase" />
    <div class="layout" :class="{ split: panelOpen }">
      <aside v-if="panelOpen" class="side" aria-label="图片筛选" @keydown.esc="closePanel">
        <GalleryFilterInspector v-bind="choices" v-on="handlers" @close="closePanel" />
      </aside>
      <section class="results" aria-label="图片列表" :aria-busy="pending">
        <div v-if="refinements.length" class="refinements">
          <button v-for="item in extraFilters" :key="item.key" class="refinement" type="button"
            :aria-label="`移除筛选：${item.label}`" @click="remove(item)">
            {{ item.label }}<UIcon name="i-tabler-x" />
          </button>
          <span class="mobile-total">{{ resultCount }}</span>
          <button v-if="data?.total" type="button" class="clear" @click="catalog.clear()">清空</button>
          <button type="button" class="save" @click="saveOpen = true">
            <UIcon name="i-tabler-bookmark-plus" />保存筛选
          </button>
        </div>
        <GalleryImageGrid v-if="pending" loading :items="[]" :view="state.view" :density="density" aria-label="正在加载图片" />
        <UAlert v-else-if="error" color="error" variant="subtle" title="图片没有加载成功">
          <template #actions><UButton label="重试" @click="refresh()" /></template>
        </UAlert>
        <div v-else-if="!data?.items.length" class="catalog-empty">
          <UIcon name="i-tabler-photo-search" />
          <h2>{{ refinements.length ? '没有符合条件的图片' : '还没有公开图片' }}</h2>
          <UButton v-if="refinements.length" label="清除筛选" variant="outline" @click="catalog.clear()" />
          <UButton v-else to="/submit" label="投稿图片" variant="outline" />
        </div>
        <GalleryImageGrid v-else :items="data.items" :priority="!showPicks" :view="state.view" :density="density" />
        <Pagination v-if="!error && data && data.total > data.size" class="mt-7"
          :total="galleryPageCount(data)" :items-per-page="1" :page="data.page" @update:page="catalog.setPage" />
      </section>
    </div>
    <USlideover v-if="narrow" v-model:open="drawerOpen" title="图片筛选">
      <template #body>
        <div v-if="!pending && data?.total === 0" class="no-results" role="status">
          没有符合条件的图片
        </div>
        <GalleryFilterInspector embedded v-bind="choices" v-on="handlers" />
      </template>
      <template #footer>
        <UButton label="清空" color="neutral" variant="ghost" :disabled="!refinements.length" @click="catalog.clear()" />
        <UButton class="ml-auto" :label="error ? '返回图库' : '查看结果' + (resultCount ? ' · ' + resultCount : '')"
          :loading="pending" @click="drawerOpen = false" />
      </template>
    </USlideover>
  <UModal v-model:open="saveOpen" title="保存筛选" :description="canSaveToAccount ? undefined : '筛选保存在此浏览器。'">
   <template #body>
    <form id="gallery-save-filter" class="space-y-4" @submit.prevent="save">
     <UFormField label="名称" required :error="saveError"><UInput v-model="saveName" maxlength="60" class="w-full" autofocus /></UFormField>
     <UFormField v-if="canSaveToAccount" label="保存到"><USelect v-model="destination" :items="destinations" class="w-full" /></UFormField>
    </form>
   </template>
   <template #footer><UButton label="取消" color="neutral" variant="ghost" @click="void (saveOpen = false)" /><UButton form="gallery-save-filter" type="submit" label="保存" :disabled="!saveName.trim() || (destination === 'account' && !canSaveToAccount)" :loading="saving" /></template>
  </UModal>
 </div>
</template>
<style scoped>
.gallery-catalog {
  --toolbar-height: 3.8rem;
  --rail-top: calc(var(--gallery-header-height) + var(--toolbar-height));
}
.catalog-toolbar {
  position: sticky;
  top: var(--gallery-header-height);
  z-index: 18;
  padding-inline: var(--gallery-inset);
  display: flex;
  align-items: center;
  gap: 1.5rem;
  height: var(--toolbar-height);
  margin-bottom: clamp(.8rem, 1.25vw, 1.4rem);
  background: var(--gallery-canvas);
  border-block: 1px solid var(--gallery-line);
}
.categories, .actions, .filter-button, .display, .refinements, .refinements button {
  display: flex;
  align-items: center;
}
.categories {
  min-width: 0;
  height: 100%;
  gap: clamp(1.25rem, 2vw, 2.2rem);
  overflow-x: auto;
  scrollbar-width: none;
}
.categories button {
  position: relative;
  flex: none;
  height: 100%;
  padding: 0 .1rem;
  font-size: .92rem;
  color: var(--gallery-muted);
}
.categories button:focus-visible { outline-offset: -2px; }
.categories button:is(:hover, [aria-pressed=true]) { color: var(--gallery-ink); }
.categories button[aria-pressed=true] { font-weight: 650; }
.categories button[aria-pressed=true]::after {
  content: "";
  position: absolute;
  inset: auto 0 0;
  height: 3px;
  background: var(--gallery-mark);
}
.actions { flex: none; gap: .85rem; margin-left: auto; }
.total, .mobile-total { font-size: .78rem; color: var(--gallery-muted); font-variant-numeric: tabular-nums; }
.mobile-total { display: none; }
.display, .filter-button { min-height: 2.3rem; gap: .4rem; font-size: .86rem; }
.display { gap: .23rem; padding: .3rem; }
.display .iconify:first-child, .filter-button .iconify { font-size: 1.2rem; }
.display:hover, .display[aria-expanded=true] { color: var(--gallery-accent); }
.filter-button {
  justify-content: center;
  border-radius: .35rem;
  padding: .3rem .85rem;
  background: var(--gallery-panel);
  font-weight: 550;
}
.filter-button:hover { box-shadow: inset 0 0 0 1px var(--gallery-accent); }
.filter-button[aria-expanded=true] { background: var(--gallery-mark); color: #181a20; }
.filter-count { font: 600 .75rem var(--font-mono); }
.display-options { display: grid; gap: .8rem; padding: .9rem; width: min(18rem, 94vw); }
.display-options > div { display: flex; gap: .2rem; }
.sort { align-items: center; justify-content: space-between; font-size: .82rem; }
.display-options button[aria-pressed] {
  flex: 1;
  display: grid;
  justify-items: center;
  gap: .35rem;
  padding: .7rem .3rem;
  font-size: .77rem;
  color: var(--gallery-muted);
  border-radius: .35rem;
}
.display-options button[aria-pressed] .iconify { font-size: 1.18rem; }
.display-options button:is(:hover,[aria-pressed=true]) { background: var(--gallery-panel); color: var(--gallery-accent); }
.display-options button[aria-pressed=true] { box-shadow: inset 0 -2px var(--gallery-mark); }
.layout { margin-inline: var(--gallery-inset); }
.split {
  display: grid;
  grid-template-columns: minmax(0,1fr) clamp(18.5rem, 23vw, 22rem);
  align-items: start;
  gap: clamp(1.1rem, 1.8vw, 2rem);
}
.side {
  grid-column: 2;
  grid-row: 1;
  position: sticky;
  top: calc(var(--rail-top) + .75rem);
  max-height: calc(100dvh - var(--rail-top) - 1.5rem);
  overflow-y: auto;
  overscroll-behavior: contain;
  scrollbar-width: thin;
  padding: .25rem .6rem .5rem clamp(1rem, 1.65vw, 1.8rem);
  border-left: 1px solid var(--gallery-line);
}
.no-results { margin-bottom: 1rem; font-size: .88rem; color: var(--gallery-muted); }
.results :deep(.gallery-image-link) { scroll-margin-top: calc(var(--rail-top) + 1rem); }
.results { min-width: 0; grid-area: 1 / 1; }
.refinements { gap: .6rem; flex-wrap: wrap; margin-bottom: 1rem; }
.refinements button { gap: .4rem; min-height: 2rem; font-size: .8rem; }
.refinement {
  padding-inline: .65rem;
  border-radius: .3rem;
  max-width: 100%;
  overflow-wrap: anywhere;
  color: var(--gallery-accent);
  background: var(--gallery-accent-soft);
}
.refinements .iconify { font-size: 1rem; flex: none; }
.clear { color: var(--gallery-muted); }
.save { margin-left: auto; }
.refinements button:hover { color: var(--gallery-ink); text-decoration: underline; }
.catalog-empty { display: grid; align-content: center; justify-items: center; gap: 1rem; min-height: 46dvh; }
.catalog-empty .iconify { font-size: 2rem; color: var(--gallery-muted); }
@media (max-width: 960px) {
  .gallery-catalog { --toolbar-height: 3.45rem; }
  .catalog-toolbar { gap: .8rem; }
  .categories { gap: 1rem; }
  .actions { gap: .5rem; }
  .total, .desktop-sort { display: none; }
  .mobile-total { display: inline; }
  .categories button { font-size: .86rem; }
  .filter-button { min-height: 2.35rem; padding-inline: .65rem; gap: .25rem; }
  .display { min-width: 2.2rem; justify-content: center; padding-inline: 0; }
  .display .iconify:last-child { display: none; }
}
@media (max-width: 360px) {
  .categories { gap: .78rem; }
  .filter-button span:not(.iconify) { display: none; }
  .filter-button { width: 2.35rem; padding: 0; }
  .actions { gap: .3rem; }
}
</style>
