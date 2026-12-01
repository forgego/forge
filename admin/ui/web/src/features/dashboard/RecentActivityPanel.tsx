import { Link } from "@tanstack/react-router";
import { formatDistanceToNowStrict } from "date-fns";
import { Activity, ChevronRight } from "lucide-react";
import { useActivity } from "../../api/hooks/adminHooks";
import type { HistoryEntry } from "../../api/types";
import { EmptyState } from "../../components/ui/empty-state";
import { Skeleton } from "../../components/ui/skeleton";
import { cn } from "../../lib/utils";

function getActorName(entry: HistoryEntry): string {
  return entry.user_name?.trim() || entry.user_id?.trim() || "System";
}

function getInitials(name: string): string {
  const parts = name
    .trim()
    .split(/[\s_.-]+/)
    .filter(Boolean);
  if (parts.length === 0) return "SY";
  if (parts.length === 1) return parts[0].slice(0, 2).toUpperCase();
  return `${parts[0][0]}${parts[1][0]}`.toUpperCase();
}

function formatAction(action?: string): string {
  if (!action) return "updated";
  const normalized = action.trim().toLowerCase();
  if (
    normalized === "create" ||
    normalized === "add" ||
    normalized === "addition"
  ) {
    return "created";
  }
  if (
    normalized === "update" ||
    normalized === "change" ||
    normalized === "edit"
  ) {
    return "updated";
  }
  if (
    normalized === "delete" ||
    normalized === "deletion" ||
    normalized === "remove"
  ) {
    return "deleted";
  }
  return action.trim();
}

function formatRelativeTime(timestamp?: string): string {
  if (!timestamp) return "";
  const parsed = new Date(timestamp);
  if (Number.isNaN(parsed.getTime())) return timestamp;
  return formatDistanceToNowStrict(parsed, { addSuffix: true });
}

export function RecentActivityPanel() {
  const { data, isLoading, isError, error } = useActivity({ limit: 8 });
  const entries = data?.results ?? [];
  const hasError = Boolean(isError || error);

  return (
    <section
      aria-labelledby="recent-activity-heading"
      className="min-w-0 rounded-lg border border-border bg-surface-2"
    >
      <header className="flex items-center justify-between gap-2.5 border-b border-border px-4 py-3">
        <h2
          id="recent-activity-heading"
          className="text-ui font-semibold text-foreground"
        >
          Recent activity
        </h2>
        <Link
          to={"/activity" as never}
          className="inline-flex items-center gap-1 rounded-sm px-2 py-1 text-meta font-medium text-muted-foreground transition-colors duration-fast hover:bg-surface-sunken hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
        >
          <span>View all</span>
          <ChevronRight className="h-3.5 w-3.5" aria-hidden />
        </Link>
      </header>

      {isLoading && !hasError ? (
        <ul
          className="divide-y divide-border"
          aria-label="Loading recent activity"
        >
          {Array.from({ length: 4 }).map((_, index) => (
            <li
              key={index}
              className="grid grid-cols-[1.5rem_minmax(0,1fr)_auto] items-center gap-2.5 px-4 py-3"
            >
              <Skeleton className="h-6 w-6 rounded-full" />
              <div className="space-y-1.5">
                <Skeleton className="h-3.5 w-3/4" />
                <Skeleton className="h-3 w-1/3" />
              </div>
              <Skeleton className="h-3 w-12" />
            </li>
          ))}
        </ul>
      ) : hasError || entries.length === 0 ? (
        <EmptyState
          icon={Activity}
          title="No recent activity"
          description="Audit events will appear here as records are created, updated, or deleted."
          className="py-10"
        />
      ) : (
        <ul className="divide-y divide-border">
          {entries.map((entry) => {
            const actor = getActorName(entry);
            const isSystem = actor.toLowerCase() === "system";
            const initials = getInitials(actor);
            const actionText = formatAction(entry.action);
            const modelText = entry.model_name?.trim() || "";
            const objectText =
              entry.object_repr?.trim() ||
              (entry.object_id ? `#${entry.object_id}` : "");
            const relativeTime = formatRelativeTime(entry.timestamp);

            return (
              <li
                key={entry.id}
                className="grid grid-cols-[1.5rem_minmax(0,1fr)_auto] items-start gap-2.5 px-4 py-2.5"
              >
                <div
                  aria-hidden="true"
                  className={cn(
                    "grid h-6 w-6 shrink-0 place-items-center rounded-full text-micro font-semibold",
                    isSystem
                      ? "bg-surface-sunken text-muted-foreground"
                      : "bg-primary-soft text-primary-ink"
                  )}
                >
                  {initials}
                </div>
                <div className="min-w-0">
                  <p className="break-words text-body text-muted-foreground">
                    <span className="font-medium text-foreground">{actor}</span>{" "}
                    <span>{actionText}</span>
                    {modelText && (
                      <>
                        {" "}
                        <span className="text-foreground">{modelText}</span>
                      </>
                    )}
                    {objectText && (
                      <>
                        {" "}
                        <span className="font-mono font-medium text-foreground">
                          {objectText}
                        </span>
                      </>
                    )}
                  </p>
                  {entry.change_stats && (
                    <p className="mt-0.5 truncate text-meta text-subtle-foreground">
                      {entry.change_stats}
                    </p>
                  )}
                </div>
                {relativeTime && (
                  <time
                    dateTime={entry.timestamp}
                    className="shrink-0 font-mono text-meta tabular-nums text-subtle-foreground"
                  >
                    {relativeTime}
                  </time>
                )}
              </li>
            );
          })}
        </ul>
      )}
    </section>
  );
}
