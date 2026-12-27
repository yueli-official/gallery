<script setup lang="ts">
import type {
  GalleryImage,
  GalleryImageCard,
  GalleryRelatedImage,
} from "~/types/gallery";
import { assignedWorkValues, workKind } from "~/utils/work-choices";
import type { ViewerNavigationSession } from "~/utils/viewerSequence";

const props = withDefaults(
  defineProps<{
    image?: GalleryImage;
    status?: "idle" | "pending" | "success" | "error";
    errorStatus?: number;
    previous?: GalleryImageCard;
    next?: GalleryImageCard;
    related?: GalleryRelatedImage[];
    relatedPending?: boolean;
    returnTitle?: string;
  }>(),
  {
    status: "idle",
    related: () => [],
    relatedPending: false,
  },
);
const emit = defineEmits<{
  close: [];
  retry: [];
  navigate: [imageId: string];
  explore: [session: ViewerNavigationSession, target: GalleryImageCard, fromRelated?: boolean];
}>();

const missing = computed(() => props.errorStatus === 404 || props.errorStatus === 410);
const image = computed(() => props.image);
const infoOpen = ref(false);
const reportOpen = ref(false);
const contributionOpen = ref(false);
const zoom = ref<number | null>(null);
const fullscreen = ref(false);
const quiet = ref(false);
const fullscreenSupported = ref(false);
const viewerElement = ref<HTMLElement>();
const viewportElement = ref<HTMLElement>();
const viewport = ref({ width: 0, height: 0 });
const pan = ref({ x: 0, y: 0 });
const drag = ref<{ id: number; x: number; y: number; panX: number; panY: number; panning: boolean }>();
const viewerError = ref("");
let qualifiedViewTimer: ReturnType<typeof setTimeout> | undefined;
const { favoritePending, toggleFavorite, shareImage, track } =
  useGalleryImageActions(image);

const fitScale = computed(() => {
  if (!image.value || !viewport.value.width || !viewport.value.height) return 1;
  return Math.min(viewport.value.width / image.value.width, viewport.value.height / image.value.height, 1);
});
const imageScale = computed(() => zoom.value ?? fitScale.value);
const zoomPercent = computed(() => Math.round(imageScale.value * 100));
const canZoomOut = computed(() => imageScale.value > .01);
const canZoomIn = computed(() => imageScale.value < 4);
const canPan = computed(() => zoom.value !== null && image.value &&
  zoom.value > Math.min(viewport.value.width / image.value.width, viewport.value.height / image.value.height));
const viewerLabel = computed(() =>
  props.image ? `图片详情：${props.image.title}` : "图片详情",
);
// Fit inside the canvas from the first paint, including while a new source
// decodes. Only explicit zoom needs a box larger than the viewport.
const mediaStyle = computed(() => zoom.value === null ? { maxWidth: "100%", maxHeight: "100%" } : {
  width: `${(image.value?.width || 0) * imageScale.value}px`,
  height: `${(image.value?.height || 0) * imageScale.value}px`,
  transform: `translate3d(${pan.value.x}px, ${pan.value.y}px, 0)`,
});

function clampPan(x = pan.value.x, y = pan.value.y): void {
  const maxX = Math.max(0, ((image.value?.width || 0) * imageScale.value - viewport.value.width) / 2);
  const maxY = Math.max(0, ((image.value?.height || 0) * imageScale.value - viewport.value.height) / 2);
  pan.value = { x: Math.max(-maxX, Math.min(maxX, x)), y: Math.max(-maxY, Math.min(maxY, y)) };
}

watch(viewportElement, (element, _, onCleanup) => {
  if (!import.meta.client || !element) return;
  const observer = new ResizeObserver(([entry]) => {
    if (!entry) return;
    viewport.value = { width: entry.contentRect.width, height: entry.contentRect.height };
    clampPan();
  });
  observer.observe(element);
  onCleanup(() => observer.disconnect());
}, { flush: "post" });

function resetMedia(): void {
  zoom.value = null;
  pan.value = { x: 0, y: 0 };
}

