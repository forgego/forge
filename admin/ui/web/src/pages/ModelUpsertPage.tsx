import RecordPage from "../features/record/RecordPage";

// Re-exported from their new home so existing import paths keep working.
export {
  resolveFieldKind,
  isIntegerField,
} from "../components/form/resolve-field-kind";
export type { FieldKind } from "../components/form/types";

interface ModelUpsertPageProps {
  mode: "create" | "edit";
}

export default function ModelUpsertPage({ mode }: ModelUpsertPageProps) {
  return <RecordPage mode={mode} />;
}
