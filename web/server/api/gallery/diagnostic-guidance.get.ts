export default defineEventHandler(async () => {
  const baseURL = process.env.DIAGNOSTICS_GUIDANCE_BASE;
  if (!baseURL) return { nodes: {}, solutions: [] };
  return await $fetch("/v1/diagnostics/guidance", {
    baseURL, timeout: 1500, retry: 0, redirect: "error",
  });
});