function changeZoom(delta: number): void {
  const scale = imageScale.value;
  // Small fit scales need smaller steps. Zooming back through fit should
  // restore automatic sizing, including when the device rotates.
  const next = delta > 0 ? Math.min(scale + delta, scale * 1.5) : Math.max(scale + delta, scale / 1.5);
  const fit = fitScale.value;
  if ((scale > fit && next <= fit) || (scale < fit && next >= fit)) resetMedia();
  else setZoom(next);
}

function setZoom(value: number): void {
  zoom.value = Math.min(4, Math.max(.01, value));
  clampPan();
}

function onZoomInput(event: Event): void {
  setZoom(Number((event.target as HTMLInputElement).value) / 100);
}

async function toggleFullscreen(): Promise<void> {
  if (!import.meta.client || !viewerElement.value) return;
  viewerError.value = "";
  try {
    if (document.fullscreenElement === viewerElement.value) await document.exitFullscreen();
    else await viewerElement.value.requestFullscreen();
  } catch { viewerError.value = "暂时无法切换全屏，请重试。"; }
}

function onFullscreenChange(): void {
  fullscreen.value = document.fullscreenElement === viewerElement.value;
  quiet.value = false;
}

function toggleQuiet() {
  quiet.value = !quiet.value;
  viewportElement.value?.focus({ preventScroll: true });
}

function navigate(target?: GalleryImageCard): void {
  if (!target || changing.value) return;
  emit("navigate", target.id);
}

function openRelated(target: GalleryImageCard) {
  if (changing.value) return;
  emit("explore", galleryGroup("相关图片", props.related.slice(0, 8), target.id), target, true);
}

function share(): void {
  if (!props.image || !import.meta.client) return;
  const url = new URL(
    `/images/${encodeURIComponent(props.image.publicId)}`,
    window.location.origin,
  ).href;
  void shareImage(url);
}

function onKeydown(event: KeyboardEvent): void {
  if (event.defaultPrevented || (event.target instanceof Element && event.target.closest("input,textarea,select,[contenteditable=true],[role=menu],[role=dialog]"))) return;
  if (infoOpen.value || reportOpen.value || contributionOpen.value) return;
  if (quiet.value && event.key === "Escape") {
    event.preventDefault();
    quiet.value = false;
  } else if (event.key === "Escape" && !fullscreen.value) {
    event.preventDefault();
    emit("close");
  } else if (event.key === "ArrowLeft" && props.previous) {
    event.preventDefault();
    navigate(props.previous);
  } else if (event.key === "ArrowRight" && props.next) {
    event.preventDefault();
    navigate(props.next);
  } else if ((event.key === "+" || event.key === "=") && canZoomIn.value) {
    event.preventDefault();
    changeZoom(0.25);
  } else if (event.key === "-" && canZoomOut.value) {
    event.preventDefault();
    changeZoom(-0.25);
  } else if (event.key === "0") {
    event.preventDefault();
    resetMedia();
  }
}

function onPointerDown(event: PointerEvent): void {
  if (event.button !== 0 || !event.isPrimary) return;
  drag.value = { id: event.pointerId, x: event.clientX, y: event.clientY, panX: pan.value.x, panY: pan.value.y, panning: Boolean(canPan.value) };
  if (canPan.value) {
    event.preventDefault();
    viewportElement.value?.setPointerCapture(event.pointerId);
  }
}

function onPointerMove(event: PointerEvent): void {
  const start = drag.value;
  if (!start?.panning || start.id !== event.pointerId) return;
  clampPan(start.panX + event.clientX - start.x, start.panY + event.clientY - start.y);
}

function onPointerUp(event: PointerEvent): void {
  const start = drag.value;
  if (!start || start.id !== event.pointerId) return;
  drag.value = undefined;
  if (viewportElement.value?.hasPointerCapture(event.pointerId)) viewportElement.value.releasePointerCapture(event.pointerId);
  const deltaX = event.clientX - start.x;
  const deltaY = event.clientY - start.y;
  if (Math.hypot(deltaX, deltaY) < 7) {
    toggleQuiet();
    return;
  }
  if (start.panning || (event.pointerType === "mouse" && !quiet.value)) return;
  if (Math.abs(deltaX) < 70 || Math.abs(deltaX) < Math.abs(deltaY) * 1.25)
    return;
  navigate(deltaX > 0 ? props.previous : props.next);
}

