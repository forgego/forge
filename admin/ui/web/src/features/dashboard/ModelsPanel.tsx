import { useMemo } from "react";
import { Link } from "@tanstack/react-router";
import { ChevronRight, Database, Plus, Search, X } from "lucide-react";
import type { ModelListMetadata } from "../../api/types";
import { ModelIcon } from "../../components/ModelIcon";
import { EmptyState } from "../../components/ui/empty-state";
import { Input } from "../../components/ui/input";

interface ModelGroupConfigItem {
  label?: string;
  name?: string;
  app?: string;
  models?: string[];
  model_names?: string[];
  modelNames?: string[];
}

export interface ModelsPanelConfig {
  model_groups?: ModelGroupConfigItem[] | Record<string, string[]>;
  modelGroups?: ModelGroupConfigItem[] | Record<string, string[]>;
  model_groups_by_app?: ModelGroupConfigItem[] | Record<string, string[]>;
}

export interface ModelsPanelProps {
  models: ModelListMetadata[];
  config?: ModelsPanelConfig;
  search: string;
  onSearchChange: (value: string) => void;
}

interface ModelGroup {
  label: string;
  models: ModelListMetadata[];
}

function formatGroupLabel(value: string): string {
  return value
    .replace(/[_-]+/g, " ")
    .replace(/\b\w/g, (char) => char.toUpperCase());
}

function buildModelGroups(
  models: ModelListMetadata[],
  config?: ModelsPanelConfig
): ModelGroup[] {
  const configGroups =
    config?.model_groups ??
    config?.modelGroups ??
    config?.model_groups_by_app ??
    null;

  const modelGroupMap = new Map<string, string>();

  if (Array.isArray(configGroups)) {
    configGroups.forEach((group) => {
      const label = group.label || group.name || group.app || "Other";
      const groupModels =
        group.models || group.model_names || group.modelNames || [];
      groupModels.forEach((modelName) => {
        modelGroupMap.set(modelName, label);
      });
    });
  } else if (configGroups && typeof configGroups === "object") {
    Object.entries(configGroups).forEach(([label, groupModels]) => {
      if (Array.isArray(groupModels)) {
        groupModels.forEach((modelName) => {
          modelGroupMap.set(modelName, label);
        });
      }
    });
  }

  const grouped = new Map<string, ModelListMetadata[]>();

  models.forEach((model) => {
    const configLabel = modelGroupMap.get(model.name);
    const derivedGroup = (() => {
      if (model.name.includes(".")) return model.name.split(".")[0];
      if (model.name.includes("__")) return model.name.split("__")[0];
      return "";
    })();
    const label = formatGroupLabel(configLabel || derivedGroup);
    const existing = grouped.get(label) || [];
    existing.push(model);
    grouped.set(label, existing);
  });

  return Array.from(grouped.entries())
    .map(([label, groupModels]) => ({
      label,
      models: [...groupModels].sort((a, b) =>
        a.verbose_name_plural.localeCompare(b.verbose_name_plural)
      ),
    }))
    .sort((a, b) => {
      if (a.label === "" && b.label !== "") return -1;
      if (a.label !== "" && b.label === "") return 1;
      return a.label.localeCompare(b.label);
    });
}

