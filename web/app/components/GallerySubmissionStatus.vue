<script setup lang="ts">
defineProps<{ inline?: boolean }>();
const { queue, running, adding, counts, pending, summary, clearFinished } = useGallerySubmissionQueue();
</script>

<template>
  <div v-if="queue.length" class="submission-status" :class="{ inline }" role="status">
    <NuxtLink to="/submit">
      <UIcon v-if="running || adding" name="i-tabler-loader-2" class="motion-safe:animate-spin" />
      <UIcon v-else-if="counts.failed" name="i-tabler-alert-circle" class="text-error" />
      <UIcon v-else :name="pending ? 'i-tabler-photo-plus' : 'i-tabler-check'" />
      {{ summary }}
      <UIcon v-if="pending" name="i-tabler-chevron-right" />
    </NuxtLink>
    <button v-if="!pending" type="button" aria-label="清除已完成的投稿队列" @click="clearFinished">
      <UIcon name="i-tabler-x" />
    </button>
  </div>
</template>

<style scoped>
.submission-status {
  position: fixed;
  inset-inline-end: var(--gallery-inset);
  bottom: calc(var(--yueli-mobile-bottom-space, 0px) + 1rem);
  display: flex;
  z-index: 27;
  border: 1px solid var(--gallery-line);
  border-radius: 2rem;
  background: var(--gallery-panel-strong);
  color: var(--gallery-ink);
  box-shadow: 0 4px 18px rgb(0 0 0 / 18%);
}
.submission-status.inline { position: static; box-shadow: none; }
a, button {
  display: flex;
  align-items: center;
  justify-content: center;
  min-height: 2.75rem;
  font-size: .8rem;
  gap: .5rem;
  cursor: pointer;
}
a { padding: 0 1rem; }
a:has(+ button) { padding-right: 0; }
button { width: 2.75rem; color: var(--gallery-muted); }
.iconify { font-size: 1rem; }
a .iconify:first-child:not(.text-error) { color: var(--gallery-accent); }
</style>
