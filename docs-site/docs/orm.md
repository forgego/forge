---
sidebar_position: 11
title: Type-safe Go ORM and QuerySets
sidebar_label: Type-Safe ORM & QuerySets
description: Query Forge models with typed field lookups, boolean expressions, relation loading, scalar aggregates, bulk writes, and transactions.
image: /social-card.png
---

# Type-safe ORM and QuerySets

Forge provides generated model managers, typed field expressions, and lazy QuerySets. Generated fields let the compiler check comparison value types and support autocomplete. The ORM also accepts field and relation names as strings through APIs such as `orm.Where`, `orm.F`, string aggregates, `OrderBy`, and `SelectRelated`; those names are validated at run time.

The implementation uses reflection to build schema metadata and map values. Generated query expressions pass comparison values as SQL parameters.

## QuerySet evaluation

QuerySets are lazy. Constructing, filtering, or slicing a QuerySet does not touch the database until a terminal method such as `All()`, `Get()`, `First()`, `Count()`, or `Exists()` runs.

Every filter or ordering method clones the QuerySet state, as do `Limit` and `Offset`. A base query can therefore be branched without changing it:

```go
// Base active products queryset
p := catalog.ProductFieldsInstance
activeProducts, err := catalog.ProductObjects.Filter(p.IsActive.Eq(true))
if err != nil {
    return err
}

// Branch 1: Cheap items
budgetItems, err := activeProducts.
    Filter(p.Price.Lte(25.00)).
    OrderBy(p.Price.Asc()).
    Limit(10).
    All(ctx)

// Branch 2: Premium items
premiumItems, err := activeProducts.
    Filter(p.Price.Gte(500.00)).
    All(ctx)
```

## Typed expressions and lookups

Forge generates expression helpers for each model during `forge generate`. For example, `ProductFieldsInstance` provides typed `orm.Field[T]` fields with lookup methods:

| Lookup method | PostgreSQL and SQLite SQL | Description |
| :--- | :--- | :--- |
| `Field.Eq(val)` | `=` | Exact equality |
| `Field.Ne(val)` | `!=` | Inequality |
| `Field.Gt(val)` | `>` | Greater than |
| `Field.Gte(val)` | `>=` | Greater than or equal |
| `Field.Lt(val)` | `<` | Less than |
| `Field.Lte(val)` | `<=` | Less than or equal |
| `Field.In(vals...)` | `IN (...)` | Contained in slice/args |
| `Field.NotIn(vals...)`| `NOT IN (...)` | Not contained in slice |
| `Field.Contains(str)` | `LIKE` | Substring match |
| `Field.IContains(str)`| PostgreSQL: `ILIKE`; SQLite: `LOWER(column) LIKE LOWER(?)` | Case-insensitive substring match |
| `Field.StartsWith(s)` | `LIKE` | Prefix match |
| `Field.EndsWith(s)` | `LIKE` | Suffix match |
| `Field.IsNull()` / `Field.IsNotNull()` | `IS NULL` / `IS NOT NULL` | Nullability check |

```go
p := catalog.ProductFieldsInstance
qs, err := catalog.ProductObjects.Filter(orm.And(
    p.Name.IContains("mechanical keyboard"),
    p.Price.Lte(150.00),
    p.StockQuantity.Gt(0),
))
if err != nil {
    return err
}
products, err := qs.All(ctx)
```

## Boolean expressions with `orm.And`, `orm.Or`, and `orm.Not`

These functions combine expressions into nested Boolean conditions:

```go
// WHERE (price < 50 OR stock_quantity > 0) AND is_active = true
p := catalog.ProductFieldsInstance
condition := orm.And(
    orm.Or(
        p.Price.Lt(50.00),
        p.StockQuantity.Gt(0),
    ),
    p.IsActive.Eq(true),
)

qs, err := catalog.ProductObjects.Filter(condition)
if err != nil {
    return err
}
items, err := qs.All(ctx)
```

Use `orm.Where(field, operator, value)` when the field name is selected at run time. Validate or whitelist user-selected fields before passing them to the ORM:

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

## Loading related records

