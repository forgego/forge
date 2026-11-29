import { useMemo, useState } from "react";
import { Link, useNavigate, useSearch } from "@tanstack/react-router";
import { AlertCircle, ChevronRight, Database, Loader2, Plus } from "lucide-react";
import AdminLayout from "../components/layout/AdminLayout";
import { Button } from "../components/ui/button";
import { EmptyState } from "../components/ui/empty-state";
import {
  useConfig,
  useMetadata,
  useModelMetadata,
} from "../api/hooks/adminHooks";
import { withAdminPrefix } from "../lib/admin-prefix";
import { SchemaEndpoints } from "../features/schema/SchemaEndpoints";
import { SchemaFieldsTable } from "../features/schema/SchemaFieldsTable";
import { SchemaFieldsets } from "../features/schema/SchemaFieldsets";
import { SchemaModelList } from "../features/schema/SchemaModelList";
import { SchemaPermissions } from "../features/schema/SchemaPermissions";
import { SchemaRelations } from "../features/schema/SchemaRelations";
import {
  buildModelEndpoints,
  groupModels,
  type ModelListWithGroup,
} from "../features/schema/schemaUtils";

export default function ModelRegistryPage() {
  const { data: metaListData, isLoading, error, refetch } = useMetadata();
  const { data: configData } = useConfig();
  const navigate = useNavigate();
  const search = useSearch({ strict: false }) as { model?: string };
  const [filterQuery, setFilterQuery] = useState("");

  const models = useMemo(
    () => (metaListData?.models ?? []) as ModelListWithGroup[],
    [metaListData?.models]
  );

  const filteredModels = useMemo(() => {
    const q = filterQuery.trim().toLowerCase();
    if (!q) return models;
    return models.filter(
      (m) =>
        m.name.toLowerCase().includes(q) ||
        m.verbose_name.toLowerCase().includes(q) ||
        m.verbose_name_plural.toLowerCase().includes(q)
    );
  }, [models, filterQuery]);

  const groupedModels = useMemo(
    () => groupModels(filteredModels, configData),
    [filteredModels, configData]
  );

  const searchModel = search?.model;
  const selectedModel = useMemo(() => {
    if (models.length === 0) return undefined;
    if (searchModel) {
      const matched = models.find((m) => m.name === searchModel);
      if (matched) return matched;
    }
    return models[0];
  }, [models, searchModel]);

  const selectedModelName = selectedModel?.name ?? "";
  const {
    data: detailMeta,
    isLoading: detailLoading,
    error: detailError,
    refetch: refetchDetail,
  } = useModelMetadata(selectedModelName);

  const selectModel = (modelName: string) => {
    navigate({
      to: "/registry",
      search: { model: modelName },
    });
  };

  if (isLoading) {
    return (
      <AdminLayout>
        <div
          className="flex h-96 flex-col items-center justify-center gap-3"
          role="status"
          aria-label="Loading schema explorer"
        >
          <Loader2 className="h-7 w-7 animate-spin text-primary" aria-hidden />
          <p className="text-body text-muted-foreground">
            Loading model schemas…
          </p>
        </div>
      </AdminLayout>
    );
  }

  if (error) {
    return (
      <AdminLayout>
        <EmptyState
          icon={AlertCircle}
          title="Could not load model registry"
          description={error.message}
          action={
            <Button variant="outline" size="sm" onClick={() => refetch()}>
              Retry
            </Button>
          }
        />
      </AdminLayout>
    );
  }

  if (models.length === 0 || !selectedModel) {
    return (
      <AdminLayout>
        <EmptyState
          icon={Database}
          title="No models registered"
          description="Register a model with the admin site to inspect its schema."
        />
      </AdminLayout>
    );
  }

  const permissions = detailMeta?.permissions ?? selectedModel.permissions;
  const verboseName =
    detailMeta?.verbose_name || selectedModel.verbose_name || selectedModel.name;
  const apiBase = withAdminPrefix("/api");
  const modelNamesSet = new Set(models.map((m) => m.name));
  const endpoints = buildModelEndpoints(apiBase, selectedModel.name);

  return (
    <AdminLayout>
      <div className="grid grid-cols-1 items-start overflow-hidden rounded-lg border border-border bg-surface-2 md:grid-cols-[240px_minmax(0,1fr)]">
        <SchemaModelList
          totalCount={models.length}
          filteredCount={filteredModels.length}
          groupedModels={groupedModels}
          selectedModelName={selectedModel.name}
          filterQuery={filterQuery}
          onFilterChange={setFilterQuery}
          onSelectModel={selectModel}
        />

        <div className="min-w-0 bg-surface-1 p-5 sm:p-6">
          <header className="mb-5 flex flex-wrap items-end justify-between gap-4 border-b border-border-subtle pb-4">
            <div className="min-w-0 flex-1 space-y-1">
              <p className="text-micro uppercase text-subtle-foreground">
                Model
                {detailMeta?.contract_version !== undefined
                  ? ` · contract v${detailMeta.contract_version}`
                  : ""}
              </p>
              <h1 className="font-display text-title text-foreground">
                {verboseName}
              </h1>
              <p className="flex flex-wrap items-center gap-x-2 gap-y-1 text-meta text-muted-foreground">
                <span className="font-mono text-foreground">
                  {selectedModel.name}
                </span>
                <span aria-hidden>·</span>
                <span className="font-mono tabular-nums">
                  {selectedModel.count.toLocaleString()}{" "}
                  {selectedModel.count === 1 ? "record" : "records"}
                </span>
                {detailMeta?.ordering && detailMeta.ordering.length > 0 && (
                  <>
                    <span aria-hidden>·</span>
                    <span>
                      ordering{" "}
                      <span className="font-mono text-foreground">
                        {detailMeta.ordering.join(", ")}
                      </span>
                    </span>
                  </>
                )}
              </p>
              {detailMeta?.description && (
                <p className="pt-1 text-body text-muted-foreground">
                  {detailMeta.description}
                </p>
              )}
            </div>

            <div className="flex shrink-0 flex-wrap items-center gap-2">
              {permissions.add && (
                <Button asChild variant="outline" size="sm">
                  <Link
                    to="/$model/create"
                    params={{ model: selectedModel.name }}
                  >
                    <Plus className="h-3.5 w-3.5" aria-hidden />
                    New {verboseName}
                  </Link>
                </Button>
              )}
              <Button asChild variant="outline" size="sm">
                <Link to="/$model" params={{ model: selectedModel.name }}>
                  Open list
                  <ChevronRight className="h-3.5 w-3.5" aria-hidden />
                </Link>
              </Button>
            </div>
          </header>

          {detailLoading && !detailMeta ? (
            <div
              className="flex h-64 flex-col items-center justify-center gap-3 rounded-lg border border-border bg-surface-2"
              role="status"
              aria-label="Loading model metadata"
            >
              <Loader2 className="h-6 w-6 animate-spin text-primary" aria-hidden />
              <p className="text-meta text-muted-foreground">
                Loading schema for {selectedModel.name}…
              </p>
            </div>
          ) : detailError && !detailMeta ? (
            <div className="rounded-lg border border-border bg-surface-2">
              <EmptyState
                icon={AlertCircle}
                title={`Could not load schema for ${selectedModel.name}`}
                description={detailError.message}
                action={
                  <Button
                    variant="outline"
                    size="sm"
                    onClick={() => refetchDetail()}
                  >
                    Retry
                  </Button>
                }
              />
            </div>
          ) : (
            <div className="space-y-4">
              <SchemaFieldsTable detailMeta={detailMeta} />

              <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
                <SchemaRelations
                  relations={detailMeta?.relations ?? []}
                  registeredModels={modelNamesSet}
                  onSelectModel={selectModel}
                />
                <SchemaFieldsets fieldsets={detailMeta?.fieldsets ?? []} />
                <SchemaPermissions
                  permissions={permissions}
                  actions={detailMeta?.actions}
                />
                <SchemaEndpoints apiBase={apiBase} endpoints={endpoints} />
              </div>
            </div>
          )}
        </div>
      </div>
    </AdminLayout>
  );
}
