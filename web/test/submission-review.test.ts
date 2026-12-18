import { describe, expect, it } from "vitest";

import type { GallerySubmission } from "../app/types/gallery";
import {
  submissionPreviewURL,
  submissionReviewAction,
  submissionStatus,
} from "../app/utils/submission-review";

function submission(patch: Partial<GallerySubmission> = {}): GallerySubmission {
  return {
    id: "submission id",
    assetId: "asset-1",
    imageId: "",
    title: "测试",
    description: "",
    sourceUrl: "",
    altText: "测试",
    primaryCategoryId: "",
    processingState: "queued",
    reviewState: "pending",
    safetyState: "pending",
    outcome: "pending",
    failureCode: "",
    reviewNote: "",
    ...patch,
  };
}

describe("submission review action", () => {
  it("explains why a queued submission cannot be approved", () => {
    expect(submissionReviewAction(submission())).toEqual({
      canApprove: false,
      label: "等待生成预览",
      reason: "预览生成后才能通过审核。",
    });
  });

  it("allows ready submissions after a human safety decision", () => {
    expect(
      submissionReviewAction(
        submission({ processingState: "ready", safetyState: "uncertain" }),
      ),
    ).toMatchObject({ canApprove: true, label: "通过" });
  });

  it("keeps approval disabled while the saved image needs a preview retry", () => {
    const saved = submission({ processingState: "failed", failureCode: "preview_generation_failed" });
    expect(submissionReviewAction(saved).canApprove).toBe(false);
    expect(submissionStatus(saved)).toBe("等待重试");
    expect(submissionReviewAction({ ...saved, processingState: "ready", failureCode: "", safetyState: "uncertain" }).canApprove).toBe(true);
  });

  it("uses the operator-gated preview route instead of the public asset route", () => {
    expect(submissionPreviewURL("submission id")).toBe(
      "/admin/submissions/submission%20id/preview",
    );
  });
});


describe("submission workflow status", () => {
  it.each([
    [{ processingState: "queued" }, "等待生成预览"],
    [{ processingState: "processing" }, "正在生成预览"],
    [{ processingState: "failed", failureCode: "preview_generation_failed" }, "等待重试"],
    [{ processingState: "failed", failureCode: "preview_generation_failed", outcome: "withdrawn" }, "已撤回"],
    [{ processingState: "failed" }, "处理失败"],
    [{ processingState: "ready", safetyState: "uncertain" }, "等待审核"],
    [{ processingState: "ready", safetyState: "safe" }, "等待审核"],
    [{ outcome: "published", reviewState: "approved", safetyState: "uncertain" }, "审核通过"],
    [{ outcome: "duplicate", reviewState: "approved" }, "审核通过"],
    [{ outcome: "rejected", reviewState: "rejected", processingState: "failed" }, "审核未通过"],
    [{ outcome: "withdrawn" }, "已撤回"],
  ] as const)("maps %j to %s", (patch, expected) => {
    expect(submissionStatus(submission(patch))).toBe(expected);
  });

  it.each(["pending", "blocked", "unavailable"])("retains the approval guard for %s", safetyState => {
    expect(submissionReviewAction(submission({ processingState: "ready", safetyState })).canApprove).toBe(false);
  });
});
