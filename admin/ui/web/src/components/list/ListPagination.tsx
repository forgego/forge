import { Button } from "../ui/button";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "../ui/select";

export type ListPaginationProps = {
  from: number;
  to: number;
  totalCount: number;
  page: number;
  totalPages: number;
  pageSize: number;
  pageSizeOptions: number[];
  onPageSizeChange: (size: string) => void;
  onPrev: () => void;
  onNext: () => void;
};

export function ListPagination({
  from,
  to,
  totalCount,
  page,
  totalPages,
  pageSize,
  pageSizeOptions,
  onPageSizeChange,
  onPrev,
  onNext,
}: ListPaginationProps) {
  return (
    <div className="px-4 py-3 bg-surface-sunken/50 border-t border-border-subtle flex flex-col lg:flex-row lg:items-center gap-3">
      <div className="flex flex-wrap items-center gap-4">
        <p
          className="text-meta text-muted-foreground font-medium"
          data-testid="pagination-status"
          aria-live="polite"
        >
          Showing <span className="font-mono tabular-nums text-foreground font-semibold">{from}–{to}</span>{" "}
          of <span className="font-mono tabular-nums text-foreground font-semibold">{totalCount.toLocaleString()}</span>
        </p>
        <span className="hidden xl:inline-flex items-center gap-1.5 text-meta text-subtle-foreground">
          <kbd className="rounded border border-border bg-surface-2 px-1 py-0.5 font-mono text-micro">j</kbd>
          <kbd className="rounded border border-border bg-surface-2 px-1 py-0.5 font-mono text-micro">k</kbd>
          move ·
          <kbd className="rounded border border-border bg-surface-2 px-1 py-0.5 font-mono text-micro">x</kbd>
          select ·
          <kbd className="rounded border border-border bg-surface-2 px-1 py-0.5 font-mono text-micro">↵</kbd>
          open ·
          <kbd className="rounded border border-border bg-surface-2 px-1 py-0.5 font-mono text-micro">esc</kbd>
          close
        </span>
      </div>
      <div className="flex items-center gap-2 lg:ml-auto">
        <label htmlFor="page-size-select" className="text-meta text-muted-foreground whitespace-nowrap">
          Rows per page
        </label>
        <Select
          value={String(pageSize)}
          onValueChange={onPageSizeChange}
        >
          <SelectTrigger
            id="page-size-select"
            data-testid="page-size-select"
            aria-label="Rows per page"
            className="h-8 w-auto min-w-[76px] text-meta"
          >
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            {pageSizeOptions.map((size) => (
              <SelectItem key={size} value={String(size)}>
                {size}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      </div>
      <div className="flex items-center gap-2">
        <p className="text-meta text-muted-foreground font-medium mr-1">
          Page <span className="font-mono tabular-nums text-foreground">{page}</span> of{" "}
          <span className="font-mono tabular-nums text-foreground">{totalPages}</span>
        </p>
        <Button
          variant="outline"
          size="sm"
          data-testid="pagination-prev"
          className="h-8 px-3 text-meta font-medium"
          onClick={onPrev}
          disabled={page <= 1}
        >
          Previous
        </Button>
        <Button
          variant="outline"
          size="sm"
          data-testid="pagination-next"
          className="h-8 px-3 text-meta font-medium"
          onClick={onNext}
          disabled={page >= totalPages}
        >
          Next
        </Button>
      </div>
    </div>
  );
}
