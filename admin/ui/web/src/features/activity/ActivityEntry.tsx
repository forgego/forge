import { Link } from "@tanstack/react-router";
import type { HistoryEntry } from "../../api/types";
import { parseChangeStats } from "../../components/history/AuditHistoryViewer";
import { cn } from "../../lib/utils";
import {
  formatActionVerb,
  formatEntryTime,
  getInitials,
} from "./activityGrouping";

interface ActivityEntryProps {
  entry: HistoryEntry;
  modelLabelMap: Map<string, string>;
}

export function ActivityEntry({ entry, modelLabelMap }: ActivityEntryProps) {
  const hasUser = Boolean(entry.user_name || entry.user_id);
  const userLabel = entry.user_name || entry.user_id || "System";
  const actionVerb = formatActionVerb(entry.action);
  const isDeleted = actionVerb === "deleted";
  const modelDisplay = entry.model_name
    ? modelLabelMap.get(entry.model_name) || entry.model_name
    : "";
  const objectDisplay =
    entry.object_repr || (entry.object_id ? `#${entry.object_id}` : "");
  const canLinkToObject =
    Boolean(entry.model_name) && Boolean(entry.object_id) && !isDeleted;
  const changes = parseChangeStats(entry.change_stats);

  return (
    <li className="grid grid-cols-[28px_minmax(0,1fr)_auto] items-start gap-3 px-4 py-3">
      <div
        aria-hidden
        className={cn(
          "grid h-7 w-7 shrink-0 place-items-center rounded-full text-micro font-semibold",
          hasUser
            ? "bg-primary-soft text-primary-ink"
            : "bg-surface-sunken text-muted-foreground"
        )}
      >
        {getInitials(userLabel)}
      </div>

      <div className="min-w-0 space-y-2">
        <p className="text-body text-muted-foreground">
          <span className="font-medium text-foreground">{userLabel}</span>{" "}
          <span>{actionVerb}</span>
          {modelDisplay ? (
            <>
              {" "}
              <span>{modelDisplay}</span>
            </>
          ) : null}
          {objectDisplay ? (
            <>
              {" "}
              {canLinkToObject ? (
                <Link
                  to="/$model/$id/view"
                  params={{
                    model: entry.model_name!,
                    id: String(entry.object_id!),
                  }}
                  className="font-medium text-primary-ink hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
                >
                  {objectDisplay}
                </Link>
              ) : (
                <span className="font-medium text-foreground">
                  {objectDisplay}
                </span>
              )}
            </>
          ) : null}
        </p>

        {changes.length > 0 && (
          <div className="overflow-hidden rounded border border-border bg-surface-1 font-mono text-meta">
            {changes.map((change, changeIdx) => (
              <div
                key={`${change.field}-${changeIdx}`}
                className="grid grid-cols-[minmax(90px,auto)_minmax(0,1fr)] items-baseline gap-3 border-b border-border-subtle px-2.5 py-1.5 last:border-b-0"
              >
                <span className="text-muted-foreground">{change.field}</span>
                {change.rawText ? (
                  <span className="break-words text-foreground">
                    {change.rawText}
                  </span>
                ) : (
                  <span className="flex flex-wrap items-center gap-1.5 break-words">
                    {change.oldValue !== undefined && (
                      <s className="text-danger line-through">
                        {change.oldValue}
                      </s>
                    )}
                    {change.oldValue !== undefined &&
                      change.newValue !== undefined && (
                        <span aria-hidden className="text-subtle-foreground">
                          →
                        </span>
                      )}
                    {change.newValue !== undefined && (
                      <ins className="text-success no-underline">
                        {change.newValue}
                      </ins>
                    )}
                  </span>
                )}
              </div>
            ))}
          </div>
        )}
      </div>

      <time
        dateTime={entry.timestamp}
        title={entry.timestamp}
        className="shrink-0 font-mono text-meta tabular-nums text-subtle-foreground"
      >
        {formatEntryTime(entry.timestamp)}
      </time>
    </li>
  );
}
