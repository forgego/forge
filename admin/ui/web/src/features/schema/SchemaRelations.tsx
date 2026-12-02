import type { RelationMetadata } from "../../api/types";

interface SchemaRelationsProps {
  relations: RelationMetadata[];
  registeredModels: Set<string>;
  onSelectModel: (modelName: string) => void;
}

export function SchemaRelations({
  relations,
  registeredModels,
  onSelectModel,
}: SchemaRelationsProps) {
  if (relations.length === 0) return null;

  return (
    <section
      aria-labelledby="schema-relations-heading"
      className="overflow-hidden rounded-lg border border-border bg-surface-2"
    >
      <header className="border-b border-border px-4 py-3">
        <h2
          id="schema-relations-heading"
          className="font-display text-lead text-foreground"
        >
          Relations
        </h2>
      </header>
      <div className="overflow-x-auto">
        <table className="w-full border-collapse text-body">
          <tbody>
            {relations.map((rel) => {
              const targetRegistered = registeredModels.has(rel.related_model);
              return (
                <tr
                  key={`${rel.name}-${rel.related_model}`}
                  className="border-b border-border-subtle last:border-b-0"
                >
                  <td className="px-4 py-2.5 font-mono text-foreground">
                    {rel.name}
                  </td>
                  <td className="px-4 py-2.5 text-muted-foreground">
                    {rel.type.replace(/_/g, " ")}
                    {rel.inline ? " · inline" : ""}
                  </td>
                  <td className="px-4 py-2.5 font-mono">
                    {targetRegistered ? (
                      <button
                        type="button"
                        onClick={() => onSelectModel(rel.related_model)}
                        className="text-primary-ink hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
                      >
                        {rel.related_model}
                      </button>
                    ) : (
                      <span className="text-foreground">
                        {rel.related_model}
                      </span>
                    )}
                  </td>
                </tr>
              );
            })}
          </tbody>
        </table>
      </div>
    </section>
  );
}
