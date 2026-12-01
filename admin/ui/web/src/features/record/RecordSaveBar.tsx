import { Loader2, Save } from "lucide-react";
import { Button } from "../../components/ui/button";

interface RecordSaveBarProps {
  mode: "create" | "edit" | "detail";
  verboseName: string;
  dirtyCount: number;
  isSubmitting: boolean;
  onDiscard: () => void;
  onCancel: () => void;
  onSave: () => void;
}

export function RecordSaveBar({
  mode,
  verboseName,
  dirtyCount,
  isSubmitting,
  onDiscard,
  onCancel,
  onSave,
}: RecordSaveBarProps) {
  const isCreate = mode === "create";
  if (!isCreate && dirtyCount === 0) {
    return null;
  }

  const countLabel =
    dirtyCount === 1
      ? "1 unsaved change"
      : `${dirtyCount} unsaved changes`;

  return (
    <div
      role="region"
      aria-label="Unsaved changes"
      data-testid="record-save-bar"
      className="sticky bottom-4 z-20 flex flex-wrap items-center gap-3 rounded-lg border border-border-strong bg-foreground px-4 py-2.5 text-background shadow-overlay"
    >
      <span
        aria-live="polite"
        className="font-mono text-meta tabular-nums font-medium"
      >
        {isCreate
          ? dirtyCount > 0
            ? `Draft · ${countLabel}`
            : "Draft · not saved yet"
          : countLabel}
      </span>

      <span className="flex-1" />

      {isCreate ? (
        <Button
          type="button"
          variant="ghost"
          size="sm"
          data-testid="cancel-button"
          onClick={onCancel}
          disabled={isSubmitting}
          className="text-background hover:bg-background/15 hover:text-background"
        >
          Cancel
        </Button>
      ) : (
        <Button
          type="button"
          variant="ghost"
          size="sm"
          data-testid="discard-button"
          onClick={onDiscard}
          disabled={isSubmitting}
          className="text-background hover:bg-background/15 hover:text-background"
        >
          Discard
        </Button>
      )}

      <Button
        type="button"
        size="sm"
        data-testid="submit-button"
        onClick={onSave}
        disabled={isSubmitting}
        className="gap-1.5"
      >
        {isSubmitting ? (
          <Loader2 className="h-3.5 w-3.5 animate-spin" />
        ) : (
          <Save className="h-3.5 w-3.5" />
        )}
        {isCreate ? `Create ${verboseName}` : "Save"}
      </Button>
    </div>
  );
}
