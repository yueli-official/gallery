import { describe, expect, it } from "vitest";
import { createUploadBatch, reusableDraft } from "../app/utils/galleryUploadBatch";

describe("gallery upload batches", () => {
  it("keeps every operation, flushes groups of ten and drains the final partial batch once", () => {
    const requests: string[][] = [];
    const batch = createUploadBatch(ids => requests.push(ids));
    const ids = Array.from({ length: 23 }, (_, index) => String(index));
    ids.forEach(id => batch.prepared(id));
    batch.flush();
    batch.flush();
    expect(requests.map(group => group.length)).toEqual([10, 10, 3]);
    expect(requests.flat()).toEqual(ids);
  });
  it("reuses an active draft only for the batch that opened it", () => {
    const batch = {};
    const draft = { id: "draft", state: "active", expiresAt: new Date(Date.now() + 60_000).toISOString() };
    expect(reusableDraft(draft, batch, batch)).toBe(true);
    expect(reusableDraft(draft, {}, batch)).toBe(false);
    expect(reusableDraft(draft, undefined, undefined)).toBe(false);
    for (const state of ["sealed", "cancelled", "committed"]) {
      expect(reusableDraft({ ...draft, state }, batch, batch)).toBe(false);
    }
    expect(reusableDraft({ ...draft, expiresAt: new Date().toISOString() }, batch, batch)).toBe(false);
  });
});
