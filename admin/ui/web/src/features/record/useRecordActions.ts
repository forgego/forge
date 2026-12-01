import { useState, type MutableRefObject } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { adminAPI } from "../../api/client";
import { parseApiError } from "../../api/errors";
import { adminKeys, useDeleteObject } from "../../api/hooks/adminHooks";
import type { ActionMetadata, Metadata } from "../../api/types";
import { useToast } from "../../hooks/use-toast";

interface UseRecordActionsParams {
  modelName: string;
  objectId: string;
  metadata: Metadata | undefined;
  bypassBlockRef: MutableRefObject<boolean>;
  onNavigateList: () => void;
}

/**
 * Manages record deletion and single-object action execution with confirmation state.
 */
export function useRecordActions({
  modelName,
  objectId,
  metadata,
  bypassBlockRef,
  onNavigateList,
}: UseRecordActionsParams) {
  const queryClient = useQueryClient();
  const { toast } = useToast();

  const [deleteDialogOpen, setDeleteDialogOpen] = useState(false);
  const [pendingAction, setPendingAction] = useState<ActionMetadata | null>(
    null
  );

  const deleteMutation = useDeleteObject(modelName);

  const actionMutation = useMutation({
    mutationFn: (actionName: string) =>
      adminAPI.executeAction(modelName, actionName, { ids: [objectId] }),
    onSuccess: (data) => {
      queryClient.invalidateQueries({ queryKey: adminKeys.model(modelName) });
      queryClient.invalidateQueries({
        queryKey: adminKeys.modelDetail(modelName, objectId),
      });
      toast({
        title: "Success",
        description: data?.message || "Action executed successfully",
      });
      setPendingAction(null);
    },
    onError: (err) => {
      toast({
        title: "Action failed",
        description: parseApiError(err, "Failed to execute action").message,
        variant: "destructive",
      });
      setPendingAction(null);
    },
  });

  const handleDelete = async () => {
    try {
      await deleteMutation.mutateAsync(objectId);
      toast({
        title: "Record deleted",
        description: `${metadata?.verbose_name || "Record"} #${objectId} was successfully removed.`,
      });
      bypassBlockRef.current = true;
      onNavigateList();
    } catch (err) {
      toast({
        title: "Deletion failed",
        description:
          err instanceof Error ? err.message : "Failed to delete record.",
        variant: "destructive",
      });
    } finally {
      setDeleteDialogOpen(false);
    }
  };

  const handleExecuteAction = (action: ActionMetadata) => {
    if (action.confirmation || action.dangerous) {
      setPendingAction(action);
    } else {
      actionMutation.mutate(action.name);
    }
  };

  return {
    deleteDialogOpen,
    setDeleteDialogOpen,
    pendingAction,
    setPendingAction,
    actionPending: actionMutation.isPending,
    executePendingAction: () => {
      if (pendingAction) {
        actionMutation.mutate(pendingAction.name);
      }
    },
    handleDelete,
    handleExecuteAction,
  };
}
