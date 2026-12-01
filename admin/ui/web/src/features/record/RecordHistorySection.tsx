import { useState } from "react";
import { History } from "lucide-react";
import type { HistoryEntry } from "../../api/types";
import { HistorySection } from "../../components/form/HistorySection";
import { AuditHistoryViewer } from "../../components/history/AuditHistoryViewer";
import { Button } from "../../components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "../../components/ui/dialog";

interface RecordHistorySectionProps {
  historyData?: { entries?: HistoryEntry[] };
  historyLoading: boolean;
  modelName?: string;
  objectId?: string | number;
}

/**
 * Renders the inline audit history section and a dialog trigger for the full AuditHistoryViewer.
 */
export function RecordHistorySection({
  historyData,
  historyLoading,
  modelName,
  objectId,
}: RecordHistorySectionProps) {
  const [fullHistoryOpen, setFullHistoryOpen] = useState(false);
  const entryCount = historyData?.entries?.length ?? 0;

  return (
    <>
      <div>
        <HistorySection
          historyData={historyData}
          historyLoading={historyLoading}
          className="rounded-b-none border-b-0"
        />
        <div className="flex flex-wrap items-center justify-between gap-2 rounded-b-lg border border-t-border-subtle border-border bg-surface-2 px-5 py-3">
          <span className="font-mono text-meta tabular-nums text-muted-foreground">
            {entryCount} {entryCount === 1 ? "event" : "events"} recorded
          </span>
          <Button
            type="button"
            variant="outline"
            size="sm"
            data-testid="view-full-history"
            onClick={() => setFullHistoryOpen(true)}
            className="gap-1.5 text-meta"
          >
            <History className="h-3.5 w-3.5" />
            View full history
          </Button>
        </div>
      </div>

      <Dialog open={fullHistoryOpen} onOpenChange={setFullHistoryOpen}>
        <DialogContent
          data-testid="record-full-history"
          className="max-w-3xl max-h-[85vh] overflow-y-auto"
        >
          <DialogHeader>
            <DialogTitle>Full Audit History</DialogTitle>
            <DialogDescription>
              Complete change trail for {modelName || "this record"}
              {objectId ? ` #${objectId}` : ""}.
            </DialogDescription>
          </DialogHeader>
          <AuditHistoryViewer
            entries={historyData?.entries}
            isLoading={historyLoading}
            modelName={modelName}
            objectId={objectId}
          />
        </DialogContent>
      </Dialog>
    </>
  );
}
