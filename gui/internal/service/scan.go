package service

import (
	"errors"
	"io/fs"
	"strconv"

	"github.com/alain2sf/notif-audit/internal/audit"
	"github.com/alain2sf/notif-audit/internal/locate"
	"github.com/alain2sf/notif-audit/internal/view"
)

// Scan is a report as the interface shows it. All text is safe to show: names
// and paths in the stores are chosen by other programs.
type Scan struct {
	ID     int    `json:"id"`
	Build  string `json:"build"`
	Copies bool   `json:"copies"` // of the stores, not the live ones
	// NeedsAccess is true if the database could not be read because the
	// application has no Full Disk Access.
	NeedsAccess bool     `json:"needsAccess"`
	ReadOnly    []string `json:"readOnly"` // reasons, empty if changes are possible
	Warnings    []string `json:"warnings"`
	Preferences Store    `json:"preferences"`
	Database    Store    `json:"database"`
	Items       []Item   `json:"items"`
}

// Store tells how reading one store went.
type Store struct {
	Count int    `json:"count"`
	Error string `json:"error"`
}

// Item is one row of the list.
type Item struct {
	Key       string   `json:"key"` // valid for this scan only
	Name      string   `json:"name"`
	BundleID  string   `json:"bundleId"`
	Status    string   `json:"status"` // one of audit.Statuses
	Label     string   `json:"label"`  // the status in words
	Attention bool     `json:"attention"`
	Reason    string   `json:"reason"`
	Stores    []string `json:"stores"` // where it is, in words
	Checks    []Check  `json:"checks"`
	Deletes   []string `json:"deletes"` // what removal deletes, empty if nothing
	Gone      []string `json:"gone"`    // sources that removal deletes
}

// Check is one piece of evidence.
type Check struct {
	Name   string `json:"name"`
	State  string `json:"state"` // present, missing, unknown or skipped
	Detail string `json:"detail"`
}

func itemKey(index int) string { return strconv.Itoa(index) }

func newScan(id int, copies bool, r *audit.Report) *Scan {
	s := &Scan{
		ID:          id,
		Build:       view.Printable(r.Build),
		Copies:      copies,
		NeedsAccess: errors.Is(r.Database.Err, fs.ErrPermission),
		ReadOnly:    safe(r.ReadOnly),
		Warnings:    safe(r.Warnings),
		Preferences: newStore(r.Preferences),
		Database:    newStore(r.Database),
		Items:       make([]Item, 0, len(r.Items)),
	}
	for i, item := range r.Items {
		s.Items = append(s.Items, newItem(i, item))
	}
	return s
}

func newStore(s audit.Store) Store {
	out := Store{Count: s.Count}
	if s.Err != nil {
		out.Error = view.Printable(s.Err.Error())
	}
	return out
}

func newItem(index int, item audit.Item) Item {
	out := Item{
		Key:       itemKey(index),
		Name:      view.Printable(item.Name),
		BundleID:  view.BundleID(item.ID),
		Status:    string(item.Status),
		Label:     view.Label(item.Status),
		Attention: item.Status.NeedsAttention(),
		Reason:    view.Printable(item.Reason),
		Stores:    []string{},
		Checks:    checks(item),
		Deletes:   safe(view.RemovalParts(item.Removal)),
		Gone:      []string{},
	}
	if out.Name == "" {
		out.Name = out.BundleID
	}
	if n := len(item.Entries); n > 0 {
		out.Stores = append(out.Stores, "Preferences: "+view.Plural(n, "entry"))
	}
	if n := len(item.Apps); n > 0 {
		records := 0
		for _, a := range item.Apps {
			records += int(a.Records)
		}
		out.Stores = append(out.Stores, "Database: "+view.Plural(n, "app")+", "+view.Plural(records, "stored notification"))
	}
	for _, ref := range item.Removal.Preferences.Sources {
		for _, e := range item.Entries {
			if e.Index == ref.Entry {
				out.Gone = append(out.Gone, view.Printable(e.Sources[ref.Source].Path))
			}
		}
	}
	return out
}

// checks lists the evidence. An item without a bundle id was not looked up.
func checks(item audit.Item) []Check {
	out := []Check{}
	for _, e := range item.Entries {
		if e.Path != "" {
			out = append(out, Check{"Recorded path", locate.CheckPath(e.Path).String(), view.Printable(e.Path)})
		}
	}
	if item.ID == "" {
		return out
	}
	ls := item.Location.LaunchServices
	out = append(out, newCheck("Launch Services", ls, false))
	// The other two are asked only if Launch Services finds nothing.
	skipped := ls.State == locate.Present
	return append(out,
		newCheck("Spotlight", item.Location.Spotlight, skipped),
		newCheck("iPhone apps", item.Location.Phone, skipped))
}

func newCheck(name string, c locate.Check, skipped bool) Check {
	out := Check{Name: name, State: c.State.String()}
	switch {
	case skipped:
		out.State, out.Detail = "skipped", "Not needed"
	case len(c.Paths) > 0:
		out.Detail = view.Printable(c.Paths[0])
	case c.State == locate.Missing:
		out.Detail = "Not found"
	default:
		out.Detail = "Could not be checked"
	}
	return out
}

// safe copies text for the interface; the result is never nil.
func safe(in []string) []string {
	out := make([]string, len(in))
	for i, s := range in {
		out[i] = view.Printable(s)
	}
	return out
}
