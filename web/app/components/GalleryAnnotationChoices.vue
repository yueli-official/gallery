<script setup lang="ts">
import type { AnnotationChoice } from "~/utils/annotation-editor";

const selected = defineModel<string[]>({ required: true });
const props = defineProps<{
  items: AnnotationChoice[];
  placeholder: string;
  label: string;
  disabled?: boolean;
}>();
const labels = computed(() => new Map(props.items.map(item => [item.value, item])));
const searchFields = ["label", "group", "aliases"];
</script>

<template>
  <div class="grid min-w-0 grid-cols-1 gap-2">
    <USelectMenu v-model="selected" multiple virtualize value-key="value" :items="items" :filter-fields="searchFields"
      :aria-label="label" :disabled="disabled" class="w-full min-w-0"
      :search-input="{ placeholder }" :ui="{ itemDescription: 'line-clamp-2' }">
      <span class="truncate text-muted">{{ placeholder }}</span>
      <span v-if="selected.length" class="ml-auto shrink-0 text-xs tabular-nums">{{ selected.length }} 项</span>
    </USelectMenu>
    <div v-if="selected.length" class="flex min-w-0 flex-wrap gap-1">
      <UButton v-for="key in selected" :key="key" size="xs" type="button" color="neutral" variant="soft"
        :title="labels.get(key)?.description" :label="labels.get(key)?.label"
        trailing-icon="i-tabler-x" :aria-label="`移除${labels.get(key)?.label}`" :disabled="disabled"
        class="max-w-full" @click="selected = selected.filter(value => value !== key)" />
    </div>
  </div>
</template>
