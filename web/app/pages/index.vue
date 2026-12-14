<script setup lang="ts">
import GalleryDailyPicks from "~/components/GalleryDailyPicks.vue";

const site = useGallerySiteSettings();
useSeoMeta({
  title: () => site.value?.title || "月离图库",
  description: () => site.value?.description || "按分类、标签、方向与分辨率浏览图片。",
});
</script>

<template>
  <GalleryCatalog>
    <template #showcase><GalleryDailyPicks /></template>
  </GalleryCatalog>
</template>
