import type {
  FieldMetadata,
  FieldsetMetadata,
  Metadata,
} from "../../api/types";
import type { InlineRelationDetail } from "../../components/form/types";

export interface FieldSection {
  id: string;
  title: string;
  description?: string;
  collapsed: boolean;
  fields: FieldMetadata[];
}

export interface OutlineSectionItem {
  id: string;
  label: string;
  kind: "fieldset" | "inline" | "history" | "json";
  errorCount: number;
  changedCount: number;
  testId?: string;
}

function slugify(value: string): string {
  const slug = value
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, "-")
    .replace(/^-+|-+$/g, "");
  return slug || "group";
}

/**
 * Groups visible model fields into sections based on `metadata.fieldsets`.
 * Unassigned fields fall into a trailing "Other" section; when no fieldsets
 * are configured, all fields live in a single "Details" section.
 */
export function buildFieldSections(
  fields: FieldMetadata[],
  fieldsets: FieldsetMetadata[] | undefined,
  mode: "create" | "edit" | "detail"
): FieldSection[] {
  const visibleFields = fields.filter(
    (f) => f.name !== "id" && !(f.read_only && mode === "create")
  );

  if (visibleFields.length === 0) {
    return [];
  }

  if (!fieldsets || fieldsets.length === 0) {
    return [
      {
        id: "section-details",
        title: "Details",
        collapsed: false,
        fields: visibleFields,
      },
    ];
  }

  const byName = new Map(visibleFields.map((f) => [f.name, f]));
  const assigned = new Set<string>();
  const sections: FieldSection[] = [];

  fieldsets.forEach((fs, index) => {
    const fsFields: FieldMetadata[] = [];
    for (const fieldName of fs.fields ?? []) {
      const field = byName.get(fieldName);
      if (field && !assigned.has(field.name)) {
        assigned.add(field.name);
        fsFields.push(field);
      }
    }
    if (fsFields.length === 0) return;

    sections.push({
      id: `section-${index}-${slugify(fs.name)}`,
      title: fs.name,
      description: fs.description,
      collapsed: Boolean(fs.collapsed),
      fields: fsFields,
    });
  });

  const remaining = visibleFields.filter((f) => !assigned.has(f.name));
  if (remaining.length > 0) {
    sections.push({
      id: "section-other",
      title: "Other",
      collapsed: false,
      fields: remaining,
    });
  }

  return sections;
}

export function getObjectRepr(
  objectData: Record<string, any> | undefined,
  objectId: string
): string {
  if (!objectData) return `#${objectId}`;
  const candidate =
    objectData.object_repr ??
    objectData.name ??
    objectData.title ??
    objectData.label ??
    objectData.number ??
    objectData.email ??
    objectData.username;
  if (candidate !== undefined && candidate !== null && String(candidate).trim() !== "") {
    return String(candidate);
  }
  return `#${objectId}`;
}

export type StatusTone = "success" | "warning" | "danger" | "neutral";

export function getStatusInfo(
  metadata: Metadata,
  objectData: Record<string, any> | undefined
): { label: string; tone: StatusTone } | null {
  if (!objectData) return null;
  const statusField = metadata.fields.find(
    (f) =>
      f.name === "status" ||
      f.name === "state" ||
      f.name === "is_active" ||
      f.name === "active"
  );
  if (!statusField) return null;
  const raw = objectData[statusField.name];
  if (raw === undefined || raw === null || raw === "") return null;

  const normalized = String(raw).toLowerCase();
  let tone: StatusTone = "neutral";
  if (
    raw === true ||
    [
      "active",
      "published",
      "completed",
      "enabled",
      "open",
      "paid",
      "approved",
      "fulfilled",
    ].includes(normalized)
  ) {
    tone = "success";
  } else if (["pending", "draft", "processing"].includes(normalized)) {
    tone = "warning";
  } else if (
    raw === false ||
    [
      "failed",
      "cancelled",
      "canceled",
      "rejected",
      "archived",
      "disabled",
    ].includes(normalized)
  ) {
    tone = "danger";
  }

  const label =
    typeof raw === "boolean"
      ? statusField.name === "is_active" || statusField.name === "active"
        ? raw
          ? "Active"
          : "Inactive"
        : raw
          ? "Yes"
          : "No"
      : String(raw);

  return { label, tone };
}

export function countInlineChanges(
  details: InlineRelationDetail[],
  inlineData: Record<string, any[]>,
  inlineOriginal: Record<string, any[]>
): number {
  let changes = 0;
  for (const detail of details) {
    const key = detail.relation.name;
    const current = inlineData[key] ?? [];
    const original = inlineOriginal[key] ?? [];
    if (JSON.stringify(current) !== JSON.stringify(original)) {
      changes += Math.max(1, Math.abs(current.length - original.length));
    }
  }
  return changes;
}

interface BuildOutlineItemsParams {
  sections: FieldSection[];
  mergedFieldErrors: Record<string, string[]>;
  changedFieldNames: Set<string>;
  mode: "create" | "edit" | "detail";
  inlineRelationDetails: InlineRelationDetail[];
  inlineData: Record<string, any[]>;
  inlineOriginal: Record<string, any[]>;
  isExisting: boolean;
}

/**
 * Builds sidebar outline navigation items for fieldsets, inline relations, history, and JSON.
 */
export function buildOutlineItems({
  sections,
  mergedFieldErrors,
  changedFieldNames,
  mode,
  inlineRelationDetails,
  inlineData,
  inlineOriginal,
  isExisting,
}: BuildOutlineItemsParams): OutlineSectionItem[] {
  const items: OutlineSectionItem[] = sections.map((sec, index) => ({
    id: sec.id,
    label: sec.title,
    kind: "fieldset",
    testId: index === 0 ? "tab-overview" : undefined,
    errorCount: sec.fields.filter(
      (f) => (mergedFieldErrors[f.name]?.length ?? 0) > 0
    ).length,
    changedCount:
      mode === "create"
        ? 0
        : sec.fields.filter((f) => changedFieldNames.has(f.name)).length,
  }));

  for (const detail of inlineRelationDetails) {
    const inlineLabel =
      detail.inlineConfig.label ||
      detail.relation.label ||
      detail.relation.name;
    const changed =
      JSON.stringify(inlineData[detail.relation.name] ?? []) !==
      JSON.stringify(inlineOriginal[detail.relation.name] ?? []);
    items.push({
      id: `section-inline-${detail.relation.name}`,
      label: inlineLabel,
      kind: "inline",
      errorCount: 0,
      changedCount: changed ? 1 : 0,
    });
  }

  if (isExisting) {
    items.push(
      {
        id: "section-history",
        label: "History",
        kind: "history",
        errorCount: 0,
        changedCount: 0,
        testId: "tab-history",
      },
      {
        id: "section-json",
        label: "JSON",
        kind: "json",
        errorCount: 0,
        changedCount: 0,
        testId: "tab-json",
      }
    );
  }

  return items;
}
