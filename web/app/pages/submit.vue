<script setup lang="ts">
import { AssetDraftNotice } from "@yueli/asset-nuxt/components";
import { FailureNotice } from "@yueli/ui/feedback/pattern";
import type { GallerySubmissionOptions } from "~/types/gallery";
import type { GallerySubmissionEditor } from "~/types/submission-editor";
import { GALLERY_UPLOAD_ACCEPT, GALLERY_UPLOAD_BATCH_LIMIT, GALLERY_UPLOAD_FORMAT_LABEL } from "~/utils/galleryUpload";
import { inferredGameCategory } from "~/utils/work-choices";
import { applyGallerySubmissionDefaults, mergeSubmissionFacets } from "~/utils/gallerySubmissionBatch";
import type { GalleryQueueItem } from "~/composables/useGallerySubmissionQueue";

const { loggedIn, login } = useAuth();
const { isAdministrator } = useGalleryMe();
const {
  queue, defaults, editingId, batch, running, adding, errors, counts, summary, draft,
  terminal, addFiles, rememberDefaults, removeItem, clearFinished, restartDraft, run: start,
} = useGallerySubmissionQueue();
const { data: options, error: optionsError, refresh: refreshOptions } = await useFetch<GallerySubmissionOptions>("/api/gallery/submission-options");
const submissionsOpen = computed(() => Boolean(options.value && (loggedIn.value
  ? isAdministrator.value || options.value.memberSubmissionsEnabled
  : options.value.guestSubmissionsEnabled)));
const dailyLimit = computed(() => loggedIn.value
  ? (isAdministrator.value ? options.value?.adminSubmissionDailyLimit : options.value?.memberSubmissionDailyLimit) ?? 0
  : options.value?.guestSubmissionDailyLimit ?? 0);
const batchLimit = computed(() => Math.min(GALLERY_UPLOAD_BATCH_LIMIT, dailyLimit.value,
  loggedIn.value ? GALLERY_UPLOAD_BATCH_LIMIT : options.value?.guestSubmissionHourlyLimit ?? 0));

const busy = computed(() => running.value || adding.value);
const heldUntil = computed(() => queue.value.some(item => item.status === "failed" && item.assetId)
  ? draft.expiresAt.value : undefined);
const fileInput = ref<HTMLInputElement>();
const focused = computed(() => queue.value.find(item => item.id === editingId.value));
const focusedModel = computed<GallerySubmissionEditor>({
  get: () => focused.value!,
  set: value => {
    if (focused.value) Object.assign(focused.value, value, { customized: true });
  },
});
const stageLabels = {
  prepare: "准备图片", draft: "准备草稿", init: "准备上传",
  transfer: "上传图片", finalize: "保存图片", submit: "投稿",
};
const statusLabels = { ready: "待提交", submitting: "提交中", completed: "已提交", duplicate: "已存在", failed: "失败" };
const now = ref(Date.now());
watch(running, (active, _, onCleanup) => {
  if (!active) return;
  const timer = setInterval(() => now.value = Date.now(), 1000);
  onCleanup(() => clearInterval(timer));
}, { immediate: true });

function itemStatus(item: GalleryQueueItem) {
  if (item.status !== "uploading") return statusLabels[item.status];
  if (item.assetId && item.stage !== "draft") return "等待提交";
  if (item.stage === "transfer") {
    return item.progress === 100 ? "等待确认" : `上传中 · ${item.progress}%`;
  }
  const seconds = Math.floor((now.value - item.stageStarted) / 1000);
  const label = stageLabels[item.stage];
  return seconds >= 1 ? `${label} · ${seconds} 秒` : label;
}

function valid(item: GalleryQueueItem) {
  return Boolean(item.title.trim() && item.primaryCategoryId && options.value?.facets.every(group => {
    const values = group.slug === "scene" ? item.sceneValueIds : item.facetValues[group.id] ?? [];
    return values.length >= group.minValues && values.length <= group.maxValues;
  }));
}
const validMetadata = computed(() => ({
  ready: queue.value.filter(item => item.status === "ready").every(valid),
  failed: queue.value.filter(item => item.status === "failed").every(valid),
}));

function chooseFiles(event: Event) {
  const input = event.target as HTMLInputElement;
  void addFiles([...(input.files ?? [])], batchLimit.value);
  input.value = "";
}

function drop(event: DragEvent) {
  void addFiles([...(event.dataTransfer?.files ?? [])], batchLimit.value);
}

