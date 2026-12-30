// Category types and checks for API responses. Browser and server code can both
// use this file.

export const categoryKinds = {
  income: "Income",
  spending: "Spending",
  savings: "Savings",
} as const;

export type CategoryKind = keyof typeof categoryKinds;

export type Category = {
  id: string;
  name: string;
  kind: CategoryKind;
  createdAt: string;
};

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

/** Checks a category from the API. Throws if it isn't in the expected format. */
export function parseCategory(value: unknown): Category {
  if (
    !isRecord(value) ||
    typeof value.id !== "string" ||
    !/^\d+$/.test(value.id) ||
    typeof value.name !== "string" ||
    typeof value.kind !== "string" ||
    // hasOwn, not "in", so inherited names such as "toString" don't count.
    !Object.hasOwn(categoryKinds, value.kind) ||
    typeof value.created_at !== "string"
  ) {
    throw new Error("unexpected category format");
  }
  return {
    id: value.id,
    name: value.name,
    kind: value.kind as CategoryKind,
    createdAt: value.created_at,
  };
}

/** Checks the response from GET /api/categories. */
export function parseCategoryList(value: unknown): Category[] {
  if (!isRecord(value) || !Array.isArray(value.categories)) {
    throw new Error("unexpected category list format");
  }
  return value.categories.map(parseCategory);
}

/** Groups categories by kind, keeping the API's order within each kind. */
export function groupByKind(categories: Category[]): Record<CategoryKind, Category[]> {
  const groups: Record<CategoryKind, Category[]> = { income: [], spending: [], savings: [] };
  for (const category of categories) {
    groups[category.kind].push(category);
  }
  return groups;
}
