import { useEffect, useMemo, useState } from "react";
import { useNavigate, useParams } from "@tanstack/react-router";
import { ArrowLeft, Loader2, XCircle } from "lucide-react";
import AdminLayout from "../../components/layout/AdminLayout";
import { Button } from "../../components/ui/button";
import { ConfirmationDialog } from "../../components/ui/confirmation-dialog";
import {
  useModelDetail,
  useModelHistory,
  useModelMetadata,
} from "../../api/hooks/adminHooks";
import { useUIComponent } from "../../hooks/useUIComponent";
import {
  buildOutlineItems,
  getObjectRepr,
  getStatusInfo,
} from "./sections";
import { RecordHeader } from "./RecordHeader";
import { RecordOutline } from "./RecordOutline";
import { RecordFieldsSections } from "./RecordFieldsSections";
import { RecordHistorySection } from "./RecordHistorySection";
import { RecordJsonSection } from "./RecordJsonSection";
import { NavigationBlocker } from "./NavigationBlocker";
import { useRecordPermissions } from "./useRecordPermissions";
import { useInlineRelations } from "./useInlineRelations";
import { useRecordForm } from "./useRecordForm";
import { useRecordActions } from "./useRecordActions";

export interface RecordPageProps {
  mode: "create" | "edit" | "detail";
}

export default function RecordPage({ mode }: RecordPageProps) {
  const params = useParams({ strict: false }) as Record<string, string>;
  const modelName = params?.model as string;
  const objectId = (params?.id as string) || "";

  return (
    <RecordPageContent
      key={`${mode}-${modelName}-${objectId}`}
      mode={mode}
      modelName={modelName}
      objectId={objectId}
    />
  );
}

interface RecordPageContentProps extends RecordPageProps {
  modelName: string;
  objectId: string;
}

