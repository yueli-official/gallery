<script setup lang="ts" generic="View extends string">
import { Tabs } from "@yueli/ui/base";

defineProps<{ items: readonly { key: View; label: string; icon: string }[] }>();
const view = defineModel<View>({ required: true });
</script>

<template>
  <Tabs
    :model-value="view"
    :items="items.map(item => ({ value: item.key, label: item.label, icon: item.icon }))"
    :content="false"
    aria-label="显示方式"
    size="xs"
    @update:model-value="value => { const item = items.find(item => item.key === value); if (item) view = item.key; }"
  />
</template>
