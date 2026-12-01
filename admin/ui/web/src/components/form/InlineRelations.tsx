import { Button } from "../ui/button";
import { Plus, X } from "lucide-react";
import { InlineFieldRenderer } from "./InlineFieldRenderer";
import type { InlineRelationDetail } from "./types";

export function getInlineFields(
  inlineMeta: any,
  inlineConfig: any,
  relatedField?: string,
  mode?: "create" | "edit" | "detail"
) {
  const allowedFields = inlineConfig?.fields?.length
    ? new Set(inlineConfig.fields)
    : null;
  return (inlineMeta?.fields ?? []).filter((field: any) => {
    if (field.name === "id") return false;
    if (relatedField && field.name === relatedField) return false;
    if (allowedFields && !allowedFields.has(field.name)) return false;
    if (field.read_only && mode === "create") return false;
    return true;
  });
}

interface InlineRelationsProps {
  details: InlineRelationDetail[];
  metaQueries: any[];
  inlineData: Record<string, any[]>;
  mode: "create" | "edit" | "detail";
  readOnly?: boolean;
  onUpdateRow: (
    relationName: string,
    rowIndex: number,
    fieldName: string,
    value: any
  ) => void;
  onAddRow: (relationName: string) => void;
  onRemoveRow: (relationName: string, rowIndex: number) => void;
}

export function InlineRelations({
  details,
  metaQueries,
  inlineData,
  mode,
  readOnly = false,
  onUpdateRow,
  onAddRow,
  onRemoveRow,
}: InlineRelationsProps) {
  return (
    <>
      {details.map((detail, index) => {
        const inlineMeta = metaQueries[index]?.data;
        const inlineRows = inlineData[detail.relation.name] ?? [];
        const inlineLabel =
          detail.inlineConfig.label ||
          detail.relation.label ||
          detail.relation.name;
        const allowMultiple = detail.inlineConfig.type === "one_to_many";
        const inlineFields = getInlineFields(
          inlineMeta,
          detail.inlineConfig,
          detail.relatedField,
          mode
        );
        const inlineRelByName = new Map(
          (inlineMeta?.relations ?? []).map((rel: any) => [rel.name, rel])
        );
        const sectionId = `section-inline-${detail.relation.name}`;
        const headingId = `${sectionId}-heading`;

        return (
          <section
            key={detail.relation.name}
            id={sectionId}
            aria-labelledby={headingId}
            data-record-section
            className="rounded-lg border border-border bg-surface-2 scroll-mt-20"
          >
            <header className="flex flex-wrap items-center justify-between gap-3 border-b border-border-subtle px-5 py-3.5">
              <div className="flex flex-wrap items-baseline gap-2.5">
                <h2
                  id={headingId}
                  className="font-display text-lead font-semibold text-foreground"
                >
                  {inlineLabel}
                </h2>
                {detail.inlineConfig.type && (
                  <p className="text-meta text-muted-foreground">
                    Inline relation &middot;{" "}
                    {detail.inlineConfig.type.replace(/_/g, " ")}
                  </p>
                )}
              </div>
              {allowMultiple && !readOnly && (
                <Button
                  type="button"
                  variant="outline"
                  size="sm"
                  onClick={() => onAddRow(detail.relation.name)}
                  className="gap-1.5"
                >
                  <Plus className="h-3.5 w-3.5" />
                  Add {inlineLabel}
                </Button>
              )}
            </header>

            <div className="space-y-4 p-5">
              {inlineFields.length === 0 && (
                <p className="text-body text-muted-foreground">
                  No editable fields configured for this inline relation.
                </p>
              )}

              {inlineRows.length === 0 && allowMultiple && (
                <div className="rounded-md border border-dashed border-border-strong p-5 text-center text-body text-muted-foreground">
                  No {inlineLabel} added yet.
                </div>
              )}

              {inlineRows.map((row, rowIndex) => (
                <div
                  key={row?.id || rowIndex}
                  className="space-y-4 rounded-md border border-border-subtle bg-surface-1 p-4"
                >
                  <div className="flex items-center justify-between">
                    <h3 className="text-body font-semibold text-foreground">
                      {inlineLabel}{" "}
                      <span className="font-mono text-meta text-muted-foreground">
                        #{rowIndex + 1}
                      </span>
                    </h3>
                    {allowMultiple && !readOnly && (
                      <Button
                        type="button"
                        variant="ghost"
                        size="sm"
                        aria-label={`Remove ${inlineLabel} ${rowIndex + 1}`}
                        onClick={() =>
                          onRemoveRow(detail.relation.name, rowIndex)
                        }
                        className="h-7 w-7 p-0 text-muted-foreground hover:text-danger"
                      >
                        <X className="h-3.5 w-3.5" />
                      </Button>
                    )}
                  </div>

                  <div className="grid grid-cols-1 gap-x-5 gap-y-4 md:grid-cols-2">
                    {inlineFields.map((field: any) => (
                      <div key={field.name} className="space-y-1.5">
                        <label
                          htmlFor={`${detail.relation.name}-${rowIndex}-${field.name}`}
                          className="flex items-center gap-1 text-meta font-medium text-foreground"
                        >
                          <span>{field.label}</span>
                          {field.required && !readOnly && (
                            <span className="text-primary">*</span>
                          )}
                        </label>
                        <InlineFieldRenderer
                          // Prefix the DOM id namespace so inline inputs
                          // never collide with main-form ids.
                          field={{
                            ...field,
                            read_only: Boolean(field.read_only || readOnly),
                            name: `${detail.relation.name}-${rowIndex}-${field.name}`,
                          }}
                          value={row?.[field.name]}
                          onChange={(val) =>
                            onUpdateRow(
                              detail.relation.name,
                              rowIndex,
                              field.name,
                              val
                            )
                          }
                          relation={inlineRelByName.get(field.name)}
                        />
                        {field.help_text && (
                          <p className="text-meta text-muted-foreground">
                            {field.help_text}
                          </p>
                        )}
                      </div>
                    ))}
                  </div>
                </div>
              ))}
            </div>
          </section>
        );
      })}
    </>
  );
}
