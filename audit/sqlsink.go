package audit

import (
	"context"
	"fmt"
	"time"

	apierrors "github.com/gosaz-dev/gosaz/api/errors"
	"github.com/gosaz-dev/gosaz/audit/migrations"
	"github.com/gosaz-dev/gosaz/db"
)

// SQLSink stores events in gosaz_audit_events. Use the supplied transaction
// whenever audit and business data must commit or roll back together.
type SQLSink struct{ database *db.DB }

func NewSQLSink(database *db.DB) *SQLSink { return &SQLSink{database: database} }

// EnsureSchema verifies or applies the audit table migration for SQLite or PostgreSQL.
func (s *SQLSink) EnsureSchema(ctx context.Context) error {
	if s == nil || s.database == nil || s.database.DB == nil {
		return fmt.Errorf("audit database is nil")
	}
	if err := migrations.CheckMigrated(ctx, s.database); err == nil {
		return nil
	}
	return migrations.Migrate(ctx, s.database)
}

func (s *SQLSink) Record(ctx context.Context, tx DBTX, event Event) error {
	if s == nil || s.database == nil || s.database.DB == nil {
		return fmt.Errorf("audit database is nil")
	}
	var executor DBTX = s.database.DB
	if tx != nil {
		executor = tx
	}
	if event.OccurredAt.IsZero() {
		event.OccurredAt = time.Now().UTC()
	}
	if event.CorrelationID == "" && ctx != nil {
		event.CorrelationID = apierrors.GetRequestIDFromContext(ctx)
	}
	query := `INSERT INTO gosaz_audit_events (occurred_at, actor_id, actor_kind, operation, model, object_id, object_repr, outcome, changes, correlation_id, source) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`
	if _, err := executor.ExecContext(ctx, s.database.RebindPlaceholders(query), event.OccurredAt, event.ActorID, event.ActorKind, event.Operation, nullString(event.Model), nullString(event.ObjectID), nullString(event.ObjectRepr), event.Outcome, nullString(event.Changes), event.CorrelationID, event.Source); err != nil {
		return fmt.Errorf("write audit event: %w", err)
	}
	return nil
}

func nullString(value string) any {
	if value == "" {
		return nil
	}
	return value
}
