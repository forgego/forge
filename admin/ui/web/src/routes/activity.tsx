import { createFileRoute } from "@tanstack/react-router";
import { lazy, Suspense } from "react";
import { Loader2 } from "lucide-react";

const ActivityPage = lazy(() => import("../pages/ActivityPage"));

export const Route = createFileRoute("/activity")({
  validateSearch: (
    search: Record<string, unknown>
  ): { model?: string; page?: number } => {
    const model =
      typeof search.model === "string" && search.model.trim() !== ""
        ? search.model.trim()
        : undefined;
    const rawPage = Number(search.page);
    const page =
      Number.isFinite(rawPage) && rawPage > 1 ? Math.floor(rawPage) : undefined;
    return { model, page };
  },
  component: () => (
    <Suspense
      fallback={
        <div className="flex min-h-[400px] w-full items-center justify-center">
          <Loader2 className="h-6 w-6 animate-spin text-muted-foreground" />
        </div>
      }
    >
      <ActivityPage />
    </Suspense>
  ),
});
