import { useModelMetadata } from '../api/hooks/adminHooks';
import ModelListPage from '../pages/ModelListPage';
import ModelUpsertPage from '../pages/ModelUpsertPage';
import ModelViewPage from '../pages/ModelViewPage';
import { useParams } from '@tanstack/react-router';

interface DynamicModelPageProps {
  mode: 'list' | 'create' | 'edit' | 'detail';
}

export default function DynamicModelPage({ mode }: DynamicModelPageProps) {
  const { model, id } = useParams({ strict: false }) as {
    model?: string;
    id?: string;
  };
  const { data: metadata, isLoading, error } = useModelMetadata(model as string);

  if (isLoading) {
    return (
      <div className="flex items-center justify-center h-full">
        <div className="animate-spin rounded-full h-12 w-12 border-b-2 border-primary"></div>
      </div>
    );
  }

  if (error || !metadata) {
    return (
      <div className="p-8 text-center text-danger">
        Error loading metadata for "{model}"
      </div>
    );
  }

  // Layout logic based on metadata (could be used for more complex switching)

  if (mode === 'list') {
    return <ModelListPage key={model} />;
  }

  if (mode === 'create' || mode === 'edit') {
    return (
      <ModelUpsertPage
        key={mode === 'edit' ? `${model}-${id ?? ''}` : model}
        mode={mode as any}
      />
    );
  }

  return <ModelViewPage key={`${model}-${id ?? ''}`} />;
}
