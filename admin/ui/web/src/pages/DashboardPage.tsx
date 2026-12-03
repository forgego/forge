import { useMemo, useState } from "react";
import { Link } from "@tanstack/react-router";
import { Database, Layers, Loader2, Plus } from "lucide-react";
import AdminLayout from "../components/layout/AdminLayout";
import { useConfig, useMetadata } from "../api/hooks/adminHooks";
import { SDUIRoot } from "../components/sdui/DynamicRenderer";
import { Button } from "../components/ui/button";
import { StatTile } from "../components/widgets/stat-tile";
import { RecentActivityPanel } from "../features/dashboard/RecentActivityPanel";
import { ModelsPanel } from "../features/dashboard/ModelsPanel";
import { cn } from "../lib/utils";

type SearchWindow = Window & {
  __gosazOpenSearch?: () => void;
};

function openCommandPalette() {
  (window as SearchWindow).__gosazOpenSearch?.();
}

function getKpiGridClass(tileCount: number): string {
  switch (tileCount) {
    case 2:
      return "grid-cols-1 sm:grid-cols-2";
    case 3:
      return "grid-cols-1 sm:grid-cols-3";
    case 4:
      return "grid-cols-1 sm:grid-cols-2 lg:grid-cols-4";
    case 5:
      return "grid-cols-1 sm:grid-cols-2 lg:grid-cols-5";
    default:
      return "grid-cols-1 sm:grid-cols-2 lg:grid-cols-4";
  }
}

export default function DashboardPage() {
  const {
    data: config,
    isLoading: configLoading,
    error: configError,
  } = useConfig();
  const { data: metadata, isLoading: metaLoading } = useMetadata();

  const [modelSearch, setModelSearch] = useState("");

  const models = useMemo(() => metadata?.models ?? [], [metadata?.models]);

  const totalRecords = useMemo(
    () => models.reduce((acc, m) => acc + (m.count || 0), 0),
    [models]
  );

  const topModels = useMemo(
    () =>
      [...models]
        .sort(
          (a, b) =>
            (b.count || 0) - (a.count || 0) ||
            a.verbose_name_plural.localeCompare(b.verbose_name_plural)
        )
        .slice(0, 4),
    [models]
  );

  const todayLabel = useMemo(
    () =>
      new Intl.DateTimeFormat(undefined, {
        weekday: "long",
        month: "long",
        day: "numeric",
      }).format(new Date()),
    []
  );

  if (configLoading || metaLoading) {
    return (
      <AdminLayout>
        <div className="flex h-96 flex-col items-center justify-center gap-3">
          <Loader2
            className="h-7 w-7 animate-spin text-primary"
            aria-hidden
          />
          <p className="text-ui text-muted-foreground">
            Loading administrative environment...
          </p>
        </div>
      </AdminLayout>
    );
  }

  if (configError) {
    return (
      <AdminLayout>
        <div className="flex h-96 flex-col items-center justify-center gap-3 text-center">
          <div className="rounded-lg bg-danger-surface p-3 text-danger">
            <Database className="h-6 w-6" aria-hidden />
          </div>
          <h1 className="font-display text-title text-foreground">
            Configuration Error
          </h1>
          <p className="max-w-sm text-ui text-muted-foreground">
            Failed to load admin system configuration. Please check backend
            service status.
          </p>
        </div>
      </AdminLayout>
    );
  }

  const pageTitle =
    config?.site_title || config?.title || "Dashboard";
  const dashboardConfig = config?.dashboard;
  const kpiTileCount = topModels.length + 1;

  return (
    <AdminLayout>
      <div className="mx-auto max-w-page space-y-6 pb-12">
        <header className="flex flex-wrap items-end justify-between gap-4">
          <div className="min-w-0 flex-1 space-y-1">
            <p className="text-micro uppercase text-subtle-foreground">
              {todayLabel}
            </p>
            <h1 className="font-display text-display font-semibold tracking-tight text-foreground">
              {pageTitle}
            </h1>
            <p className="max-w-2xl text-ui text-muted-foreground">
              Overview of registered models, record volume, and recent activity.
            </p>
          </div>
          <div className="flex shrink-0 items-center gap-2">
            <Button
              type="button"
              variant="outline"
              size="sm"
              data-testid="dashboard-create-button"
              className="h-8 gap-1.5 border-border-strong bg-surface-2 px-3 text-body font-medium text-foreground hover:bg-surface-sunken"
              onClick={openCommandPalette}
            >
              <Plus className="h-3.5 w-3.5" aria-hidden />
              Create…
            </Button>
          </div>
        </header>

        <section aria-label="Key metrics">
          <div className={cn("grid gap-3", getKpiGridClass(kpiTileCount))}>
            {topModels.map((model) => (
              <Link
                key={model.name}
                to="/$model"
                params={{ model: model.name }}
                className="block rounded-lg focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
              >
                <StatTile
                  label={model.verbose_name_plural}
                  value={(model.count ?? 0).toLocaleString()}
                  description={model.count === 1 ? "record" : "records"}
                  className="h-full"
                />
              </Link>
            ))}
            <StatTile
              label="Total records"
              value={totalRecords.toLocaleString()}
              description={`${models.length} ${models.length === 1 ? "model" : "models"}`}
              icon={Layers}
            />
          </div>
        </section>

        <div className="grid grid-cols-1 items-start gap-4 lg:grid-cols-12">
          <div className="min-w-0 lg:col-span-7">
            <RecentActivityPanel />
          </div>
          <div className="min-w-0 lg:col-span-5">
            <ModelsPanel
              models={models}
              config={config}
              search={modelSearch}
              onSearchChange={setModelSearch}
            />
          </div>
        </div>

        {dashboardConfig?.Layout && (
          <section aria-label="Configured dashboard widgets" className="space-y-4">
            <SDUIRoot component={dashboardConfig.Layout} />
          </section>
        )}
      </div>
    </AdminLayout>
  );
}
