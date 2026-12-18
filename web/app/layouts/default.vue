<script setup lang="ts">
import { MobileBottomNav, type MobileBottomNavItem } from "@yueli/ui/navigation/mobile-bottom-nav";
import type { GallerySite } from "~/types/gallery";

const route = useRoute();
const viewing = computed(() => route.name === "images-imageId");
const site = useGallerySiteSettings();
const { data: response, refresh: refreshSite } = await useFetch<{ site: GallerySite }>("/api/gallery/site", { key: "gallery-public-site-settings" });
useGalleryMediaRefresh(response, refreshSite);
watch(() => response.value?.site, value => { if (value) site.value = value; }, { immediate: true });
useGallerySavedFilters().trackFilters();
useGalleryViewerReturn();

const drawerOpen = ref(false);
const mobileNavigation = computed<MobileBottomNavItem[]>(() => [
  { id: "home", label: "发现", icon: "i-tabler-compass", to: "/", active: route.path === "/" },
  { id: "images", label: "图库", icon: "i-tabler-photo", to: "/images", active: route.path.startsWith("/images") },
  { id: "submit", label: "投稿", icon: "i-tabler-square-plus", to: "/submit", active: route.path === "/submit" },
  { id: "favorites", label: "收藏", icon: "i-tabler-heart", to: "/favorites", active: route.path === "/favorites" },
  { id: "account", label: "我的", icon: "i-tabler-user", to: "/me", active: route.path === "/me" },
]);
useHead({ bodyAttrs: { class: "gallery-public-active" } });
</script>

<template>
  <div class="gallery-workspace">
    <a href="#public-main" class="sr-only focus:not-sr-only">跳到主要内容</a>
    <GalleryHeader v-if="!viewing" @open-navigation="drawerOpen = true" />
    <main id="public-main" :class="{ viewing, catalog: route.path === '/' || route.path === '/images' }" tabindex="-1"><slot /></main>
    <MobileBottomNav v-if="!viewing" :items="mobileNavigation" label="移动主导航" />
    <GallerySubmissionStatus v-if="!viewing && route.name !== 'submit' && route.name !== 'submissions'" />
    <USlideover v-model:open="drawerOpen" side="left" title="图库导航" :ui="{ content: 'max-w-72', body: 'p-0' }">
      <template #body><GalleryPublicSidebar @navigate="drawerOpen = false" /></template>
    </USlideover>
  </div>
</template>

<style scoped>
.gallery-workspace {
  --gallery-header-height: 4.65rem;
  --gallery-content-max: 108rem;
  --gallery-gutter: clamp(1.25rem, 4vw, 4.5rem);
  --gallery-inset: max(var(--gallery-gutter), calc((100% - var(--gallery-content-max)) / 2 + var(--gallery-gutter)));
  min-height: 100dvh;
  color: var(--gallery-ink);
}
#public-main {
  max-width: var(--gallery-content-max);
  margin-inline: auto;
  padding: 1.6rem var(--gallery-gutter) calc(2rem + var(--yueli-mobile-bottom-space, 0px));
  outline: none;
}
#public-main.catalog, #public-main.viewing {
  max-width: none;
  padding-inline: 0;
  padding-top: 0;
}
#public-main.viewing { padding-bottom: 2rem; }
@media (max-width: 960px) { .gallery-workspace { --gallery-header-height: 4.1rem; } }
@media (max-width: 767px) { .gallery-workspace { --gallery-header-height: 3.65rem; } }
@media (max-width: 700px) {
  .gallery-workspace { --gallery-gutter: .95rem; }
  #public-main { padding-top: 1rem; }
}
</style>
