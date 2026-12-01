import { useEffect, useMemo, useRef, useState } from "react";
import { useQueries, useQueryClient } from "@tanstack/react-query";
import { adminAPI } from "../../api/client";
import { adminKeys } from "../../api/hooks/adminHooks";
import type { Metadata } from "../../api/types";
import type { InlineRelationDetail } from "../../components/form/types";
import { countInlineChanges } from "./sections";

function cloneRowsMap(src: Record<string, any[]>): Record<string, any[]> {
  const next: Record<string, any[]> = {};
  for (const [k, rows] of Object.entries(src)) {
    next[k] = rows.map((row) => ({ ...row }));
  }
  return next;
}

interface UseInlineRelationsParams {
  modelName?: string;
  metadata: Metadata | undefined;
  objectId: string;
  isExisting: boolean;
  readOnly: boolean;
}

/**
 * Manages inline relation metadata/data queries, row edits, and persistence.
 */
export function useInlineRelations({
  modelName,
  metadata,
  objectId,
  isExisting,
  readOnly,
}: UseInlineRelationsParams) {
  const queryClient = useQueryClient();
  const recordKey = `${modelName ?? metadata?.name ?? ""}:${objectId}`;
  const prevRecordKeyRef = useRef(recordKey);
  const inlineOriginalRef = useRef<Record<string, any[]>>({});
  const [inlineOriginalData, setInlineOriginalData] = useState<
    Record<string, any[]>
  >({});
  const [inlineData, setInlineData] = useState<Record<string, any[]>>({});

  const inlineRelations = useMemo(
    () => metadata?.relations?.filter((relation) => relation.inline) ?? [],
    [metadata?.relations]
  );

  const inlineRelationDetails: InlineRelationDetail[] = useMemo(
    () =>
      inlineRelations.map((relation) => {
        const inlineConfig = relation.inline ?? {};
        return {
          relation,
          inlineConfig,
          relatedModel: inlineConfig.related_model || relation.related_model,
          relatedField: inlineConfig.related_field || relation.related_field,
        };
      }),
    [inlineRelations]
  );

  const inlineMetadataQueries = useQueries({
    queries: inlineRelationDetails.map((detail) => ({
      queryKey: adminKeys.modelMeta(detail.relatedModel),
      queryFn: () => adminAPI.getModelMetadata(detail.relatedModel),
      enabled: Boolean(detail.relatedModel),
      staleTime: 5 * 60 * 1000,
    })),
  });

  const inlineListQueries = useQueries({
    queries: inlineRelationDetails.map((detail) => ({
      queryKey: adminKeys.modelList(
        detail.relatedModel,
        detail.relatedField && isExisting && objectId
          ? { [detail.relatedField]: objectId, page_size: 250 }
          : undefined
      ),
      queryFn: () =>
        adminAPI.listObjects(detail.relatedModel, {
          [detail.relatedField || ""]: objectId,
          page_size: 250,
        }),
      enabled:
        isExisting &&
        Boolean(objectId) &&
        Boolean(detail.relatedModel) &&
        Boolean(detail.relatedField),
    })),
  });

  useEffect(() => {
    const recordChanged = prevRecordKeyRef.current !== recordKey;
    if (recordChanged) {
      prevRecordKeyRef.current = recordKey;
      inlineOriginalRef.current = {};
    }

    const additions: Record<string, any[]> = {};
    let hasAdditions = false;
    inlineRelationDetails.forEach((detail, index) => {
      const relationKey = detail.relation.name;
      const listQuery = inlineListQueries[index];
      if (!listQuery?.data) return;
      if (inlineOriginalRef.current[relationKey]) return;
      const results = (listQuery.data as any)?.results ?? [];
      inlineOriginalRef.current[relationKey] = results;
      additions[relationKey] = results;
      hasAdditions = true;
    });

    if (recordChanged) {
      setInlineOriginalData(additions);
      setInlineData(cloneRowsMap(additions));
    } else if (hasAdditions) {
      setInlineOriginalData((prev) => ({ ...prev, ...additions }));
      setInlineData((prev) => ({ ...prev, ...cloneRowsMap(additions) }));
    }
  }, [recordKey, inlineListQueries, inlineRelationDetails]);

  const inlineChangeCount = useMemo(
    () =>
      countInlineChanges(
        inlineRelationDetails,
        inlineData,
        inlineOriginalData
      ),
    [inlineRelationDetails, inlineData, inlineOriginalData]
  );

  const updateInlineRow = (
    relationName: string,
    rowIndex: number,
    fieldName: string,
    value: any
  ) => {
    if (readOnly) return;
    setInlineData((prev) => {
      const rows = [...(prev[relationName] ?? [])];
      const row = { ...(rows[rowIndex] ?? {}) };
      row[fieldName] = value;
      rows[rowIndex] = row;
      return { ...prev, [relationName]: rows };
    });
  };

  const addInlineRow = (relationName: string) => {
    if (readOnly) return;
    setInlineData((prev) => ({
      ...prev,
      [relationName]: [...(prev[relationName] ?? []), {}],
    }));
  };

  const removeInlineRow = (relationName: string, rowIndex: number) => {
    if (readOnly) return;
    setInlineData((prev) => {
      const rows = [...(prev[relationName] ?? [])];
      rows.splice(rowIndex, 1);
      return { ...prev, [relationName]: rows };
    });
  };

  const resetInlineData = () => {
    setInlineData(cloneRowsMap(inlineOriginalRef.current));
  };

  const persistInlineRelations = async (parentId: string | number) => {
    if (!inlineRelationDetails.length) return;
    const operations: Promise<any>[] = [];
    const touchedModels = new Set<string>();

    inlineRelationDetails.forEach((detail) => {
      const relationKey = detail.relation.name;
      const relatedModel = detail.relatedModel;
      const relatedField = detail.relatedField;
      if (!relatedModel || !relatedField) return;

      const prevOpCount = operations.length;
      const currentItems = inlineData[relationKey] ?? [];
      const originalItems = inlineOriginalRef.current[relationKey] ?? [];
      const originalIds = new Set(
        originalItems.map((item: any) => item?.id).filter(Boolean)
      );
      const currentIds = new Set(
        currentItems.map((item: any) => item?.id).filter(Boolean)
      );

      originalIds.forEach((itemId) => {
        if (!currentIds.has(itemId)) {
          operations.push(adminAPI.deleteObject(relatedModel, itemId));
        }
      });

      currentItems.forEach((item: any) => {
        const { id: itemId, ...rest } = item || {};
        const payload = { ...rest, [relatedField]: parentId };
        if (itemId) {
          operations.push(adminAPI.updateObject(relatedModel, itemId, payload));
        } else {
          operations.push(adminAPI.createObject(relatedModel, payload));
        }
      });

      if (operations.length > prevOpCount) {
        touchedModels.add(relatedModel);
      }
    });

    if (operations.length) {
      await Promise.all(operations);
      inlineOriginalRef.current = {};
      await Promise.all(
        Array.from(touchedModels, (relatedModel) =>
          queryClient.invalidateQueries({
            queryKey: adminKeys.model(relatedModel),
          })
        )
      );
    }
  };

  return {
    inlineRelationDetails,
    inlineMetadataQueries,
    inlineData,
    inlineOriginalData,
    inlineChangeCount,
    updateInlineRow,
    addInlineRow,
    removeInlineRow,
    resetInlineData,
    persistInlineRelations,
  };
}
