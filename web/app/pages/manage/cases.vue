<script setup lang="ts">
import { CollectionFooter } from "@yueli/ui/collection/pattern";
import { AdminPageTemplate } from "@yueli/ui/templates";
import AdminTabsPanel from "~/components/AdminTabsPanel.vue";
import SortableColumn from "~/components/SortableColumn.vue";
import { CollectionHeaderTools } from "@yueli/ui/collection/pattern";

import {
  ManageEmpty,
  SkeletonList,
} from "~/utils/manageComponents";

import type { GalleryAdminCasePage, GalleryCase, GallerySubmissionOptions } from "~/types/gallery";

definePageMeta({ layout: "manage", middleware: ["auth", "admin"] });
useSeoMeta({ title: "处理单 · 图库管理" });
const route = useRoute();
const router = useRouter();
const { call } = useGalleryApi();
const { can } = useGalleryMe();
const hydrated = useClientHydrated();
const canResolveCases = computed(() => can("gallery.case.resolve"));
const canEditImages = computed(() => can("gallery.image.update"));
const { data: classificationOptions } = await useFetch<GallerySubmissionOptions>("/api/gallery/submission-options", { server: false });
function metadataRows(item: GalleryCase) {
  const value = item.proposedMetadata;
  if (!value) return [];
  const rows: { label: string; value: string }[] = [];
  for (const [key, label] of [["title", "标题"], ["altText", "替代文本"], ["description", "说明"], ["sourceUrl", "来源地址"]] as const) {
    if (value[key] !== undefined) rows.push({ label, value: value[key] || "（清空）" });
  }
  if (value.classification) {
    const options = classificationOptions.value;
    rows.push({ label: "主分类", value: options?.categories.find(node => node.id === value.classification!.primaryCategoryId)?.name || "分类选项尚未就绪" });
    rows.push({ label: "作品角色与图片特征", value: value.classification.facetValueIds.map(id => {
      for (const group of options?.facets || []) { const node = group.values.find(node => node.id === id); if (node) return `${group.name}：${node.name}`; }
      return "选项已调整，请核对目录";
    }).join("、") || "（清空）" });
  }
  return rows;
}
function canApplyMetadata(item: GalleryCase) {
  if (!canEditImages.value) return false;
  const selection = item.proposedMetadata?.classification;
  if (!selection) return true;
  const options = classificationOptions.value;
  return Boolean(options?.categories.some(node => node.id === selection.primaryCategoryId) && selection.facetValueIds.every(id => options.facets.some(group => group.values.some(node => node.id === id))));
}
const page = computed(() => Math.max(1, Number(route.query.page) || 1));
const pageSize = computed(() => [20, 40, 60].includes(Number(route.query.size)) ? Number(route.query.size) : 20);
const q = computed(() => String(route.query.q || ""));
const qDraft = ref(q.value);
const status = computed(() => String(route.query.status || "open"));
const kind = computed(() => String(route.query.kind || ""));
type CaseSortBy = "createdAt" | "updatedAt" | "kind" | "status";
type CaseSortOrder = "asc" | "desc";
const sortBy = computed<CaseSortBy>(() => {
  const value = String(route.query.sortBy || "createdAt");
  return ["createdAt", "updatedAt", "kind", "status"].includes(value)
    ? (value as CaseSortBy)
    : "createdAt";
});
const sortOrder = computed<CaseSortOrder>(() =>
  String(route.query.sortOrder || "asc") === "desc" ? "desc" : "asc",
);
watch(q, (value) => {
  qDraft.value = value;
});

const notes = ref<Record<string, string>>({});
const acting = ref("");
const actionErrors = ref<Record<string, string>>({});
const resolvingId = ref("");
const { data, pending, error, refresh } = await useAsyncData(
  "gallery-manage-cases",
  () =>
    call<GalleryAdminCasePage>("/admin/cases", {
      query: {
        q: q.value || undefined,
        sortBy: sortBy.value,
        sortOrder: sortOrder.value,
        status: status.value,
        kind: kind.value || undefined,
        page: page.value,
        size: pageSize.value,
      },
    }),
  {
    server: false,
    watch: [q, sortBy, sortOrder, status, kind, page, pageSize],
    default: () => ({
      items: [],
      page: 1,
      size: 20,
      total: 0,
    }),
  },
);