const batchError = ref("");
watch(batch, () => { batchError.value = ""; });
watch(() => defaults.value.facetValues, () => { batchError.value = ""; }, { deep: true });
function applyDefaults() {
  if (!options.value) return;
  const updates = queue.value.filter(item => !terminal(item)).map(item => ({
    item, facets: mergeSubmissionFacets(item.facetValues, defaults.value.facetValues, options.value!.facets),
  }));
  const overflow = updates.find(update => !update.facets);
  if (overflow) {
    batchError.value = `「${overflow.item.title}」的游戏和角色合计超出上限，请减少选项后再应用。`;
    return;
  }
  batchError.value = "";
  const work = options.value.facets.find(group => group.slug === "work");
  const inferredCategory = work && inferredGameCategory(work.values, defaults.value.facetValues[work.id] ?? [], options.value.categories);
  for (const { item, facets } of updates) {
    applyGallerySubmissionDefaults(item, defaults.value);
    if (!item.primaryCategoryId && inferredCategory) item.primaryCategoryId = inferredCategory;
    item.facetValues = facets!;
  }
  rememberDefaults(inferredCategory || "");
  batch.value = false;
}

function run(status: "ready" | "failed") {
  if (!options.value || optionsError.value || !validMetadata.value[status] || !submissionsOpen.value) return;
  void start(status, options.value.facets);
}

