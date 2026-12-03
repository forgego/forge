# Reference Workload Benchmark (T063)

Reproducible benchmark and smoke suite for representative Gosaz ORM/DB workloads (`SC-011` / `FR-070`):

- **List**: paginated 50-row filtered and ordered query (`BenchmarkReferenceWorkload_List`)
- **Detail**: primary-key record lookup (`BenchmarkReferenceWorkload_Detail`)
- **Create / Update**: record creation followed by targeted update (`BenchmarkReferenceWorkload_CreateUpdate`)
- **Concurrent Mixed**: parallel list, detail, and update operations (`BenchmarkReferenceWorkload_ConcurrentMixed`)

Each benchmark reports `queries/op` and `p95_ms` alongside standard Go `ns/op` and `B/op` allocation metrics.

## Running

From `tests/`:

```bash
# Default (SQLite in temporary directory)
go test -bench=. -benchmem -run=^$ ./bench/reference_workload/...

# Smoke verification (used in CI; never skips)
go test -race -count=1 ./bench/reference_workload/...

# PostgreSQL
GOSAZ_TEST_DATABASE_URL="postgres://postgres:123@localhost:5432/gosaz_test?sslmode=disable" \
  go test -bench=. -benchmem -run=^$ ./bench/reference_workload/...
```
