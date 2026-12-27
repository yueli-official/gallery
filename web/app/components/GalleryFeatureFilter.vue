<script setup lang="ts">
import type { GalleryFeatureOption } from "~/types/gallery";
import { featureGroups } from "~/utils/feature-filters";

const props = defineProps<{
  terms: GalleryFeatureOption[];
  included: string[];
  excluded: string[];
  search: string;
  samePerson?: boolean;
}>();
const emit = defineEmits<{
  feature: [key: string, excluding: boolean];
  samePerson: [enabled: boolean];
}>();
const excluding = ref(false);
const expanded = ref(false);
const detailed = ref(false);
const term = computed(() => props.search.trim());
const groups = computed(() => featureGroups(props.terms, term.value));
const hasCommon = computed(() => groups.value.some(group => group.tier !== 3));
const hasPerson = computed(() => props.terms.some(item => item.person && props.included.includes(item.key)));
const chosen = (key: string) => props.included.includes(key) || props.excluded.includes(key);
const visible = computed(() => groups.value.filter(group =>
  term.value || !hasCommon.value || group.tier === 1 || (group.tier === 2 && expanded.value) || (group.tier === 3 && detailed.value)
    || group.items.some(item => chosen(item.key)),
));
const atLimit = computed(() => props.included.length + props.excluded.length >= 64);
function toggle(key: string) {
  emit("feature", key, excluding.value);
}
</script>

<template>
  <section v-if="groups.length" aria-label="图片特征" class="grid min-w-0 gap-3">
    <div class="flex items-center justify-between gap-2">
      <h3 class="text-sm font-semibold">图片特征</h3>
      <div class="flex gap-0.5 rounded-md bg-elevated p-0.5" role="group" aria-label="添加特征条件">
        <UButton v-for="mode in [false, true]" :key="String(mode)" size="xs" color="neutral"
          :variant="excluding === mode ? 'solid' : 'ghost'" :aria-pressed="excluding === mode"
          :label="mode ? '排除' : '包含'" @click="excluding = mode" />
      </div>
    </div>
    <UCheckbox v-if="hasPerson || samePerson" :model-value="!!samePerson" size="sm"
      label="人物特征须属于同一人" @update:model-value="emit('samePerson', $event === true)" />
    <p v-if="atLimit" role="status" class="text-xs text-muted">最多选择 64 个特征，请先移除已有条件。</p>
    <section v-for="group in visible" :key="group.name" :aria-label="group.name" class="min-w-0">
      <h4 class="mb-1.5 text-xs font-medium text-muted">{{ group.name }}</h4>
      <div class="flex flex-wrap gap-1.5">
        <button v-for="item in group.items" :key="item.key" type="button"
          class="inline-flex min-h-8 max-w-full items-center gap-1.5 rounded-md border px-2 text-xs transition-colors focus-visible:outline-2 focus-visible:outline-offset-2 disabled:opacity-50"
          :class="excluded.includes(item.key) ? 'border-error/50 bg-error/10 text-error' : included.includes(item.key)
            ? 'border-primary bg-primary/10 text-primary' : 'border-default hover:border-accented hover:bg-elevated'"
          :aria-pressed="chosen(item.key)" :disabled="atLimit && !chosen(item.key)"
          :aria-label="(excluding ? '排除' : '包含') + item.name + '，' + item.count + ' 张'"
          @click="toggle(item.key)">
          <UIcon v-if="chosen(item.key)" :name="excluded.includes(item.key) ? 'i-tabler-minus' : 'i-tabler-check'" />
          <span class="wrap-anywhere">{{ item.name }}</span>
          <span class="tabular-nums opacity-70">{{ item.count }}</span>
        </button>
      </div>
    </section>
    <div v-if="!term" class="flex flex-wrap items-center gap-x-3 gap-y-1">
      <UButton v-if="groups.some(group => group.tier === 2)" size="xs" color="neutral" variant="link" class="px-0"
        :aria-expanded="expanded" :label="expanded ? '收起更多条件' : '更多条件'"
        :trailing-icon="expanded ? 'i-tabler-chevron-up' : 'i-tabler-chevron-down'" @click="expanded = !expanded" />
      <UButton v-if="hasCommon && groups.some(group => group.tier === 3)" size="xs" color="neutral" variant="link" class="px-0"
        :aria-expanded="detailed" :label="detailed ? '收起细分特征' : '细分特征'"
        :trailing-icon="detailed ? 'i-tabler-chevron-up' : 'i-tabler-chevron-down'" @click="detailed = !detailed" />
    </div>
  </section>
</template>