const statusTabs = [
  { label: "待处理", value: "open" },
  { label: "待结论", value: "reviewing" },
  { label: "已解决", value: "resolved" },
  { label: "已忽略", value: "dismissed" },
  { label: "全部", value: "all" },
];
const kindItems = [
  { label: "全部类型", value: "all" },
  { label: "内容举报", value: "report" },
  { label: "来源修正", value: "source_correction" },
  { label: "信息补充", value: "metadata_correction" },
  { label: "安全不确定", value: "safety_uncertain" },
  { label: "近重复", value: "near_duplicate" },
  { label: "下架调查", value: "takedown" },
];
const kindLabel = Object.fromEntries(
  kindItems.slice(1).map((item) => [item.value, item.label]),
);
const statusLabel = Object.fromEntries(
  statusTabs.slice(0, 4).map((item) => [item.value, item.label]),
);
const statusModel = computed({
  get: () => status.value,
  set: (value: string) => setQuery({ status: value }),
});
const tabItems = statusTabs.map((item) => ({
  value: item.value,
  label: item.label,
  ui: {
    trigger: "gap-1 px-1.5 text-xs sm:gap-1.5 sm:px-3 sm:text-sm",
    leadingIcon: "size-4 sm:size-5",
  },
  icon:
    item.value === "open"
      ? "i-tabler-inbox"
      : item.value === "reviewing"
        ? "i-tabler-progress"
          : item.value === "resolved"
            ? "i-tabler-circle-check"
            : item.value === "dismissed"
              ? "i-tabler-eye-off"
              : "i-tabler-shield-check",
}));
const filterCount = computed(() => [kind.value].filter(Boolean).length);

function formatDate(value?: string) {
  if (!value) return "时间未知";
  return new Intl.DateTimeFormat("zh-CN", {
    year: "numeric",
    month: "2-digit",
    day: "2-digit",
    hour: "2-digit",
    minute: "2-digit",
  }).format(new Date(value));
}

function closeResolution() {
  resolvingId.value = "";
}

function toggleResolution(itemId: string) {
  resolvingId.value = resolvingId.value === itemId ? "" : itemId;
}

function setQuery(values: Record<string, string | number | undefined>) {
  const resetsPage = !("page" in values);
  const query = Object.fromEntries(
    Object.entries(route.query).filter(
      ([key]) => !(key in values) && !(resetsPage && key === "page"),
    ),
  );
  for (const [key, value] of Object.entries(values)) {
    if (
      value === undefined ||
      value === "" ||
      value === "all" ||
      (key === "page" && value === 1) ||
      (key === "status" && value === "open") ||
      (key === "sortBy" && value === "createdAt") ||
      (key === "sortOrder" && value === "asc")
    )
      continue;
    query[key] = String(value);
  }
  if (values.status === "all") query.status = "all";
  void router.push({ query });
}
function search() {
  setQuery({ q: qDraft.value.trim() || undefined });
}
function changeColumnSort(nextSortBy: CaseSortBy) {
  if (sortBy.value === nextSortBy) {
    setQuery({ sortOrder: sortOrder.value === "asc" ? "desc" : "asc" });
    return;
  }
  setQuery({ sortBy: nextSortBy, sortOrder: "desc" });
}
async function resolve(
  item: GalleryCase,
  nextStatus: "reviewing" | "resolved" | "dismissed",
) {
  if (!canResolveCases.value || !item.updatedAt || (item.kind === "metadata_correction" && nextStatus === "resolved" && !canApplyMetadata(item))) return;
  acting.value = item.id;
  actionErrors.value = Object.fromEntries(
    Object.entries(actionErrors.value).filter(([id]) => id !== item.id),
  );
  try {
    await call(
      `/admin/cases/${encodeURIComponent(item.id)}/resolve`,
      {
        method: "POST",
        body: {
          expectedUpdatedAt: item.updatedAt,
          status: nextStatus,
          applyMetadata: item.kind === "metadata_correction" && nextStatus === "resolved" ? true : undefined,
          note: notes.value[item.id] || "",
        },
      },
    );
    await refresh();
  } catch (reason: any) {
    actionErrors.value = {
      ...actionErrors.value,
      [item.id]:
        galleryFailureMessage(reason, "处理单可能已被其他运营者更新；当前备注已保留，请刷新后重试。"),
    };
  } finally {
    acting.value = "";
  }
}
</script>

