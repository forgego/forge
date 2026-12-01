import { createFileRoute } from "@tanstack/react-router";
import { lazy, Suspense } from "react";
import { Loader2 } from "lucide-react";

const DynamicModelPage = lazy(() => import("../../components/DynamicModelPage"));

export const Route = createFileRoute("/$model/$id/view")({
  component: ModelViewRoute,
});

function ModelViewRoute() {
  const { model, id } = Route.useParams();
  return (
    <Suspense
      fallback={
        <div className="flex min-h-[400px] w-full items-center justify-center">
          <Loader2 className="h-6 w-6 animate-spin text-muted-foreground" />
        </div>
      }
    >
      <DynamicModelPage key={`${model}-${id}`} mode="detail" />
    </Suspense>
  );
}
