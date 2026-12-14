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
function shuffle() {
  void router.push({ query: { ...route.query, seed: createBrowserUUID(), pick: undefined } });
}
</script>

<template>
  <div class="picks">
    <div v-if="pending" class="feature-placeholder" aria-label="正在加载图片">
      <USkeleton class="placeholder-print" />
    </div>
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
.picks {
  --film-height: min(52svh, 40vw, 45rem);
  --legend-height: 5.25rem;
  --reel-padding: clamp(.85rem, 1.6vw, 1.8rem);
}
.feature-placeholder { padding-bottom: calc(var(--legend-height) + var(--reel-padding)); }
.placeholder-print { margin-inline: auto; width: min(86%, var(--film-height)); height: var(--film-height); }
@media (max-width: 700px) {
  .picks { --film-height: min(50svh, 92vw); --legend-height: 4rem; }
}
@media (max-width: 540px) {
  .picks { --legend-height: 5.65rem; }
}
</style>
