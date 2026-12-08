<script setup lang="ts" generic="Tab extends string">
import { Card, Tabs } from "@yueli/ui/base";
import type { TabsItem } from "@nuxt/ui";

defineProps<{ items: readonly (TabsItem & { value: Tab })[]; navigationLabel: string }>();
const active = defineModel<Tab>({ required: true });
</script>

<template>
  <Card data-admin-tabs-panel :ui="{ root: 'rounded-xl shadow-none', body: 'p-0 sm:p-0', header: 'flex flex-wrap items-center justify-between gap-2 p-0 sm:p-0' }">
    <template #header>
      <Tabs :ui="{ list: 'border-0' }" :model-value="active" @update:model-value="value => { const tab = items.find(tab => tab.value === value); if (tab) active = tab.value; }" :items="[...items]" :aria-label="navigationLabel" variant="link" scrollable :content="false" class="min-w-0 grow basis-56" />
      <div v-if="$slots.actions" class="ml-auto flex max-w-full flex-wrap items-center gap-2 px-3 py-1.5"><slot name="actions" /></div>
    </template>
    <slot />
  </Card>
</template>
