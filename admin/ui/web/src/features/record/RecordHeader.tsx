import { useState } from "react";
import { ArrowLeft, Check, Copy, Edit, MoreHorizontal, Trash2 } from "lucide-react";
import type { ActionMetadata, Metadata } from "../../api/types";
import { Button } from "../../components/ui/button";
import { StatusBadge } from "../../components/ui/status-badge";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "../../components/ui/dropdown-menu";
import type { StatusTone } from "./sections";

interface RecordHeaderProps {
  metadata: Metadata;
  mode: "create" | "edit" | "detail";
  objectId: string;
  title: string;
  readOnly: boolean;
  canEdit?: boolean;
  statusInfo: { label: string; tone: StatusTone } | null;
  actions: ActionMetadata[];
  actionPending: boolean;
  onBack: () => void;
  onEdit?: () => void;
  onExecuteAction: (action: ActionMetadata) => void;
  onRequestDelete: () => void;
}

export function RecordHeader({
  metadata,
  mode,
  objectId,
  title,
  readOnly,
  canEdit = false,
  statusInfo,
  actions,
  actionPending,
  onBack,
  onEdit,
  onExecuteAction,
  onRequestDelete,
}: RecordHeaderProps) {
  const [copiedId, setCopiedId] = useState(false);
  const isExisting = mode === "edit" || mode === "detail";

  const copyId = async () => {
    try {
      if (navigator.clipboard?.writeText) {
        await navigator.clipboard.writeText(objectId);
      }
      setCopiedId(true);
      setTimeout(() => setCopiedId(false), 1500);
    } catch {
      // Ignore clipboard failures in restricted environments.
    }
  };

  return (
    <header className="flex flex-col gap-3 border-b border-border-subtle pb-5">
      <div className="flex flex-wrap items-start justify-between gap-4">
        <div className="min-w-0 flex-1 space-y-1.5">
          <div className="flex flex-wrap items-center gap-2 text-micro text-muted-foreground">
            <button
              type="button"
              onClick={onBack}
              className="inline-flex items-center gap-1 hover:text-foreground transition-colors"
            >
              <ArrowLeft className="h-3 w-3" />
              <span>{metadata.verbose_name_plural}</span>
            </button>
            <span aria-hidden="true">/</span>
            <span>{metadata.verbose_name}</span>
          </div>

          <div className="flex flex-wrap items-center gap-2.5">
            <h1 className="font-display text-title text-foreground truncate">
              {title}
            </h1>
            {isExisting && objectId && (
              <span className="inline-flex items-center gap-1 rounded-sm border border-border bg-surface-sunken px-1.5 py-0.5 font-mono text-meta tabular-nums text-muted-foreground">
                #{objectId}
                <button
                  type="button"
                  onClick={copyId}
                  aria-label="Copy record ID"
                  className="ml-0.5 text-subtle-foreground hover:text-foreground transition-colors"
                >
                  {copiedId ? (
                    <Check className="h-3 w-3 text-success" />
                  ) : (
                    <Copy className="h-3 w-3" />
                  )}
                </button>
              </span>
            )}
            {statusInfo && (
              <StatusBadge tone={statusInfo.tone} dot>
                {statusInfo.label}
              </StatusBadge>
            )}
            {readOnly && (
              <StatusBadge tone="neutral">Read-only</StatusBadge>
            )}
          </div>

          {mode === "create" && (
            <p className="text-body text-muted-foreground">
              Fields marked <span className="text-primary">*</span> are required.
            </p>
          )}
        </div>

        {isExisting && (
          <div className="flex shrink-0 flex-wrap items-center gap-2">
            {mode === "detail" && canEdit && onEdit && (
              <Button
                type="button"
                variant="outline"
                size="sm"
                data-testid="edit-record"
                onClick={onEdit}
                className="gap-1.5"
              >
                <Edit className="h-3.5 w-3.5" />
                Edit
              </Button>
            )}

            {actions.length > 0 && (
              <DropdownMenu>
                <DropdownMenuTrigger asChild>
                  <Button
                    type="button"
                    variant="outline"
                    size="sm"
                    disabled={actionPending}
                    data-testid="record-actions-trigger"
                    className="gap-1.5"
                  >
                    <MoreHorizontal className="h-4 w-4" />
                    Actions
                  </Button>
                </DropdownMenuTrigger>
                <DropdownMenuContent align="end">
                  {actions.map((action) => (
                    <DropdownMenuItem
                      key={action.name}
                      onSelect={() => onExecuteAction(action)}
                      className={
                        action.dangerous
                          ? "text-danger focus:text-danger"
                          : undefined
                      }
                    >
                      {action.label}
                    </DropdownMenuItem>
                  ))}
                </DropdownMenuContent>
              </DropdownMenu>
            )}

            {metadata.permissions?.delete && (
              <Button
                type="button"
                variant="outline"
                size="sm"
                data-testid="delete-record"
                onClick={onRequestDelete}
                className="gap-1.5 border-danger/30 text-danger hover:bg-danger-surface hover:text-danger"
              >
                <Trash2 className="h-3.5 w-3.5" />
                Delete
              </Button>
            )}
          </div>
        )}
      </div>
    </header>
  );
}
