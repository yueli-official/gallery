<script setup lang="ts">
import {AssetDraftNotice} from '@yueli/asset-nuxt/components';
import { createBrowserUUID } from "@yueli/nuxt-runtime/runtime";
import { FailureNotice } from "@yueli/ui/feedback/pattern";
import type { SolutionSnapshot } from "@yueli/http-runtime";
import type { GallerySubmission, GallerySubmissionOptions } from "~/types/gallery";
import type { GallerySubmissionEditor } from "~/types/submission-editor";
import { GALLERY_UPLOAD_ACCEPT, GALLERY_UPLOAD_BATCH_LIMIT, GALLERY_UPLOAD_FORMAT_LABEL, galleryUploadAnimationError, galleryUploadFileError } from "~/utils/galleryUpload";
import { applyGallerySubmissionDefaults } from "~/utils/gallerySubmissionBatch";
import { gallerySubmissionFailure } from "~/utils/gallerySubmissionFailure";
import { galleryDraftKey } from "~/utils/clientId";
import type { GalleryUploadStage } from "~/composables/useGalleryAssetUpload";
type QueueStatus = "ready" | "uploading" | "submitting" | "completed" | "duplicate" | "failed";
type SubmissionStage = GalleryUploadStage | "submit";
interface QueueItem extends GallerySubmissionEditor { id:string; file:File; previewUrl:string; customized:boolean; status:QueueStatus;progress:number;failure:ReturnType<typeof gallerySubmissionFailure> | null;assetId:string;operationId?:string;failureStage?:SubmissionStage;submission?:GallerySubmission }
const { loggedIn, login } = useAuth();
const { isAdministrator } = useGalleryMe();
const { call } = useGalleryApi();
const { upload,draft } = useGalleryAssetUpload('gallery-submission-queue');
const { data: guidance, refresh: refreshGuidance } = useLazyFetch<SolutionSnapshot>("/api/gallery/diagnostic-guidance", { server: false });
const build = useRuntimeConfig().public.diagnosticsBuild;
const { data: options, error: optionsError, refresh: refreshOptions } = await useFetch<GallerySubmissionOptions>("/api/gallery/submission-options");
const submissionsOpen = computed(() => Boolean(options.value && (loggedIn.value
  ? isAdministrator.value || options.value.memberSubmissionsEnabled
  : options.value.guestSubmissionsEnabled)));
const dailyLimit = computed(() => loggedIn.value
  ? (isAdministrator.value ? options.value?.adminSubmissionDailyLimit : options.value?.memberSubmissionDailyLimit) ?? 0
  : options.value?.guestSubmissionDailyLimit ?? 0);
const batchLimit = computed(() => Math.min(GALLERY_UPLOAD_BATCH_LIMIT, dailyLimit.value,
  loggedIn.value ? GALLERY_UPLOAD_BATCH_LIMIT : options.value?.guestSubmissionHourlyLimit ?? 0));
