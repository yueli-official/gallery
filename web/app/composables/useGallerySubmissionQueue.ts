import { createBrowserUUID } from "@yueli/nuxt-runtime/runtime";
import type { SolutionSnapshot } from "@yueli/http-runtime";
import type { InjectionKey } from "vue";
import type { GallerySubmissionOptions, GalleryUploadedAsset } from "~/types/gallery";
import type { GallerySubmissionEditor } from "~/types/submission-editor";
import { galleryUploadAnimationError, galleryUploadFileError } from "~/utils/galleryUpload";
import { gallerySubmissionFailure } from "~/utils/gallerySubmissionFailure";
import { galleryDraftKey } from "~/utils/clientId";
import type { GalleryUploadStage } from "./useGalleryAssetUpload";
import { createUploadBatch } from "../utils/galleryUploadBatch";

type Stage = GalleryUploadStage | "submit";
type Status = "ready" | "uploading" | "submitting" | "completed" | "duplicate" | "failed";
export interface GalleryQueueItem extends GallerySubmissionEditor {
  id: string;
  file: File;
  previewUrl: string;
  customized: boolean;
  status: Status;
  progress: number;
  stage: Stage;
  stageStarted: number;
  failure: ReturnType<typeof gallerySubmissionFailure> | null;
  assetId: string;
  operationId?: string;
}

function emptyFields(): GallerySubmissionEditor {
  return { title: "", description: "", sourceUrl: "", primaryCategoryId: "", sceneValueIds: [], tags: "", facetValues: {} };
}

function metadata(item: GalleryQueueItem, facets: GallerySubmissionOptions["facets"]) {
  const title = item.title.trim();
  return {
    title, description: item.description.trim(), sourceUrl: item.sourceUrl.trim(), altText: title,
    categoryIds: [item.primaryCategoryId], primaryCategoryId: item.primaryCategoryId,
    tags: item.tags.split(/[,，]/).map(value => value.trim()).filter(Boolean),
    facets: facets.map(group => ({
      facetId: group.id,
      valueIds: [...(group.slug === "scene" ? item.sceneValueIds : item.facetValues[group.id] ?? [])],
    })).filter(group => group.valueIds.length),
  };
}

function observeFailure(item: GalleryQueueItem, stage: Stage) {
  const failure = item.failure;
  void $fetch("/api/gallery/submission-observation", {
    method: "POST", retry: 0, timeout: 1500,
    body: {
      operationId: item.operationId, stage, status: 400, traceId: failure?.technical?.traceId,
      code: failure?.technical?.code, solutionId: failure?.solution?.id, solutionRevision: failure?.solution?.revision,
    },
  }).catch(() => undefined);
}

