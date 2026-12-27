<script setup lang="ts">
import type { GalleryClassificationNode } from "~/types/gallery";
import { workChoices } from "~/utils/work-choices";

const props = defineProps<{
  nodes: GalleryClassificationNode[];
  selectedIds: string[];
  search?: string;
  counts?: boolean;
  limit?: number;
}>();
defineEmits<{ select: [node: GalleryClassificationNode] }>();
const choices = computed(() => workChoices(props.nodes, props.selectedIds));
const searchText = ref("");
const term = computed(() => (props.search ?? searchText.value).trim().toLocaleLowerCase());
const expanded = reactive<Record<string, boolean>>({});
const sections = computed(() => [
  { name: "游戏", nodes: choices.value.games },
  { name: "角色", nodes: choices.value.characters },
  { name: "角色分组", nodes: choices.value.containers },
].map(({ name, nodes }) => {
  const matches = nodes.filter(node => !term.value || `${node.name} ${node.slug}`.toLocaleLowerCase().includes(term.value));
  const visible = matches.filter((node, i) =>
    term.value || expanded[name] || i < 6 || props.selectedIds.includes(node.id),
  );
  return { name, visible, count: matches.length };
}).filter(section => section.count));
</script>

<template>
  <div class="grid min-w-0 gap-3">
    <UInput v-if="!counts && nodes.length > 8" v-model="searchText" size="sm" icon="i-tabler-search"
      placeholder="搜索游戏或角色" aria-label="搜索游戏或角色" class="w-full" @keydown.enter.prevent />
    <section v-for="section in sections" :key="section.name" :aria-label="section.name" class="min-w-0">
      <div class="mb-2 flex items-center justify-between gap-2">
        <h3 class="text-sm font-semibold">{{ section.name }}</h3>
        <button v-if="!term && section.count > 6" type="button" class="text-xs text-muted hover:text-highlighted"
          :aria-expanded="!!expanded[section.name]" @click="expanded[section.name] = !expanded[section.name]">
          {{ expanded[section.name] ? "收起" : `全部 ${section.count} 项` }}
        </button>
      </div>
      <div class="flex flex-wrap gap-1.5">
        <GalleryVisualChoice v-for="node in section.visible" :key="node.id" :node="node" compact
          :icon="section.name === '游戏' ? 'device-gamepad-2' : 'user'"
          :aria-pressed="selectedIds.includes(node.id)" :selected="selectedIds.includes(node.id)"
          :count="counts ? node.count : undefined"
          :disabled="!!limit && selectedIds.length >= limit && !selectedIds.includes(node.id)"
          @select="$emit('select', node)" />
      </div>
    </section>
    <p v-if="!sections.length && term" class="text-xs text-muted">没有匹配的游戏或角色</p>
    <p v-if="!counts && choices.inferred.length" class="text-xs text-muted" role="status">
      已随角色关联{{ choices.inferred.map(node => node.name).join("、") }}，无需再选游戏。
    </p>
    <p v-if="limit && selectedIds.length >= limit" class="text-xs text-muted" role="status">游戏和角色合计最多 {{ limit }} 项，请先移除已选项。</p>
  </div>
</template>
