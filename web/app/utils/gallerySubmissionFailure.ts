import { AssetDraftSessionResetRequired } from "@yueli/asset-nuxt/references";
import { getApiFailure, type PublishedSolution, type SolutionSelector, type SolutionSnapshot } from "@yueli/http-runtime";
import { galleryFailureFeedback } from "./galleryFailure";
import { GalleryImagePreparationError } from "./galleryUpload";

export function gallerySubmissionErrorMessage(reason: unknown): string {
  return gallerySubmissionFailure(reason).message;
}

export function gallerySubmissionFailure(
  reason: unknown,
  stage: "upload" | "submission" = "submission",
  guidance?: { snapshot: SolutionSnapshot; locale: string; context: SolutionSelector },
): {
  kind: "already-submitted" | "retryable";
  message: string;
  technical?: { code: string; traceId?: string };
  recovery?: string;
  solution?: PublishedSolution;
} {
  if (reason instanceof GalleryImagePreparationError) {
    return { kind: "retryable", message: "浏览器无法处理这张图片，请重新导出或选择另一张图片。" };
  }
  if (reason instanceof AssetDraftSessionResetRequired) {
    return { kind: "retryable", message: "图片草稿已失效，请重新开始草稿后再上传。" };
  }
  const fallback = stage === "upload"
    ? "图片上传或处理未完成，请稍后重试。"
    : "投稿未完成，请稍后重试。";
  const feedback = galleryFailureFeedback(reason, fallback, undefined, guidance);
  const failure = getApiFailure(reason);
  if (stage === "submission" && failure?.kind === "remote" && failure.code === "gallery.conflict") {
    if (failure.params.resource === "submission") {
      return { kind: "already-submitted", message: "这张图片已经投稿，无需重复提交。" };
    }
    return {
      kind: "retryable",
      message: failure.params.resource === "classification_revision"
        ? "分类刚刚更新，这次投稿未保存。"
        : "未能确认投稿结果。",
      recovery: failure.params.resource === "classification_revision"
        ? "请核对分类后重试，无需重新上传。"
        : "请先查看我的投稿，确认没有这张图片后再重试。",
      technical: feedback.technical,
    };
  }
  return {
    kind: "retryable",
    message: [feedback.message, ...feedback.summary].join(" "),
    ...(feedback.recovery ? { recovery: feedback.recovery } : {}),
    ...(feedback.solution ? { solution: feedback.solution } : {}),
    ...(feedback.technical.traceId ? { technical: feedback.technical } : {}),
  };
}
