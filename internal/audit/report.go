package audit

import (
	"github.com/alain2sf/notif-audit/internal/locate"
	"github.com/alain2sf/notif-audit/internal/ncprefs"
	"github.com/alain2sf/notif-audit/internal/usernoted"
)

// Status classifies an item.
type Status string

const (
	StatusMissing     Status = "missing"      // the application is gone
	StatusStaleSource Status = "stale-source" // the entry stays, a tool recorded in it is gone
	StatusBroken      Status = "broken"       // preferences entry without a bundle id
	StatusUnknown     Status = "unknown"      // not enough evidence, nothing is offered
	StatusMoved       Status = "moved"        // exists, but not at its recorded path
	StatusHelper      Status = "helper"       // part of an application that exists
	StatusPhone       Status = "iphone"       // application of the user's iPhone, not of this Mac
	StatusSystem      Status = "system"       // belongs to macOS or a web site, never removed
	StatusOK          Status = "ok"
)

// Statuses lists every status, the ones that need attention first.
var Statuses = []Status{
	StatusMissing, StatusStaleSource, StatusBroken, StatusUnknown,
	StatusMoved, StatusHelper, StatusPhone, StatusSystem, StatusOK,
}

// NeedsAttention tells whether there is something to remove or to look at.
func (s Status) NeedsAttention() bool {
	switch s {
	case StatusMissing, StatusStaleSource, StatusBroken, StatusUnknown:
		return true
	default:
		return false
	}
}

// Report is the result of Run.
type Report struct {
	Build       string // macOS build of the running system
	Preferences Store
	Database    Store
	// ReadOnly gives the reasons why nothing may be changed. Empty means that
	// both stores were read and have the layout verified for Build.
	ReadOnly []string
	Warnings []string
	Items    []Item // ordered by status, as in Statuses, then by bundle id
	// Document is the version of the preferences that the positions in the
	// items refer to. It is nil if the preferences could not be read.
	Document *ncprefs.Document
}

// Store tells how reading one store went.
type Store struct {
	Count int   // preferences entries, or registered apps
	Err   error // why it could not be read
}

// Item is one bundle id with what both stores hold for it. The stores spell
// ids differently, so letter case is ignored. Entries without a bundle id are
// separate items.
type Item struct {
	ID     string // as in the preferences if it is there
	Name   string // name of the application, or the bundle id
	Status Status
	Reason string // one sentence for the user
	Parent string // StatusHelper: bundle id or path of the application it belongs to

	Entries  []ncprefs.Entry // in the preferences
	Apps     []usernoted.App // in the database
	Location locate.Result   // where its id was looked up, and the answers

	// Removal is what would be deleted. It is empty for an item that has
	// nothing to remove.
	Removal Removal
}

// Removal selects rows of both stores.
type Removal struct {
	Preferences ncprefs.Selection
	Apps        []usernoted.App
}

// Empty tells whether nothing is selected.
func (r Removal) Empty() bool {
	return len(r.Preferences.Entries) == 0 && len(r.Preferences.Sources) == 0 && len(r.Apps) == 0
}
