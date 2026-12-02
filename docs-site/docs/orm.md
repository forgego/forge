---
sidebar_position: 11
title: Type-safe Go ORM and QuerySets
sidebar_label: Type-Safe ORM & QuerySets
description: Query Forge models with typed field lookups, boolean expressions, relation loading, scalar aggregates, bulk writes, and transactions.
image: /social-card.png
---

# Type-Safe ORM & QuerySets

Forge provides a compiled, type-safe ORM inspired by Django's QuerySet semantics and optimized for Go's concurrency and static type system. 

Key advantages:
- **Compile-Time Safety**: Field names, types, and relational traversal paths are verified by the Go compiler.
- **Zero Stringly-Typed Bugs**: No runtime typos like `db.Where("stauts = ?", 1)`.
- **Zero Reflection in Hot Execution**: High-speed SQL generation with query parameter binding.
- **Django-Grade Query Fluency**: Method chaining, lazy execution, complex boolean queries (`orm.Q`), and JOIN/prefetch optimization.

---

## The QuerySet Philosophy

QuerySets are **lazy**. Constructing, filtering, or slicing a QuerySet does not touch the database until an execution terminal method (`All()`, `Get()`, `First()`, `Count()`, `Exists()`) is called.

Every filter or ordering method returns an immutable, cloned `QuerySet`, making it completely thread-safe to branch queries across requests:

```go
// Base active products queryset
activeProducts := ProductManager.QuerySet().Filter(ProductExpr.InStock.Eq(true))

// Branch 1: Cheap items
budgetItems, err := activeProducts.
    Filter(ProductExpr.Price.Lte(25.00)).
    OrderBy(orm.Asc("price")).
    Limit(10).
    All(ctx)

// Branch 2: Premium items
premiumItems, err := activeProducts.
    Filter(ProductExpr.Price.Gte(500.00)).
    All(ctx)
```

---

## Type-Safe Expressions & Lookups

Forge generates expression helpers for each model during `forge generate`. For example, `ProductFieldsInstance` provides typed `orm.Field[T]` fields with lookup methods:

| Lookup Method | SQL Operator | Description |
| :--- | :--- | :--- |
| `Field.Eq(val)` | `=` | Exact equality |
| `Field.Ne(val)` | `!=` | Inequality |
| `Field.Gt(val)` | `>` | Greater than |
| `Field.Gte(val)` | `>=` | Greater than or equal |
| `Field.Lt(val)` | `<` | Less than |
| `Field.Lte(val)` | `<=` | Less than or equal |
| `Field.In(vals...)` | `IN (...)` | Contained in slice/args |
| `Field.NotIn(vals...)`| `NOT IN (...)` | Not contained in slice |
| `Field.Contains(str)` | `LIKE '%str%'` | Substring match |
| `Field.IContains(str)`| `ILIKE '%str%'` | Case-insensitive substring match |
| `Field.StartsWith(s)` | `LIKE 's%'` | Prefix match |
| `Field.EndsWith(s)` | `LIKE '%s'` | Suffix match |
| `Field.IsNull()` / `Field.IsNotNull()` | `IS NULL` / `IS NOT NULL` | Nullability check |

```go
p := catalog.ProductFieldsInstance
qs, err := catalog.ProductObjects.Filter(orm.And(
    p.Name.IContains("mechanical keyboard"),
    p.Price.Lte(150.00),
    p.DeletedAt.IsNull(),
))
if err != nil {
    return err
}
products, err := qs.All(ctx)
```

---

## Complex Boolean Logic with `orm.And` / `orm.Or` / `orm.Not`

Compose complex boolean expressions using `orm.And()`, `orm.Or()`, and `orm.Not()`:

```go
// WHERE (price < 50 OR in_stock = true) AND status != 'discontinued'
p := catalog.ProductFieldsInstance
condition := orm.And(
    orm.Or(
        p.Price.Lt(50.00),
        p.InStock.Eq(true),
    ),
    p.Status.Ne("discontinued"),
)

qs, err := catalog.ProductObjects.Filter(condition)
if err != nil {
    return err
}
items, err := qs.All(ctx)
```

You can also use SQL-like explicit `orm.Where(field, operator, value)` when building dynamic search queries from user input:

```go
qs := catalog.ProductObjects.QuerySet()
if minPrice > 0 {
    qs = qs.Filter(orm.Where("price", orm.OpGreaterOrEqual, minPrice))
}
if search != "" {
    qs = qs.Filter(orm.Where("name", orm.OpIContains, search))
}
results, err := qs.All(ctx)
```

---

## Eager Loading: Solving the N+1 Problem

Forge provides two eager-loading mechanisms optimized for relational databases (note: no runtime guardrail reports accessing a relation that was not loaded):

### 1. `SelectRelated` (SQL JOIN)
Use `SelectRelated` for single-valued relationships (`ForeignKey` and `OneToOne`). It performs an SQL `INNER JOIN` or `LEFT JOIN`, populating the parent and related structs in a single round-trip:

```go
// Fetches order and joins customer + shipping address in 1 SQL query
o := orders.OrderFieldsInstance
qs, err := orders.OrderObjects.SelectRelated("Customer", "ShippingAddress").Filter(o.Id.Eq(orderID))
if err != nil {
    return err
}
order, err := qs.Get(ctx)
```

### 2. `PrefetchRelated` (Batched Queries)
Use `PrefetchRelated` for multi-valued relationships (`ManyToMany` or reverse foreign keys). Forge executes a secondary batched query using `WHERE ... IN (...)` and stitches the records in Go memory:

