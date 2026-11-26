<script setup lang="ts">
import { AssetReferenceStatus } from "@yueli/asset-nuxt/components";
import { ManagePage } from "@yueli/ui/admin";
import { createAssetReferenceSyncAdapter } from "@yueli/asset-nuxt/references";
import { galleryFailureMessage } from "~/utils/galleryFailure";

definePageMeta({ layout: "manage", middleware: ["auth", "admin"] });
useSeoMeta({ title: "资源引用 · 图库管理" });
const { can } = useGalleryMe();
const {call}=useApi('platform');
const referenceSync=createAssetReferenceSyncAdapter(call,{kindLabels:{'gallery-image':'图片','gallery-submission-image':'投稿','gallery-classification-cover':'分类','gallery-site-artwork':'站点视觉'},describeError:error=>galleryFailureMessage(error,'资源引用操作失败，请稍后重试。')});
</script>

<template>
  <ManagePage id="assets" title="资源引用" icon="i-tabler-link">
    <AssetReferenceStatus :adapter="referenceSync" :can-retry="can('gallery.asset_settings.manage')" />
  </ManagePage>
</template>