<template>
  <AdminPageTemplate id="cases" title="处理单" icon="i-tabler-shield-check">
    <template #tools><CollectionHeaderTools v-model:search="qDraft" label="处理单搜索与筛选" search-placeholder="搜索原因、说明或处理结论…" :filter-count="filterCount" :controls="[{kind:'select',id:'kind',label:'处理单类型',value:kind || 'all',options:kindItems}]" @search="search" @filters="values => setQuery({kind:String(values.kind)})" /></template>
    <AdminTabsPanel
      v-model="statusModel"
      :items="tabItems"
      navigation-label="处理单队列"
      data-manage-surface="cases"
    >
      <div v-if="!hydrated || pending" class="p-4 sm:p-5">
        <SkeletonList :rows="6" />
      </div>
      <UAlert
        v-else-if="error"
        class="m-4 sm:m-5"
        color="error"
        variant="subtle"
        title="处理单加载失败"
        ><template #actions><UButton label="重试" @click="refresh()" /></template
      ></UAlert>
      <section
        v-else-if="data.items.length"
        class="overflow-hidden"
        aria-label="信任处理单队列"
      >
      <div
        class="grid grid-cols-[minmax(0,1fr)_7rem] items-center gap-3 border-b border-default bg-elevated/50 px-4 py-2 text-xs font-medium text-muted md:grid-cols-[minmax(0,1fr)_8rem_8rem_7rem]"
      >
        <SortableColumn
          label="处理单"
          :active="sortBy === 'createdAt'"
          :sort-order="sortOrder"
          @sort="changeColumnSort('createdAt')"
        />
        <SortableColumn
          class="hidden md:inline-flex"
          label="类型"
          :active="sortBy === 'kind'"
          :sort-order="sortOrder"
          @sort="changeColumnSort('kind')"
        />
        <SortableColumn
          class="hidden md:inline-flex"
          label="状态"
          :active="sortBy === 'status'"
          :sort-order="sortOrder"
          @sort="changeColumnSort('status')"
        />
        <span class="text-right">操作</span>
      </div>
      <article
        v-for="item in data.items"
        :key="item.id"
        class="grid gap-3 border-b border-default p-4 last:border-b-0 md:grid-cols-[minmax(0,1fr)_8rem_8rem_7rem] md:items-start"
      >
        <div class="min-w-0">
          <div class="flex flex-wrap items-center gap-x-2 gap-y-1">
            <h2 class="font-semibold text-highlighted">
              {{ item.reason || kindLabel[item.kind] || "待运营复核" }}
            </h2>
            <span class="text-xs text-muted">{{ kindLabel[item.kind] }}</span>
          </div>
          <p
            v-if="item.description"
            class="mt-1 line-clamp-2 text-sm leading-5 text-muted"
          >
            {{ item.description }}
          </p>
          <div
            class="mt-3 flex flex-wrap items-center gap-x-4 gap-y-1 text-xs text-dimmed"
          >
            <span>创建于 {{ formatDate(item.createdAt) }}</span>
            <a
              v-if="item.proposedSourceUrl"
              :href="item.proposedSourceUrl"
              target="_blank"
              rel="noopener noreferrer nofollow"
              class="max-w-72 truncate text-primary hover:underline"
              >查看建议来源</a
            >
          </div>
          <details v-if="item.proposedMetadata" class="mt-3 rounded-lg border border-default p-3" :open="resolvingId === item.id">
            <summary class="cursor-pointer text-sm">建议修改（{{ metadataRows(item).length }} 项）</summary>
            <dl class="mt-3 space-y-3"><div v-for="row in metadataRows(item)" :key="row.label"><dt class="text-xs text-muted">{{ row.label }}</dt><dd class="mt-1 max-h-48 overflow-auto whitespace-pre-wrap break-words text-sm">{{ row.value }}</dd></div></dl>
            <UButton v-if="canEditImages" :to="`/manage/images/${encodeURIComponent(item.imageId)}`" label="查看当前图片信息" color="neutral" variant="outline" size="xs" class="mt-3" />
          </details>
          <UAlert
            v-if="actionErrors[item.id]"
            class="mt-3"
            color="error"
            variant="subtle"
            title="本项操作失败"
            :description="actionErrors[item.id]"
          />
          <div
            v-if="canResolveCases && resolvingId === item.id"
            class="mt-4 rounded-lg border border-default bg-elevated/35 p-3"
          >
            <p v-if="item.kind === 'metadata_correction' && !canApplyMetadata(item)" class="mb-3 text-xs text-muted">采纳需要图片编辑权限，且建议中的分类选项仍然有效。</p>
            <UFormField label="处理结论" required>
              <UTextarea
                v-model="notes[item.id]"
                aria-label="处理结论"
                class="w-full"
                :rows="3"
                placeholder="说明核查依据和最终判断"
              />
            </UFormField>
            <div class="mt-3 flex flex-wrap justify-end gap-2">
              <UButton
                color="neutral"
                variant="ghost"
                label="取消"
                @click="closeResolution"
              />
              <UButton
                color="error"
                variant="outline"
                label="忽略处理单"
                :loading="acting === item.id"
                :disabled="!item.updatedAt || !notes[item.id]?.trim()"
                @click="resolve(item, 'dismissed')"
              /><UButton
                :label="item.kind === 'metadata_correction' ? '采纳并保存' : '标记已解决'"
                :loading="acting === item.id"
                :disabled="!item.updatedAt || !notes[item.id]?.trim() || (item.kind === 'metadata_correction' && !canApplyMetadata(item))"
                @click="resolve(item, 'resolved')"
              />
            </div>
          </div>
          <p v-else-if="item.resolutionNote" class="mt-3 text-sm text-muted">
            结论：{{ item.resolutionNote }}
          </p>
        </div>
        <span class="hidden text-xs text-muted md:block">{{ kindLabel[item.kind] }}</span>
        <span class="hidden text-xs text-muted md:block">{{ statusLabel[item.status] }}</span>
        <div class="flex flex-wrap items-center gap-1 md:justify-end">
          <UTooltip
            v-if="canResolveCases && item.status === 'open'"
            text="接手处理"
          >
            <UButton
              icon="i-tabler-hand-click"
              aria-label="接手处理"
              size="xs"
              square
              :loading="acting === item.id"
              :disabled="!item.updatedAt"
              @click="resolve(item, 'reviewing')"
            />
          </UTooltip>
          <UButton
            v-else-if="canResolveCases && item.status === 'reviewing'"
            icon="i-tabler-pencil"
            label="填写结论"
            size="xs"
            variant="soft"
            @click="toggleResolution(item.id)"
          />
          <UTooltip v-if="item.imageId" text="查看关联图片">
            <UButton
              :to="`/images/${item.imagePublicId}`"
              target="_blank"
              color="neutral"
              variant="ghost"
              icon="i-tabler-photo"
              size="xs"
              square
              aria-label="查看关联图片"
            />
          </UTooltip>
        </div>
      </article>
      </section>
      <ManageEmpty
        v-else
        class="m-4 sm:m-5"
        icon="i-tabler-flag-off"
        title="当前队列为空"
        description="选择其他状态或类型可以查看已处理记录。"
      />

      <div class="border-t border-default p-3 sm:px-4">
        <CollectionFooter :page="page" :total="data.total" label="处理单分页" :size="pageSize" :total-pages="Math.max(1, Math.ceil((data.total) / (pageSize)))" :with-sidebar="false" :page-size-options="[20, 40, 60]" @update:page="setQuery({ page: $event })" @update:size="setQuery({ size: $event })" />
      </div>
    </AdminTabsPanel>
  </AdminPageTemplate>
</template>
