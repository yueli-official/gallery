<script setup lang="ts">
import { featureGroups, hasAlternatives as hasFeatureAlternatives } from "~/utils/feature-filters";
import { workKind } from "~/utils/work-choices";
import type { GalleryClassificationNode, GalleryFacet, GalleryFeatureOption, GalleryTagCandidate } from "~/types/gallery";

const props = defineProps<{
  categories: GalleryClassificationNode[];
  facets: GalleryFacet[];
  tags: GalleryTagCandidate[];
  selectedCategories: string[];
  selectedFacets: string[];
  selectedTag: string;
  features: GalleryFeatureOption[];
  included: string[];
  excluded: string[];
  samePerson?: boolean;
  matchAll?: boolean;
  orientation?: string;
  minLongEdge?: number;
  embedded?: boolean;
}>();
defineEmits<{
  category: [slug: string];
  facet: [key: string];
  tag: [slug: string];
  feature: [key: string, excluding: boolean];
  technical: [value: { samePerson?: boolean; matchAll?: boolean; orientation?: string; minLongEdge?: number }];
  close: [];
}>();

const orientations = [
  { label: "全部", value: "" },
  { label: "横图", value: "landscape" },
  { label: "竖图", value: "portrait" },
  { label: "方图", value: "square" },
];
const resolutions = [
  { label: "不限", value: 0 },
  { label: "2K+", value: 2560 },
  { label: "4K+", value: 3840 },
];
const search = ref("");
const term = computed(() => search.value.trim().toLocaleLowerCase());
const expanded = ref<string[]>([]);
const matches = (item: { name: string; slug: string }) => `${item.name} ${item.slug}`.toLocaleLowerCase().includes(term.value);
const categoriesShown = computed(() => props.categories.filter(matches));
const tagsShown = computed(() => props.tags.filter(matches));
const matchingFeatures = computed(() => featureGroups(props.features, term.value));
const groups = computed(() => props.facets.filter(group =>
  !["orientation","image-features"].includes(group.slug) && group.values.some(matches),
));
const hasAlternatives = computed(() => props.matchAll || hasFeatureAlternatives(props.features, props.included) || props.facets.some(group =>
  group.slug === "work"
    ? ["游戏", "角色"].some(kind => group.values.filter(node => workKind(node) === kind && selectedIds(group).includes(node.id)).length > 1)
    : group.slug !== "image-features" && selectedIds(group).length > 1,
));

function selectedIds(group: GalleryFacet) {
  return group.values.filter(node => props.selectedFacets.includes(group.slug + ":" + node.slug)).map(node => node.id);
}
function values(group: GalleryFacet) {
  if (term.value) return group.values.filter(matches);
  if (expanded.value.includes(group.id)) return group.values;
  return group.values.filter((node, index) => index < 6 || props.selectedFacets.includes(group.slug + ":" + node.slug));
}
function expand(id: string) {
  expanded.value = expanded.value.includes(id) ? expanded.value.filter(value => value !== id) : [...expanded.value, id];
}
</script>