useSeoMeta({title:"投稿图片 · 月离图库",robots:"noindex,follow"});
</script>
<template>
 <div class="submission-page">
  <header class="submission-heading">
    <h1>投稿图片</h1>
    <p v-if="!loggedIn && counts.completed && !counts.ready && !counts.failed && !busy" class="mt-2 text-xs text-muted">
      游客投稿仅限本浏览器管理。<button type="button" class="text-primary hover:underline" @click="void login()">登录并关联投稿</button>
    </p>
  </header>
  <UAlert v-if="optionsError" color="error" title="分类选项加载失败" class="mb-4"><template #actions><UButton label="重试" @click="refreshOptions()" /></template></UAlert>
  <UAlert v-else-if="options && !submissionsOpen" color="neutral" variant="soft"
    :title="loggedIn ? '暂未开放图片投稿' : '暂未开放游客投稿'"
    :actions="!loggedIn && options.memberSubmissionsEnabled ? [{ label: '登录', onClick: () => { void login() } }] : []" />
  <template v-if="submissionsOpen">
  <AssetDraftNotice v-if="draft.resetRequired.value" :reset-required="draft.resetRequired.value" :disabled="busy" @restart="restartDraft" />
  <p v-else-if="heldUntil && !running" class="submission-help">
    已上传的图片保留至 {{ new Date(heldUntil).toLocaleString("zh-CN") }}。请在本页重试，刷新会清空队列。
  </p>
  <div class="submission-workspace">
   <section class="submission-queue">
    <div class="submission-drop" @dragover.prevent @drop.prevent="drop"><UIcon name="i-tabler-photo-plus" /><div><p>可拖入图片</p><small>{{ GALLERY_UPLOAD_FORMAT_LABEL }} · 每批最多 {{ batchLimit }} 张 · 单张不超过 20 MiB<span> · 每 24 小时最多 {{ dailyLimit }} 张</span><span v-if="!loggedIn && options && options.guestSubmissionHourlyLimit < dailyLimit"> · 每小时最多 {{ options.guestSubmissionHourlyLimit }} 张</span></small></div><UButton label="选择图片" icon="i-tabler-folder-open" variant="outline" :disabled="busy||queue.length>=batchLimit" @click="fileInput?.click()" /><input ref="fileInput" type="file" multiple :accept="GALLERY_UPLOAD_ACCEPT" :disabled="busy" class="sr-only" aria-label="选择投稿图片" @change="chooseFiles" /></div>
    <UAlert v-if="errors.length" color="warning" title="部分文件没有加入" class="mt-4"><template #description><ul><li v-for="message in errors" :key="message">{{ message }}</li></ul></template></UAlert>
    <div v-if="queue.length" class="submission-queue-heading"><h2>文件队列 <span>· {{ queue.length }} 张</span></h2><div class="flex gap-2"><UButton v-if="!busy && (counts.completed || counts.duplicate)" label="清除已完成" color="neutral" variant="ghost" size="sm" @click="clearFinished" /><UButton v-if="counts.ready || counts.failed" label="批量设置" icon="i-tabler-adjustments-horizontal" color="neutral" variant="outline" size="sm" :disabled="busy||!queue.length" @click="void (batch = true)" /></div></div>
    <div v-if="queue.length" class="submission-cards"><article v-for="item in queue" :key="item.id" :class="{editing:editingId===item.id&&!batch, 'has-failure': item.status === 'failed' && item.failure}" class="submission-card"><button type="button" class="submission-card-select" :aria-label="`编辑图片：${item.title}`" @click="editingId=item.id;batch=false"><img :src="item.previewUrl" :alt="item.title" /><div class="submission-card-copy"><h3>{{ item.title }}</h3><p :class="{ active: item.status === 'uploading' || item.status === 'submitting' }">{{ itemStatus(item) }}</p></div></button><UButton icon="i-tabler-x" color="neutral" variant="ghost" :ui="{ base: 'size-8 justify-center p-0' }" :aria-label="`移除文件：${item.file.name}`" :disabled="busy" class="submission-remove" @click="removeItem(item.id)" />
     <FailureNotice v-if="item.failure && item.status === 'failed'" impact="elevated" class="mx-2 mb-2"
      :message="item.failure.message" :recovery="item.failure.recovery" :help-url="item.failure.solution?.helpUrl"
      :reference="item.failure.technical?.traceId || item.operationId" :code="item.failure.technical?.code"
      :stage="`${stageLabels[item.stage]}失败`" />
    </article></div>
   </section>
   <aside v-if="queue.length" class="submission-inspector">
    <div class="submission-inspector-heading">
     <h2>{{ batch ? '批量设置' : '图片信息' }}</h2>
     <UButton v-if="batch" label="返回逐张编辑" color="neutral" variant="ghost" size="xs" @click="batch = false" />
     <span v-else-if="focused">{{ queue.indexOf(focused) + 1 }} / {{ queue.length }}</span>
    </div>
    <p v-if="batch" class="submission-help">只替换已填写的项目。游戏和角色分别应用，留空保留各图原值。</p>
    <GallerySubmissionFields v-if="batch" v-model="defaults" :options="options" :disabled="busy" batch />
    <GallerySubmissionFields v-else-if="focused" :key="focused.id" v-model="focusedModel" :options="options" :disabled="busy || terminal(focused)" />
   </aside>
  </div>
  <footer class="submission-footer">
    <div role="status">
      <div v-if="queue.length || adding" class="flex flex-wrap items-baseline gap-x-3">
        <p>{{ summary }}</p>
        <NuxtLink v-if="(counts.completed || counts.failed || counts.duplicate) && !running" to="/submissions" class="text-xs text-primary hover:underline">查看我的投稿</NuxtLink>
      </div>
      <small v-if="batch && batchError" role="alert" class="!text-error">{{ batchError }}</small>
      <small v-else-if="batch">应用后可逐张检查再提交。</small>
      <small v-else-if="busy">可以在站内看图，请先别关闭或刷新。</small>
      <small v-else-if="!validMetadata.ready || !validMetadata.failed">请补全标题、分类和必填项。</small>
      <small v-else-if="counts.ready || counts.failed">刷新或关闭会丢失未提交的内容。</small>
      <small v-else-if="counts.completed">可以关闭页面，预览会在后台生成。</small>
      <small v-else-if="counts.duplicate">已有投稿记录，无需重复提交。</small>
    </div>
    <div class="submission-submit-actions">
      <UButton v-if="batch" label="应用到待提交图片" :disabled="busy || Boolean(optionsError)" @click="applyDefaults" />
      <UButton v-else-if="running" label="正在投稿" loading />
      <template v-else>
        <UButton v-if="counts.failed" :label="`重试 ${counts.failed} 张`" color="neutral" variant="outline" :disabled="adding || draft.resetRequired.value || !validMetadata.failed || Boolean(optionsError)" @click="run('failed')" />
        <UButton v-if="counts.ready || !queue.length" :label="counts.ready ? `提交 ${counts.ready} 张` : '提交'" icon="i-tabler-upload" :disabled="adding || !counts.ready || !validMetadata.ready || Boolean(optionsError)" @click="run('ready')" />
        <UButton v-if="queue.length && !counts.failed && !counts.ready" label="继续投稿" icon="i-tabler-plus" :disabled="adding" @click="clearFinished(); fileInput?.click()" />
      </template>
    </div>
  </footer>
  </template>
 </div>
