<script setup lang="ts">
import { createBrowserUUID } from "@yueli/nuxt-runtime/runtime";
import type { GalleryDiscovery } from "~/types/gallery";

const route = useRoute();
const router = useRouter();
const seed = computed(() => typeof route.query.seed === "string" ? route.query.seed : undefined);
const { data, status, error, refresh } = await useFetch<GalleryDiscovery>("/api/gallery/discovery", { query: { seed } });
useGalleryMediaRefresh(data, refresh);
const pending = useMinimumLoading(computed(() => status.value === "pending" || status.value === "idle"));
const picks = computed(() => data.value?.images.slice(0, 7) || []);
const selected = computed(() => Math.max(0, picks.value.findIndex(item => item.publicId === route.query.pick)));

function select(index: number) {
  void router.replace({ query: { ...route.query, pick: index ? picks.value[index]?.publicId : undefined } });
}
async function shuffle() {
  await router.push({ query: { ...route.query, seed: createBrowserUUID(), pick: undefined } });
  window.scrollTo({ top: 0, behavior: "instant" });
}
</script>

<template>
  <div class="picks">
    <USkeleton v-if="pending" class="feature-placeholder" aria-label="正在加载图片" />
    <UAlert v-else-if="error" class="error" color="error" variant="subtle" title="图片没有加载成功">
      <template #actions><UButton label="重试" @click="refresh()" /></template>
    </UAlert>
    <GalleryReel v-else-if="picks.length" :key="data?.seed"
      :items="picks" :selected="selected" :shuffled="Boolean(seed)"
      @select="select" @shuffle="shuffle" />
  </div>
</template>

<style scoped>
.error { margin-inline: var(--gallery-inset); }
.feature-placeholder { margin: 4rem auto; width: 65%; height: min(52svh, 40vw); }
</style>
