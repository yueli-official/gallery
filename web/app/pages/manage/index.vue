<script setup lang="ts">
import DashboardTrendChart from "~/components/DashboardTrendChart.vue";
import { ManagePage, AdminOverview, AdminMetricCard } from "@yueli/ui/admin";
import type { GalleryAdminOverview } from "~/types/gallery";

definePageMeta({ layout: "manage", middleware: ["auth", "admin"] });
useSeoMeta({ title: "控制台 · 图库管理" });

const { can } = useGalleryMe();
const { call } = useGalleryApi();
const hydrated = useClientHydrated();
const period = ref(14);
const periodItems = [
  { label: "7 天", value: 7 },
  { label: "14 天", value: 14 },
  { label: "30 天", value: 30 },
];

const { data, pending, error, refresh } = await useAsyncData(
  "gallery-admin-overview",
  () =>
    call<{ overview: GalleryAdminOverview }>("/admin/overview", {
      query: { days: period.value },
    }),
  {
    server: false,
    watch: [period],
    default: () => ({
      overview: {
        pendingSubmissions: 0,
        openCases: 0,
        publishedImages: 0,
        failedProcessing: 0,
        days: period.value,
        allTimeViews: 0,
        periodViews: 0,
        previousPeriodViews: 0,
        periodFavorites: 0,
        previousPeriodFavorites: 0,
        series: [],
        topImages: [],
      },
    }),
  },
);
const overview = computed(() => data.value.overview);
const formatter = new Intl.NumberFormat("zh-CN");
function formatNumber(value: number) {
  return formatter.format(value || 0);
}

function comparison(current: number, previous: number) {
  if (!previous)
    return current ? `本期新增 ${formatNumber(current)}` : "与前期持平";
  const percent = Math.round(((current - previous) / previous) * 100);
  return `${percent >= 0 ? "+" : ""}${percent}% 较前 ${period.value} 天`;
}

const metricCards = computed(() => [
  {
    label: "待审核投稿",
    value: formatNumber(overview.value.pendingSubmissions),
    icon: "i-tabler-photo-check",
    to: "/manage/submissions",
  },
  {
    label: "处理失败",
    value: formatNumber(overview.value.failedProcessing),
    icon: "i-tabler-alert-triangle",
    to: "/manage/submissions",
  },
  {
    label: "待结案",
    value: formatNumber(overview.value.openCases),
    icon: "i-tabler-file-text",
    to: "/manage/cases",
  },
  {
    label: "公开图片",
    value: formatNumber(overview.value.publishedImages),
    icon: "i-tabler-photo",
    to: "/manage/images?status=published",
  },
]);
</script>

<template>
  <ManagePage
    id="dashboard"
    title="控制台"
    icon="i-tabler-dashboard"
    data-gallery-dashboard
  >
    <template v-if="can('gallery.dashboard.read') && !error" #tools>
      <AdminOverview>
        <template #artwork><ManageOverviewArtwork /></template>
        <div v-if="!hydrated || (pending && !overview.series.length)" data-admin-metrics><USkeleton v-for="n in 4" :key="n" class="h-24 rounded-xl" /></div>
        <div v-else data-admin-metrics><AdminMetricCard v-for="card in metricCards" :key="card.label" :label="card.label" :value="card.value" :icon="card.icon" :to="card.to" data-gallery-dashboard-metric /></div>
      </AdminOverview>
    </template>

    <UAlert
      v-if="!can('gallery.dashboard.read')"
      color="error"
      variant="subtle"
      icon="i-tabler-lock"
      title="当前账号没有图库管理权限"
    />
    <UAlert
      v-else-if="error"
      color="error"
      variant="subtle"
      icon="i-tabler-alert-circle"
      title="统计暂时不可用"
      description="图片管理不受影响；重试后仍失败时再检查 Gallery API。"
    >
      <template #actions>
        <UButton
          color="error"
          variant="soft"
          icon="i-tabler-refresh"
          label="重试"
          @click="refresh()"
        />
      </template>
    </UAlert>

    <UCard
      v-else
      variant="soft"
      class="divide-y-0 bg-default"
      data-gallery-dashboard-trend
      :aria-busy="pending"
      :ui="{
        header: 'p-5 sm:p-6',
        body: 'space-y-4 px-5 pb-5 pt-0 sm:px-6 sm:pb-6 sm:pt-0',
      }"
    >
      <template #header>
        <div class="flex flex-wrap items-center justify-between gap-3">
          <h2 class="text-base font-semibold text-highlighted">收藏趋势</h2>
          <UTabs
            v-model="period"
            :items="periodItems"
            :content="false"
            :disabled="!hydrated || pending"
            size="sm"
            aria-label="统计时间范围"
          />
        </div>
      </template>

      <div class="flex flex-wrap items-center gap-3">
        <p class="text-sm text-muted">
          <strong class="text-lg tabular-nums text-highlighted">
            {{ formatNumber(overview.periodFavorites) }}
          </strong>
          次收藏
        </p>
        <UBadge
          color="neutral"
          variant="soft"
          :label="comparison(overview.periodFavorites, overview.previousPeriodFavorites)"
        />
      </div>
      <DashboardTrendChart :points="overview.series" />
    </UCard>
  </ManagePage>
</template>
