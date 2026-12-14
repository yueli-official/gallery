import { assetUploadURL } from "@yueli/asset-nuxt/upload";
import type { GalleryImageCard } from "~/types/gallery";

type FileFacts = { url: string; mime: string; sizeBytes: number };

async function convertToJpg(source: Blob): Promise<Blob> {
  const bitmap = await createImageBitmap(source);
  try {
    const canvas = document.createElement("canvas");
    canvas.width = bitmap.width;
    canvas.height = bitmap.height;
    const context = canvas.getContext("2d");
    if (!context) throw new Error("image_conversion_failed");
    context.fillStyle = "#fff";
    context.fillRect(0, 0, canvas.width, canvas.height);
    context.drawImage(bitmap, 0, 0);
    return await new Promise<Blob>((resolve, reject) => {
      canvas.toBlob(value => value ? resolve(value) : reject(new Error("image_conversion_failed")), "image/jpeg", .95);
    });
  } finally {
    bitmap.close();
  }
}

export function useGalleryDownload(image: ComputedRef<GalleryImageCard | undefined>) {
  const fileFacts = ref<FileFacts>();
  const downloadPending = ref(false);
  const downloadError = ref("");
  const downloadItems = computed(() => [
    { label: "原图", icon: "i-tabler-photo", disabled: downloadPending.value, onSelect: () => { void download("original"); } },
    { label: "JPG", icon: "i-tabler-file-type-jpg", disabled: downloadPending.value, onSelect: () => { void download("jpg"); } },
  ]);
  watch(() => image.value?.id, () => {
    fileFacts.value = undefined;
    downloadError.value = "";
  });

  async function download(format: "original" | "jpg") {
    const current = image.value;
    if (!current || downloadPending.value) return;
    downloadPending.value = true;
    downloadError.value = "";
    try {
      const facts = await $fetch<FileFacts>(`/api/gallery/images/${encodeURIComponent(current.id)}/download`);
      if (image.value?.id === current.id) fileFacts.value = facts;
      const response = await fetch(assetUploadURL(facts.url));
      if (!response.ok) throw new Error("image_download_failed");
      const blob = await response.blob();
      const extension = format === "jpg" ? "jpg" : /^image\/(jpeg|png|webp)$/.exec(facts.mime)?.[1];
      if (!extension) throw new Error("unknown_image_type");
      const url = URL.createObjectURL(format === "jpg" ? await convertToJpg(blob) : blob);
      const anchor = document.createElement("a");
      anchor.href = url;
      anchor.download = `${current.title.replace(/[\\/:*?"<>|]/g, "_")}.${extension}`;
      document.body.appendChild(anchor);
      anchor.click();
      anchor.remove();
      // The browser reads the blob asynchronously after the click.
      setTimeout(() => URL.revokeObjectURL(url), 1000);
    } catch (reason) {
      if (image.value?.id === current.id) downloadError.value = galleryFailureMessage(reason, "图片下载失败，请稍后重试");
    } finally {
      downloadPending.value = false;
    }
  }

  return { fileFacts, downloadPending, downloadError, downloadItems };
}
