import type { ViewerNavigationSession } from "~/utils/viewerSequence";

export function useGalleryViewerNavigation(currentId = "") {
  return useState<ViewerNavigationSession>("gallery-viewer-navigation", () =>
    createViewerNavigationSession(currentId),
  );
}

// The public layout survives stepping through several photos. Remember only
// the list we actually left, never a scroll offset from a different query.
export function useGalleryViewerReturn() {
  if (import.meta.server) return;
  const router = useRouter();
  const nuxt = useNuxtApp();
  const isImage = (path: string) => /^\/images\/[^/]+\/?$/.test(path);
  let entering = false;
  let origin: { url: string; top: number; href: string } | undefined;

  const unregister = router.beforeEach((to, from) => {
    entering = isImage(to.path) && !isImage(from.path);
    if (isImage(to.path)) {
      if (isImage(from.path)) {
        to.meta.scrollToTop = false;
      } else {
        origin = { url: from.fullPath, top: window.scrollY, href: to.path };
      }
    } else if (isImage(from.path) && origin?.url === to.fullPath) {
      to.meta.scrollToTop = false;
    } else {
      origin = undefined;
    }
  });
  onScopeDispose(unregister);

  // A change of image can still emit loading:end while leaving the viewer.
  // Wait for the new page's suspense boundary to resolve before restoring.
  const unhook = nuxt.hook("page:finish", () => {
    const route = router.currentRoute.value;
    if (entering && isImage(route.path)) {
      entering = false;
      window.scrollTo({ top: 0, behavior: "instant" });
      return;
    }
    if (!origin || route.fullPath !== origin.url) return;
    const { top, href } = origin;
    origin = undefined;
    const links = document.querySelectorAll<HTMLAnchorElement>("#public-main a[href]");
    const link = Array.from(links).find(item => item.pathname === href);
    link?.focus({ preventScroll: true });
    window.scrollTo({ top, behavior: "instant" });
  });
  onScopeDispose(unhook);
}
