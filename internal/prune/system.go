package prune

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"time"

	"github.com/alain2sf/notif-audit/internal/audit"
	"github.com/alain2sf/notif-audit/internal/ncprefs"
	"github.com/alain2sf/notif-audit/internal/usernoted"
)

// ErrChanged means that the stores are no longer as they were reported.
var ErrChanged = errors.New("the stores changed since the report, run it again")

// Preferences is where the preferences are kept: ncprefs.Domain or ncprefs.File.
type Preferences interface {
	Name() string
	Load(context.Context) (*ncprefs.Document, error)
	Write(context.Context, *ncprefs.Verified) error
	RestoreCommand(backup string) string
}

// System is what a change works on.
type System struct {
	Build        string // as printed by sw_vers -buildVersion
	Version      string // of this program, for the manifest
	Preferences  Preferences
	DatabasePath string
	Locator      audit.Locator
	BackupDir    string // holds one directory per change
	// Restart makes the running services read the stores again. It is nil when
	// the stores are files that no service uses.
	Restart func(context.Context) error
	// Settle is how long to wait before checking whether removed entries
	// return. It is not used without Restart.
	Settle time.Duration
	// Progress is told what happens, one call per step.
	Progress func(Step)

	refuse error // why NewSystem allows reports only
}

// Step is something that a change has done, or is about to do.
type Step struct {
	ID   StepID
	Text string // one line for a person
}

// StepID identifies a step for a program.
type StepID string

const (
	StepCheck       StepID = "check"       // comparing with the report, before anything else
	StepBackup      StepID = "backup"      // both stores are backed up
	StepPreferences StepID = "preferences" // written and read back
	StepDatabase    StepID = "database"    // changed and counted
	StepRestart     StepID = "restart"     // services restarted, result checked after a pause
	StepWarning     StepID = "warning"     // complete, but something needs attention
)

// Audit reports on the stores of the system.
func (s *System) Audit(ctx context.Context) (*audit.Report, error) {
	return audit.Run(ctx, audit.Options{
		Build:           s.Build,
		LoadPreferences: s.Preferences.Load,
		DatabasePath:    s.DatabasePath,
		Locator:         s.Locator,
	})
}

// Plan is a set of items to remove. Only NewPlan makes one.
type Plan struct {
	items []audit.Item
}

// NewPlan selects items of a report. It refuses a read-only report, and items
// that have nothing to remove.
func NewPlan(r *audit.Report, items []audit.Item) (*Plan, error) {
	if len(r.ReadOnly) > 0 {
		return nil, fmt.Errorf("nothing may be changed: %s", r.ReadOnly[0])
	}
	if len(items) == 0 {
		return nil, errors.New("nothing selected")
	}
	for _, item := range items {
		if item.Removal.Empty() {
			return nil, fmt.Errorf("%q has nothing to remove", item.ID)
		}
		if !contains(r.Items, item) {
			return nil, fmt.Errorf("%q is not in the report", item.ID)
		}
	}
	return &Plan{items: slices.Clone(items)}, nil
}

// Removal combines what the items remove.
func (p *Plan) Removal() audit.Removal {
	var all audit.Removal
	for _, item := range p.items {
		rm := item.Removal
		all.Preferences.Entries = append(all.Preferences.Entries, rm.Preferences.Entries...)
		all.Preferences.Sources = append(all.Preferences.Sources, rm.Preferences.Sources...)
		all.Apps = append(all.Apps, rm.Apps...)
	}
	return all
}

// check tells whether a newer report still says the same about every item.
func (p *Plan) check(r *audit.Report) error {
	if len(r.ReadOnly) > 0 {
		return fmt.Errorf("nothing may be changed: %s", r.ReadOnly[0])
	}
	for _, item := range p.items {
		if !contains(r.Items, item) {
			return fmt.Errorf("%w: %q", ErrChanged, item.ID)
		}
	}
	return nil
}

// contains compares what matters for a removal, including the positions in the
// preferences and the number of stored notifications.
func contains(items []audit.Item, want audit.Item) bool {
	return slices.ContainsFunc(items, func(item audit.Item) bool {
		return item.ID == want.ID && item.Status == want.Status &&
			reflect.DeepEqual(item.Entries, want.Entries) &&
			reflect.DeepEqual(item.Apps, want.Apps) &&
			reflect.DeepEqual(item.Removal, want.Removal)
	})
}

func (s *System) progress(id StepID, format string, args ...any) {
	if s.Progress != nil {
		s.Progress(Step{ID: id, Text: fmt.Sprintf(format, args...)})
	}
}

// openDatabase opens and verifies a database. The caller closes it.
func (s *System) openDatabase(ctx context.Context, path string) (*usernoted.DB, *usernoted.Verified, error) {
	db, err := usernoted.Open(ctx, path)
	if err != nil {
		return nil, nil, err
	}
	v, err := db.Verify(ctx, s.Build)
	if err != nil {
		return nil, nil, errors.Join(err, db.Close())
	}
	return db, v, nil
}