function onWheel(event: WheelEvent): void {
  if (event.ctrlKey || event.metaKey) {
    event.preventDefault();
    changeZoom(event.deltaY < 0 ? .1 : -.1);
  } else if (canPan.value) {
    event.preventDefault();
    clampPan(pan.value.x - event.deltaX, pan.value.y - event.deltaY);
  }
}

function beginQualifiedView(): void {
  if (qualifiedViewTimer) clearTimeout(qualifiedViewTimer);
  if (!props.image) return;
  qualifiedViewTimer = setTimeout(() => void track("qualified_view"), 2200);
}

watch(
  () => props.image?.id,
  () => {
    resetMedia();
    infoOpen.value = false;
    drag.value = undefined;
    beginQualifiedView();
  },
);

onMounted(() => {
  window.addEventListener("keydown", onKeydown);
  document.addEventListener("fullscreenchange", onFullscreenChange);
  fullscreenSupported.value = Boolean(document.fullscreenEnabled && document.documentElement.requestFullscreen);
  onFullscreenChange();
  beginQualifiedView();
});
onBeforeUnmount(() => {
  window.removeEventListener("keydown", onKeydown);
  document.removeEventListener("fullscreenchange", onFullscreenChange);
  if (qualifiedViewTimer) clearTimeout(qualifiedViewTimer);
});

const router = useRouter();
const { data: classificationOptions } = await useFetch<import("~/types/gallery").GallerySubmissionOptions>("/api/gallery/submission-options");
const assignedGroups = computed(() => (classificationOptions.value?.facets ?? []).map(group => {
  const ids = image.value?.facets.filter(item => item.facetId === group.id).map(item => item.valueId) ?? [];
  const values = group.slug === "work" ? assignedWorkValues(group.values, ids) : group.values.filter(node => ids.includes(node.id));
  return { group, values };
}).filter(item => item.values.length));
const category = computed(() => classificationOptions.value?.categories.find(node => node.slug === image.value?.primaryCategorySlug));
const relatedBrowse = computed(() => {
  for (const slug of ["work"]) {
    const assignment = assignedGroups.value.find(item => item.group.slug === slug);
    const value = assignment?.values.find(node => node.parentId) || assignment?.values[0];
    if (assignment && value) return { label: `更多${value.name}图片`, to: { path: "/images", query: { facets: `${assignment.group.slug}:${value.slug}` } } };
  }
  if (category.value) return { label: `更多${category.value.name}图片`, to: { path: "/images", query: { categories: category.value.slug } } };
  return undefined;
});
const { fileFacts, downloadPending, downloadError, downloadItems } = useGalleryDownload(image);
const factsFailed = ref(false);
const navigation = useGalleryViewerNavigation();
const changing = computed(() => {
  const { sequence } = navigation.value;
  return props.status === "pending" || sequence.ids[sequence.index] !== props.image?.id;
});
const { can } = useGalleryMe();
async function loadFacts() {
  const id = image.value?.id;
  if (!id) return;
  factsFailed.value = false;
  try {
    const facts = await $fetch<{ url: string; mime: string; sizeBytes: number }>(
      `/api/gallery/images/${encodeURIComponent(id)}/download`,
    );
    if (image.value?.id === id) fileFacts.value = facts;
  } catch {
    if (image.value?.id === id) factsFailed.value = true;
  }
}
watch(infoOpen, open => {
  if (open && !fileFacts.value) void loadFacts();
});
watch(() => image.value?.id, () => {
  factsFailed.value = false;
});
function facetLink(slug: string, value: string) {
  const query = slug === "image-features" ? { features: value } : { facets: `${slug}:${value}` };
  void router.push({ path: "/images", query });
}

