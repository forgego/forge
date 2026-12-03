---
sidebar_position: 6
description: API Reference for model lifecycle hooks, validation, and execution order.
---

# Lifecycle hooks API reference

The `github.com/gosaz-dev/gosaz/schema` package defines hooks that run around ORM create, update, and delete operations. Hooks can modify an instance, validate it, or run work after the SQL statement.

## The `ModelHooks` struct

Models register hooks by returning `*schema.ModelHooks` from their `Hooks()` method:

```go
func (Product) Hooks() *schema.ModelHooks {
    return schema.NewModelHooks().
        WithBeforeCreate(beforeCreateHook).
        WithAfterCreate(afterCreateHook).
        WithBeforeSave(beforeSaveHook).
        WithClean(cleanValidationHook)
}
```

## Hook points

| Hook Method | Signature | Trigger Event |
| :--- | :--- | :--- |
| `WithBeforeCreate` | `func(ctx context.Context, instance any) error` | Before a new record is inserted into the database. |
| `WithAfterCreate` | `func(ctx context.Context, instance any) error` | After the INSERT succeeds and the ID is assigned; if using a transaction, this can run before commit. |
| `WithBeforeUpdate` | `func(ctx context.Context, instance any) error` | Before an existing record is updated in the database. |
| `WithAfterUpdate` | `func(ctx context.Context, instance any) error` | After an existing record is updated in the database. |
| `WithBeforeSave` | `func(ctx context.Context, instance any) error` | Before either create or update execution. |
| `WithAfterSave` | `func(ctx context.Context, instance any) error` | After either create or update execution succeeds. |
| `WithBeforeDelete` | `func(ctx context.Context, instance any) error` | Before a record is deleted from the database. |
| `WithAfterDelete` | `func(ctx context.Context, instance any) error` | After a record has been deleted from the database. |
| `WithClean` | `func(instance any) error` | Invoked during `Validate()` or pre-save validation passes. |

## Execution order

### Record creation (`Create` or `Save` on a new instance)

1. `BeforeCreate(ctx, instance)`
2. `BeforeSave(ctx, instance)`
3. `Clean(instance)`
4. SQL `INSERT` inside the current transaction, if any
5. `AfterCreate(ctx, instance)`
6. `AfterSave(ctx, instance)`

### Record update (`Update` or `Save` on an existing instance)

1. `BeforeUpdate(ctx, instance)`
2. `BeforeSave(ctx, instance)`
3. `Clean(instance)`
4. SQL `UPDATE` inside the current transaction, if any
5. `AfterUpdate(ctx, instance)`
6. `AfterSave(ctx, instance)`

### Transactions and hook errors

`Create` and `Update` do not open a transaction of their own. A hook that returns an error stops the call and the error is returned, but an `AfterCreate`, `AfterUpdate` or `AfterSave` error does not undo a write that already ran. To make a hook error roll the write back, run the call inside a transaction:

```go
err := database.WithTx(ctx, func(tx *db.Tx) error {
    return orders.WithTx(tx).Create(ctx, order)
})
```

For workflows that change several records, the `github.com/gosaz-dev/gosaz/operation` package runs an operation in one transaction.

## Example

```go
func (Order) Hooks() *schema.ModelHooks {
    return schema.NewModelHooks().
        WithClean(func(instance interface{}) error {
            order := instance.(*Order)
            if order.ShippingAmount < 0 {
                return errors.New("shipping amount cannot be negative")
            }
            return nil
        }).
        WithBeforeSave(func(ctx context.Context, instance interface{}) error {
            order := instance.(*Order)
            // Compute total amount from items, tax, and shipping
            order.TotalAmount = order.Subtotal + order.TaxAmount + order.ShippingAmount
            return nil
        }).
        WithAfterCreate(func(ctx context.Context, instance interface{}) error {
            order := instance.(*Order)
            // Fire asynchronous webhook or email event
            go NotifyOrderPlaced(order.ID)
            return nil
        })
}
```

