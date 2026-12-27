import type { GalleryClassificationNode } from "../types/gallery";

const containers = new Set(["independent-characters", "unassigned-characters"]);

export function workKind(node: Pick<GalleryClassificationNode, "slug" | "parentId">) {
  if (node.parentId) return "角色";
  return containers.has(node.slug) ? "角色分组" : "游戏";
}

// The catalog owns the relationship. Derived games are shown in the form but
// never copied into assignments or counted against the user's limit.
export function workChoices(nodes: GalleryClassificationNode[], selectedIds: string[]) {
  const selected = new Set(selectedIds);
  const byId = new Map(nodes.map(node => [node.id, node]));
  const games = nodes.filter(node => workKind(node) === "游戏");
  const characters = nodes.filter(node => workKind(node) === "角色");
  const inferred = new Set<string>();
  for (const role of characters) {
    if (!selected.has(role.id)) continue;
    const visited = new Set<string>();
    let root = role;
    while (root.parentId && !visited.has(root.id)) {
      visited.add(root.id);
      const parent = byId.get(root.parentId);
      if (!parent) break;
      root = parent;
    }
    if (workKind(root) === "游戏" && !selected.has(root.id)) inferred.add(root.id);
  }
  return {
    games, characters,
    inferred: games.filter(node => inferred.has(node.id)),
    // An explicitly assigned organizing node can still be removed.
    containers: nodes.filter(node => workKind(node) === "角色分组" && selected.has(node.id)),
  };
}

export function assignedWorkValues(nodes: GalleryClassificationNode[], ids: string[]) {
  const { games, characters, inferred } = workChoices(nodes, ids);
  return [
    ...characters.filter(node => ids.includes(node.id)),
    ...games.filter(node => ids.includes(node.id) || inferred.includes(node)),
  ];
}

export function inferredGameCategory(
  nodes: GalleryClassificationNode[], ids: string[], categories: GalleryClassificationNode[],
) {
  const { games, inferred } = workChoices(nodes, ids);
  if (!inferred.length && !games.some(game => ids.includes(game.id))) return "";
  return categories.find(node => node.slug === "game")?.id ?? "";
}
