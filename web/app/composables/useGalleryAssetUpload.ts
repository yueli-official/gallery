import { failureFromProblemResponse, operationHeader } from "@yueli/http-runtime";
import type { GalleryUploadedAsset } from "~/types/gallery";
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
  operationId: string;
  setStage: (stage: GalleryUploadStage) => void;
}

export function useGalleryAssetUpload(draftKey = "gallery-media-editor") {
  const { call } = useAssetApi();
  const { assetNamespace } = useSiteRuntime();
  let draftOperationId: string | undefined;
  const draft = useAssetDraftSession(
    (url, options) => call(url, { ...options, operationId: draftOperationId }),
    draftKey,
  );

  function put(
    url: string,
    file: File,
    headers: Record<string, string>,
    onProgress?: (value: number) => void,
  ) {
    return new Promise<void>((resolve, reject) => {
      const request = new XMLHttpRequest();
      request.open("PUT", assetUploadURL(url));
      Object.entries(headers).forEach(([key, value]) =>
        request.setRequestHeader(key, value),
      );
      request.upload.onprogress = (event) => {
        if (event.lengthComputable)
          onProgress?.(Math.round((event.loaded / event.total) * 95));
      };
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

  async function upload(file: File, onProgress?: (value: number) => void, diagnostics?: UploadDiagnostics) {
    diagnostics?.setStage("prepare");
    const prepared = await prepareImage(file).catch((cause: unknown) => {
      throw new GalleryImagePreparationError("Unable to prepare the gallery image", { cause });
    });
    return uploadPrepared(prepared, onProgress, diagnostics);
  }

  // The shared image workbench already produces normalized, metadata-free
  // WebP. Preserve its output instead of encoding it a second time.
  async function uploadPrepared(file: File, onProgress?: (value: number) => void, diagnostics?: UploadDiagnostics) {
    diagnostics?.setStage("draft");
    draftOperationId = diagnostics?.operationId;
    const session = await draft.ensure().finally(() => { draftOperationId = undefined; });
    diagnostics?.setStage("init");
    const init = await call<UploadInit>("/api/v1/assets/upload-init", {
      method: "POST",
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
    await put(init.uploadUrl, file, headers, onProgress);
    onProgress?.(98);
    diagnostics?.setStage("finalize");
    const finalized = await call<{ asset: GalleryUploadedAsset }>(
      "/api/v1/assets/finalize",
      {
        method: "POST",
        operationId: diagnostics?.operationId,
        body: { uploadToken: init.uploadToken,draftSessionId:session.id },
      },
    );
    onProgress?.(100);
    return finalized.asset;
  }

  return { upload, uploadPrepared,draft };
}
