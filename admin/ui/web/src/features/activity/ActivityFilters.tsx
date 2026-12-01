import type { ModelListMetadata } from "../../api/types";

interface ActivityFiltersProps {
  models: ModelListMetadata[];
  selectedModel: string | undefined;
  totalCount: number;
  onModelChange: (nextModel: string) => void;
}

export function ActivityFilters({
  models,
  selectedModel,
  totalCount,
  onModelChange,
}: ActivityFiltersProps) {
  return (
    <div className="flex flex-wrap items-center justify-between gap-3">
      <div className="flex items-center gap-2">
        <label
          htmlFor="activity-model-filter"
          className="text-meta font-medium text-muted-foreground"
        >
          Model
        </label>
        <select
          id="activity-model-filter"
          data-testid="activity-model-filter"
          aria-label="Model"
          value={selectedModel ?? ""}
          onChange={(e) => onModelChange(e.target.value)}
          className="h-9 rounded border border-border bg-surface-2 px-3 text-body text-foreground transition-colors duration-fast focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
        >
          <option value="">Any model</option>
          {models.map((m) => (
            <option key={m.name} value={m.name}>
              {m.verbose_name_plural || m.verbose_name || m.name}
            </option>
          ))}
        </select>
      </div>

      {totalCount > 0 && (
        <span className="font-mono text-meta tabular-nums text-subtle-foreground">
          {totalCount.toLocaleString()}{" "}
          {totalCount === 1 ? "entry" : "entries"}
        </span>
      )}
    </div>
  );
}