```go
// Fetches 20 products, then fetches all associated tags and reviews in batch queries
p := catalog.ProductFieldsInstance
qs, err := catalog.ProductObjects.Filter(p.InStock.Eq(true))
if err != nil {
    return err
}
products, err := qs.PrefetchRelated("Tags", "Reviews").Limit(20).All(ctx)
```

---

## Aggregations

Execute ungrouped database-level aggregates with `orm.AggregateValues(ctx, queryset, ...)`:

```go
p := catalog.ProductFieldsInstance
qs, err := catalog.ProductObjects.Filter(p.InStock.Eq(true))
if err != nil {
    return err
}
stats, err := orm.AggregateValues(ctx, qs,
    orm.Count("id"),
    orm.Avg("price"),
    orm.Max("price"),
    orm.Min("price"),
    orm.Sum("inventory_count"),
)

fmt.Printf("Total: %v, Avg Price: %v\n", stats["count"], stats["avg"])
```

Supported aggregate functions:
- `orm.Count(field)`
- `orm.Sum(field)`
- `orm.Avg(field)`
- `orm.Min(field)`
- `orm.Max(field)`

Grouped aggregates, `StdDev`, `Variance`, `orm.RegisterAggregate`, aggregates over many-to-many paths, and `Union`/`Intersection`/`Difference` return `NotImplemented`. For window functions, recursive CTEs, or full-text search, use the `*sql.DB` embedded in `*db.DB`.

---

## Mutations & Bulk Operations

### Single Record Operations

```go
// Create (initialize embedded <Model>Generated fields explicitly)
product := &catalog.Product{
    ProductGenerated: catalog.ProductGenerated{
        Name:  "Wireless Mouse",
        Price: 29.99,
    },
}
err := catalog.ProductObjects.Create(ctx, product)

// Update
product.Price = 24.99
err = catalog.ProductObjects.Update(ctx, product)

// Delete
err = catalog.ProductObjects.Delete(ctx, product)
```

`Create` writes `false`, `0` and `""` on required fields and fields with a
schema `Default` (an optional field without one stays `NULL`); a schema
`Default` is applied by `ProductObjects.New()`, not at insert. `Update` and `Save` refresh `AutoNow` fields. See
[defaults, zero values and timestamps](/docs/models/#defaults-zero-values-and-timestamps).

### High-Performance Bulk Operations

Avoid thousands of individual round-trips with bulk operations:

```go
// Bulk Create (Single multi-row INSERT statement)
newItems := []*catalog.Product{
    {ProductGenerated: catalog.ProductGenerated{Name: "Item A", Price: 10.0}},
    {ProductGenerated: catalog.ProductGenerated{Name: "Item B", Price: 20.0}},
}
err := catalog.ProductObjects.BulkCreate(ctx, newItems)

// QuerySet-level Update (Single SQL UPDATE statement)
p := catalog.ProductFieldsInstance
rowsAffected, err := catalog.ProductObjects.QuerySet().
    Filter(p.Status.Eq("pending")).
    Update(ctx, orm.UpdateMap{
        "status":      "archived",
        "archived_at": time.Now(),
    })

// QuerySet-level Delete (Single SQL DELETE statement)
deletedCount, err := catalog.ProductObjects.QuerySet().
    Filter(p.DeletedAt.IsNotNull()).
    Delete(ctx)
```

---

## Transactions

Execute multiple writes within one transaction with `(*db.DB).WithTx`. Bind each
generated manager to the transaction with `WithTx(tx)`. When the function returns
an error or panics, every write in it is rolled back; otherwise the transaction
commits:

```go
err := database.WithTx(ctx, func(tx *db.Tx) error {
    order := &Order{}
    order.CustomerId = customerID
    if err := OrderObjects.WithTx(tx).Create(ctx, order); err != nil {
        return err
    }

    line := &OrderLine{}
    line.OrderId = order.Id
    line.ProductId = productID
    return OrderLineObjects.WithTx(tx).Create(ctx, line)
})
```

The bound manager also provides `RawQuery` and `RawExec` for parameterized SQL
that does not fit the QuerySet API. They use the manager's active connection,
rebind `$1`, `$2`, ... placeholders for its dialect, and accept data values as
arguments. A raw query made through a transaction-bound manager sees its
uncommitted writes. Those writes remain invisible outside the transaction until
commit, and are rolled back when the callback returns an error or panics. Using
the bound manager after the callback ends returns the database driver's
completed-transaction error.

```go
err := database.WithTx(ctx, func(tx *db.Tx) error {
    orders := OrderObjects.WithTx(tx)
    _, err := orders.RawExec(ctx,
        "UPDATE orders SET status = $1 WHERE id = $2", "paid", orderID)
    if err != nil {
        return err
    }

    rows, err := orders.RawQuery(ctx,
        "SELECT id, status FROM orders WHERE id = $1", orderID)
    if err != nil {
        return err
    }
    defer rows.Close()
    // Scan rows before returning from the transaction callback.
    return nil
})
```

For partial rollback inside a transaction, `sp, err := tx.CreateSavepoint(name)` returns a `*db.Savepoint`; call `sp.RollbackToSavepoint()` on that savepoint.

---

## Next Steps

- **[FilterSets & Search](/docs/filters/)**: Advanced parameter filtering and search widgets.
- **[QuerySet API Reference](/docs/api-reference/queryset/)**: Full method reference.
- **[Admin Integration](/docs/admin/overview/)**: Wiring ORM queries into the React Admin console.

