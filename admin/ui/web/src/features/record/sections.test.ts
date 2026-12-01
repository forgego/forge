import { describe, expect, it } from "vitest";
import type { FieldMetadata } from "../../api/types";
import { buildFieldSections, getObjectRepr } from "./sections";

const makeField = (
  name: string,
  overrides: Partial<FieldMetadata> = {}
): FieldMetadata => ({
  name,
  label: name,
  type: "string",
  widget: "text",
  required: false,
  read_only: false,
  ...overrides,
});

describe("buildFieldSections", () => {
  const fields: FieldMetadata[] = [
    makeField("id", { read_only: true }),
    makeField("name"),
    makeField("sku"),
    makeField("description", { widget: "textarea" }),
    makeField("notes"),
    makeField("created_at", { read_only: true }),
  ];

  it("places all visible fields in a single Details section when no fieldsets are defined", () => {
    const sections = buildFieldSections(fields, undefined, "edit");
    expect(sections).toHaveLength(1);
    expect(sections[0].title).toBe("Details");
    expect(sections[0].fields.map((f) => f.name)).toEqual([
      "name",
      "sku",
      "description",
      "notes",
      "created_at",
    ]);
  });

  it("groups fields by fieldsets and places unassigned fields in a trailing Other section", () => {
    const sections = buildFieldSections(
      fields,
      [
        { name: "Identity", fields: ["name", "sku"] },
        {
          name: "Advanced",
          fields: ["notes"],
          collapsed: true,
          description: "Extra info",
        },
      ],
      "edit"
    );

    expect(sections.map((s) => s.title)).toEqual([
      "Identity",
      "Advanced",
      "Other",
    ]);
    expect(sections[0].fields.map((f) => f.name)).toEqual(["name", "sku"]);
    expect(sections[1].collapsed).toBe(true);
    expect(sections[1].description).toBe("Extra info");
    expect(sections[2].fields.map((f) => f.name)).toEqual([
      "description",
      "created_at",
    ]);
  });

  it("excludes read-only fields in create mode and omits empty fieldsets", () => {
    const sections = buildFieldSections(
      fields,
      [
        { name: "Identity", fields: ["name"] },
        { name: "Audit", fields: ["created_at"] },
      ],
      "create"
    );

    expect(sections.map((s) => s.title)).toEqual(["Identity", "Other"]);
    expect(sections[1].fields.map((f) => f.name)).toEqual([
      "sku",
      "description",
      "notes",
    ]);
  });
});

describe("getObjectRepr", () => {
  it("picks object_repr, name, title, or falls back to #id", () => {
    expect(getObjectRepr({ object_repr: "Order #9", name: "Ignored" }, "9")).toBe("Order #9");
    expect(getObjectRepr({ name: "Field Jacket" }, "4")).toBe("Field Jacket");
    expect(getObjectRepr({ title: "Autumn" }, "4")).toBe("Autumn");
    expect(getObjectRepr({}, "42")).toBe("#42");
  });
});
