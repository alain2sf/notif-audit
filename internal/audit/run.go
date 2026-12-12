package audit

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/alain2sf/notif-audit/internal/locate"
	"github.com/alain2sf/notif-audit/internal/ncprefs"
	"github.com/alain2sf/notif-audit/internal/usernoted"
)

// Locator finds applications by bundle id; see locate.Locator.
type Locator interface {
	Apps(ctx context.Context, ids []string) (locate.Results, error)
}

// Options says what to audit.
type Options struct {
	Build           string // as printed by sw_vers -buildVersion
	LoadPreferences func(context.Context) (*ncprefs.Document, error)
	DatabasePath    string
	Locator         Locator
}

// Run reads both stores and reports on them. If only one can be read it
// reports on that one, read-only.
func Run(ctx context.Context, opts Options) (*Report, error) {
	r := &Report{Build: opts.Build}
	entries, err := r.readPreferences(ctx, opts)
	if err != nil {
		r.Preferences.Err = err
		r.ReadOnly = append(r.ReadOnly, "the preferences could not be read")
	}
	apps, err := r.readDatabase(ctx, opts)
	if err != nil {
		r.Database.Err = err
		r.ReadOnly = append(r.ReadOnly, "the database could not be read")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if r.Preferences.Err != nil && r.Database.Err != nil {
		return nil, errors.Join(r.Preferences.Err, r.Database.Err)
	}

	r.Items = group(entries, apps)
	if err := r.judge(ctx, opts.Locator); err != nil {
		return nil, err
	}
	slices.SortStableFunc(r.Items, func(a, b Item) int {
		return cmp.Or(
			cmp.Compare(slices.Index(Statuses, a.Status), slices.Index(Statuses, b.Status)),
			cmp.Compare(strings.ToLower(a.ID), strings.ToLower(b.ID)))
	})
	return r, nil
}

func (r *Report) readPreferences(ctx context.Context, opts Options) ([]ncprefs.Entry, error) {
	doc, err := opts.LoadPreferences(ctx)
	if err != nil {
		return nil, err
	}
	entries, err := doc.Entries()
	if err != nil {
		return nil, err
	}
	r.Preferences.Count = len(entries)
	r.Document = doc
	if _, err := ncprefs.Verify(opts.Build, doc); err != nil {
		r.ReadOnly = append(r.ReadOnly, err.Error())
	}
	return entries, nil
}

func (r *Report) readDatabase(ctx context.Context, opts Options) (_ []usernoted.App, err error) {
	db, err := usernoted.Open(ctx, opts.DatabasePath)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, db.Close()) }()
	apps, err := db.Apps(ctx)
	if err != nil {
		return nil, err
	}
	r.Database.Count = len(apps)
	if _, err := db.Verify(ctx, opts.Build); err != nil {
		r.ReadOnly = append(r.ReadOnly, err.Error())
	}
	return apps, nil
}

// group makes one item per bundle id, and one per entry without an id.
func group(entries []ncprefs.Entry, apps []usernoted.App) []Item {
	var items []Item
	byID := make(map[string]int) // lowercased id → position in items
	find := func(id string) *Item {
		key := strings.ToLower(id)
		i, seen := byID[key]
		if !seen || id == "" {
			i = len(items)
			items = append(items, Item{ID: id})
			byID[key] = i
		}
		return &items[i]
	}
	for _, e := range entries {
		item := find(e.BundleID)
		item.Entries = append(item.Entries, e)
	}
	for _, a := range apps {
		item := find(a.Identifier)
		item.Apps = append(item.Apps, a)
	}
	return items
}

// judge looks up every item and then gives it a status.
func (r *Report) judge(ctx context.Context, locator Locator) error {
	var ids []string
	for _, item := range r.Items {
		ids = append(ids, item.ID)
	}
	apps, err := r.lookUp(ctx, locator, ids)
	if err != nil {
		return err
	}

	// An id that is found nowhere can be a helper that the services do not
	// index. Look for the application it could belong to.
	var parents []string
	for i := range r.Items {
		item := &r.Items[i]
		item.Location = apps[item.ID]
		if item.existence() == locate.Missing {
			parents = append(parents, possibleParents(item.ID)...)
		}
	}
	found := map[string]locate.Result{}
	if len(parents) > 0 {
		if found, err = r.lookUp(ctx, locator, parents); err != nil {
			return err
		}
	}
	for i := range r.Items {
		r.Items[i].judge(found)
	}
	return nil
}

func (r *Report) lookUp(ctx context.Context, locator Locator, ids []string) (map[string]locate.Result, error) {
	res, err := locator.Apps(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, err := range []error{res.SpotlightErr, res.PhoneErr} {
		if err == nil {
			continue
		}
		w := fmt.Sprintf("%v. Applications that Launch Services does not know are reported as unknown.", err)
		if !slices.Contains(r.Warnings, w) {
			r.Warnings = append(r.Warnings, w)
		}
	}
	return res.ByID, nil
}

// possibleParents returns the shorter ids an id starts with, longest first:
// com.example.app.helper can belong to com.example.app, or to com.example.
func possibleParents(id string) []string {
	var parents []string
	for {
		i := strings.LastIndexByte(id, '.')
		if i < 0 || !strings.Contains(id[:i], ".") {
			return parents
		}
		id = id[:i]
		parents = append(parents, id)
	}
}
