import { useEffect, useMemo, useRef, useState } from "react";
import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { z } from "zod";
import { parseApiError } from "../../api/errors";
import { useCreateObject, useUpdateObject } from "../../api/hooks/adminHooks";
import type { FieldMetadata, Metadata, RelationMetadata } from "../../api/types";
import { changedFields } from "../../components/form/changed-fields";
import { createDefaults } from "../../components/form/create-defaults";
import { resolveFieldKind } from "../../components/form/resolve-field-kind";
import { useToast } from "../../hooks/use-toast";
import { buildFieldSections } from "./sections";

function buildRecordSchema(
  fields: FieldMetadata[],
  relationsByName: Map<string, RelationMetadata>,
  mode: "create" | "edit" | "detail"
) {
  const shape: Record<string, z.ZodTypeAny> = {};
  for (const field of fields) {
    if (field.name === "id" || (field.read_only && mode === "create")) {
      continue;
    }
    if (resolveFieldKind(field, relationsByName.get(field.name)) === "json") {
      shape[field.name] = z
        .any()
        .refine(
          (val) => {
            if (val === undefined || val === null || val === "") return true;
            if (typeof val !== "string") return true;
            try {
              JSON.parse(val);
              return true;
            } catch {
              return false;
            }
          },
          { message: "Must be valid JSON" }
        )
        .optional();
    } else {
      shape[field.name] = z.any().optional();
    }
  }
  return z.object(shape).passthrough();
}

interface UseRecordFormParams {
  modelName: string;
  objectId: string;
  mode: "create" | "edit" | "detail";
  isExisting: boolean;
  readOnly: boolean;
  metadata: Metadata | undefined;
  objectData: Record<string, any> | undefined;
  inlineChangeCount: number;
  resetInlineData: () => void;
  persistInlineRelations: (parentId: string | number) => Promise<void>;
  onNavigateList: () => void;
}

/**
 * Manages record form initialization, dirty tracking, validation error mapping, and submission.
 */
