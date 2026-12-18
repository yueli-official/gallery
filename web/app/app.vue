<script setup lang="ts">

const { brand } = useSiteRuntime();
const hydrated = useClientHydrated();
provideGallerySubmissionQueue();

useHead({
  htmlAttrs: { lang: "zh-CN" },
  titleTemplate: (title) => (title ? `${title} · ${brand.value}` : brand.value),
});
</script>

<template>
  <div
    class="contents"
    :data-gallery-hydrated="hydrated ? 'true' : 'false'"
  >
    <UApp :toaster="null">
      <NuxtLoadingIndicator color="var(--ui-primary)" :height="3" />
      <ConsumerSiteFeedback site="gallery" :areas="{ images: 'images', collections: 'collections', submit: 'submit', favorites: 'favorites' }">
      <NuxtLayout><NuxtPage /></NuxtLayout>
    </ConsumerSiteFeedback>
      <YFeedbackToastRegion />
    </UApp>
  </div>
</template>

