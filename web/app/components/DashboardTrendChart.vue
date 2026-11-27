<script setup lang="ts">
import { AdminTrendChart } from "@yueli/ui/admin";
import type { GalleryAdminTrafficPoint } from "~/types/gallery";

const props = defineProps<{ points: readonly GalleryAdminTrafficPoint[] }>();

const trendPoints = computed(() => props.points.map((point) => ({
  label: point.day,
  axisLabel: point.day.slice(5).replace("-", "/"),
  value: point.favorites,
})));
</script>

<template>
  <AdminTrendChart
    data-gallery-dashboard-trend-chart
    :points="trendPoints"
    metric-label="收藏"
    unit=" 次"
    empty-label="当前周期还没有收藏记录"
  />
</template>
