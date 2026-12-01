import type { FormEventHandler, RefObject } from "react";
import type { FieldMetadata, Metadata, RelationMetadata } from "../../api/types";
import { FieldRenderer } from "../../components/form/FieldRenderer";
import { InlineRelations } from "../../components/form/InlineRelations";
import { formField } from "../../components/form/create-defaults";
import type { InlineRelationDetail } from "../../components/form/types";
import { useUIComponent } from "../../hooks/useUIComponent";
import { RecordSaveBar } from "./RecordSaveBar";
import { RecordSectionCard } from "./RecordSectionCard";
import type { FieldSection } from "./sections";

interface RecordFieldsSectionsProps {
  formRef: RefObject<HTMLFormElement | null>;
  onSubmit: FormEventHandler<HTMLFormElement>;
  metadata: Metadata;
  mode: "create" | "edit" | "detail";
  readOnly: boolean;
  sections: FieldSection[];
  collapsedOverrides: Record<string, boolean>;
  onToggleCollapse: (sectionId: string, defaultCollapsed: boolean) => void;
  values: Record<string, any>;
  changedFieldNames: Set<string>;
  fieldErrors: Record<string, string[]>;
  displayedFormErrors: string[];
  relationsByName: Map<string, RelationMetadata>;
  onFieldChange: (name: string, value: any) => void;
  inlineRelationDetails: InlineRelationDetail[];
  inlineMetadataQueries: any[];
  inlineData: Record<string, any[]>;
  onUpdateInlineRow: (
    relationName: string,
    rowIndex: number,
    fieldName: string,
    value: any
  ) => void;
  onAddInlineRow: (relationName: string) => void;
  onRemoveInlineRow: (relationName: string, rowIndex: number) => void;
  dirtyCount: number;
  isSubmitting: boolean;
  onDiscard: () => void;
  onCancel: () => void;
}

/**
 * Renders the record form sections, UI overrides, inline relations, and save bar.
 */
export function RecordFieldsSections({
  formRef,
  onSubmit,
  metadata,
  mode,
  readOnly,
  sections,
  collapsedOverrides,
  onToggleCollapse,
  values,
  changedFieldNames,
  fieldErrors,
  displayedFormErrors,
  relationsByName,
  onFieldChange,
  inlineRelationDetails,
  inlineMetadataQueries,
  inlineData,
  onUpdateInlineRow,
  onAddInlineRow,
  onRemoveInlineRow,
  dirtyCount,
  isSubmitting,
  onDiscard,
  onCancel,
}: RecordFieldsSectionsProps) {
  const FormFooter = useUIComponent(
    metadata.ui_overrides?.["form.footer"] || "",
    "div"
  );
  const FormBody = useUIComponent(
    metadata.ui_overrides?.["form.body"] || "",
    null as any
  );

  const renderOverrideField = (field: FieldMetadata) => (
    <FieldRenderer
      field={formField(field, mode)}
      value={values[field.name] ?? ""}
      onChange={(val: any) => onFieldChange(field.name, val)}
      relation={relationsByName.get(field.name)}
      mode={mode}
      overrideKey={metadata.ui_overrides?.[`field.${field.name}`]}
      metadata={metadata}
      readOnly={readOnly}
    />
  );

  return (
    <form ref={formRef} onSubmit={onSubmit} className="space-y-5">
      {displayedFormErrors.length > 0 && (
        <div
          role="alert"
          data-testid="form-errors"
          className="rounded-md border border-danger/30 bg-danger-surface px-4 py-3 text-body text-danger"
        >
          <ul className="list-disc space-y-1 pl-5">
            {displayedFormErrors.map((msg) => (
              <li key={msg}>{msg}</li>
            ))}
          </ul>
        </div>
      )}

      {FormBody ? (
        <section
          id="section-details"
          aria-labelledby="section-details-heading"
          data-record-section
          className="rounded-lg border border-border bg-surface-2 p-5"
        >
          <h2
            id="section-details-heading"
            className="mb-4 font-display text-lead font-semibold text-foreground"
          >
            Details
          </h2>
          {/* eslint-disable-next-line react-hooks/static-components -- useUIComponent returns a stable registry ref */}
          <FormBody
            fields={metadata.fields.map((field) => formField(field, mode))}
            formData={values}
            errors={fieldErrors}
            onChange={onFieldChange}
            renderField={renderOverrideField}
            metadata={metadata}
            mode={mode}
          />
        </section>
      ) : (
        sections.map((section) => {
          const isCollapsed =
            collapsedOverrides[section.id] ?? section.collapsed;
          return (
            <RecordSectionCard
              key={section.id}
              section={section}
              isCollapsed={isCollapsed}
              onToggleCollapse={(id) =>
                onToggleCollapse(id, section.collapsed)
              }
              values={values}
              changedFieldNames={changedFieldNames}
              fieldErrors={fieldErrors}
              relationsByName={relationsByName}
              metadata={metadata}
              mode={mode}
              readOnly={readOnly}
              onChange={onFieldChange}
            />
          );
        })
      )}

      {inlineRelationDetails.length > 0 && (
        <InlineRelations
          details={inlineRelationDetails}
          metaQueries={inlineMetadataQueries}
          inlineData={inlineData}
          mode={mode}
          readOnly={readOnly}
          onUpdateRow={onUpdateInlineRow}
          onAddRow={onAddInlineRow}
          onRemoveRow={onRemoveInlineRow}
        />
      )}

      {/* eslint-disable-next-line react-hooks/static-components -- useUIComponent returns a stable registry ref */}
      <FormFooter />

      {!readOnly && (
        <RecordSaveBar
          mode={mode}
          verboseName={metadata.verbose_name}
          dirtyCount={dirtyCount}
          isSubmitting={isSubmitting}
          onDiscard={onDiscard}
          onCancel={onCancel}
          onSave={() => formRef.current?.requestSubmit()}
        />
      )}
    </form>
  );
}
