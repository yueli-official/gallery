<script setup lang="ts" generic="Tab extends string">
import { Card, Tabs } from "@yueli/ui/base";
import type { TabsItem } from "@nuxt/ui";

defineProps<{ items: readonly (TabsItem & { value: Tab })[]; navigationLabel: string }>();
const active = defineModel<Tab>({ required: true });
</script>

<template>
  <Card :ui="{ body: 'p-0 sm:p-0', header: 'flex flex-wrap items-center justify-between gap-2 px-3 py-2 sm:px-4' }">
    <template #header>
      <Tabs  :model-value="active" @update:model-value="value => { const tab = items.find(tab => tab.value === value); if (tab) active = tab.value; }" :items="[...items]" :aria-label="navigationLabel" variant="link" scrollable :content="false" class="min-w-0 flex-1" />
      <slot name="actions" />
    </template>
    <slot />
  </Card>
</template>
