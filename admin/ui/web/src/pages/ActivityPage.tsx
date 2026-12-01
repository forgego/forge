import { useMemo } from "react";
import { useNavigate, useSearch } from "@tanstack/react-router";
import {
  Activity as ActivityIcon,
  AlertCircle,
  ChevronLeft,
  ChevronRight,
  Loader2,
} from "lucide-react";
import AdminLayout from "../components/layout/AdminLayout";
import { Button } from "../components/ui/button";
import { EmptyState } from "../components/ui/empty-state";
import { PageHeader } from "../components/ui/page-header";
import { useActivity, useMetadata } from "../api/hooks/adminHooks";
import { ActivityDayGroup } from "../features/activity/ActivityDayGroup";
import { ActivityFilters } from "../features/activity/ActivityFilters";
import { groupActivityByDay } from "../features/activity/activityGrouping";

const PAGE_LIMIT = 50;

export default function ActivityPage() {
  const navigate = useNavigate();
  const search = useSearch({ strict: false }) as {
    model?: string;
    page?: number;
  };

  const selectedModel =
    typeof search?.model === "string" && search.model.trim() !== ""
      ? search.model.trim()
      : undefined;
  const page =
    typeof search?.page === "number" && search.page > 0
      ? Math.floor(search.page)
      : 1;
  const offset = (page - 1) * PAGE_LIMIT;

  const { data: metaData } = useMetadata();
  const { data, isLoading, error, refetch } = useActivity({
    limit: PAGE_LIMIT,
    offset,
    model: selectedModel,
  });

  const models = useMemo(() => metaData?.models ?? [], [metaData?.models]);
  const modelLabelMap = useMemo(() => {
    const map = new Map<string, string>();
    models.forEach((m) => {
      map.set(m.name, m.verbose_name || m.name);
    });
    return map;
  }, [models]);

  const entries = useMemo(() => data?.results ?? [], [data?.results]);
  const totalCount = data?.count ?? 0;
  const effectiveLimit = data?.limit ?? PAGE_LIMIT;
  const totalPages = Math.max(1, Math.ceil(totalCount / effectiveLimit));
  const hasPrev = page > 1;
  const hasNext = offset + entries.length < totalCount;

  const groupedByDay = useMemo(() => groupActivityByDay(entries), [entries]);

  const handleModelChange = (nextModel: string) => {
    navigate({
      to: "/activity",
      search: {
        model: nextModel || undefined,
        page: undefined,
      },
    });
  };

  const handlePageChange = (nextPage: number) => {
    navigate({
      to: "/activity",
      search: {
        model: selectedModel,
        page: nextPage > 1 ? nextPage : undefined,
      },
    });
  };

  return (
    <AdminLayout>
      <div className="mx-auto w-full max-w-[980px] space-y-5 pb-12">
        <PageHeader
          eyebrow="Audit log"
          title="Activity"
          description="Every create, change and delete recorded by the audit log."
        />

        <ActivityFilters
          models={models}
          selectedModel={selectedModel}
          totalCount={totalCount}
          onModelChange={handleModelChange}
        />

        {isLoading ? (
          <div
            className="flex h-64 flex-col items-center justify-center gap-3 rounded-lg border border-border bg-surface-2"
            role="status"
            aria-label="Loading activity"
          >
            <Loader2 className="h-6 w-6 animate-spin text-primary" aria-hidden />
            <p className="text-meta text-muted-foreground">Loading activity…</p>
          </div>
        ) : error ? (
          <div className="rounded-lg border border-border bg-surface-2">
            <EmptyState
              icon={AlertCircle}
              title="Could not load activity"
              description={error.message}
              action={
                <Button variant="outline" size="sm" onClick={() => refetch()}>
                  Retry
                </Button>
              }
            />
          </div>
        ) : entries.length === 0 ? (
          <div className="rounded-lg border border-border bg-surface-2">
            <EmptyState
              icon={ActivityIcon}
              title={
                selectedModel
                  ? "No activity for this model"
                  : "No activity recorded yet"
              }
              description={
                selectedModel
                  ? "Try switching back to any model to see all audit events."
                  : "Creates, updates, and deletions across registered models will appear here."
              }
              action={
                selectedModel ? (
                  <Button
                    variant="outline"
                    size="sm"
                    onClick={() => handleModelChange("")}
                  >
                    Show any model
                  </Button>
                ) : undefined
              }
            />
          </div>
        ) : (
          <div className="space-y-6">
            {groupedByDay.map((group) => (
              <ActivityDayGroup
                key={group.key}
                group={group}
                modelLabelMap={modelLabelMap}
              />
            ))}

            {totalCount > effectiveLimit && (
              <nav
                aria-label="Activity pagination"
                className="flex flex-wrap items-center justify-between gap-3 border-t border-border-subtle pt-4 text-meta text-muted-foreground"
              >
                <span className="font-mono tabular-nums">
                  Showing {offset + 1}–{offset + entries.length} of{" "}
                  {totalCount.toLocaleString()}
                </span>
                <div className="flex items-center gap-2">
                  <Button
                    type="button"
                    variant="outline"
                    size="sm"
                    disabled={!hasPrev}
                    onClick={() => handlePageChange(page - 1)}
                  >
                    <ChevronLeft className="h-3.5 w-3.5" aria-hidden />
                    Previous
                  </Button>
                  <span className="font-mono tabular-nums text-foreground">
                    Page {page} of {totalPages}
                  </span>
                  <Button
                    type="button"
                    variant="outline"
                    size="sm"
                    disabled={!hasNext}
                    onClick={() => handlePageChange(page + 1)}
                  >
                    Next
                    <ChevronRight className="h-3.5 w-3.5" aria-hidden />
                  </Button>
                </div>
              </nav>
            )}
          </div>
        )}
      </div>
    </AdminLayout>
  );
}