</template>
<style scoped>
.submission-page{padding-bottom:5rem}.submission-heading{margin-bottom:1.3rem}.submission-heading h1{font-size:1.45rem;font-weight:650}.submission-workspace{display:grid;grid-template-columns:minmax(0,1fr);gap:1.2rem;align-items:start}.submission-queue{min-width:0}.submission-drop{display:flex;align-items:center;justify-content:center;gap:1rem;padding:1.7rem 1rem;border:1px dashed var(--gallery-line);border-radius:.5rem;background:var(--gallery-panel)}.submission-drop>.iconify{font-size:2rem;color:var(--gallery-muted);flex-shrink:0}.submission-drop p{font-size:.8rem}.submission-drop small{display:block;font-size:.61rem;color:var(--gallery-muted);margin-top:.35rem}.submission-queue-heading{display:flex;justify-content:space-between;align-items:center;margin:1.3rem 0 1rem}.submission-queue-heading h2{font-size:.9rem;font-weight:600}.submission-queue-heading h2 span{color:var(--gallery-muted);font-weight:400}.submission-cards{display:grid;grid-template-columns:repeat(auto-fill,minmax(13.5rem,1fr));gap:.6rem;align-items:start}.submission-card{position:relative;overflow:hidden;border:1px solid var(--gallery-line);border-radius:.45rem;background:var(--gallery-panel)}.submission-card.editing{border-color:var(--gallery-accent)}.submission-card-select{display:block;text-align:left;width:100%}.submission-card-select img{display:block;width:100%;aspect-ratio:3/4;object-fit:contain;background:var(--gallery-viewer-canvas)}.submission-card-copy{padding:.65rem}.submission-card-copy h3{font-size:.72rem;overflow:hidden;text-overflow:ellipsis;white-space:nowrap}.submission-card-copy p{font-size:.65rem;color:var(--gallery-muted);margin-top:.3rem}.submission-remove{position:absolute;inset-block-start:.25rem;inset-inline-end:.25rem;background:var(--gallery-panel-strong)}.submission-inspector{position:sticky;top:5rem;max-height:calc(100dvh - 11rem);overflow:auto;scrollbar-width:thin;padding:1rem;background:var(--gallery-panel);border:1px solid var(--gallery-line);border-radius:.5rem}.submission-inspector-heading{display:flex;align-items:center;justify-content:space-between;margin-bottom:1rem}.submission-inspector-heading h2{font-size:.95rem;font-weight:600}.submission-inspector-heading>span,.submission-help{font-size:.7rem;color:var(--gallery-muted)}.submission-help{line-height:1.7;margin-bottom:1rem}.submission-footer{position:fixed;bottom:var(--yueli-mobile-bottom-space,0px);left:0;right:0;z-index:28;display:flex;justify-content:space-between;align-items:center;gap:1rem;padding:1rem var(--gallery-inset);background:var(--gallery-canvas);border-top:1px solid var(--gallery-line)}.submission-footer p{font-size:.73rem;color:var(--gallery-muted)}.submission-footer small{display:block;font-size:.65rem;margin-top:.35rem;color:var(--gallery-accent)}.submission-footer button{cursor:pointer}.submission-submit-actions{display:flex;gap:.5rem;flex-shrink:0}
.submission-card-copy p.active { color:var(--gallery-accent); }
.submission-footer > div:first-child { min-width:0; }
@media (min-width:701px) {
  .submission-workspace:has(> .submission-inspector) { grid-template-columns:minmax(0,1fr) var(--submission-inspector-width,23rem); }
  .submission-drop { min-height:14rem; }
  .submission-workspace:has(> .submission-inspector) .submission-drop { min-height:8rem; }
  .submission-card-select { display:flex; align-items:center; gap:.75rem; padding:.5rem 2.25rem .5rem .5rem; }
  .submission-card-select img { flex-shrink:0; width:3.75rem; height:3.75rem; aspect-ratio:1; border-radius:.25rem; }
  .submission-card-copy { min-width:0; padding:0; }
}
@media (min-width: 701px) and (max-width: 1250px) {
  .submission-workspace { --submission-inspector-width: 20rem; }
  .submission-cards { grid-template-columns: repeat(2, minmax(0, 1fr)); }
}
@media (max-width: 1250px) {
  .submission-drop { flex-wrap: wrap; }
}
@media (max-width: 900px) {
  .submission-footer { padding: .75rem var(--gallery-gutter); }
  .submission-footer p { font-size: .65rem; }
}
@media (max-width: 700px) {
  .submission-workspace:has(.submission-cards) .submission-drop { padding: .8rem; gap: .5rem; }
  .submission-queue-heading { margin: .9rem 0 .65rem; }
  .submission-cards { grid-template-columns: repeat(3, minmax(0, 1fr)); gap: .45rem; }
  .submission-card-select img { height: clamp(3.25rem, 18vw, 5.25rem); aspect-ratio: auto; }
  .submission-card-copy { padding: .35rem .45rem; }
  .submission-card-copy p { margin-top: .15rem; }
  .submission-card.has-failure { grid-column: 1 / -1; }
  .submission-card.has-failure .submission-card-select { display: flex; align-items: center; gap: .5rem; padding: .35rem 2.25rem .35rem .35rem; }
  .submission-card.has-failure .submission-card-select img { width: 3.25rem; height: 3.25rem; flex-shrink: 0; }
  .submission-inspector { position: static; max-height: none; }
  .submission-footer { align-items: center; gap: .5rem; }
  .submission-footer p, .submission-footer small { font-size: .68rem; }
  .submission-submit-actions { max-width: 50%; flex-wrap: wrap; justify-content: flex-end; }
}
</style>
