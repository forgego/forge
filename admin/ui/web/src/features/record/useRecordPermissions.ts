import type { Metadata } from "../../api/types";

export interface RecordPermissions {
  isExisting: boolean;
  canChange: boolean;
  canEdit: boolean;
  readOnly: boolean;
}

/**
 * Derives record mode and edit/view permissions from model metadata.
 */
export function useRecordPermissions(
  metadata: Metadata | undefined,
  mode: "create" | "edit" | "detail"
): RecordPermissions {
  const isExisting = mode === "edit" || mode === "detail";
  const canChange = metadata?.permissions
    ? Boolean(metadata.permissions.change)
    : true;
  const canEdit = mode === "detail" && Boolean(metadata?.permissions?.change);
  const readOnly = isExisting && !canChange;

  return {
    isExisting,
    canChange,
    canEdit,
    readOnly,
  };
}
