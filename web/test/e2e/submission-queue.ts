import { expect, type Page } from "@playwright/test";
import { settleNuxt } from "./runtime";

export async function checkSubmissionQueue(page: Page, origin: string) {
  const submissionOptions = {
    guestSubmissionsEnabled: true, guestSubmissionHourlyLimit: 20, guestSubmissionDailyLimit: 20,
    memberSubmissionsEnabled: true, memberSubmissionDailyLimit: 20, adminSubmissionDailyLimit: 20,
    categories: [{ id: "a", name: "动漫", slug: "illustration" }, { id: "b", name: "游戏", slug: "game" }],
    facets: [{ id: "scene", name: "场景", slug: "scene", minValues: 1, maxValues: 1,
      values: [{ id: "outdoors", name: "户外", slug: "nature" }] }],
  };
  const transfers: string[] = [];
  const finalized: string[] = [];
  const submissions: Array<{ title: string; assetId: string; primaryCategoryId: string; facets: unknown[] }> = [];
  let release!: () => void;
  const gate = new Promise<void>(resolve => { release = resolve; });
  await page.route("**/api/gallery/submission-options", route => route.fulfill({ json: submissionOptions }));
  await page.route("**/api/gallery/submission-observation", route => route.fulfill({ status: 204 }));
  await page.route("**/api/gallery/diagnostic-guidance", route => route.fulfill({ json: { nodes: {}, solutions: [] } }));
  await page.route("**/asset-api/api/v1/**", async route => {
    const path = new URL(route.request().url()).pathname;
    if (path.endsWith("/drafts")) {
      return route.fulfill({ json: { id: "test-draft", expiresAt: new Date(Date.now() + 60000).toISOString(), state: "active" } });
    }
    if (path.endsWith("/upload-init")) {
      const name = route.request().postDataJSON().filename;
      return route.fulfill({ json: { uploadToken: name, uploadUrl: "/api/v1/assets/blob/" + name } });
    }
    if (path.includes("/blob/")) {
      transfers.push(path.split("/").pop()!);
      return route.fulfill({ status: 200 });
    }
    if (path.endsWith("/finalize")) {
      expect(route.request().postDataJSON()).toMatchObject({ deferPreviews: true, draftSessionId: "test-draft" });
      const token = route.request().postDataJSON().uploadToken;
      finalized.push(token);
      if (token === "first.webp") await gate;
      return route.fulfill({ json: { asset: { id: token } } });
    }
    return route.abort();
  });
  await page.route("**/api/gallery/submissions", async route => {
    const body = route.request().postDataJSON();
    submissions.push(body);
    if (submissions.length === 2) return route.abort("failed");
    return route.fulfill({ status: 201, json: { submission: { id: body.assetId, processingState: "queued", outcome: "pending" } } });
  });

  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto(new URL("/me", origin).toString());
  await settleNuxt(page);
  const nav = page.getByRole("navigation", { name: "移动主导航" });
  await nav.getByRole("link", { name: "投稿" }).click();
  const png = await page.evaluate(() => {
    const canvas = document.createElement("canvas");
    canvas.width = 256;
    canvas.height = 320;
    const context = canvas.getContext("2d")!;
    const gradient = context.createLinearGradient(0, 0, 220, 270);
    gradient.addColorStop(0, "#fadcbd");
    gradient.addColorStop(1, "#7387ac");
    context.fillStyle = gradient;
    context.fillRect(0, 0, 256, 320);
    return canvas.toDataURL("image/png").split(",")[1]!;
  });
  await page.getByLabel("选择投稿图片").setInputFiles(["first", "second", "third"].map(name => ({
    name: name + ".png", mimeType: "image/png", buffer: Buffer.from(png, "base64"),
  })));
  await page.getByRole("button", { name: "批量设置" }).click();
  await page.getByRole("button", { name: "游戏", exact: true }).click();
  await page.getByRole("button", { name: "户外", exact: true }).click();
  await page.getByRole("button", { name: "应用到待提交图片" }).click();
  const title = page.getByPlaceholder("图片标题");
  await title.fill("远山");
  await title.blur();
  const guarded = () => page.evaluate(() => !window.dispatchEvent(new Event("beforeunload", { cancelable: true })));
  expect(await guarded()).toBe(true);
  await nav.getByRole("link", { name: "我的" }).click();
  await expect(page.getByRole("link", { name: /3 张待提交/ })).toBeVisible();
  await page.goBack();
  await expect.poll(() => page.getByAltText("远山", { exact: true }).evaluate((img: HTMLImageElement) => img.naturalWidth)).toBe(256);
  await expect(title).toHaveValue("远山");
  await expect(page.getByRole("button", { name: "游戏", exact: true })).toHaveAttribute("aria-pressed", "true");
  await expect(page.getByRole("button", { name: "户外", exact: true })).toHaveAttribute("aria-pressed", "true");
  await page.getByRole("button", { name: "提交 3 张" }).click();
  try {
    await expect.poll(() => [...finalized]).toEqual(["first.webp", "second.webp"]);
    await expect(page.getByText(/保存图片/).first()).toBeVisible();
    expect(submissions).toHaveLength(0);
    await nav.getByRole("link", { name: "我的" }).click();
    await expect(page.getByRole("link", { name: /投稿中/ })).toBeVisible();
    expect(await guarded()).toBe(true);
    expect(transfers).toHaveLength(2);
  } finally {
    release();
  }
  await page.getByRole("link", { name: /1 张投稿失败/ }).click();
  expect(await guarded()).toBe(true);
  expect(submissions.map(body => body.title)).toEqual(["远山", "second", "third"]);
  expect(submissions[2]).toMatchObject({
    primaryCategoryId: "b", facets: [{ facetId: "scene", valueIds: ["outdoors"] }],
  });
  await page.getByRole("button", { name: /重试 1 张/ }).click();
  await expect(page.getByText("3 张已提交", { exact: true })).toBeVisible();
  await expect(page.getByText(/可以关闭页面/)).toBeVisible();
  expect(submissions.map(body => body.assetId)).toEqual(["first.webp", "second.webp", "third.webp", "second.webp"]);
  expect(transfers).toEqual(["first.webp", "second.webp", "third.webp"]);
  expect(finalized).toEqual(transfers);
  expect(await guarded()).toBe(false);
  await nav.getByRole("link", { name: "我的" }).click();
  await page.getByRole("button", { name: "清除已完成的投稿队列" }).click();
  await nav.getByRole("link", { name: "投稿" }).click();
  await expect(title).toHaveCount(0);
}