const queue = ref<QueueItem[]>([]);
const defaults = ref<GallerySubmissionEditor>({ title:"",description:"",sourceUrl:"",primaryCategoryId:"",sceneValueIds:[],tags:"",facetValues:{} });
const editingId = ref("");
const batch = ref(false);
const running = ref(false);
const errors = ref<string[]>([]);
const fileInput = ref<HTMLInputElement>();
const focused = computed(() => queue.value.find(item => item.id === editingId.value));
const focusedModel = computed<GallerySubmissionEditor>({ get: () => focused.value!, set: value => {if (focused.value) Object.assign(focused.value,value,{customized:true});} });
const counts = computed(() => ({ ready:queue.value.filter(item=>item.status==='ready').length,failed:queue.value.filter(item=>item.status==='failed').length,completed:queue.value.filter(item=>item.status==='completed').length }));
const statusLabels:Record<QueueStatus,string>={ready:"待提交",uploading:"上传中",submitting:"提交中",completed:"已提交",duplicate:"已存在",failed:"失败"};
const stageLabels: Record<SubmissionStage, string> = { prepare:"准备图片", draft:"准备草稿", init:"初始化上传", transfer:"传输图片", finalize:"处理图片", submit:"提交审核" };
function terminal(item:QueueItem){return item.status==='completed'||item.status==='duplicate';}
function valid(item:QueueItem){return Boolean(item.title.trim() && item.primaryCategoryId) && Boolean(options.value) && options.value!.facets.every(group=>{const n=(group.slug==='scene'?item.sceneValueIds:item.facetValues[group.id]||[]).length;return n>=group.minValues && n<=group.maxValues;});}
const validMetadata = computed(() => queue.value.filter(item=>!terminal(item)).every(valid));
async function addFiles(files:File[]) {
 if(running.value)return;errors.value=[];
 const capacity=batchLimit.value-queue.value.length;
 if(files.length>capacity)errors.value.push(`每批最多 ${batchLimit.value} 张，本次只加入前 ${Math.max(0,capacity)} 张。`);
 for(const file of files.slice(0,Math.max(0,capacity))) {
  if(queue.value.some(item=>item.file.name===file.name&&item.file.size===file.size&&item.file.lastModified===file.lastModified))continue;
  const failure=galleryUploadFileError(file)||await galleryUploadAnimationError(file);
  if(failure){errors.value.push(`${file.name}：${failure}`);continue;}
  const item:QueueItem={...JSON.parse(JSON.stringify(defaults.value)),id:galleryDraftKey(),title:defaults.value.title.trim()||file.name.replace(/\.[^.]+$/,""),file,previewUrl:URL.createObjectURL(file),customized:false,status:"ready",progress:0,failure:null,assetId:""};
  queue.value.push(item);if(!editingId.value)editingId.value=item.id;
 }
}
async function chooseFiles(event:Event){const input=event.target as HTMLInputElement;await addFiles([...(input.files||[])]);input.value="";}
function drop(event:DragEvent){void addFiles([...(event.dataTransfer?.files||[])]);}
function removeItem(id:string){const index=queue.value.findIndex(item=>item.id===id);if(index<0||running.value)return;URL.revokeObjectURL(queue.value[index]!.previewUrl);queue.value.splice(index,1);if(editingId.value===id)editingId.value=queue.value[0]?.id||"";}
function applyDefaults(){for(const item of queue.value){if(terminal(item))continue;applyGallerySubmissionDefaults(item,defaults.value);item.facetValues=JSON.parse(JSON.stringify(defaults.value.facetValues));}batch.value=false;}
function body(item:QueueItem){const title=item.title.trim();return {assetId:item.assetId,title,description:item.description.trim(),sourceUrl:item.sourceUrl.trim(),altText:title,categoryIds:[item.primaryCategoryId],primaryCategoryId:item.primaryCategoryId,tags:item.tags.split(/[,，]/).map(value=>value.trim()).filter(Boolean),facets:(options.value?.facets||[]).map(group=>({facetId:group.id,valueIds:group.slug==='scene'?item.sceneValueIds:item.facetValues[group.id]||[]})).filter(group=>group.valueIds.length)};}
function observe(item: QueueItem, stage: GalleryUploadStage | "submit", status: 200 | 400) {
 const failure = status === 400 ? item.failure : null;
 void $fetch("/api/gallery/submission-observation", {
  method: "POST", retry: 0, timeout: 1500,
  body: {
   operationId: item.operationId, stage, status, traceId: failure?.technical?.traceId,
   code: failure?.technical?.code, solutionId: failure?.solution?.id, solutionRevision: failure?.solution?.revision,
  },
 }).catch(() => undefined);
}
async function run(status:'ready'|'failed'){
 if(running.value||!validMetadata.value||!submissionsOpen.value)return;running.value=true;
 const currentGuidance = refreshGuidance();
 try {for(const item of queue.value.filter(item=>item.status===status)){
  item.failure=null;
  const operationId = item.operationId ??= createBrowserUUID().replaceAll("-", "");
  let stage: SubmissionStage = "prepare";
  try {
   if(!item.assetId){item.status="uploading";item.assetId=(await upload(item.file,value=>item.progress=value,{ operationId, setStage: value => {
    stage = value;
    if (value === "init") observe(item, "prepare", 200);
   } })).id;}
   stage="submit";
   item.status="submitting";item.submission=(await call<{submission:GallerySubmission}>("/submissions",{method:"POST",body:body(item),operationId})).submission;item.status="completed";item.progress=100;
  }catch(reason){
   await currentGuidance;
   const failure=gallerySubmissionFailure(reason,item.status==='uploading'?"upload":"submission",
    guidance.value ? { snapshot: guidance.value, locale: "zh-CN", context: { site: "gallery", stage, build } } : undefined);
   item.status=failure.kind==='already-submitted'?"duplicate":"failed";
   item.failure=failure;
   if (item.status === "failed") {
    item.failureStage = stage;
    observe(item, stage, 400);
   }
  }
 }}finally{running.value=false;}
}
onBeforeUnmount(()=>queue.value.forEach(item=>URL.revokeObjectURL(item.previewUrl)));
useSeoMeta({title:"投稿图片 · 月离图库",robots:"noindex,follow"});
</script>
<template>
 <div class="submission-page">
  <header class="submission-heading"><h1>投稿图片</h1></header>
  <UAlert v-if="optionsError" color="error" title="分类选项加载失败" class="mb-4"><template #actions><UButton label="重试" @click="refreshOptions()" /></template></UAlert>
  <UAlert v-else-if="options && !submissionsOpen" color="neutral" variant="soft"
    :title="loggedIn ? '暂未开放图片投稿' : '暂未开放游客投稿'"
    :actions="!loggedIn && options.memberSubmissionsEnabled ? [{ label: '登录', onClick: () => { void login() } }] : []" />
  <template v-if="submissionsOpen">
  <AssetDraftNotice :expires-at="draft.expiresAt.value" :reset-required="draft.resetRequired.value" :disabled="running" @restart="draft.restart" />
  <div class="submission-workspace">
   <section class="submission-queue">
    <div class="submission-drop" @dragover.prevent @drop.prevent="drop"><UIcon name="i-tabler-photo-plus" /><div><p>可拖入图片</p><small>{{ GALLERY_UPLOAD_FORMAT_LABEL }} · 每批最多 {{ batchLimit }} 张 · 单张不超过 20 MiB<span> · 每 24 小时最多 {{ dailyLimit }} 张</span><span v-if="!loggedIn && options && options.guestSubmissionHourlyLimit < dailyLimit"> · 每小时最多 {{ options.guestSubmissionHourlyLimit }} 张</span></small></div><UButton label="选择图片" icon="i-tabler-folder-open" variant="outline" :disabled="running||queue.length>=batchLimit" @click="fileInput?.click()" /><input ref="fileInput" type="file" multiple :accept="GALLERY_UPLOAD_ACCEPT" :disabled="running" class="sr-only" aria-label="选择投稿图片" @change="chooseFiles" /></div>
    <UAlert v-if="errors.length" color="warning" title="部分文件没有加入" class="mt-4"><template #description><ul><li v-for="message in errors" :key="message">{{ message }}</li></ul></template></UAlert>
    <div v-if="queue.length" class="submission-queue-heading"><h2>文件队列 <span>· {{ queue.length }} 张</span></h2><UButton label="批量设置" icon="i-tabler-adjustments-horizontal" color="neutral" variant="outline" size="sm" :disabled="running||!queue.length" @click="void (batch = true)" /></div>
    <div v-if="queue.length" class="submission-cards"><article v-for="item in queue" :key="item.id" :class="{editing:editingId===item.id&&!batch, 'has-failure': item.status === 'failed' && item.failure}" class="submission-card"><button type="button" class="submission-card-select" :aria-label="`编辑图片：${item.title}`" @click="editingId=item.id;batch=false"><img :src="item.previewUrl" :alt="item.title" /><div class="submission-card-copy"><h3>{{ item.title }}</h3><p>{{ statusLabels[item.status] }}<span v-if="item.status==='uploading'"> · {{ item.progress }}%</span></p></div></button><UButton icon="i-tabler-x" color="neutral" variant="ghost" :ui="{ base: 'size-8 justify-center p-0' }" :aria-label="`移除文件：${item.file.name}`" :disabled="running" class="submission-remove" @click="removeItem(item.id)" />
     <FailureNotice v-if="item.failure && item.status === 'failed'" impact="elevated" class="mx-2 mb-2"
      :message="item.failure.message" :recovery="item.failure.recovery" :help-url="item.failure.solution?.helpUrl"
      :reference="item.failure.technical?.traceId || item.operationId" :code="item.failure.technical?.code"
      :stage="item.failureStage ? stageLabels[item.failureStage] : undefined" />
     <p v-else-if="item.failure" class="submission-error" role="status">{{ item.failure.message }}</p>
    </article></div>
   </section>
   <aside v-if="queue.length" class="submission-inspector"><div class="submission-inspector-heading"><h2>{{ batch ? '批量设置' : '图片信息' }}</h2><UButton v-if="batch" label="返回逐张编辑" color="neutral" variant="ghost" size="xs" @click="void (batch=false)" /><span v-else-if="focused">{{ queue.indexOf(focused)+1 }} / {{ queue.length }}</span></div><p v-if="batch" class="submission-help">批量设置会覆盖待提交图片的对应字段。</p><GallerySubmissionFields v-if="batch" v-model="defaults" :options="options" :disabled="running" batch /><GallerySubmissionFields v-else-if="focused" v-model="focusedModel" :options="options" :disabled="running||terminal(focused)" /><UButton v-if="batch" label="应用到待提交图片" variant="outline" block class="mt-4" :disabled="running" @click="applyDefaults" /></aside>
  </div>
  <footer class="submission-footer"><div><p v-if="counts.completed">{{ counts.completed }} 张已提交<span v-if="counts.failed">，{{ counts.failed }} 张可重试</span></p><NuxtLink v-if="counts.completed" to="/submissions" class="text-xs text-primary hover:underline">查看我的投稿</NuxtLink><small v-if="queue.length&&!validMetadata">请为待提交图片填写标题、分类和必填维度。</small><small v-else-if="!loggedIn && queue.length">游客投稿可在此浏览器管理。<button type="button" class="underline" @click="void login()">登录并关联投稿</button></small></div><div class="submission-submit-actions"><UButton v-if="counts.failed" label="重试失败项目" color="neutral" variant="outline" :loading="running" :disabled="!validMetadata" @click="run('failed')" /><UButton :label="running ? '正在提交' : counts.ready ? `提交 ${counts.ready} 张` : '提交'" icon="i-tabler-upload" :loading="running" :disabled="!counts.ready||!validMetadata||Boolean(optionsError)" @click="run('ready')" /></div></footer>
  </template>
 </div>