export function ModelsPanel({
  models,
  config,
  search,
  onSearchChange,
}: ModelsPanelProps) {
  const trimmedSearch = search.trim().toLowerCase();

  const filteredGroups = useMemo(() => {
    const groups = buildModelGroups(models, config);
    if (!trimmedSearch) return groups;
    return groups
      .map((group) => ({
        ...group,
        models: group.models.filter(
          (model) =>
            model.name.toLowerCase().includes(trimmedSearch) ||
            model.verbose_name.toLowerCase().includes(trimmedSearch) ||
            model.verbose_name_plural.toLowerCase().includes(trimmedSearch) ||
            group.label.toLowerCase().includes(trimmedSearch)
        ),
      }))
      .filter((group) => group.models.length > 0);
  }, [models, config, trimmedSearch]);

  const filteredCount = useMemo(
    () => filteredGroups.reduce((sum, group) => sum + group.models.length, 0),
    [filteredGroups]
  );

  const showGroupHeadings = filteredGroups.length > 1;

  return (
    <section
      aria-labelledby="models-panel-heading"
      className="min-w-0 rounded-lg border border-border bg-surface-2"
    >
      <header className="flex items-center justify-between gap-2.5 border-b border-border px-4 py-3">
        <div className="flex items-baseline gap-2">
          <h2
            id="models-panel-heading"
            className="text-ui font-semibold text-foreground"
          >
            Models
          </h2>
          <span className="font-mono text-meta tabular-nums text-subtle-foreground">
            {models.length}
          </span>
        </div>
        <Link
          to="/registry"
          className="inline-flex items-center gap-1 rounded-sm px-2 py-1 text-meta font-medium text-muted-foreground transition-colors duration-fast hover:bg-surface-sunken hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
        >
          <span>Schema</span>
          <ChevronRight className="h-3.5 w-3.5" aria-hidden />
        </Link>
      </header>

      <div className="border-b border-border px-4 py-2.5">
        <div className="relative">
          <label htmlFor="dashboard-model-filter" className="sr-only">
            Filter models
          </label>
          <Search
            className="pointer-events-none absolute left-2.5 top-1/2 h-3.5 w-3.5 -translate-y-1/2 text-subtle-foreground"
            aria-hidden
          />
          <Input
            id="dashboard-model-filter"
            value={search}
            onChange={(event) => onSearchChange(event.target.value)}
            placeholder="Filter models…"
            className="h-8 border-border bg-surface-1 pl-8 pr-8 text-body"
          />
          {search && (
            <button
              type="button"
              aria-label="Clear model filter"
              onClick={() => onSearchChange("")}
              className="absolute right-2 top-1/2 -translate-y-1/2 rounded-sm p-0.5 text-subtle-foreground transition-colors duration-fast hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
            >
              <X className="h-3.5 w-3.5" aria-hidden />
            </button>
          )}
        </div>
        {trimmedSearch && (
          <p
            className="mt-1.5 text-meta text-subtle-foreground"
            aria-live="polite"
          >
            {filteredCount} of {models.length} models shown
          </p>
        )}
      </div>

      {filteredCount === 0 ? (
        <EmptyState
          icon={Database}
          title={
            models.length === 0 ? "No models registered" : "No matching models"
          }
          description={
            models.length === 0
              ? "Register a model in your Gosaz admin configuration to manage it here."
              : `No models matched "${search}".`
          }
          className="py-10"
        />
      ) : (
        <div className="divide-y divide-border">
          {filteredGroups.map((group) => (
            <div key={group.label || "__ungrouped"}>
              {showGroupHeadings && (
                <h3 className="border-b border-border bg-surface-1 px-4 py-1.5 text-micro uppercase text-subtle-foreground">
                  {group.label || "General"}
                </h3>
              )}
              <ul className="divide-y divide-border">
                {group.models.map((model) => (
                  <li
                    key={model.name}
                    className="flex items-center gap-2 px-4 transition-colors duration-fast hover:bg-surface-sunken"
                  >
                    <Link
                      to="/$model"
                      params={{ model: model.name }}
                      className="flex min-w-0 flex-1 items-center gap-2.5 py-2.5 text-body text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
                    >
                      <span
                        aria-hidden="true"
                        className="shrink-0 text-subtle-foreground"
                      >
                        <ModelIcon name={model.icon} className="h-4 w-4" />
                      </span>
                      <span className="truncate font-medium">
                        {model.verbose_name_plural}
                      </span>
                      <span className="ml-auto shrink-0 font-mono text-meta tabular-nums text-subtle-foreground">
                        {(model.count ?? 0).toLocaleString()}
                      </span>
                    </Link>
                    {model.permissions?.add && (
                      <Link
                        to="/$model/create"
                        params={{ model: model.name }}
                        aria-label={`New ${model.verbose_name}`}
                        className="grid h-7 w-7 shrink-0 place-items-center rounded-sm text-subtle-foreground transition-colors duration-fast hover:bg-surface-3 hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
                      >
                        <Plus className="h-3.5 w-3.5" aria-hidden />
                      </Link>
                    )}
                  </li>
                ))}
              </ul>
            </div>
          ))}
        </div>
      )}
    </section>
  );
}