function RecordPageContent({
  mode,
  modelName,
  objectId,
}: RecordPageContentProps) {
  const navigate = useNavigate();

  const [activeSectionId, setActiveSectionId] = useState<string>("");

  const { data: metadata, isLoading: metaLoading } =
    useModelMetadata(modelName);
  const { isExisting, canEdit, readOnly } = useRecordPermissions(
    metadata,
    mode
  );

  const {
    data: objectData,
    isLoading: objectLoading,
    error: objectError,
  } = useModelDetail(modelName, objectId, {
    enabled: isExisting && Boolean(objectId),
  } as any);

  const { data: historyData, isLoading: historyLoading } = useModelHistory(
    modelName,
    objectId,
    {
      enabled: isExisting && Boolean(objectId),
    } as any
  );

  const navigateToList = () =>
    navigate({ to: "/$model", params: { model: modelName } });

  const inline = useInlineRelations({
    modelName,
    metadata,
    objectId,
    isExisting,
    readOnly,
  });

  const recordForm = useRecordForm({
    modelName,
    objectId,
    mode,
    isExisting,
    readOnly,
    metadata,
    objectData: objectData as Record<string, any> | undefined,
    inlineChangeCount: inline.inlineChangeCount,
    resetInlineData: inline.resetInlineData,
    persistInlineRelations: inline.persistInlineRelations,
    onNavigateList: navigateToList,
  });

  const actions = useRecordActions({
    modelName,
    objectId,
    metadata,
    bypassBlockRef: recordForm.bypassBlockRef,
    onNavigateList: navigateToList,
  });

  const outlineItems = useMemo(
    () =>
      buildOutlineItems({
        sections: recordForm.sections,
        mergedFieldErrors: recordForm.mergedFieldErrors,
        changedFieldNames: recordForm.changedFieldNames,
        mode,
        inlineRelationDetails: inline.inlineRelationDetails,
        inlineData: inline.inlineData,
        inlineOriginal: inline.inlineOriginalData,
        isExisting,
      }),
    [
      recordForm.sections,
      recordForm.mergedFieldErrors,
      recordForm.changedFieldNames,
      mode,
      inline.inlineRelationDetails,
      inline.inlineData,
      inline.inlineOriginalData,
      isExisting,
    ]
  );

  const effectiveActiveSectionId = outlineItems.some(
    (item) => item.id === activeSectionId
  )
    ? activeSectionId
    : outlineItems[0]?.id ?? "";

  useEffect(() => {
    if (
      outlineItems.length === 0 ||
      typeof IntersectionObserver === "undefined"
    ) {
      return;
    }
    const elements = outlineItems
      .map((item) => document.getElementById(item.id))
      .filter((el): el is HTMLElement => Boolean(el));
    if (elements.length === 0) return;

    const observer = new IntersectionObserver(
      (entries) => {
        const visible = entries
          .filter((entry) => entry.isIntersecting)
          .sort(
            (a, b) => a.boundingClientRect.top - b.boundingClientRect.top
          );
        if (visible[0]?.target?.id) {
          setActiveSectionId(visible[0].target.id);
        }
      },
      { rootMargin: "-80px 0px -60% 0px", threshold: 0.1 }
    );

    elements.forEach((el) => observer.observe(el));
    return () => observer.disconnect();
  }, [outlineItems]);

  // Resolve UI override (top-level: stable hook order)
  const FormHeader = useUIComponent(
    metadata?.ui_overrides?.["form.header"] || "",
    "div"
  );

  if (metaLoading || (isExisting && objectLoading)) {
    return (
      <AdminLayout>
        <div className="flex h-96 items-center justify-center">
          <Loader2 className="h-8 w-8 animate-spin text-primary" />
        </div>
      </AdminLayout>
    );
  }

  if (!metadata || (isExisting && (objectError || !objectData))) {
    return (
      <AdminLayout>
        <div className="flex h-96 flex-col items-center justify-center gap-4 text-center">
          <div className="rounded-full bg-danger-surface p-3.5 text-danger">
            <XCircle className="h-7 w-7" />
          </div>
          <div className="space-y-1">
            <h2 className="font-display text-title text-foreground">
              Unable to load record
            </h2>
            <p className="max-w-md text-body text-muted-foreground">
              Could not retrieve {metadata?.verbose_name || modelName}{" "}
              {objectId ? `#${objectId}` : ""}.
            </p>
          </div>
          <Button variant="outline" onClick={navigateToList}>
            <ArrowLeft className="mr-2 h-4 w-4" />
            Back to {metadata?.verbose_name_plural || "records"}
          </Button>
        </div>
      </AdminLayout>
    );
  }

  const typedObjectData = objectData as Record<string, any> | undefined;
  const title = isExisting
    ? getObjectRepr(typedObjectData, objectId)
    : `New ${metadata.verbose_name}`;
  const statusInfo = isExisting
    ? getStatusInfo(metadata, typedObjectData)
    : null;

  return (
    <AdminLayout>
      <div className="space-y-6 pb-12">
        <NavigationBlocker
          dirty={recordForm.isDirty && !readOnly}
          shouldBypassRef={recordForm.bypassBlockRef}
        />

        {/* eslint-disable-next-line react-hooks/static-components -- useUIComponent returns a stable registry ref */}
        <FormHeader>
          <RecordHeader
            metadata={metadata}
            mode={mode}
            objectId={objectId}
            title={title}
            readOnly={readOnly}
            canEdit={canEdit}
            statusInfo={statusInfo}
            actions={metadata.actions ?? []}
            actionPending={actions.actionPending}
            onBack={navigateToList}
            onEdit={() =>
              navigate({
                to: "/$model/$id",
                params: { model: modelName, id: objectId },
              })
            }
            onExecuteAction={actions.handleExecuteAction}
            onRequestDelete={() => actions.setDeleteDialogOpen(true)}
          />
        </FormHeader>

        <div className="grid grid-cols-1 gap-6 lg:grid-cols-[240px_minmax(0,1fr)]">
          <RecordOutline
            items={outlineItems}
            activeSectionId={effectiveActiveSectionId}
            onSelectSection={(id) => {
              setActiveSectionId(id);
              document
                .getElementById(id)
                ?.scrollIntoView({ behavior: "smooth", block: "start" });
            }}
            metadata={metadata}
            mode={mode}
            objectId={objectId}
            objectData={isExisting ? typedObjectData : undefined}
          />

          <div className="min-w-0 space-y-5">
            <RecordFieldsSections
              formRef={recordForm.formRef}
              onSubmit={recordForm.submitForm}
              metadata={metadata}
              mode={mode}
              readOnly={readOnly}
              sections={recordForm.sections}
              collapsedOverrides={recordForm.collapsedOverrides}
              onToggleCollapse={recordForm.toggleSectionCollapse}
              values={recordForm.watchedValues}
              changedFieldNames={recordForm.changedFieldNames}
              fieldErrors={recordForm.mergedFieldErrors}
              displayedFormErrors={recordForm.displayedFormErrors}
              relationsByName={recordForm.relationsByName}
              onFieldChange={recordForm.handleFieldChange}
              inlineRelationDetails={inline.inlineRelationDetails}
              inlineMetadataQueries={inline.inlineMetadataQueries}
              inlineData={inline.inlineData}
              onUpdateInlineRow={inline.updateInlineRow}
              onAddInlineRow={inline.addInlineRow}
              onRemoveInlineRow={inline.removeInlineRow}
              dirtyCount={recordForm.dirtyCount}
              isSubmitting={recordForm.isSubmitting}
              onDiscard={recordForm.handleDiscard}
              onCancel={recordForm.handleCancelCreate}
            />

            {isExisting && (
              <RecordHistorySection
                historyData={historyData}
                historyLoading={historyLoading}
                modelName={metadata.verbose_name}
                objectId={objectId}
              />
            )}

            {isExisting && typedObjectData && (
              <RecordJsonSection objectData={typedObjectData} />
            )}
          </div>
        </div>

        <ConfirmationDialog
          open={recordForm.showExitDialog}
          onOpenChange={recordForm.setShowExitDialog}
          testId="exit-dialog"
          title="Unsaved Changes"
          description="You have unsaved changes. Are you sure you want to leave? Your changes will be lost."
          confirmLabel="Leave"
          variant="destructive"
          onConfirm={recordForm.confirmLeave}
        />

        <ConfirmationDialog
          open={actions.deleteDialogOpen}
          onOpenChange={actions.setDeleteDialogOpen}
          testId="delete-record-dialog"
          title={`Delete ${metadata.verbose_name}`}
          description={`Are you sure you want to permanently delete record #${objectId}? This action cannot be undone.`}
          confirmLabel="Delete Record"
          variant="destructive"
          onConfirm={actions.handleDelete}
        />

        <ConfirmationDialog
          open={Boolean(actions.pendingAction)}
          onOpenChange={(open) => {
            if (!open) actions.setPendingAction(null);
          }}
          testId="record-action-dialog"
          title={actions.pendingAction?.label || "Confirm action"}
          description={
            actions.pendingAction?.confirmation ||
            `Run "${actions.pendingAction?.label}" on ${title}?`
          }
          confirmLabel={actions.pendingAction?.label || "Run"}
          variant={actions.pendingAction?.dangerous ? "destructive" : "default"}
          onConfirm={actions.executePendingAction}
        />
      </div>
    </AdminLayout>
  );
}