function subjectLabel(slot: number, position: string) {
  if (!slot) return "整图特征";
  if (position === "主位") return "人物特征";
  const positions: Record<string, string> = { 左: "左侧", 右: "右侧", 前: "前方", 后: "后方", 中: "中间" };
  return `人物 ${slot} · ${positions[position] ?? position}`;
}
function gcd(a:number,b:number):number {while(b){const n=a%b;a=b;b=n;}return a||1;}
const ratio = computed(()=>{if(!image.value)return "";const divisor=gcd(image.value.width,image.value.height);return `${image.value.width/divisor}:${image.value.height/divisor}`;});
</script>
<template>
  <article class="gallery-detail" :class="{ 'has-image': image, 'is-quiet': quiet && image && !errorStatus }" :aria-label="viewerLabel">
    <div class="detail-toolbar">
      <button type="button" class="leave" :aria-label="returnTitle ? '返回 · ' + returnTitle : '返回'" @click="emit('close')">
        <UIcon name="i-tabler-arrow-left" /><span>{{ returnTitle ? '返回 · ' + returnTitle : '返回' }}</span>
      </button>
      <h1 v-if="image">{{ image.title }}</h1>
      <div v-if="image && !errorStatus" class="detail-main-actions" :inert="changing">
        <UDropdownMenu :items="downloadItems" :content="{ align:'start' }"><UButton icon="i-tabler-download" label="下载" color="neutral" class="detail-download-button" :loading="downloadPending" :disabled="downloadPending" aria-label="选择图片下载格式" /></UDropdownMenu>
        <UTooltip :text="image.favorited ? '取消收藏' : '收藏图片'"><UButton :icon="image.favorited ? 'i-tabler-heart-filled' : 'i-tabler-heart'" color="neutral" variant="ghost" :aria-label="image.favorited ? '取消收藏图片' : '收藏图片'" :aria-pressed="Boolean(image.favorited)" :loading="favoritePending" @click="toggleFavorite" /></UTooltip>
        <UTooltip text="分享图片"><UButton icon="i-tabler-share-3" color="neutral" variant="ghost" aria-label="分享图片" @click="share" /></UTooltip>
        <UButton icon="i-tabler-info-circle" color="neutral" variant="ghost" aria-label="图片信息"
          title="图片信息" aria-haspopup="dialog" :aria-expanded="infoOpen" @click="infoOpen = true" />
      </div>
    </div>
    <USkeleton v-if="!image && (status==='pending' || status==='idle')" class="detail-loading" />
    <UAlert v-else-if="errorStatus || !image" color="error" variant="subtle"
    :title="missing ? '图片不存在或已下线' : '图片暂时无法查看'"
    :description="missing ? '请核对图片链接，或返回图库浏览其他图片。' : '请稍后重新加载图片。'"><template #actions><UButton v-if="!missing" label="重试" @click="emit('retry')" /><UButton to="/images" label="返回图库" color="neutral" variant="outline" /></template></UAlert>
    <template v-else>
      <p v-if="downloadError" class="text-xs text-error text-center" role="alert">{{ downloadError }}</p>
      <div class="detail-browse">
      <section ref="viewerElement" class="detail-viewer-column" :aria-label="`图片查看器：${image.title}`">
     <div class="detail-image-stage" :aria-busy="status==='pending'">
      <div ref="viewportElement" class="detail-image-viewport" :class="{ 'can-pan':canPan, dragging:drag?.panning }"
        role="button" tabindex="0" :aria-label="quiet ? '显示看图工具' : '隐藏看图工具'" :aria-pressed="quiet"
        @keydown.enter.prevent="toggleQuiet" @keydown.space.prevent="toggleQuiet"
        @pointerdown="onPointerDown" @pointermove="onPointerMove" @pointerup="onPointerUp" @pointercancel="drag=undefined" @wheel="onWheel">
       <img v-bind="galleryImageSources(image,'display',true)" :alt="image.altText || image.title" :width="image.width" :height="image.height" :style="mediaStyle" :draggable="false" />
      </div>
      <UButton class="detail-image-nav is-previous" icon="i-tabler-chevron-left" color="neutral" variant="soft" aria-label="上一张图片" :disabled="!previous || status==='pending'" @click="navigate(previous)" />
      <UButton class="detail-image-nav is-next" icon="i-tabler-chevron-right" color="neutral" variant="soft" aria-label="下一张图片" :disabled="!next || status==='pending'" @click="navigate(next)" />
      <span v-if="status==='pending'" class="detail-image-loading" role="status"><UIcon name="i-tabler-loader-2" class="animate-spin" />正在加载</span>
     </div>
     <div class="detail-viewer-tools" role="toolbar" aria-label="图片工具栏">
      <span v-if="fullscreen" class="detail-viewer-title">{{ image.title }}</span>
      <div class="detail-zoom-controls">
       <UButton icon="i-tabler-minus" color="neutral" variant="ghost" aria-label="缩小图片" :disabled="!canZoomOut" @click="changeZoom(-.25)" />
       <output class="detail-zoom-value" aria-label="当前图片缩放比例">{{ zoomPercent }}%</output>
       <UButton icon="i-tabler-plus" color="neutral" variant="ghost" aria-label="放大图片" :disabled="!canZoomIn" @click="changeZoom(.25)" />
       <input class="detail-zoom-slider" type="range" min="1" max="400" step="1" :value="zoomPercent" aria-label="图片缩放比例" @input="onZoomInput" />
      </div>
      <div class="detail-fit-controls">
       <UButton icon="i-tabler-arrows-minimize" label="适应窗口" color="neutral" variant="ghost" size="sm" :aria-pressed="zoom===null" @click="resetMedia" />
      </div>
      <UButton v-if="fullscreenSupported && !fullscreen" class="detail-immersive-action" icon="i-tabler-maximize" aria-label="沉浸浏览" title="沉浸浏览" color="neutral" variant="ghost" size="md" @click="toggleFullscreen" />
      <UButton v-if="fullscreen" icon="i-tabler-x" label="退出浏览" color="neutral" variant="ghost" size="sm" @click="toggleFullscreen" />
     </div>
     <p v-if="viewerError" class="detail-viewer-error" role="alert">{{ viewerError }}</p>
    </section>
      <GalleryExplore :inert="changing" :image="image" :facets="classificationOptions?.facets || []" :related="related"
        @navigate="emit('navigate', $event)" @explore="(session, target) => emit('explore', session, target)" />
      </div>
      <USlideover v-model:open="infoOpen" title="图片信息" :description="image.title">
        <template #body>
          <div class="detail-information">
            <p v-if="image.description" class="description">{{ image.description }}</p>
            <section v-if="category || assignedGroups.length" class="detail-taxonomy" aria-label="分类、游戏与角色">
      <GalleryVisualChoice v-if="category" :node="category" kind="category" compact :aria-label="`分类：${category.name}`" :title="`分类：${category.name}`" @select="void router.push({path:'/images',query:{categories:category.slug}})" />
      <template v-for="item in assignedGroups" :key="item.group.id"><GalleryVisualChoice v-for="node in item.values" :key="node.id" :node="node" compact :aria-label="`${item.group.slug === 'work' ? workKind(node) : item.group.name}：${node.name}`" :title="`${item.group.slug === 'work' ? workKind(node) : item.group.name}：${node.name}`" @select="facetLink(item.group.slug,node.slug)" /></template>
     </section>
     <section v-if="image.annotations.length" class="grid min-w-0 gap-2" aria-label="图片特征">
       <details v-for="part in image.annotations" :key="part.slot" class="rounded-md border border-default">
         <summary class="cursor-pointer px-3 py-2 text-sm font-medium">
           {{ subjectLabel(part.slot, part.position) }}
           <span class="ml-1 text-xs font-normal text-muted">{{ part.terms.length }} 项</span>
         </summary>
         <div class="flex flex-wrap gap-1.5 px-3 pb-3">
           <NuxtLink v-for="item in part.terms" :key="item.key" :to="{ path: '/images', query: { features: item.key } }"
             class="rounded-md bg-elevated px-2 py-1 text-xs hover:text-primary">{{ item.name }}</NuxtLink>
         </div>
       </details>
     </section>
     <section class="detail-metadata-group"><h2>文件信息</h2><dl><div><dt>分辨率</dt><dd>{{ image.width }} × {{ image.height }}</dd></div><div><dt>比例</dt><dd>{{ ratio }}</dd></div><template v-if="fileFacts"><div><dt>格式</dt><dd>{{ fileFacts.mime.replace('image/','').toUpperCase() }}</dd></div><div><dt>文件大小</dt><dd>{{ (fileFacts.sizeBytes/1024/1024).toFixed(2) }} MiB</dd></div></template></dl><p v-if="factsFailed" class="detail-facts-error">文件信息未能读取 <button type="button" @click="loadFacts">重试</button></p></section>
     <section v-if="image.tags.length" class="detail-metadata-group"><h2>标签</h2><div v-if="image.tags.length" class="detail-tags mb-2"><NuxtLink v-for="tag in image.tags" :key="tag" :to="{path:'/images',query:{tag}}">{{ tag }}</NuxtLink></div></section>
     <section class="detail-metadata-group"><h2>来源</h2><a v-if="image.sourceUrl" :href="image.sourceUrl" target="_blank" rel="noopener noreferrer nofollow" referrerpolicy="no-referrer" class="detail-source">查看原始页面 <UIcon name="i-tabler-arrow-up-right" /></a><p v-else class="detail-facts-error">未填写</p></section>
     <div class="detail-secondary-actions"><UButton v-if="can('gallery.image.update')" :to="`/manage/images/${encodeURIComponent(image.id)}`" icon="i-tabler-edit" label="编辑信息" color="neutral" variant="ghost" size="xs" /><GalleryInformationContribution v-else v-model:open="contributionOpen" :image="image" /><UButton icon="i-tabler-flag" label="报告问题" color="neutral" variant="ghost" size="xs" @click="void (reportOpen=true)" /></div>
          </div>
        </template>
      </USlideover>
      <div class="more">
        <section v-if="related.length" class="detail-related">
          <div class="gallery-section-heading">
            <h2>相关图片</h2>
            <NuxtLink v-if="relatedBrowse" :to="relatedBrowse.to" class="text-xs text-muted">{{ relatedBrowse.label }} →</NuxtLink>
          </div>
          <GalleryImageGrid :items="related.slice(0, 8)" heading-level="h3" view="related" @related="openRelated" />
        </section>
   <GalleryCommentSection :key="image.id" :image-id="image.id" />
   <GalleryReportDialog v-model:open="reportOpen" :image-id="image.id" kind="report" />
      </div>
    </template>
  </article>
