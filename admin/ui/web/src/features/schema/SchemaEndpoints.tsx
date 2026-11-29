import { cn } from "../../lib/utils";
import { VERB_TONE_CLASSES, type SchemaEndpoint } from "./schemaUtils";

interface SchemaEndpointsProps {
  apiBase: string;
  endpoints: SchemaEndpoint[];
}

export function SchemaEndpoints({ apiBase, endpoints }: SchemaEndpointsProps) {
  return (
    <section
      aria-labelledby="schema-endpoints-heading"
      className="overflow-hidden rounded-lg border border-border bg-surface-2 lg:col-span-2"
    >
      <header className="flex flex-wrap items-center justify-between gap-2 border-b border-border px-4 py-3">
        <h2
          id="schema-endpoints-heading"
          className="font-display text-lead text-foreground"
        >
          API endpoints
        </h2>
        <span className="font-mono text-meta text-subtle-foreground">
          {apiBase}
        </span>
      </header>
      <ul className="divide-y divide-border-subtle">
        {endpoints.map((ep) => (
          <li
            key={`${ep.verb}-${ep.path}`}
            className="grid grid-cols-[68px_minmax(0,1fr)] items-center gap-3 px-4 py-2 font-mono text-meta"
          >
            <span
              className={cn(
                "rounded-sm px-1.5 py-0.5 text-center text-micro font-semibold",
                VERB_TONE_CLASSES[ep.verb] ??
                  "bg-surface-sunken text-foreground"
              )}
            >
              {ep.verb}
            </span>
            <span className="break-all text-foreground">{ep.path}</span>
          </li>
        ))}
      </ul>
    </section>
  );
}
