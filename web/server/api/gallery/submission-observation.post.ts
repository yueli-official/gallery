import { isOperationId } from "@yueli/http-runtime";
import { withSafeBffErrors } from "../../utils/safeBff";

const stages = new Set(["prepare", "draft", "init", "transfer", "finalize", "submit"]);
const codePattern = /^(?:asset|gallery|foundation)\.[a-z][a-z0-9._-]{1,110}$/;

export default withSafeBffErrors(defineEventHandler(async (event) => {
  const config = useRuntimeConfig(event);
  const origin = new URL(config.public.oidcRedirectUri).origin;
  if (getRequestHeader(event, "origin") !== origin) throw createError({ statusCode: 403 });
  if (getRequestHeader(event, "content-type") !== "application/json") throw createError({ statusCode: 400 });
  const bytes = Number(getRequestHeader(event, "content-length"));
  if (!Number.isInteger(bytes) || bytes < 1 || bytes > 1024) throw createError({ statusCode: 413 });
  const userHeaders = await sessionAuthHeaders(event);
  const guest = userHeaders.authorization ? undefined : await guestSessionAuthHeaders(event, config.public.oidcClientId, false);
  if (!userHeaders.authorization && !guest?.authorization) {
    setResponseStatus(event, 204);
    return;
  }
  const data = await readBody<Record<string, unknown>>(event);
  if (data?.stage === "prepare" && data.status === 200) {
    const ids = data.operationIds;
    if (!Array.isArray(ids) || ids.length < 1 || ids.length > 10 || new Set(ids).size !== ids.length ||
      ids.some(id => typeof id !== "string" || !isOperationId(id))) throw createError({ statusCode: 400 });
    for (const operationId of ids) {
      const diagnostic = {
        time: new Date().toISOString(), service: "gallery-browser", route: "/submit", method: "POST",
        version: config.public.diagnosticsBuild, operationId, traceId: operationId,
        stage: "prepare", status: 200, durationMs: 0,
      };
      console.info(JSON.stringify({ schema: "yueli.diagnostics.v1", diagnostic }));
    }
    setResponseStatus(event, 204);
    return;
  }
  if (!data || typeof data.operationId !== "string" || !isOperationId(data.operationId)
    || typeof data.stage !== "string" || !stages.has(data.stage)
    || data.status !== 400) {
    throw createError({ statusCode: 400 });
  }
  const diagnostic = {
    time: new Date().toISOString(), service: "gallery-browser", route: "/submit", method: "POST",
    version: config.public.diagnosticsBuild,
    operationId: data.operationId,
    traceId: typeof data.traceId === "string" && isOperationId(data.traceId) ? data.traceId : data.operationId,
    stage: data.stage, status: data.status, durationMs: 0,
    code: typeof data.code === "string" && codePattern.test(data.code) ? data.code : undefined,
    solutionId: typeof data.solutionId === "string" && isOperationId(data.solutionId) ? data.solutionId : undefined,
    solutionRevision: typeof data.solutionRevision === "number" && Number.isSafeInteger(data.solutionRevision) && data.solutionRevision > 0
      ? data.solutionRevision : undefined,
  };
  console.info(JSON.stringify({ schema: "yueli.diagnostics.v1", diagnostic }));
  setResponseStatus(event, 204);
}));
