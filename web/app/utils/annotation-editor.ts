export type AnnotationStatus = "unmarked" | "review" | "marked" | "edited";
export const annotationStatuses: Record<AnnotationStatus, string> = {
  unmarked: "未标注", review: "待复核", marked: "已标注", edited: "人工修订",
};

export interface AnnotationDocument {
  sceneObservedKeys: string[];
  partialSubjectDetails: { slot: number; position: string; observedKeys: string[] }[];
}

export interface AnnotationRecord {
  imageId: string;
  assetId: string;
  revision: number;
  status: AnnotationStatus;
  document: AnnotationDocument;
}

export interface AnnotationWorkspace {
  version: string;
  terms: { key: string; name: string; group: string; person: boolean; aliases: string[]; definition: string }[];
  items: AnnotationRecord[];
}

// Batch edits intentionally touch only the observed scene, not other people's
// clothing, gestures, inferred labels, or the ordinary submission fields.
export function changeScene(doc: AnnotationDocument, keys: string[], remove: boolean) {
  const next = remove
    ? doc.sceneObservedKeys.filter(key => !keys.includes(key))
    : [...new Set([...doc.sceneObservedKeys, ...keys])];
  return { ...doc, sceneObservedKeys: next };
}

export function addSubject(doc: AnnotationDocument) {
  const people = doc.partialSubjectDetails;
  if (people.length >= 32) return;
  let slot = 1;
  while (people.some(person => person.slot === slot)) slot++;
  const positions = ["左", "右", "前", "后", "中"];
  if (people.length === 1 && people[0]?.position === "主位") people[0].position = "左";
  const position = people.length ? positions.find(value => !people.some(person => person.position === value)) : "主位";
  people.push({ slot, position: position ?? "中", observedKeys: [] });
}

export interface AnnotationChoice {
  value: string;
  label: string;
  group: string;
  description: string;
  aliases: string;
  person: boolean;
}
