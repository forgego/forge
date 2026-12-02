import { Input } from "../ui/input";
import { Checkbox } from "../ui/checkbox";
import { SearchableSelect } from "../ui/searchable-select";
import { Switch } from "../ui/switch";
import { X } from "lucide-react";
import { fromDateTimeLocal, toDateTimeLocal } from "./datetime";
import { resolveFieldKind, isIntegerField } from "./resolve-field-kind";
import type { InlineFieldRendererProps } from "./types";
import { cn } from "../../lib/utils";

const INPUT_CLS =
  "rounded border-border-strong bg-surface-2 text-body focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring/20 focus-visible:border-primary transition-colors";
const TEXTAREA_CLS =
  "flex min-h-[100px] w-full rounded border border-border-strong bg-surface-2 px-3 py-2 text-body ring-offset-background placeholder:text-muted-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring/20 focus-visible:border-primary disabled:cursor-not-allowed disabled:opacity-50 transition-colors";
const SELECT_CLS =
  "flex h-9 w-full rounded border border-border-strong bg-surface-2 px-3 py-1.5 text-body ring-offset-background focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring/20 focus-visible:border-primary disabled:cursor-not-allowed disabled:opacity-50 transition-colors";
const BOOL_BOX_CLS =
  "flex items-center gap-3 rounded border border-border bg-surface-2 px-3 py-2";

