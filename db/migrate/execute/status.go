package execute

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strconv"
	"time"

	"github.com/forgego/forge/db/migrate/runner"
)

// DetailedStatus provides detailed migration status information.
type DetailedStatus struct {
	Current    string
	Next       string
	Applied    []MigrationInfo
	Pending    []MigrationInfo
	OutOfOrder []MigrationInfo
	Status     string
	Error      string
}

// MigrationInfo contains information about a single migration.
type MigrationInfo struct {
	Version   string
	Name      string
	Applied   bool
	Checksum  string
	AppliedAt string
}

// StatusReporter collects detailed migration status.
type StatusReporter struct {
	native *runner.Runner
}

func NewStatusReporter(native *runner.Runner) *StatusReporter {
	return &StatusReporter{native: native}
}

func (r *StatusReporter) GetDetailedStatus(ctx context.Context) (*DetailedStatus, error) {
	state, err := r.native.Status(ctx)
	if err != nil {
		return nil, err
	}
	status := &DetailedStatus{
		Current: "No migration applied yet",
		Next:    "Already at latest version",
		Status:  "OK",
	}
	if state.MaxAppliedVersion > 0 {
		status.Current = strconv.FormatUint(state.MaxAppliedVersion, 10)
	}

	records := slices.Clone(state.Applied)
	slices.SortFunc(records, func(a, b runner.AppliedRecord) int { return cmp.Compare(a.Version, b.Version) })
	for _, record := range records {
		if record.Status != "applied" {
			continue
		}
		status.Applied = append(status.Applied, MigrationInfo{
			Version: fmt.Sprintf("%06d", record.Version), Name: record.Name,
			Applied: true, Checksum: record.UpChecksum, AppliedAt: record.AppliedAt.Format(time.RFC3339),
		})
	}
	for _, migration := range state.Pending {
		info := MigrationInfo{
			Version: fmt.Sprintf("%06d", migration.Version), Name: migration.Name, Checksum: migration.UpChecksum,
		}
		if migration.Version < state.MaxAppliedVersion {
			status.OutOfOrder = append(status.OutOfOrder, info)
		} else {
			status.Pending = append(status.Pending, info)
		}
	}
	if len(status.Pending) > 0 {
		status.Next = status.Pending[0].Version
	}
	if len(state.Pending) > 0 {
		status.Status = "PENDING"
	}
	if record := dirtyRecord(state); record != nil {
		status.Current = strconv.FormatUint(record.Version, 10)
		status.Status = "DIRTY"
		status.Error = describeIncomplete(record)
	}
	return status, nil
}

func dirtyRecord(status runner.StatusResult) *runner.AppliedRecord {
	for i := range status.Applied {
		if status.Applied[i].Status != "applied" {
			return &status.Applied[i]
		}
	}
	return nil
}

func describeIncomplete(record *runner.AppliedRecord) string {
	message := fmt.Sprintf("migration %d (%s) is %s after %d of %d statements",
		record.Version, record.Direction, record.Status, record.AppliedStatements, record.TotalStatements)
	if record.ErrorMessage != "" {
		message += ": " + record.ErrorMessage
	}
	return message
}
