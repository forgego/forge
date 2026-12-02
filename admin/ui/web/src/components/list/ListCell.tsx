import { Link, type useNavigate } from "@tanstack/react-router";
import type { FieldMetadata, RelationMetadata, Metadata } from "../../api/types";
import { TableCell } from "../ui/table";
import { EmptyValue } from "../ui/empty-state";
import { StatusBadge, type StatusBadgeProps } from "../ui/status-badge";
import { CheckCircle, XCircle } from "lucide-react";
import { cn } from "../../lib/utils";

const SUCCESS_CHOICES = new Set([
  "active",
  "paid",
  "published",
  "completed",
  "approved",
  "open",
  "enabled",
  "fulfilled",
  "shipped",
  "verified",
]);

const WARNING_CHOICES = new Set([
  "pending",
  "processing",
  "draft",
  "paused",
  "in_review",
  "scheduled",
]);

const DANGER_CHOICES = new Set([
  "failed",
  "cancelled",
  "canceled",
  "refunded",
  "rejected",
  "disabled",
  "closed",
  "error",
  "expired",
]);

const INFO_CHOICES = new Set(["new", "in_progress", "queued", "trial"]);

/** Maps status-like choice values to semantic StatusBadge tones. */
export function choiceTone(value: unknown): StatusBadgeProps["tone"] {
  const normalized = String(value ?? "").trim().toLowerCase();
  if (SUCCESS_CHOICES.has(normalized)) return "success";
  if (WARNING_CHOICES.has(normalized)) return "warning";
  if (DANGER_CHOICES.has(normalized)) return "danger";
  if (INFO_CHOICES.has(normalized)) return "info";
  return "neutral";
}

function isNumericField(
  fieldName: string,
  field: FieldMetadata | undefined,
  val: unknown
): boolean {
  return (
    fieldName === "id" ||
    field?.type === "integer" ||
    field?.type === "number" ||
    field?.type === "decimal" ||
    field?.type === "float" ||
    typeof val === "number"
  );
}

export type ListCellProps = {
  fieldName: string;
  colIdx: number;
  obj: Record<string, any>;
  field: FieldMetadata | undefined;
  relation: RelationMetadata | undefined;
  navigate: ReturnType<typeof useNavigate>;
  isSelected?: boolean;
  isOpen?: boolean;
  metadata?: Metadata;
  recordLinkModel?: string;
  display?: Record<string, Record<string, string>>;
};

export function ListCell({
  fieldName,
  colIdx,
  obj,
  field,
  relation,
  navigate,
  isSelected = false,
  isOpen = false,
  recordLinkModel,
  display,
}: ListCellProps) {
  const val = obj[fieldName];
  const isPrimary = colIdx === 0;
  const isNumeric = isNumericField(fieldName, field, val);
  const isDate =
    field?.type === "date" ||
    field?.type === "datetime" ||
    fieldName.endsWith("_at") ||
    fieldName.endsWith("_date");
  const matchedChoice = field?.choices?.find(
    (c) => String(c.value) === String(val)
  );
  const labels = relation
    ? (display?.[relation.name] ?? display?.[fieldName])
    : undefined;
  const label = labels?.[String(val)];
  const hasLabel = typeof label === "string" && label.trim() !== "";
  const isEmpty = val === null || val === undefined || val === "";

  const content = isEmpty ? (
    <EmptyValue />
  ) : fieldName === "active" || typeof val === "boolean" ? (
    val ? (
      <StatusBadge tone="success">
        <CheckCircle className="h-3 w-3" aria-hidden /> Yes
      </StatusBadge>
    ) : (
      <StatusBadge tone="danger">
        <XCircle className="h-3 w-3" aria-hidden /> No
      </StatusBadge>
    )
  ) : matchedChoice ? (
    <StatusBadge tone={choiceTone(val)} dot>
      {matchedChoice.label}
    </StatusBadge>
  ) : isDate && val ? (
    <span className="font-mono text-meta tabular-nums text-muted-foreground">
      {(() => {
        try {
          const d = new Date(val);
          return isNaN(d.getTime())
            ? String(val)
            : d.toLocaleDateString(undefined, {
                month: "short",
                day: "numeric",
                year: "numeric",
              });
        } catch {
          return String(val);
        }
      })()}
    </span>
  ) : relation && recordLinkModel ? (
    hasLabel ? label : `#${String(val)}`
  ) : relation ? (
    hasLabel ? (
      <button
        type="button"
        data-testid={`fk-${fieldName}-${obj.id}`}
        onClick={(e) => {
          e.stopPropagation();
          navigate({
            to: "/$model/$id/view",
            params: {
              model: relation.related_model,
              id: String(val),
            },
          });
        }}
        title={label}
        className="text-body truncate max-w-[16rem] transition-colors duration-fast ease-out hover:text-primary hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring rounded"
      >
        {label}
        <span className="ml-1.5 font-mono text-meta text-muted-foreground tabular-nums">
          #{String(val)}
        </span>
      </button>
    ) : (
      <button
        type="button"
        data-testid={`fk-${fieldName}-${obj.id}`}
        onClick={(e) => {
          e.stopPropagation();
          navigate({
            to: "/$model/$id/view",
            params: {
              model: relation.related_model,
              id: String(val),
            },
          });
        }}
        title={`View related ${relation.label ?? relation.related_model}`}
        className="font-mono text-meta tabular-nums text-muted-foreground transition-colors duration-fast ease-out hover:text-primary hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring rounded"
      >
        #{String(val)}
      </button>
    )
  ) : isPrimary ? (
    <span
      className={cn(
        "font-semibold text-foreground",
        isNumeric && "font-mono tabular-nums"
      )}
    >
      {val?.toString() || `#${obj.id}`}
    </span>
  ) : isNumeric ? (
    <span className="font-mono tabular-nums">{String(val)}</span>
  ) : (
    String(val)
  );

  return (
    <TableCell
      className={cn(
        "py-0 text-body font-medium text-foreground/85 whitespace-nowrap",
        isNumeric && !isPrimary && "text-right",
        isPrimary && "sticky left-[var(--sticky-id-offset)] z-20",
        isPrimary && (isSelected || isOpen ? "bg-inherit" : "bg-surface-2")
      )}
    >
      {recordLinkModel ? (
        <Link
          to="/$model/$id"
          params={{ model: recordLinkModel, id: String(obj.id) }}
          aria-label={isEmpty ? `Open record ${obj.id}` : undefined}
          onClick={(event) => event.stopPropagation()}
          onAuxClick={(event) => event.stopPropagation()}
          className="rounded-sm hover:text-primary hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
        >
          {content}
        </Link>
      ) : content}
    </TableCell>
  );
}