export function InlineFieldRenderer({
  field,
  value,
  onChange,
  relation,
}: InlineFieldRendererProps) {
  const isReadOnly = field.read_only;
  const isSwitchWidget =
    field.widget === "switch" || field.widget === "toggle";
  const kind = resolveFieldKind(field, relation);
  switch (kind) {
    case "boolean":
      if (isSwitchWidget) {
        return (
          <div className={BOOL_BOX_CLS}>
            <Switch
              id={field.name}
              checked={!!value}
              onCheckedChange={(checked) => onChange(checked)}
              disabled={isReadOnly}
            />
            <label
              htmlFor={field.name}
              className="text-body font-medium leading-none cursor-pointer select-none"
            >
              {field.label}
            </label>
          </div>
        );
      }
      return (
        <div className={BOOL_BOX_CLS}>
          <Checkbox
            id={field.name}
            checked={!!value}
            onChange={(e) => onChange(e.target.checked)}
            disabled={isReadOnly}
          />
          <label
            htmlFor={field.name}
            className="text-body font-medium leading-none cursor-pointer select-none"
          >
            {field.label}
          </label>
        </div>
      );
    case "textarea":
      return (
        <textarea
          id={field.name}
          value={value || ""}
          onChange={(e) => onChange(e.target.value)}
          className={TEXTAREA_CLS}
          required={field.required}
          disabled={isReadOnly}
        />
      );
    case "text":
    case "email":
    case "url":
    case "tel":
    case "color":
      return (
        <Input
          type={kind}
          id={field.name}
          value={value || ""}
          onChange={(e) => onChange(e.target.value)}
          className={INPUT_CLS}
          required={field.required}
          maxLength={field.max_length}
          minLength={field.min_length}
          disabled={isReadOnly}
        />
      );
    case "number":
      return (
        <Input
          type="number"
          id={field.name}
          value={value ?? ""}
          onChange={(e) =>
            onChange(
              e.target.value === "" ? "" : Number(e.target.value)
            )
          }
          className={cn(INPUT_CLS, "font-mono tabular-nums")}
          required={field.required}
          min={field.min_value}
          max={field.max_value}
          step={isIntegerField(field) ? 1 : "any"}
          disabled={isReadOnly}
        />
      );
    case "date":
      return (
        <Input
          type="date"
          id={field.name}
          value={value || ""}
          onChange={(e) => onChange(e.target.value)}
          className={cn(INPUT_CLS, "font-mono tabular-nums")}
          required={field.required}
          disabled={isReadOnly}
        />
      );
    case "datetime":
      return (
        <Input
          type="datetime-local"
          id={field.name}
          value={toDateTimeLocal(value)}
          onChange={(e) => onChange(fromDateTimeLocal(e.target.value))}
          className={cn(INPUT_CLS, "font-mono tabular-nums")}
          required={field.required}
          disabled={isReadOnly}
        />
      );
    case "time":
      return (
        <Input
          type="time"
          id={field.name}
          value={value || ""}
          onChange={(e) => onChange(e.target.value)}
          className={cn(INPUT_CLS, "font-mono tabular-nums")}
          required={field.required}
          disabled={isReadOnly}
        />
      );
    case "choice":
      if (!field.choices?.length) {
        return (
          <Input
            id={field.name}
            value={value || ""}
            onChange={(e) => onChange(e.target.value)}
            className={INPUT_CLS}
            required={field.required}
            disabled={isReadOnly}
          />
        );
      }
      return (
        <select
          id={field.name}
          value={value || ""}
          onChange={(e) => onChange(e.target.value)}
          className={SELECT_CLS}
          required={field.required}
          disabled={isReadOnly}
        >
          <option value="">Select {field.label}</option>
          {field.choices?.map((choice: any) => (
            <option key={choice.value} value={choice.value}>
              {choice.label}
            </option>
          ))}
        </select>
      );
    case "password":
      return (
        <Input
          type="password"
          id={field.name}
          value={value || ""}
          onChange={(e) => onChange(e.target.value)}
          className={INPUT_CLS}
          required={field.required}
          disabled={isReadOnly}
          autoComplete="new-password"
        />
      );
    case "json":
      return (
        <textarea
          id={field.name}
          value={
            typeof value === "object" ? JSON.stringify(value, null, 2) : value
          }
          onChange={(e) => onChange(e.target.value)}
          className={cn(TEXTAREA_CLS, "min-h-[120px] bg-surface-sunken font-mono text-meta")}
          placeholder="{}"
          required={field.required}
          disabled={isReadOnly}
        />
      );
    case "fk":
      return (
        <SearchableSelect
          model={relation?.related_model || field.related_model}
          value={value}
          onChange={(val) => onChange(val)}
          placeholder={`Select ${field.label}...`}
          required={field.required}
          disabled={isReadOnly}
        />
      );
    case "m2m": {
      const m2mValue = Array.isArray(value) ? value : [];
      return (
        <div className="space-y-2.5">
          {m2mValue.length > 0 && (
            <div className="flex flex-wrap gap-1.5 rounded border border-border-strong bg-surface-2 p-2">
              {m2mValue.map((item: any, idx: number) => (
                <div
                  key={item.id || idx}
                  className="inline-flex items-center gap-1.5 rounded-sm border border-border bg-surface-sunken px-2 py-0.5 text-meta font-medium text-foreground"
                >
                  <span>
                    {item.name ||
                      item.title ||
                      item.label ||
                      `ID: ${item.id || item}`}
                  </span>
                  {!isReadOnly && (
                    <button
                      type="button"
                      aria-label={`Remove ${field.label} item ${idx + 1}`}
                      onClick={() => {
                        const newValue = m2mValue.filter(
                          (_: any, i: number) => i !== idx
                        );
                        onChange(newValue);
                      }}
                      className="text-muted-foreground hover:text-danger transition-colors"
                    >
                      <X className="h-3 w-3" />
                    </button>
                  )}
                </div>
              ))}
            </div>
          )}
          {!isReadOnly && (
            <SearchableSelect
              model={relation?.related_model || field.related_model}
              value={null}
              onChange={(val) => {
                if (!val) return;
                if (
                  m2mValue.some(
                    (v: any) => (typeof v === "object" ? v.id : v) === val
                  )
                )
                  return;
                onChange([...m2mValue, val]);
              }}
              placeholder={`Add ${field.label}...`}
              disabled={isReadOnly}
            />
          )}
        </div>
      );
    }
    default:
      return (
        <Input
          id={field.name}
          value={value || ""}
          onChange={(e) => onChange(e.target.value)}
          className={INPUT_CLS}
          required={field.required}
          disabled={isReadOnly}
        />
      );
  }
}
