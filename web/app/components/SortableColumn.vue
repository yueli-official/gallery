<script setup lang="ts">
defineProps<{ label: string; active?: boolean; sortOrder?: "asc" | "desc" }>();
defineEmits<{ sort: [] }>();
</script>

<template>
  <UButton :label="label" :aria-pressed="active" :trailing-icon="active ? (sortOrder === 'asc' ? 'i-tabler-arrow-up' : 'i-tabler-arrow-down') : 'i-tabler-arrows-sort'" color="neutral" variant="ghost" size="xs" class="justify-start px-0" @click="$emit('sort')" />
</template>
