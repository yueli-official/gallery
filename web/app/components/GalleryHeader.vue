<script setup lang="ts">
import type { AccountMenuAction } from "@yueli/ui/account-menu/pattern";

defineEmits<{ openNavigation: [] }>();
const route = useRoute();
const site = useGallerySiteSettings();
const { loggedIn } = useAuth();
const { canManage, refreshMe } = useGalleryMe();
const nav = [
  { label: "发现", to: "/" },
  { label: "图库", to: "/images" },
  { label: "收藏", to: "/favorites" },
];
const contextActions = computed<AccountMenuAction[]>(() => [
  { label: "我的收藏", icon: "i-tabler-heart", to: "/favorites" },
  { label: "我的投稿", icon: "i-tabler-history", to: "/submissions" },
  ...(canManage.value ? [{ label: "控制台", icon: "i-tabler-layout-dashboard", to: "/manage" }] : []),
]);
onMounted(() => { if (loggedIn.value) void refreshMe(); });
watch(loggedIn, value => { if (value) void refreshMe(); });
</script>

<template>
  <header class="gallery-header">
    <NuxtLink to="/" class="brand" :aria-label="`${site?.name || '月离图库'}首页`">
      <svg viewBox="0 0 40 40" width="35" height="35" aria-hidden="true">
        <use href="/favicon.svg?v=moon-gold#mark" />
      </svg>
      <span>月离图库</span>
    </NuxtLink>
    <nav aria-label="主要导航">
      <NuxtLink v-for="item in nav" :key="item.to" :to="item.to"
        :aria-current="route.path === item.to || route.path.startsWith(item.to + '/') ? 'page' : undefined">
        {{ item.label }}
      </NuxtLink>
    </nav>
    <GalleryGlobalSearch :placeholder="site?.searchPlaceholder" />
    <div class="header-actions">
      <NuxtLink to="/submit" class="submit"><UIcon name="i-tabler-plus" />投稿</NuxtLink>
      <UColorModeButton aria-label="切换明暗主题" />
      <YSiteLauncher />
      <ConsumerAccountControl :trigger-mode="loggedIn ? 'collapsed' : 'inline'" class="max-md:hidden" :context-actions="contextActions" />
      <button type="button" class="menu" aria-label="打开导航" title="导航和已保存的筛选" @click="$emit('openNavigation')">
        <UIcon name="i-tabler-menu-2" />
      </button>
    </div>
  </header>
</template>

<style scoped>
.gallery-header {
  position: sticky;
  top: 0;
  z-index: 25;
  display: flex;
  align-items: center;
  gap: clamp(1rem,2.7vw,3.25rem);
  height: var(--gallery-header-height);
  padding-inline: var(--gallery-inset);
  background: var(--gallery-canvas);
}
.brand, .menu, nav, .header-actions, .submit { display: flex; align-items: center; flex-shrink: 0; }
.brand { gap: .6rem; font: 700 1.38rem var(--gallery-serif); letter-spacing: .055em; white-space: nowrap; }
.brand svg { width: 2.1rem; color: var(--gallery-accent); }
nav { gap: clamp(1.2rem,2.15vw,2.4rem); height: 100%; }
nav a {
  position: relative;
  display: grid;
  align-items: center;
  height: 100%;
  font-size: .88rem;
  font-weight: 500;
  color: var(--gallery-muted);
}
nav a:hover, nav [aria-current] { color: var(--gallery-ink); }
nav [aria-current] { color: var(--gallery-accent); font-weight: 700; }
nav [aria-current]::after {
  content: "";
  position: absolute;
  inset: auto 0 .9rem;
  margin: auto;
  width: .34rem;
  aspect-ratio: 1;
  background: var(--gallery-mark);
  border-radius: 50%;
}
.header-actions { gap: .38rem; }
.menu { justify-content: center; width: 2.25rem; height: 2.5rem; margin-right: -.4rem; font-size: 1.3rem; }
.submit { gap: .35rem; padding: .45rem .85rem; margin-right: .4rem; color: var(--gallery-canvas);
  background: var(--gallery-ink); font-size: .8rem; border-radius: .26rem; }
.submit .iconify { font-size: 1.05rem; }
.submit:hover { background: var(--gallery-accent); color: var(--gallery-on-accent); }
.menu:hover { color: var(--gallery-accent); }
@media (max-width: 1080px) {
  .gallery-header { gap: 1rem; }
  nav { gap: 1rem; }
  .header-actions { gap: .15rem; }
}
@media (max-width: 960px) {
  nav { display: none; }
}
@media (max-width: 767px) {
  .gallery-header { gap: .75rem; }
  .submit { display: none; }
  .brand { font-size: 1.07rem; gap: .35rem; }
  .brand svg { width: 1.8rem; }
  .header-actions { gap: 0; }
  .menu { width: 2.2rem; }
}
@media (max-width: 560px) {
  .brand span { display: none; }
  .gallery-header { gap: clamp(.25rem, calc(10vw - 1.75rem), .62rem); }
}
</style>