<template>
  <div class="filter-inspector">
    <div v-if="!embedded" class="inspector-heading">
      <h2>图片筛选</h2>
      <UButton icon="i-tabler-x" color="neutral" variant="ghost" size="sm" aria-label="收起筛选" @click="$emit('close')" />
    </div>
    <UInput v-model="search" icon="i-tabler-search" placeholder="搜索游戏、角色、特征或标签"
      aria-label="搜索筛选项" size="md" class="w-full" />
    <p v-if="term && !categoriesShown.length && !groups.length && !matchingFeatures.length && !tagsShown.length" class="no-matches">
      没有匹配的筛选项
    </p>
    <section v-if="categoriesShown.length">
      <h3>分类</h3>
      <div class="choices">
        <GalleryVisualChoice v-for="node in categoriesShown" :key="node.id" :node="node" kind="category"
          compact :aria-pressed="selectedCategories.includes(node.slug)" :selected="selectedCategories.includes(node.slug)"
          :count="node.count" @select="$emit('category', node.slug)" />
      </div>
    </section>
    <section v-if="hasAlternatives">
      <h3>同组多选时</h3>
      <div class="segments">
        <button type="button" :aria-pressed="!matchAll" @click="$emit('technical', { matchAll: false })">任一匹配</button>
        <button type="button" :aria-pressed="!!matchAll" @click="$emit('technical', { matchAll: true })">同时出现</button>
      </div>
    </section>
    <section v-for="group in groups" :key="group.id">
      <div v-if="group.slug !== 'work'" class="group-heading">
        <h3>{{ group.name }}</h3>
        <button v-if="!term && group.values.length > 6"
          type="button" :aria-expanded="expanded.includes(group.id)" @click="expand(group.id)">
          {{ expanded.includes(group.id) ? '收起' : '查看全部' }}
        </button>
      </div>
      <GalleryWorkChoices v-if="group.slug === 'work'" :nodes="group.values" :search="search"
        :selected-ids="selectedIds(group)" counts @select="$emit('facet', group.slug + ':' + $event.slug)" />
      <div v-else class="choices">
        <GalleryVisualChoice v-for="node in values(group)" :key="node.id" :node="node" :count="node.count"
          :selected="selectedFacets.includes(group.slug + ':' + node.slug)" @select="$emit('facet', group.slug + ':' + node.slug)" />
      </div>
    </section>
    <GalleryFeatureFilter :terms="features" :included="included" :excluded="excluded" :search="search"
      :same-person="samePerson" @feature="(key, excluding) => $emit('feature', key, excluding)"
      @same-person="$emit('technical', { samePerson: $event })" />
    <section v-if="!term">
      <h3>图片方向</h3>
      <div class="segments">
        <button v-for="item in orientations" :key="item.value" type="button"
          :aria-pressed="(orientation || '') === item.value" @click="$emit('technical', { orientation: item.value || undefined })">
          <span v-if="item.value" :class="item.value" aria-hidden="true"></span>
          {{ item.label }}
        </button>
      </div>
    </section>
    <section v-if="!term">
      <h3>分辨率<span>按长边</span></h3>
      <div class="segments">
        <button v-for="item in resolutions" :key="item.value" type="button"
          :aria-pressed="(minLongEdge || 0) === item.value" @click="$emit('technical', { minLongEdge: item.value || undefined })">
          {{ item.label }}
        </button>
      </div>
    </section>
    <section v-if="tagsShown.length">
      <h3>标签</h3>
      <div class="tags">
        <button v-for="tag in tagsShown" :key="tag.id" type="button" :aria-pressed="selectedTag === tag.slug"
          @click="$emit('tag', tag.slug)">{{ tag.name }}</button>
      </div>
    </section>
  </div>
</template>

<style scoped>
.filter-inspector { min-width: 0; }
.inspector-heading, .group-heading { display: flex; align-items: center; justify-content: space-between; }
.inspector-heading { margin-bottom: .95rem; }
.inspector-heading h2 { font-size: 1.05rem; font-weight: 650; }
.filter-inspector > section { padding-block: 1.2rem; }
.filter-inspector > section + section { border-top: 1px solid var(--gallery-line); }
h3 { font-size: .86rem; font-weight: 600; margin-bottom: .75rem; }
h3 span, .no-matches { color: var(--gallery-muted); font-size: .78rem; font-weight: 400; }
h3 span { margin-left: .65rem; }
.no-matches { padding-block: 1.5rem; text-align: center; }
.group-heading h3 { margin: 0; }
.group-heading { margin-bottom: .8rem; }
.group-heading button { font-size: .8rem; color: var(--gallery-accent); }
.choices { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%,4.8rem), 1fr)); gap: .4rem; }
.choices :deep(.is-compact) { justify-content: center; min-height: 2.35rem; padding-inline: .25rem; }
.choices :deep(.is-compact:not(.with-image) .visual-choice-media) { display: none; }
.choices :deep(.visual-choice-name) { font-size: .8rem; }
.choices :deep(.visual-choice-count) { font-size: .72rem; }
.segments { display: flex; gap: .28rem; }
.segments button, .tags button {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: .32rem;
  min-height: 2.35rem;
  font-size: .8rem;
  border: 1px solid var(--gallery-line);
  border-radius: .32rem;
}
.segments button { flex: 1; }
.segments button span { width: .72rem; height: .72rem; border: 1px solid currentColor; border-radius: .1rem; }
.segments .landscape { width: .88rem; height: .6rem; }
.segments .portrait { width: .6rem; height: .88rem; }
.tags { display: flex; flex-wrap: wrap; gap: .5rem; }
.tags button { padding-inline: .8rem; }
:is(.segments, .tags) button:hover { border-color: var(--gallery-muted); }
:is(.segments, .tags) button[aria-pressed=true] {
  color: var(--gallery-accent);
  border-color: currentColor;
  background: var(--gallery-accent-soft);
}
</style>