// Files and preview URLs belong to the live tab. Never serialize them in Nuxt's SSR payload.
function createQueue() {
  const { user } = useAuth();
  const { call } = useGalleryApi();
  const { transfer, ensureDraft, draft } = useGalleryAssetUpload("gallery-submission-queue", "memory");
  const build = useRuntimeConfig().public.diagnosticsBuild;
  const queue = ref<GalleryQueueItem[]>([]);
  const defaults = ref(emptyFields());
  // Adding files should only inherit settings that were actually applied.
  let appliedDefaults = emptyFields();
  function rememberDefaults(inferredCategory: string) {
    appliedDefaults = structuredClone(toRaw(defaults.value));
    appliedDefaults.primaryCategoryId ||= inferredCategory;
  }
  const editingId = ref("");
  const batch = ref(false);
  const running = ref(false);
  const adding = ref(false);
  const batchSize = ref(0);
  const processed = ref(0);
  const errors = ref<string[]>([]);
  let owner = new AbortController();

  const terminal = (item: GalleryQueueItem) => item.status === "completed" || item.status === "duplicate";
  const counts = computed(() => ({
    ready: queue.value.filter(item => item.status === "ready").length,
    failed: queue.value.filter(item => item.status === "failed").length,
    completed: queue.value.filter(item => item.status === "completed").length,
    duplicate: queue.value.filter(item => item.status === "duplicate").length,
  }));
  const pending = computed(() => adding.value || running.value || queue.value.some(item => !terminal(item)));
  const summary = computed(() => {
    const { ready, failed, completed, duplicate } = counts.value;
    if (adding.value) return "正在添加图片";
    if (running.value) return `投稿中 · 已处理 ${processed.value}/${batchSize.value}`;
    if (failed) return `${failed} 张投稿失败`;
    if (ready) return `${ready} 张待提交`;
    return [completed && `${completed} 张已提交`, duplicate && `${duplicate} 张已存在`].filter(Boolean).join("，");
  });

  async function addFiles(files: File[], limit: number) {
    if (running.value || adding.value || !files.length) return;
    const { signal } = owner;
    adding.value = true;
    errors.value = [];
    const capacity = Math.max(0, limit - queue.value.length);
    if (files.length > capacity) errors.value.push(`每批最多 ${limit} 张，本次只加入前 ${capacity} 张。`);
    try {
      for (const file of files.slice(0, capacity)) {
        if (queue.value.some(({ file: other }) => other.name === file.name && other.size === file.size && other.lastModified === file.lastModified)) continue;
        const failure = galleryUploadFileError(file) || await galleryUploadAnimationError(file).catch(() => "无法读取文件，请重新选择。");
        if (signal.aborted) return;
        if (failure) {
          errors.value.push(`${file.name}：${failure}`);
          continue;
        }
        const id = galleryDraftKey();
        queue.value.push({
          ...structuredClone(appliedDefaults), id, title: appliedDefaults.title.trim() || file.name.replace(/\.[^.]+$/, ""),
          file, previewUrl: URL.createObjectURL(file), customized: false, status: "ready", progress: 0,
          stage: "prepare", stageStarted: 0, failure: null, assetId: "",
        });
        if (!editingId.value) editingId.value = id;
      }
    } finally {
      adding.value = false;
    }
  }

  function removeItem(id: string) {
    const index = queue.value.findIndex(item => item.id === id);
    if (index < 0 || running.value || adding.value) return;
    URL.revokeObjectURL(queue.value[index]!.previewUrl);
    queue.value.splice(index, 1);
    if (editingId.value === id) editingId.value = queue.value[0]?.id || "";
    if (!queue.value.length) {
      defaults.value = emptyFields();
      appliedDefaults = emptyFields();
      batch.value = false;
      errors.value = [];
      draft.restart();
    }
  }

  function clearFinished() {
    for (const item of queue.value.filter(terminal)) removeItem(item.id);
  }

  function restartDraft() {
    if (running.value || adding.value) return;
    draft.restart();
    for (const item of queue.value) {
      if (!terminal(item)) item.assetId = "";
    }
  }

  async function run(status: "ready" | "failed", facets: GallerySubmissionOptions["facets"]) {
    if (running.value || adding.value) return;
    // Snapshot all fields before the page's async data can be disposed on navigation.
    const jobs = queue.value.filter(item => item.status === status).map(item => ({ item, body: metadata(item, facets) }));
    if (!jobs.length) return;
    batchSize.value = jobs.length;
    processed.value = 0;
    running.value = true;
    const { signal } = owner;
    for (const { item } of jobs) {
      item.status = "ready";
      item.failure = null;
    }
    const guidance = $fetch<SolutionSnapshot>("/api/gallery/diagnostic-guidance", {
      signal, retry: 0, timeout: 2000,
    }).catch(() => undefined);

    async function fail(item: GalleryQueueItem, reason: unknown) {
      const snapshot = await guidance;
      if (signal.aborted) return;
      const stage = item.stage;
      const failure = gallerySubmissionFailure(reason, stage === "submit" ? "submission" : "upload",
        snapshot ? { snapshot, locale: "zh-CN", context: { site: "gallery", stage, build } } : undefined);
      item.status = failure.kind === "already-submitted" ? "duplicate" : "failed";
      item.failure = item.status === "failed" ? failure : null;
      if (item.status === "failed") observeFailure(item, stage);
    }

    async function finish({ item, body }: typeof jobs[number], previous: Promise<void>, finalize?: () => Promise<GalleryUploadedAsset>) {
      try {
        if (finalize) item.assetId = (await finalize()).id;
        // Preserve selection order and serialize writes to the guest's submission history.
        await previous;
        if (signal.aborted) return;
        item.stage = "submit";
        item.status = "submitting";
        const saved = await call<{ submission: { id: string } }>("/submissions", {
          method: "POST", body: { ...body, assetId: item.assetId }, operationId: item.operationId, signal,
        });
        if (!saved?.submission?.id) throw new Error("missing submission receipt");
        item.status = "completed";
      } catch (reason) {
        await fail(item, reason);
      } finally {
        processed.value++;
      }
    }

    const uploadBatch = createUploadBatch(operationIds => {
      void $fetch("/api/gallery/submission-observation", {
        method: "POST", retry: 0, timeout: 1500,
        body: { operationIds, stage: "prepare", status: 200 },
      }).catch(() => undefined);
    });
    let previous = Promise.resolve();
    try {
      for (const job of jobs) {
        if (signal.aborted) break;
        const { item } = job;
        const operationId = item.operationId ??= createBrowserUUID().replaceAll("-", "");
        item.status = "uploading";
        item.progress = 0;
        const diagnostics = {
          operationId, signal, batch: uploadBatch,
          setStage(stage: GalleryUploadStage) {
            item.stage = stage;
            item.stageStarted = Date.now();
            if (stage === "init") uploadBatch.prepared(operationId);
          },
        };
        let finalize;
        try {
          if (item.assetId) {
            // A failed submission can reuse the finalized asset while its draft is active.
            diagnostics.setStage("draft");
            await ensureDraft(diagnostics);
          } else {
            finalize = await transfer(item.file, value => item.progress = value, diagnostics);
          }
        } catch (reason) {
          await fail(item, reason);
          processed.value++;
          continue;
        }
        if (signal.aborted) break;
        // Only one canvas / PUT at a time, at most two files in flight including server processing.
        const next = finish(job, previous, finalize);
        await previous;
        previous = next;
      }
      await previous;
    } finally {
      uploadBatch.flush();
      running.value = false;
      if (signal.aborted) draft.restart();
    }
  }

  function discard() {
    owner.abort();
    for (const item of queue.value) URL.revokeObjectURL(item.previewUrl);
    queue.value = [];
    editingId.value = "";
    defaults.value = emptyFields();
    appliedDefaults = emptyFields();
    batch.value = false;
    errors.value = [];
    if (!running.value) draft.restart();
  }

  if (import.meta.client) {
    const warn = (event: BeforeUnloadEvent) => {
      event.preventDefault();
      event.returnValue = true;
    };
    watch(pending, (active, _, onCleanup) => {
      if (!active) return;
      window.addEventListener("beforeunload", warn);
      onCleanup(() => window.removeEventListener("beforeunload", warn));
    }, { flush: "sync" });
    watch(() => user.value?.sub, () => {
      discard();
      owner = new AbortController();
    }, { flush: "sync" });
    onBeforeUnmount(discard);
  }

  return {
    queue, defaults, editingId, batch, running, adding, errors, counts, pending, summary, draft,
    terminal, addFiles, rememberDefaults, removeItem, clearFinished, restartDraft, run,
  };
}

const key: InjectionKey<ReturnType<typeof createQueue>> = Symbol("gallery-submission-queue");

export function provideGallerySubmissionQueue() {
  provide(key, createQueue());
}

export function useGallerySubmissionQueue() {
  const queue = inject(key);
  if (!queue) throw new Error("Gallery submission queue is unavailable");
  return queue;
}
