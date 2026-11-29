import type { Metadata } from "../../api/types";
import { getFieldFlags, type FieldMetadataWithExtras } from "./schemaUtils";

interface SchemaFieldsTableProps {
  detailMeta: Metadata | undefined;
}

export function SchemaFieldsTable({ detailMeta }: SchemaFieldsTableProps) {
  return (
    <section
      data-testid="schema-fields-panel"
      aria-labelledby="schema-fields-heading"
      className="overflow-hidden rounded-lg border border-border bg-surface-2"
    >
      <header className="flex flex-wrap items-center justify-between gap-2 border-b border-border px-4 py-3">
        <h2
          id="schema-fields-heading"
          className="font-display text-lead text-foreground"
        >
          Fields
        </h2>
        {detailMeta && (
          <span className="font-mono text-meta text-subtle-foreground">
            {detailMeta.fields.length}{" "}
            {detailMeta.fields.length === 1 ? "field" : "fields"}
            {detailMeta.list_display?.length
              ? ` · list shows ${detailMeta.list_display.join(", ")}`
              : ""}
          </span>
        )}
      </header>
      <div className="overflow-x-auto">
        <table className="w-full border-collapse text-body">
          <thead>
            <tr className="border-b border-border text-left text-meta font-medium text-subtle-foreground">
              <th className="px-4 py-2.5">Field</th>
              <th className="px-4 py-2.5">Type</th>
              <th className="px-4 py-2.5">Label</th>
              <th className="px-4 py-2.5">Flags</th>
            </tr>
          </thead>
          <tbody>
            {(detailMeta?.fields ?? []).map((field) => {
              const flags = getFieldFlags(
                field as FieldMetadataWithExtras,
                detailMeta ?? {}
              );
              return (
                <tr
                  key={field.name}
                  className="border-b border-border-subtle last:border-b-0"
                >
                  <td className="px-4 py-2.5 align-top font-mono text-foreground">
                    {field.name}
                  </td>
                  <td className="px-4 py-2.5 align-top font-mono text-muted-foreground">
                    {field.type}
                  </td>
                  <td className="px-4 py-2.5 align-top text-foreground">
                    {field.label || field.name}
                  </td>
                  <td className="px-4 py-2.5 align-top">
                    <div className="flex flex-wrap gap-1.5">
                      {flags.map((flag) => (
                        <span
                          key={flag}
                          className="inline-flex items-center rounded-sm border border-border bg-surface-1 px-1.5 py-0.5 text-meta text-muted-foreground"
                        >
                          {flag}
                        </span>
                      ))}
                    </div>
                  </td>
                </tr>
              );
            })}
            {detailMeta && detailMeta.fields.length === 0 && (
              <tr>
                <td
                  colSpan={4}
                  className="px-4 py-6 text-center text-meta text-subtle-foreground"
                >
                  No fields declared in metadata.
                </td>
              </tr>
            )}
          </tbody>
        </table>
      </div>
    </section>
  );
}
