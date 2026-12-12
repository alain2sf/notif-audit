package main

import (
	"encoding/json"
	"io"

	"github.com/alain2sf/notif-audit/internal/audit"
	"github.com/alain2sf/notif-audit/internal/locate"
)

// The JSON form is for other programs. It is separate from the types of the
// internal packages, so that those can change without changing the output.

// jsonFormat is increased when a field is removed or changes its meaning.
const jsonFormat = 1

type jsonReport struct {
	Format      int        `json:"format"`
	Version     string     `json:"version"`
	MacOSBuild  string     `json:"macosBuild"`
	ReadOnly    []string   `json:"readOnly"` // reasons; empty if changes are possible
	Warnings    []string   `json:"warnings"`
	Preferences jsonStore  `json:"preferences"`
	Database    jsonStore  `json:"database"`
	Items       []jsonItem `json:"items"`
}

type jsonStore struct {
	Count int    `json:"count"`
	Error string `json:"error,omitempty"`
}

type jsonItem struct {
	BundleID       string       `json:"bundleId"`
	Name           string       `json:"name"`
	Status         audit.Status `json:"status"`
	Reason         string       `json:"reason"`
	Parent         string       `json:"parent,omitempty"`
	LaunchServices jsonCheck    `json:"launchServices"`
	Spotlight      jsonCheck    `json:"spotlight"`
	IPhone         jsonCheck    `json:"iphone"`
	Preferences    []jsonEntry  `json:"preferences"`
	Database       []jsonApp    `json:"database"`
	Removal        *jsonRemoval `json:"removal,omitempty"`
}

type jsonCheck struct {
	State string   `json:"state"`
	Paths []string `json:"paths"`
}

type jsonEntry struct {
	Index   int          `json:"index"`
	Path    string       `json:"path,omitempty"`
	Sources []jsonSource `json:"sources"`
}

type jsonSource struct {
	Index int    `json:"index"`
	Path  string `json:"path,omitempty"`
}

type jsonApp struct {
	AppID         int64  `json:"appId"`
	Identifier    string `json:"identifier"`
	Notifications int64  `json:"notifications"`
}

type jsonRemoval struct {
	Entries       []int           `json:"entries"` // positions in the preferences
	Sources       []jsonSourceRef `json:"sources"`
	Apps          []int64         `json:"apps"` // appId
	Notifications int64           `json:"notifications"`
}

type jsonSourceRef struct {
	Entry  int `json:"entry"`
	Source int `json:"source"`
}

func writeJSON(w io.Writer, r *audit.Report) error {
	out := jsonReport{
		Format:      jsonFormat,
		Version:     Version,
		MacOSBuild:  r.Build,
		ReadOnly:    list(r.ReadOnly),
		Warnings:    list(r.Warnings),
		Preferences: toJSONStore(r.Preferences),
		Database:    toJSONStore(r.Database),
		Items:       make([]jsonItem, 0, len(r.Items)),
	}
	for _, item := range r.Items {
		out.Items = append(out.Items, toJSONItem(item))
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(out)
}

// list makes an empty list print as [] instead of null.
func list[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}

func toJSONStore(s audit.Store) jsonStore {
	out := jsonStore{Count: s.Count}
	if s.Err != nil {
		out.Error = s.Err.Error()
	}
	return out
}

func toJSONItem(item audit.Item) jsonItem {
	out := jsonItem{
		BundleID:       item.ID,
		Name:           item.Name,
		Status:         item.Status,
		Reason:         item.Reason,
		Parent:         item.Parent,
		LaunchServices: toJSONCheck(item.Location.LaunchServices),
		Spotlight:      toJSONCheck(item.Location.Spotlight),
		IPhone:         toJSONCheck(item.Location.Phone),
		Preferences:    []jsonEntry{},
		Database:       []jsonApp{},
	}
	for _, e := range item.Entries {
		entry := jsonEntry{Index: e.Index, Path: e.Path, Sources: []jsonSource{}}
		for _, s := range e.Sources {
			entry.Sources = append(entry.Sources, jsonSource{Index: s.Index, Path: s.Path})
		}
		out.Preferences = append(out.Preferences, entry)
	}
	for _, a := range item.Apps {
		out.Database = append(out.Database, jsonApp{AppID: a.ID, Identifier: a.Identifier, Notifications: a.Records})
	}
	if rm := item.Removal; !rm.Empty() {
		removal := jsonRemoval{
			Entries:       list(rm.Preferences.Entries),
			Sources:       []jsonSourceRef{},
			Apps:          []int64{},
			Notifications: notifications(rm),
		}
		for _, s := range rm.Preferences.Sources {
			removal.Sources = append(removal.Sources, jsonSourceRef{Entry: s.Entry, Source: s.Source})
		}
		for _, a := range rm.Apps {
			removal.Apps = append(removal.Apps, a.ID)
		}
		out.Removal = &removal
	}
	return out
}

func toJSONCheck(c locate.Check) jsonCheck {
	return jsonCheck{State: c.State.String(), Paths: list(c.Paths)}
}