Forge has two relation-loading mechanisms. It does not report when application code accesses a relation that was not loaded.

### `SelectRelated` joins

Use `SelectRelated` for foreign-key and one-to-one relations. It uses an `INNER JOIN` or `LEFT JOIN` and fills the parent and related structs from one query:

```go
// Fetches products and joins category and brand in one SQL query
p := catalog.ProductFieldsInstance
qs := catalog.ProductObjects.SelectRelated("Category", "Brand").Filter(p.IsActive.Eq(true))
products, err := qs.All(ctx)
```

### `PrefetchRelated` queries

Use `PrefetchRelated` for many-to-many and reverse foreign-key relations. Forge runs additional batched queries with `WHERE ... IN (...)` and assigns the related records in Go:

```go
// Fetches 20 products, then fetches associated reviews and questions in batch queries
p := catalog.ProductFieldsInstance
qs, err := catalog.ProductObjects.Filter(p.IsActive.Eq(true))
if err != nil {
    return err
}
products, err := qs.PrefetchRelated("reviews", "questions").Limit(20).All(ctx)
```

## Aggregations

`orm.AggregateValues(ctx, queryset, ...)` runs ungrouped scalar aggregates in the database:

```go
p := catalog.ProductFieldsInstance
qs, err := catalog.ProductObjects.Filter(p.IsActive.Eq(true))
if err != nil {
    return err
}
stats, err := orm.AggregateValues(ctx, qs,
    orm.Count("id"),
    orm.Avg("price"),
    orm.Max("price"),
    orm.Min("price"),
    orm.Sum("stock_quantity"),
)

fmt.Printf("Total: %v, Avg Price: %v\n", stats["count"], stats["avg"])
```

The supported aggregate constructors are:

- `orm.Count(field)`
- `orm.Sum(field)`
- `orm.Avg(field)`
- `orm.Min(field)`
- `orm.Max(field)`

Grouped aggregates, `StdDev`, `Variance`, aggregates registered through `orm.RegisterAggregate`, aggregates over many-to-many paths, and `Union`, `Intersection`, and `Difference` return `NotImplemented`. Use the `*sql.DB` embedded in `*db.DB` for window functions, recursive CTEs, or full-text search.

## Writes and bulk operations

### Single-record operations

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

### Bulk operations

`BulkCreate` uses one multi-row `INSERT`. QuerySet `Update` and `Delete` each use one SQL statement:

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
    Filter(p.IsActive.Eq(true)).
    Update(ctx, orm.UpdateMap{
        "is_featured": true,
        "updated_at":  time.Now(),
    })

// QuerySet-level Delete (Single SQL DELETE statement)
deletedCount, err := catalog.ProductObjects.QuerySet().
    Filter(p.IsActive.Eq(false)).
    Delete(ctx)
```

## Transactions

Run multiple writes within one transaction with `(*db.DB).WithTx`. Bind each
generated manager to the transaction with `WithTx(tx)`. When the function returns
an error or panics, every write in it is rolled back; otherwise the transaction
commits:

```go
err := database.WithTx(ctx, func(tx *db.Tx) error {
    order := &orders.Order{
        OrderGenerated: orders.OrderGenerated{CustomerId: customerID},
    }
    if err := orders.OrderObjects.WithTx(tx).Create(ctx, order); err != nil {
        return err
    }

    line := &orders.OrderItem{
        OrderItemGenerated: orders.OrderItemGenerated{
            OrderId:   order.Id,
            ProductId: productID,
        },
    }
    return orders.OrderItemObjects.WithTx(tx).Create(ctx, line)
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
    manager := orders.OrderObjects.WithTx(tx)
    _, err := manager.RawExec(ctx,
        "UPDATE orders SET status = $1 WHERE id = $2", "paid", orderID)
    if err != nil {
        return err
    }

    rows, err := manager.RawQuery(ctx,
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

## Related guides

- [FilterSets and search](/docs/filters/): parameter filtering and search widgets
- [QuerySet API reference](/docs/api-reference/queryset/): method reference
- [Admin integration](/docs/admin/overview/): ORM-backed admin registration

