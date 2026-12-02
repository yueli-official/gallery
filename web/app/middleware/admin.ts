const routeCapabilities: Array<{
  matches: (path: string) => boolean;
  capabilities: string[];
}> = [
  {
    matches: (path) => /^\/manage\/images\/[^/]+$/.test(path),
    capabilities: ["gallery.image.update"],
  },
  {
    matches: (path) => path === "/manage/authorization",
    capabilities: ["authorization.manage"],
  },
  {
    matches: (path) => path === "/manage/discovery",
    capabilities: ["gallery.discovery.read", "gallery.discovery.manage"],
  },
  {
    matches: (path) => path === "/manage/cases",
    capabilities: ["gallery.case.read", "gallery.case.resolve"],
  },
  {
    matches: (path) => path === "/manage/classification",
    capabilities: [
      "gallery.classification.read",
      "gallery.classification.proposal_review",
      "gallery.classification.govern",
    ],
  },
  {
    matches: (path) => path.startsWith("/manage/collections"),
    capabilities: ["gallery.collection.read", "gallery.collection.manage"],
  },
  {
    matches: (path) => path === "/manage/comments",
    capabilities: [
      "gallery.comment.read",
      "gallery.comment.moderate",
      "gallery.comment.delete",
      "authorization.manage",
    ],
  },
  {
    matches: (path) => path === "/manage/submissions",
    capabilities: ["gallery.submission.read", "gallery.submission.review"],
  },
  {
    matches: (path) => path === "/manage/images",
    capabilities: [
      "gallery.image.read",
      "gallery.image.update",
      "gallery.image.hide",
    ],
  },
  {
    matches: (path) => path === "/manage",
    capabilities: ["gallery.dashboard.read"],
  },
];

const managementLandingPages = [
  { path: "/manage", capabilities: ["gallery.dashboard.read"] },
  {
    path: "/manage/images",
    capabilities: [
      "gallery.image.read",
      "gallery.image.update",
      "gallery.image.hide",
    ],
  },
  {
    path: "/manage/comments",
    capabilities: [
      "gallery.comment.read",
      "gallery.comment.moderate",
      "gallery.comment.delete",
      "authorization.manage",
    ],
  },
  {
    path: "/manage/submissions",
    capabilities: ["gallery.submission.read", "gallery.submission.review"],
  },
  {
    path: "/manage/collections",
    capabilities: ["gallery.collection.read", "gallery.collection.manage"],
  },
  {
    path: "/manage/classification",
    capabilities: [
      "gallery.classification.read",
      "gallery.classification.proposal_review",
      "gallery.classification.govern",
    ],
  },
  {
    path: "/manage/cases",
    capabilities: ["gallery.case.read", "gallery.case.resolve"],
  },
  {
    path: "/manage/discovery",
    capabilities: ["gallery.discovery.read", "gallery.discovery.manage"],
  },
  { path: "/manage/authorization", capabilities: ["authorization.manage"] },
] as const;

export default defineNuxtRouteMiddleware(async (to) => {
  try {
    const { refresh } = useGalleryAdministratorClaim();
    const setup = await refresh();
    if (!setup.claimed) {
      if (to.path !== "/manage/setup") return navigateTo("/manage/setup");
      return;
    }
    if (to.path === "/manage/setup") return navigateTo("/manage");
    const { can, canManage, refreshMe } = useGalleryMe();
    const failure = await refreshMe();
    if (failure) throw failure;

    const requirement = routeCapabilities.find((item) => item.matches(to.path));
    if (requirement?.capabilities.some(can)) return;

    if (!canManage.value) throw createError({ statusCode: 403 });
    const landing = managementLandingPages.find((item) =>
      item.capabilities.some(can),
    );
    if (to.path === "/manage" && landing && landing.path !== to.path) return navigateTo(landing.path);
    throw createError({ statusCode: 403 });
  } catch (cause) {
    const error = createError<{ returnTo?: string }>(cause as Error);
    error.data = { ...error.data, returnTo: to.fullPath };
    error.fatal = true;
    throw error;
  }
});
