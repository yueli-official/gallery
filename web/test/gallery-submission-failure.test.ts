import { describe, expect, it } from "vitest";
import {
  gallerySubmissionFailure,
  gallerySubmissionErrorMessage,
} from "../app/utils/gallerySubmissionFailure";
import { remoteFailure } from "./http-failure-fixture";
import { GalleryImagePreparationError } from "../app/utils/galleryUpload";
const network = {
  failure: {
    kind: "network",
    code: "foundation.request.network",
    reauth: "not-attempted",
  },
};
describe("Gallery submission failure", () => {
  it("uses structured failures and never interprets raw thrown text", () => {
    expect(
      gallerySubmissionErrorMessage(
        remoteFailure("gallery.upstream_failed", 502),
      ),
    ).toBe("图片处理服务暂时不可用，请稍后重试。");
    expect(gallerySubmissionErrorMessage(network)).toMatch(/检查网络.*核对操作结果/);
    expect(
      gallerySubmissionErrorMessage(new Error("SQL password=secret")),
    ).toBe("投稿未完成，请稍后重试。");
    expect(
      gallerySubmissionErrorMessage(new Error("gallery.upstream_failed")),
    ).toBe("投稿未完成，请稍后重试。");
    expect(
      gallerySubmissionFailure(remoteFailure("asset.image_process.invalid_request", 400), "upload"),
    ).toMatchObject({
      kind: "retryable",
      message: expect.stringContaining("图片处理失败"),
      recovery: expect.stringContaining("重新导出"),
      technical: { code: "asset.image_process.invalid_request", traceId: "test-trace" },
    });
    expect(gallerySubmissionFailure(new GalleryImagePreparationError(), "upload").message)
      .toContain("浏览器无法处理");
  });
  it("treats an explicit duplicate as already submitted and leaves uncertain requests retryable", () => {
    expect(
      gallerySubmissionFailure(remoteFailure("gallery.conflict", 409, { params: { resource: "submission" } })),
    ).toEqual({
      kind: "already-submitted",
      message: "这张图片已经投稿，无需重复提交。",
    });
    for (const resource of ["classification_revision", "submission_fields", ""]) {
      const reason = remoteFailure("gallery.conflict", 409, { params: { resource } });
      expect(gallerySubmissionFailure(reason)).toMatchObject({
        kind: "retryable",
        technical: { code: "gallery.conflict", traceId: "test-trace" },
      });
    }
    expect(gallerySubmissionFailure(network)).toEqual({
      kind: "retryable",
      message: expect.stringMatching(/检查网络.*核对操作结果/),
    });
  });
});