</template>
<style scoped>
.gallery-detail {
  --bar: 4rem;
  --controls: 3.5rem;
  --strip: clamp(4.25rem, 9.5svh, 7rem);
  --stage-height: calc(100svh - var(--bar) - var(--controls) - var(--strip) - 4rem);
  --edge: clamp(1.5rem, 3vw, 4rem);
}
.detail-toolbar {
  display: grid;
  grid-template-columns: minmax(16rem,1fr) minmax(0, 1.6fr) minmax(16rem,1fr);
  padding-inline: var(--edge);
  align-items: center;
  min-height: var(--bar);
  gap: 1rem;
}
.leave { display: inline-flex; align-items: center; justify-self: start; gap: .65rem; font-size: .88rem; min-height: 2.75rem; }
.leave .iconify { font-size: 1.35rem; }
.leave { max-width: 100%; min-width: 0; }
.leave span { overflow: hidden; white-space: nowrap; text-overflow: ellipsis; }
.leave .iconify { flex: none; }
.leave:hover { color: var(--gallery-accent); }
.detail-toolbar h1 {
  font: 600 1.25rem/1.5 var(--gallery-serif);
  text-align: center;
  letter-spacing: .04em;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.detail-main-actions { display: flex; align-items: center; justify-self: end; gap: .5rem; }
.detail-main-actions button { min-height: 2.35rem; }
.detail-download-button { padding-inline: 1rem; }
.detail-loading, .detail-image-stage { height: max(13rem, var(--stage-height)); }
.detail-viewer-column { min-width: 0; }
.detail-image-stage { position: relative; }
.detail-image-viewport {
  position: absolute;
  inset: 0 6rem;
  display: flex;
  align-items: center;
  justify-content: center;
  overflow: hidden;
  touch-action: pan-y pinch-zoom;
}
.detail-image-viewport img { flex: none; max-width: none; max-height: none; object-fit: contain; user-select: none; -webkit-user-drag: none; }
.detail-image-viewport.can-pan { cursor: grab; touch-action: none; }
.detail-image-viewport.dragging { cursor: grabbing; }
.detail-image-nav {
  position: absolute;
  top: 50%;
  transform: translateY(-50%);
  display: grid;
  width: 3.05rem;
  height: 3.05rem;
  place-items: center;
  padding: 0;
  border: 1px solid var(--gallery-line);
  border-radius: 50%;
  color: var(--gallery-ink);
  background: var(--gallery-canvas);
}
.detail-image-nav:hover:not(:disabled) { background: var(--gallery-ink); color: var(--gallery-canvas); }
.detail-image-nav:disabled { opacity: .25; }
.detail-image-nav.is-previous { left: 1.5rem; }
.detail-image-nav.is-next { right: 1.5rem; }
.detail-image-loading { position: absolute; top: 1rem; left: 50%; transform: translateX(-50%); display: flex; align-items: center; gap: .45rem; padding: .35rem .65rem; border-radius: 1rem; background: #0e1015cc; color: white; font-size: .77rem; }
.detail-viewer-tools, .detail-zoom-controls, .detail-fit-controls {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: .45rem;
}
.detail-viewer-tools { flex-wrap: wrap; min-height: var(--controls); padding: .35rem 1rem; }
.detail-viewer-title { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-size: .9rem; }
.detail-zoom-value { width: 3.1rem; text-align: center; font: 500 .8rem var(--font-mono); font-variant-numeric: tabular-nums; }
.detail-zoom-slider { width: clamp(4rem,9vw,8rem); margin-inline: .5rem; accent-color: var(--gallery-ink); cursor: pointer; }
.detail-viewer-error { padding: .5rem .8rem; font-size: .8rem; color: var(--ui-error); }
.detail-viewer-column:fullscreen {
  display: flex;
  flex-direction: column;
  width: 100%;
  height: 100dvh;
  background: var(--gallery-canvas);
  color: var(--gallery-ink);
}
.detail-viewer-column:fullscreen .detail-image-stage { flex: 1; min-height: 0; height: auto; }
.detail-viewer-column:fullscreen .detail-image-viewport { inset: 0; }
.detail-viewer-column:fullscreen .detail-viewer-tools { padding-bottom: max(.65rem,env(safe-area-inset-bottom)); }
:global(html:has(.gallery-detail.is-quiet)) { overflow: hidden; }
.detail-image-viewport { cursor: pointer; }
.gallery-detail.is-quiet .detail-viewer-column {
  position: fixed;
  inset: 0;
  z-index: 40;
  background: #07080a;
  touch-action: pinch-zoom;
}
.gallery-detail.is-quiet .detail-viewer-column .detail-image-stage {
  height: 100dvh;
  min-height: 0;
  max-height: none;
}
.gallery-detail.is-quiet .detail-image-viewport { inset: 0; }
.is-quiet :is(.detail-viewer-tools, .detail-image-nav, .detail-toolbar, .more, .explore) { display: none; }
.is-quiet .detail-image-viewport:focus-visible { outline-offset: -3px; }
.detail-information .description { font-size: .88rem; line-height: 1.8; margin-bottom: 1.2rem; white-space: pre-line; overflow-wrap: anywhere; }
.more { margin-inline: var(--gallery-inset); padding-top: .15rem; border-top: 1px solid var(--gallery-line); }
.detail-metadata-group{padding:1rem 0;border-bottom:1px solid var(--gallery-line)}.detail-metadata-group h2{font-size:.9rem;font-weight:600;margin-bottom:.65rem}.detail-taxonomy{display:flex;align-items:center;flex-wrap:wrap;gap:.4rem;padding:.2rem 0 1rem;border-bottom:1px solid var(--gallery-line)}.detail-metadata-group dl{display:grid;gap:.5rem;font-size:.82rem}.detail-metadata-group dl>div{display:flex;justify-content:space-between;gap:1rem}.detail-metadata-group dt{color:var(--gallery-muted)}
.detail-tags{display:flex;flex-wrap:wrap;gap:.35rem}.detail-tags>a{border:1px solid var(--gallery-line);background:var(--gallery-panel);border-radius:.3rem;padding:.25rem .5rem;font-size:.78rem}.detail-source{font-size:.72rem;color:var(--gallery-accent)}.detail-facts-error{font-size:.68rem;color:var(--gallery-muted)}.detail-facts-error button{color:var(--gallery-accent)}.detail-secondary-actions{display:flex;flex-wrap:wrap;gap:.15rem;padding-top:.8rem}.detail-related{container:gallery-related / inline-size;margin:2rem 0;min-width:0}

@media (max-width: 940px) {
  .detail-toolbar { grid-template-columns: minmax(3rem, .6fr) minmax(0,1.4fr) auto; }
  .detail-main-actions { gap: .2rem; }
  .detail-image-viewport { inset-inline: 4.2rem; }
  .detail-image-nav { width: 2.6rem; height: 2.6rem; }
  .detail-image-nav.is-previous { left: .75rem; }
  .detail-image-nav.is-next { right: .75rem; }
}
@media (max-width: 790px) {
  .gallery-detail { --bar: 3.9rem; --edge: 1rem; --controls: 3.85rem; }
  .detail-toolbar { grid-template-columns: auto minmax(0, 1fr) auto; gap: .7rem; }
  .detail-toolbar h1 { font-size: 1rem; text-align: left; }
  .detail-download-button { padding-inline: .75rem; }
  .detail-main-actions button { min-height: 2.4rem; }
  .leave span:not(.iconify) { display: none; }
  .leave { min-width: 1.8rem; }
  .detail-image-viewport { inset: 0; }
  .detail-image-nav, .detail-viewer-column:fullscreen .detail-image-nav { background: #0e101599; border-color: #ffffff29; color: white; }
  .detail-image-nav.is-previous { left: .45rem; }
  .detail-image-nav.is-next { right: .45rem; }
  .detail-related { margin: 1.25rem 0; }
  .detail-viewer-title { display: none; }
}
@media (max-width: 520px) {
  .detail-toolbar { gap: .4rem; padding-inline: .8rem; }
  .detail-main-actions { gap: 0; }
  .detail-main-actions button { padding: .52rem; }
  .detail-download-button :deep([data-slot="label"]) { display: none; }
  .detail-zoom-slider { display: none; }
  .detail-viewer-tools,.detail-zoom-controls { gap: .15rem; }
  .detail-viewer-tools { padding-inline: .35rem; }
}
@media (orientation: landscape) and (max-height: 32rem) and (min-width: 35rem) {
  .gallery-detail {
    --bar: 3rem;
    --controls: 3rem;
    --stage-height: calc(100svh - var(--bar) - var(--controls));
  }
  .detail-browse { display: grid; grid-template-columns: minmax(0, 1fr) clamp(10rem, 26vw, 15rem); }
  .detail-loading, .detail-image-stage { height: var(--stage-height); }
  .detail-image-viewport { inset: 0; }
  .detail-viewer-tools { gap: .2rem; padding: .15rem .35rem; }
  .detail-image-nav { background: #0e101599; border-color: #ffffff29; color: white; }
  .detail-zoom-slider { display: none; }
}
@media (max-width: 365px) {
  .detail-fit-controls :deep([data-slot="label"]) { display: none; }
  .detail-main-actions button { padding-inline: .4rem; }
}
</style>
