import { describe, expect, it } from "vitest";
import { groupAdminModels } from "./AdminLayout";

describe("groupAdminModels", () => {
  it("places a model with group 'catalog' under 'Catalog'", () => {
    const result = groupAdminModels([
      {
        name: "categories",
        verbose_name: "Category",
        verbose_name_plural: "Categories",
        group: "catalog",
      },
      {
        name: "products",
        verbose_name: "Product",
        verbose_name_plural: "Products",
        group: "catalog",
      },
    ]);

    expect(result).toHaveLength(1);
    expect(result[0].label).toBe("Catalog");
    expect(result[0].models.map((m) => m.name)).toEqual([
      "categories",
      "products",
    ]);
  });

  it("prioritizes config model_groups over model.group and derived name", () => {
    const result = groupAdminModels(
      [
        {
          name: "catalog.categories",
          verbose_name: "Category",
          verbose_name_plural: "Categories",
          group: "catalog",
        },
        {
          name: "orders.orders",
          verbose_name: "Order",
          verbose_name_plural: "Orders",
        },
      ],
      {
        model_groups: [{ label: "Merchandising", models: ["catalog.categories"] }],
      }
    );

    expect(result.map((g) => g.label)).toEqual(["Merchandising", "Orders"]);
    expect(result[0].models.map((m) => m.name)).toEqual(["catalog.categories"]);
    expect(result[1].models.map((m) => m.name)).toEqual(["orders.orders"]);
  });

  it("puts ungrouped models in 'Other' sorted last when other groups exist", () => {
    const result = groupAdminModels([
      {
        name: "settings",
        verbose_name: "Setting",
        verbose_name_plural: "Settings",
      },
      {
        name: "orders",
        verbose_name: "Order",
        verbose_name_plural: "Orders",
        group: "sales",
      },
      {
        name: "categories",
        verbose_name: "Category",
        verbose_name_plural: "Categories",
        group: "catalog",
      },
    ]);

    expect(result.map((g) => g.label)).toEqual(["Catalog", "Sales", "Other"]);
    expect(result[2].models.map((m) => m.name)).toEqual(["settings"]);
  });

  it("keeps empty label when ungrouped models are the only group", () => {
    const result = groupAdminModels([
      {
        name: "products",
        verbose_name: "Product",
        verbose_name_plural: "Products",
      },
      {
        name: "categories",
        verbose_name: "Category",
        verbose_name_plural: "Categories",
      },
    ]);

    expect(result).toHaveLength(1);
    expect(result[0].label).toBe("");
    expect(result[0].models.map((m) => m.name)).toEqual([
      "categories",
      "products",
    ]);
  });
});