export function useRecordForm({
  modelName,
  objectId,
  mode,
  isExisting,
  readOnly,
  metadata,
  objectData,
  inlineChangeCount,
  resetInlineData,
  persistInlineRelations,
  onNavigateList,
}: UseRecordFormParams) {
  const { toast } = useToast();
  const formRef = useRef<HTMLFormElement>(null);
  const bypassBlockRef = useRef(false);
  const initializedSourceRef = useRef<unknown>(null);
  const recordKey = `${modelName}:${mode}:${objectId}`;
  const prevRecordKeyRef = useRef(recordKey);

  const [serverFieldErrors, setServerFieldErrors] = useState<
    Record<string, string[]>
  >({});
  const [formErrors, setFormErrors] = useState<string[]>([]);
  const [collapsedOverrides, setCollapsedOverrides] = useState<
    Record<string, boolean>
  >({});
  const [showExitDialog, setShowExitDialog] = useState(false);

  const createMutation = useCreateObject(modelName);
  const updateMutation = useUpdateObject(modelName);

  const relationsByName = useMemo(
    () =>
      new Map(
        (metadata?.relations ?? []).map((rel) => [rel.name, rel])
      ),
    [metadata?.relations]
  );

  const recordSchema = useMemo(
    () => buildRecordSchema(metadata?.fields ?? [], relationsByName, mode),
    [metadata?.fields, relationsByName, mode]
  );

  const form = useForm<Record<string, any>>({
    resolver: zodResolver(recordSchema),
    defaultValues: {},
  });

  useEffect(() => {
    if (prevRecordKeyRef.current !== recordKey) {
      prevRecordKeyRef.current = recordKey;
      initializedSourceRef.current = null;
      bypassBlockRef.current = false;
      setServerFieldErrors({});
      setFormErrors([]);
      setCollapsedOverrides({});
      setShowExitDialog(false);
      form.clearErrors();
      form.reset({});
    }
    if (isExisting && objectData && initializedSourceRef.current !== objectData) {
      initializedSourceRef.current = objectData;
      form.reset(objectData);
    } else if (
      mode === "create" &&
      metadata &&
      initializedSourceRef.current !== metadata
    ) {
      initializedSourceRef.current = metadata;
      form.reset({ ...createDefaults(metadata.fields) });
    }
  }, [recordKey, isExisting, mode, objectData, metadata, form]);

  const watchedValues = form.watch();

  const changedMap = useMemo(() => {
    if (!isExisting || !metadata) return {};
    return changedFields(
      objectData,
      watchedValues,
      metadata.fields ?? []
    );
  }, [isExisting, metadata, objectData, watchedValues]);

  const changedFieldNames = useMemo(
    () => new Set(Object.keys(changedMap)),
    [changedMap]
  );

  const dirtyCount = isExisting
    ? changedFieldNames.size + inlineChangeCount
    : (form.formState.isDirty ? Object.keys(form.formState.dirtyFields).length : 0) +
      inlineChangeCount;

  const isDirty = isExisting
    ? dirtyCount > 0
    : form.formState.isDirty || inlineChangeCount > 0;

  const mergedFieldErrors = useMemo(() => {
    const out: Record<string, string[]> = { ...serverFieldErrors };
    for (const [key, err] of Object.entries(form.formState.errors)) {
      const msg = typeof err?.message === "string" ? err.message : undefined;
      if (msg && !out[key]) {
        out[key] = [msg];
      }
    }
    return out;
  }, [serverFieldErrors, form.formState.errors]);

  const displayedFormErrors = useMemo(() => {
    const errors = [...formErrors];
    const renderedFieldNames = new Set(
      metadata?.fields
        ?.filter((f) => !(f.name === "id" || (f.read_only && mode === "create")))
        ?.map((f) => f.name) ?? []
    );
    for (const [key, msgs] of Object.entries(mergedFieldErrors)) {
      if (!renderedFieldNames.has(key)) {
        for (const msg of msgs) {
          errors.push(`${key}: ${msg}`);
        }
      }
    }
    return errors;
  }, [formErrors, mergedFieldErrors, metadata?.fields, mode]);

  const sections = useMemo(
    () =>
      buildFieldSections(
        metadata?.fields ?? [],
        metadata?.fieldsets,
        mode
      ),
    [metadata?.fields, metadata?.fieldsets, mode]
  );

  const isSubmitting =
    createMutation.isPending || updateMutation.isPending;

  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "s") {
        if (e.defaultPrevented) return;
        if (document.querySelector('[role="dialog"], [role="alertdialog"]')) {
          return;
        }
        if (readOnly || isSubmitting) return;
        if (isExisting && dirtyCount === 0) return;
        e.preventDefault();
        formRef.current?.requestSubmit();
      }
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [readOnly, isSubmitting, isExisting, dirtyCount]);

  const expandSectionsWithErrors = (errorKeys: string[]) => {
    const keySet = new Set(errorKeys);
    const toExpand: Record<string, boolean> = {};
    for (const sec of sections) {
      if (sec.fields.some((f) => keySet.has(f.name))) {
        toExpand[sec.id] = false;
      }
    }
    if (Object.keys(toExpand).length > 0) {
      setCollapsedOverrides((prev) => ({ ...prev, ...toExpand }));
    }
  };

  const toggleSectionCollapse = (sectionId: string, defaultCollapsed: boolean) => {
    setCollapsedOverrides((prev) => ({
      ...prev,
      [sectionId]: !(prev[sectionId] ?? defaultCollapsed),
    }));
  };

  const onValidSubmit = async (values: Record<string, any>) => {
    if (readOnly) return;
    setServerFieldErrors({});
    setFormErrors([]);

    try {
      if (mode === "create") {
        const created = await createMutation.mutateAsync(values);
        const createdId =
          created?.id ?? created?.ID ?? created?.Id ?? created?.pk;
        if (createdId) {
          await persistInlineRelations(createdId);
        }
        toast({
          title: "Success",
          description: `${metadata?.verbose_name} created successfully`,
        });
      } else {
        const changes = changedFields(
          objectData,
          values,
          metadata?.fields ?? []
        );
        if (Object.keys(changes).length > 0) {
          await updateMutation.mutateAsync({ id: objectId, data: changes });
        }
        await persistInlineRelations(objectId);
        toast({
          title: "Success",
          description: `${metadata?.verbose_name} updated successfully`,
        });
      }
      bypassBlockRef.current = true;
      form.reset(values);
      onNavigateList();
    } catch (error) {
      const info = parseApiError(
        error,
        "Failed to save changes. Please try again."
      );
      setServerFieldErrors(info.fieldErrors);
      setFormErrors(info.formErrors);
      for (const [key, msgs] of Object.entries(info.fieldErrors)) {
        form.setError(key, { type: "server", message: msgs.join(", ") });
      }
      expandSectionsWithErrors(Object.keys(info.fieldErrors));
      toast({
        title: "Could not save",
        description: info.message,
        variant: "destructive",
      });
    }
  };

  const onInvalidSubmit = (errors: Record<string, any>) => {
    expandSectionsWithErrors(Object.keys(errors));
    toast({
      title: "Invalid form input",
      description: "Please fix the highlighted fields.",
      variant: "destructive",
    });
  };

  const handleFieldChange = (name: string, value: any) => {
    if (readOnly) return;
    form.setValue(name, value, { shouldDirty: true, shouldTouch: true });
    form.clearErrors(name);
    if (serverFieldErrors[name]) {
      setServerFieldErrors((prev) => {
        const next = { ...prev };
        delete next[name];
        return next;
      });
    }
  };

  const handleDiscard = () => {
    form.reset(objectData ?? {});
    resetInlineData();
    setServerFieldErrors({});
    setFormErrors([]);
  };

  const handleCancelCreate = () => {
    if (isDirty) {
      setShowExitDialog(true);
    } else {
      onNavigateList();
    }
  };

  const confirmLeave = () => {
    bypassBlockRef.current = true;
    onNavigateList();
  };

  return {
    form,
    formRef,
    bypassBlockRef,
    confirmLeave,
    relationsByName,
    sections,
    collapsedOverrides,
    toggleSectionCollapse,
    watchedValues,
    changedFieldNames,
    dirtyCount,
    isDirty,
    isSubmitting,
    mergedFieldErrors,
    displayedFormErrors,
    showExitDialog,
    setShowExitDialog,
    submitForm: form.handleSubmit(onValidSubmit, onInvalidSubmit),
    handleFieldChange,
    handleDiscard,
    handleCancelCreate,
  };
}
