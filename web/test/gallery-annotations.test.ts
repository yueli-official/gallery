import { describe, it, expect } from "vitest";
import type { GalleryClassificationNode, GalleryFacet, GalleryFeatureOption } from "../app/types/gallery";
import { workChoices, assignedWorkValues, inferredGameCategory } from "../app/utils/work-choices";
import { mergeSubmissionFacets } from "../app/utils/gallerySubmissionBatch";
import { featureGroups, hasAlternatives, toggleFeatureSelection } from "../app/utils/feature-filters";
import { galleryCatalogQuery, galleryCatalogRequest, parseGalleryCatalogState } from "../app/utils/catalog";
import { addSubject, changeScene, type AnnotationDocument } from "../app/utils/annotation-editor";

function node(id: string, name: string, parentId?: string): GalleryClassificationNode {
  return { id, name, slug: id, parentId, count: 0, selected: false };
}
const values = [
  node("blue", "碧蓝档案"), node("other", "其他游戏"),
  node("plana", "普拉娜", "blue"), node("mutsuki", "睦月", "blue"),
  node("independent-characters", "独立角色"), node("guest", "小月", "independent-characters"),
];
const work: GalleryFacet = { id: "w", slug: "work", name: "游戏和角色", values, minValues: 0, maxValues: 3 };

describe("游戏与角色", () => {
  it("selecting characters implies their game once without adding assignments", () => {
    const selection = ["mutsuki", "plana", "guest"];
    const choices = workChoices(values, selection);
    expect(choices.games.map(g => g.name)).toEqual(["碧蓝档案", "其他游戏"]);
    expect(choices.characters.map(g => g.name)).toEqual(["普拉娜", "睦月", "小月"]);
    expect(choices.inferred.map(g => g.name)).toEqual(["碧蓝档案"]);
    expect(assignedWorkValues(values, [...selection, "blue"]).map(g => g.name))
      .toEqual(["普拉娜", "睦月", "小月", "碧蓝档案"]);
    expect(selection).toEqual(["mutsuki", "plana", "guest"]);
    expect(workChoices(values, ["guest"]).inferred).toEqual([]);
    const categories = [node("game", "游戏")];
    expect(inferredGameCategory(values, ["plana"], categories)).toBe("game");
    expect(inferredGameCategory(values, ["blue"], categories)).toBe("game");
    expect(inferredGameCategory(values, ["guest"], categories)).toBe("");
  });
  it("keeps the other field and other facets in batch edits and detects overflow before applying", () => {
    const current = { w: ["other", "plana"], unrelated: ["keep"] };
    expect(mergeSubmissionFacets(current, { w: ["blue"] }, [work]))
      .toEqual({ w: ["plana", "blue"], unrelated: ["keep"] });
    expect(mergeSubmissionFacets(current, { w: ["guest"] }, [work])?.w).toEqual(["other", "guest"]);
    expect(mergeSubmissionFacets(current, { w: ["blue", "mutsuki"] }, [work])?.w).toEqual(["blue", "mutsuki"]);
    expect(mergeSubmissionFacets(current, { w: [] }, [work])).toEqual(current);
    expect(mergeSubmissionFacets(current, { w: ["plana", "mutsuki", "guest"] }, [work])).toBeNull();
    expect(current.w).toEqual(["other", "plana"]);
  });
});

describe("特征筛选", () => {
  const choices: GalleryFeatureOption[] = [
    { key: "blue", name: "蓝发", group: "发色", tier: 1, person: true, count: 6 },
    { key: "gray", name: "灰发", group: "发色", tier: 1, person: true, count: 2 },
    { key: "maid", name: "女仆服", group: "服装", tier: 2, aliases: ["女仆装"], person: true, count: 3 },
  ];
  it("matches aliases and knows when a group can be intersected", () => {
    expect(featureGroups(choices, " 女仆装 ")).toEqual([{ name: "服装", tier: 2, items: [choices[2]] }]);
    expect(featureGroups(choices, "发色")[0]?.items.length).toBe(2);
    expect(hasAlternatives(choices, ["blue", "maid"])).toBe(false);
    expect(hasAlternatives(choices, ["blue", "gray"])).toBe(true);
  });
  it("moves a term between include and exclude without contradictory conditions", () => {
    expect(toggleFeatureSelection(["blue"], ["maid"], "blue", true))
      .toEqual({ features: [], exclude: ["maid", "blue"] });
    expect(toggleFeatureSelection(["blue"], ["maid"], "maid", false))
      .toEqual({ features: ["blue", "maid"], exclude: [] });
    expect(toggleFeatureSelection(["blue"], ["maid"], "maid", true))
      .toEqual({ features: ["blue"], exclude: [] });
  });
  it("round-trips independent work sections, exclusions and same-person searches", () => {
    const input = { facets: "work:blue,work:plana", grouped: "true", samePerson: "true", features: "blue,maid", exclude: "gray", matchAll: "true" };
    const state = parseGalleryCatalogState(input);
    expect(galleryCatalogRequest(state)).toMatchObject({ ...input, grouped: true, samePerson: true, matchAll: true });
    expect(parseGalleryCatalogState(galleryCatalogQuery(state))).toEqual(state);
    const existing = parseGalleryCatalogState({ facets: "work:blue,work:other" });
    expect(galleryCatalogRequest(existing).grouped).toBeUndefined();
  });
});

describe("整图与人物标注", () => {
  it("batch changes affect only direct scene keys and do not mutate the original", () => {
    const doc: AnnotationDocument = { sceneObservedKeys: ["duo"], partialSubjectDetails: [{slot: 1, position:"左", observedKeys:["blue"]}] };
    const changed = changeScene(doc, ["duo", "outdoor"], false);
    expect(changed.sceneObservedKeys).toEqual(["duo", "outdoor"]);
    expect(changeScene(changed, ["duo", "blue"], true)).toEqual({ ...doc, sceneObservedKeys: ["outdoor"] });
    expect(doc.sceneObservedKeys).toEqual(["duo"]);
  });
  it("adds distinct subject slots without transferring their observations", () => {
    const doc: AnnotationDocument = { sceneObservedKeys: [], partialSubjectDetails: [] };
    addSubject(doc);
    doc.partialSubjectDetails[0]!.observedKeys.push("blue");
    addSubject(doc);
    expect(doc.partialSubjectDetails).toEqual([{slot: 1, position:"左", observedKeys:["blue"]}, {slot: 2, position:"右", observedKeys:[]}]);
    doc.partialSubjectDetails.shift();
    addSubject(doc);
    expect(doc.partialSubjectDetails.map(x => x.slot)).toEqual([2, 1]);
  });
});