</template>
<style scoped>
.submission-page{padding-bottom:5rem}.submission-heading{margin-bottom:1.3rem}.submission-heading h1{font-size:1.45rem;font-weight:650}.submission-workspace{display:grid;grid-template-columns:minmax(0,1fr);gap:1.2rem;align-items:start}.submission-queue{min-width:0}.submission-drop{display:flex;align-items:center;justify-content:center;gap:1rem;padding:1.7rem 1rem;border:1px dashed var(--gallery-line);border-radius:.5rem;background:var(--gallery-panel)}.submission-drop>.iconify{font-size:2rem;color:var(--gallery-muted);flex-shrink:0}.submission-drop p{font-size:.8rem}.submission-drop small{display:block;font-size:.61rem;color:var(--gallery-muted);margin-top:.35rem}.submission-queue-heading{display:flex;justify-content:space-between;align-items:center;margin:1.3rem 0 1rem}.submission-queue-heading h2{font-size:.9rem;font-weight:600}.submission-queue-heading h2 span{color:var(--gallery-muted);font-weight:400}.submission-cards{display:grid;grid-template-columns:repeat(auto-fill,minmax(13.5rem,1fr));gap:.6rem;align-items:start}.submission-card{position:relative;overflow:hidden;border:1px solid var(--gallery-line);border-radius:.45rem;background:var(--gallery-panel)}.submission-card.editing{border-color:var(--gallery-accent)}.submission-card-select{display:block;text-align:left;width:100%}.submission-card-select img{display:block;width:100%;aspect-ratio:3/4;object-fit:contain;background:var(--gallery-viewer-canvas)}.submission-card-copy{padding:.65rem}.submission-card-copy h3{font-size:.72rem;overflow:hidden;text-overflow:ellipsis;white-space:nowrap}.submission-card-copy p{font-size:.65rem;color:var(--gallery-muted);margin-top:.3rem}.submission-remove{position:absolute;inset-block-start:.25rem;inset-inline-end:.25rem;background:var(--gallery-panel-strong)}.submission-error{font-size:.7rem;padding:0 .65rem .65rem;color:var(--ui-error)}.submission-inspector{position:sticky;top:5rem;max-height:calc(100dvh - 11rem);overflow:auto;scrollbar-width:thin;padding:1rem;background:var(--gallery-panel);border:1px solid var(--gallery-line);border-radius:.5rem}.submission-inspector-heading{display:flex;align-items:center;justify-content:space-between;margin-bottom:1rem}.submission-inspector-heading h2{font-size:.95rem;font-weight:600}.submission-inspector-heading>span,.submission-help{font-size:.7rem;color:var(--gallery-muted)}.submission-help{line-height:1.7;margin-bottom:1rem}.submission-footer{position:fixed;bottom:var(--yueli-mobile-bottom-space,0px);left:12.5rem;right:0;z-index:28;display:flex;justify-content:space-between;align-items:center;gap:1rem;padding:1rem max(1.25rem,calc((100% - 12.5rem - var(--gallery-content-max))/2 + 1.25rem));background:var(--gallery-canvas);border-top:1px solid var(--gallery-line)}.submission-footer p{font-size:.73rem;color:var(--gallery-muted)}.submission-footer small{display:block;font-size:.65rem;margin-top:.35rem;color:var(--gallery-accent)}.submission-footer button{cursor:pointer}.submission-submit-actions{display:flex;gap:.5rem;flex-shrink:0}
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
  .submission-footer { left: 0; padding: .75rem; }
  .submission-footer p { font-size: .65rem; }
}
@media (max-width: 700px) {
  .submission-workspace:has(.submission-cards) .submission-drop { padding: .8rem; gap: .5rem; }
  .submission-queue-heading { margin: .9rem 0 .65rem; }
  .submission-cards { grid-template-columns: repeat(3, minmax(0, 1fr)); gap: .45rem; }
  .submission-card-select img { height: clamp(3.25rem, 18vw, 5.25rem); aspect-ratio: auto; }
  .submission-card-copy { padding: .35rem .45rem; }
  .submission-card-copy p { margin-top: .15rem; }
  .submission-error { overflow-wrap: anywhere; }
  .submission-card.has-failure { grid-column: 1 / -1; }
  .submission-card.has-failure .submission-card-select { display: flex; align-items: center; gap: .5rem; padding: .35rem 2.25rem .35rem .35rem; }
  .submission-card.has-failure .submission-card-select img { width: 3.25rem; height: 3.25rem; flex-shrink: 0; }
  .submission-inspector { position: static; max-height: none; }
  .submission-footer { align-items: flex-start; }
  .submission-footer > div:first-child { max-width: 48%; }
  .submission-footer p, .submission-footer small { font-size: .58rem; }
  .submission-submit-actions { flex-wrap: wrap; justify-content: flex-end; }
}
</style>
