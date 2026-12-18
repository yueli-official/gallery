<script setup lang="ts">
useSeoMeta({ title: "我的" });
const { loggedIn } = useAuth();
const colorMode = useColorMode();
const hydrated = useClientHydrated();
const appearanceOptions = [
  { label: "跟随系统", value: "system" },
  { label: "浅色", value: "light" },
  { label: "深色", value: "dark" },
];

const site = useGallerySiteSettings();
const { isAdministrator, canManage } = useGalleryMe();
const actions = computed(() => [
  { label: "我的收藏", icon: "i-tabler-heart", to: "/favorites" },
  { label: "我的投稿", icon: "i-tabler-history", to: "/submissions" },
  { label: "投稿图片", icon: "i-tabler-square-plus", to: "/submit" },
  ...(canManage.value ? [{ label: "控制台", icon: "i-tabler-layout-dashboard", to: "/manage" }] : []),
]);
</script>

<template>
  <div class="mx-auto my-5 w-full max-w-xl space-y-4 px-4">
    <ConsumerAccountPanel
      guest-title="我的图库" guest-description="登录后查看收藏和投稿"
      :site-name="site?.name || '月离图库'" :can-manage="isAdministrator" :context-actions="actions"
    />
    <UFormField v-if="!loggedIn" label="外观" class="rounded-xl border border-default bg-default p-4">
      <USelect v-if="hydrated" v-model="colorMode.preference" :items="appearanceOptions" class="w-full" />
      <div v-else aria-hidden="true" class="h-8" />
    </UFormField>
  </div>
</template>
