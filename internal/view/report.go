package view

import (
	"github.com/alain2sf/notif-audit/internal/audit"
	"github.com/alain2sf/notif-audit/internal/locate"
)

// FormatVersion is increased when a field is removed or changes its meaning.
const FormatVersion = 1

// Report is a complete report.
type Report struct {
	Format      int      `json:"format"`
	Version     string   `json:"version"`
	MacOSBuild  string   `json:"macosBuild"`
	ReadOnly    []string `json:"readOnly"` // reasons; empty if changes are possible
	Warnings    []string `json:"warnings"`
	Preferences Store    `json:"preferences"`
	Database    Store    `json:"database"`
	Items       []Item   `json:"items"`
}

// Store tells how reading one store went.
type Store struct {
	Count int    `json:"count"`
	Error string `json:"error,omitempty"`
}

// Item is one bundle id with what both stores hold for it.
type Item struct {
	BundleID       string       `json:"bundleId"`
	Name           string       `json:"name"`
	Status         audit.Status `json:"status"`
	Reason         string       `json:"reason"`
	Parent         string       `json:"parent,omitempty"`
	LaunchServices Check        `json:"launchServices"`
	Spotlight      Check        `json:"spotlight"`
	IPhone         Check        `json:"iphone"`
	Preferences    []Entry      `json:"preferences"`
	Database       []App        `json:"database"`
	Removal        *Removal     `json:"removal,omitempty"`
}

// Check is the answer of one service.
type Check struct {
	State string   `json:"state"`
	Paths []string `json:"paths"`
}

// Entry is a preferences entry.
type Entry struct {
	Index   int      `json:"index"`
	Path    string   `json:"path,omitempty"`
	Sources []Source `json:"sources"`
}

// Source is a program recorded in an entry.
type Source struct {
	Index int    `json:"index"`
	Path  string `json:"path,omitempty"`
}

// App is a database row.
type App struct {
	AppID         int64  `json:"appId"`
	Identifier    string `json:"identifier"`
	Notifications int64  `json:"notifications"`
}

// Removal is what removing an item deletes.
type Removal struct {
	Entries       []int       `json:"entries"` // positions in the preferences
	Sources       []SourceRef `json:"sources"`
	Apps          []int64     `json:"apps"` // appId
	Notifications int64       `json:"notifications"`
}

// SourceRef is the position of a source.
type SourceRef struct {
	Entry  int `json:"entry"`
	Source int `json:"source"`
}

// NewReport converts a report. The version is that of this program.
func NewReport(r *audit.Report, version string) Report {
	out := Report{
		Format:      FormatVersion,
		Version:     version,
		MacOSBuild:  r.Build,
		ReadOnly:    list(r.ReadOnly),
		Warnings:    list(r.Warnings),
		Preferences: newStore(r.Preferences),
		Database:    newStore(r.Database),
		Items:       make([]Item, 0, len(r.Items)),
	}
	for _, item := range r.Items {
		out.Items = append(out.Items, newItem(item))
	}
	return out
}

// list makes an empty list print as [] instead of null.
func list[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}

func newStore(s audit.Store) Store {
	out := Store{Count: s.Count}
	if s.Err != nil {
		out.Error = s.Err.Error()
	}
	return out
}

func newItem(item audit.Item) Item {
	out := Item{
		BundleID:       item.ID,
		Name:           item.Name,
		Status:         item.Status,
		Reason:         item.Reason,
		Parent:         item.Parent,
		LaunchServices: newCheck(item.Location.LaunchServices),
		Spotlight:      newCheck(item.Location.Spotlight),
		IPhone:         newCheck(item.Location.Phone),
		Preferences:    []Entry{},
		Database:       []App{},
	}
	for _, e := range item.Entries {
		entry := Entry{Index: e.Index, Path: e.Path, Sources: []Source{}}
		for _, s := range e.Sources {
			entry.Sources = append(entry.Sources, Source{Index: s.Index, Path: s.Path})
		}
		out.Preferences = append(out.Preferences, entry)
	}
	for _, a := range item.Apps {
		out.Database = append(out.Database, App{AppID: a.ID, Identifier: a.Identifier, Notifications: a.Records})
	}
	if rm := item.Removal; !rm.Empty() {
		removal := Removal{
			Entries:       list(rm.Preferences.Entries),
			Sources:       []SourceRef{},
			Apps:          []int64{},
			Notifications: notifications(rm),
		}
		for _, s := range rm.Preferences.Sources {
			removal.Sources = append(removal.Sources, SourceRef{Entry: s.Entry, Source: s.Source})
		}
		for _, a := range rm.Apps {
			removal.Apps = append(removal.Apps, a.ID)
		}
		out.Removal = &removal
	}
	return out
}

func newCheck(c locate.Check) Check {
	return Check{State: c.State.String(), Paths: list(c.Paths)}
}
