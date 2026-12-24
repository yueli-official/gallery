// Preparation success is best-effort. Failures still travel immediately with
// their own trace, recovery code and solution revision.
export function createUploadBatch(report: (operationIds: string[]) => void) {
  let pending: string[] = [];
  function flush() {
    if (!pending.length) return;
    const operations = pending;
    pending = [];
    report(operations);
  }
  return {
    prepared(operationId: string) {
      pending.push(operationId);
      if (pending.length === 10) flush();
    },
    flush,
  };
}

export function reusableDraft(
  current: { id: string; state: string; expiresAt: string } | null,
  batch: object | undefined,
  openedFor: object | undefined,
) {
  return !!current?.id && !!batch && openedFor === batch && current.state === "active"
    && Date.parse(current.expiresAt) > Date.now() + 30_000;
}
