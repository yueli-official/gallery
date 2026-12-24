import { failureFromProblemResponse, operationHeader } from "@yueli/http-runtime";
import type { GalleryUploadedAsset } from "~/types/gallery";
import { reusableDraft } from "../utils/galleryUploadBatch";
import { assetUploadURL, canvasImageBlob } from "@yueli/asset-nuxt/upload";
import { useAssetDraftSession } from "@yueli/asset-nuxt/references";
import { GalleryImagePreparationError } from "~/utils/galleryUpload";

interface UploadInit {
  uploadUrl: string;
  uploadToken: string;
  uploadHeaders?: Record<string, string>;
}

export type GalleryUploadStage = "prepare" | "draft" | "init" | "transfer" | "finalize";

interface UploadDiagnostics {
  batch?: object;
  operationId: string;
  signal: AbortSignal;
  setStage: (stage: GalleryUploadStage) => void;
}

export function useGalleryAssetUpload(draftKey = "gallery-media-editor", storage: "tab" | "memory" = "tab") {
  const { call } = useAssetApi();
  const { assetNamespace } = useSiteRuntime();
  let draftRequest: UploadDiagnostics | undefined;
  let openedFor: object | undefined;
  const draft = useAssetDraftSession(
    (url, options) => call(url, { ...options, operationId: draftRequest?.operationId, signal: draftRequest?.signal }),
    draftKey,
    { storage },
  );

  async function ensureDraft(diagnostics?: UploadDiagnostics, reuse = false) {
    // Only a new upload in this live queue may reuse a server-confirmed draft.
    // Finalization checks the owner, expiry and hold atomically for each file.
    const current = draft.session.value;
    if (reuse && storage === "memory" && current && reusableDraft(current, diagnostics?.batch, openedFor)) return current;
    openedFor = undefined;
    draftRequest = diagnostics;
    try {
      const session = await draft.ensure();
      openedFor = diagnostics?.batch;
      return session;
    } finally {
      draftRequest = undefined;
    }
  }

  function put(
    url: string,
    file: File,
    headers: Record<string, string>,
    onProgress?: (value: number) => void,
    signal?: AbortSignal,
  ) {
    return new Promise<void>((resolve, reject) => {
      signal?.throwIfAborted();
      const request = new XMLHttpRequest();
      request.open("PUT", assetUploadURL(url));
      Object.entries(headers).forEach(([key, value]) =>
        request.setRequestHeader(key, value),
      );
      request.upload.onprogress = (event) => {
        if (event.lengthComputable && event.total > 0)
          onProgress?.(Math.floor((event.loaded / event.total) * 100));
      };
      const abort = () => request.abort();
      signal?.addEventListener("abort", abort, { once: true });
      request.onloadend = () => signal?.removeEventListener("abort", abort);
      request.onabort = () => reject(signal?.reason);
      request.onload = async () => {
        if (request.status >= 200 && request.status < 300) {
          resolve();
          return;
        }
        if (request.status < 400) {
          reject({
            kind: "network",
            code: "foundation.request.network",
            reauth: "not-attempted",
          });
          return;
        }
        const response = new Response(request.responseText, {
          status: request.status,
          headers: {
            "content-type": request.getResponseHeader("content-type") || "",
            "x-trace-id": request.getResponseHeader("x-trace-id") || "",
          },
        });
        reject(await failureFromProblemResponse(response, 64 * 1024));
      };
      request.onerror = () =>
        reject({
          kind: "network",
          code: "foundation.request.network",
          reauth: "not-attempted",
        });
      request.send(file);
    });
  }

  async function prepareImage(file: File) {
    // Normalize orientation/color in the browser before transmission. Asset
    // independently enforces the registered WebP storage target.
    const canvas = document.createElement("canvas");
    const bitmap = await createImageBitmap(file, { imageOrientation: "from-image" });
    try {
      const scale = Math.min(1, 4096 / Math.max(bitmap.width, bitmap.height));
      canvas.width = Math.max(1, Math.round(bitmap.width * scale));
      canvas.height = Math.max(1, Math.round(bitmap.height * scale));
      const context = canvas.getContext("2d", { colorSpace: "srgb" });
      if (!context) throw new Error("image_processing_unavailable");
      context.imageSmoothingEnabled = true;
      context.imageSmoothingQuality = "high";
      context.drawImage(bitmap, 0, 0, canvas.width, canvas.height);
      const blob = await canvasImageBlob(canvas, "image/webp", 1);
      return new File([blob], file.name.replace(/\.[^.]+$/, "") + ".webp", { type: blob.type });
    } finally {
      canvas.width = canvas.height = 1;
      bitmap.close();
    }
  }

  async function transfer(file: File, onProgress: (value: number) => void, diagnostics: UploadDiagnostics) {
    diagnostics.setStage("prepare");
    const prepared = await prepareImage(file).catch((cause: unknown) => {
      throw new GalleryImagePreparationError("Unable to prepare the gallery image", { cause });
    });
    diagnostics.signal.throwIfAborted();
    return transferPrepared(prepared, "submission", onProgress, diagnostics);
  }

  // The shared image workbench already produces normalized, metadata-free
  // WebP. Preserve its output instead of encoding it a second time.
  async function transferPrepared(file: File, intent: "submission" | "cover", onProgress?: (value: number) => void, diagnostics?: UploadDiagnostics) {
    diagnostics?.setStage("draft");
    const session = await ensureDraft(diagnostics, intent === "submission");
    diagnostics?.setStage("init");
    const init = await call<UploadInit>("/api/v1/assets/upload-init", {
      method: "POST",
      signal: diagnostics?.signal,
      operationId: diagnostics?.operationId,
      body: {
        filename: file.name,
        mime: file.type || "application/octet-stream",
        size: file.size,
        siteKey: assetNamespace.value,
        profileKey: "gallery-submission",
        category: "gallery-submission",
        visibility: "private",
        multipart: false,
        imageProcess: { execution: "auto", target: "stored", preprocessed: true },
      },
    });
    diagnostics?.setStage("transfer");
    const headers: Record<string, string> = { "Content-Type": file.type, ...init.uploadHeaders };
    // External presigned transfers must retain the provider's signed headers.
    if (diagnostics && assetUploadURL(init.uploadUrl).startsWith("/asset-api/")) {
      headers[operationHeader] = diagnostics.operationId;
    }
    await put(init.uploadUrl, file, headers, onProgress, diagnostics?.signal);
    return async () => {
      diagnostics?.setStage("finalize");
      const finalized = await call<{ asset: GalleryUploadedAsset }>(
        "/api/v1/assets/finalize",
        {
          method: "POST",
          signal: diagnostics?.signal,
          operationId: diagnostics?.operationId,
          body: { uploadToken: init.uploadToken, draftSessionId: session.id, deferPreviews: intent === "submission" },
        },
      );
      return finalized.asset;
    };
  }

  async function uploadPrepared(file: File, onProgress?: (value: number) => void) {
    const finalize = await transferPrepared(file, "cover", onProgress);
    return finalize();
  }

  return { transfer, uploadPrepared, ensureDraft, draft };
}