export async function checkSubmissionPreviews(page: Page, origin: string) {
  await page.setViewportSize({ width: 390, height: 844 });
  let reads = 0;
  let release!: () => void;
  const gate = new Promise<void>(resolve => { release = resolve; });
  await page.route("**/api/gallery/me/submissions**", async route => {
    const initial = ++reads === 1;
    if (!initial) await gate;
    const items = [
      { id: "a", title: "雨后的街灯", processingState: initial ? "processing" : "ready" },
      { id: "b", title: "湖边的早晨", processingState: "failed", failureCode: "preview_generation_failed" },
    ].map(item => ({ outcome: "pending", reviewState: "pending", reviewNote: "", safetyState: "uncertain", ...item }));
    await route.fulfill({ json: { items, total: items.length, size: 20, page: 1 } });
  });
  await page.goto(new URL("/submissions", origin).toString());
  await settleNuxt(page);
  const current = page.getByRole("article").filter({ hasText: "雨后的街灯" });
  const failed = page.getByRole("article").filter({ hasText: "湖边的早晨" });
  try {
    await expect(current).toContainText("正在生成预览");
    await expect(failed).toContainText("等待重试");
    await expect.poll(() => reads, { timeout: 12000 }).toBe(2);
    // The previous page must stay usable during a slow refresh.
    await expect(current.getByRole("button", { name: "撤回" })).toBeEnabled();
  } finally {
    release();
  }
  await expect(current).toContainText("等待审核");
  await expect(failed.getByRole("button", { name: "撤回" })).toBeEnabled();
}
