package audit

import (
	"path/filepath"
	"slices"
	"strings"

	"github.com/alain2sf/notif-audit/internal/locate"
	"github.com/alain2sf/notif-audit/internal/ncprefs"
)

// judge sets the status, the reason and the removal of an item whose Location
// is known. parents holds the lookups of possibleParents.
func (item *Item) judge(parents map[string]locate.Result) {
	item.Name = item.name()

	if item.ID == "" {
		item.judgeWithoutID()
		return
	}
	if strings.HasPrefix(item.ID, "_") { // _SYSTEM_CENTER_:… and _WEB_CENTER_:…
		item.set(StatusSystem, "Registered by macOS or by a web site; there is no application to check.")
		return
	}

	switch state := item.existence(); {
	case state == locate.Present:
		item.judgePresent()
	case item.isApple() && !item.hasPath():
		// Components of macOS are often not applications, so not finding one
		// by its id proves nothing.
		item.set(StatusSystem, "Part of macOS, with no recorded path to check.")
	case state == locate.Missing:
		item.judgeMissing(parents)
	default:
		item.set(StatusUnknown, "It could not be determined whether the application still exists.")
	}
	if item.Status != StatusMissing {
		item.judgeSources()
	}
}

func (item *Item) set(s Status, reason string) {
	item.Status, item.Reason = s, reason
}

func (item *Item) judgeWithoutID() {
	if len(item.Entries) == 0 {
		// usernoted creates such a row again as soon as it restarts.
		item.set(StatusSystem, "A database row without a bundle id. macOS creates it again when it is removed.")
		return
	}
	item.set(StatusBroken, "The entry has no bundle id, so it belongs to no application.")
	item.selectEntries()
}

func (item *Item) judgePresent() {
	if item.pathState() != locate.Present && !item.Location.OnMac() {
		item.set(StatusPhone, "An application of your iPhone, whose notifications can appear on this Mac.")
		return
	}
	if parent := item.enclosingApp(); parent != "" {
		item.Parent = parent
		item.set(StatusHelper, "Part of "+parent+".")
		return
	}
	if item.hasPath() && item.pathState() == locate.Missing {
		item.set(StatusMoved, "No longer at its recorded path, but found at "+item.located()[0]+".")
		return
	}
	item.set(StatusOK, "The application exists.")
}

func (item *Item) judgeMissing(parents map[string]locate.Result) {
	for _, id := range possibleParents(item.ID) {
		switch parents[id].State() {
		case locate.Present:
			item.Parent = id
			item.set(StatusHelper, "Not found, but its bundle id says that it is part of "+id+", which exists.")
			return
		case locate.Unknown:
			item.set(StatusUnknown, "Not found, but it may be part of "+id+", which could not be checked.")
			return
		}
	}
	for _, e := range item.Entries {
		if !usablePath(e.Path) {
			item.set(StatusUnknown, "Not found, but an entry records no path, which is too little evidence.")
			return
		}
	}

	if len(item.Entries) > 0 {
		item.set(StatusMissing, "Gone from its recorded path, and not found anywhere else.")
	} else {
		item.set(StatusMissing, "Not found on this Mac, nor among your iPhone apps.")
	}
	item.selectEntries()
	if !item.isApple() { // the database records no path, so Apple ids are never removed there
		item.Removal.Apps = slices.Clone(item.Apps)
	}
}

// judgeSources looks for tools that are gone in an entry that stays.
func (item *Item) judgeSources() {
	var gone []string
	for _, e := range item.Entries {
		for _, s := range e.Sources {
			if !usablePath(s.Path) || item.isOwnPath(s.Path) || locate.CheckPath(s.Path) != locate.Missing {
				continue
			}
			gone = append(gone, s.Path)
			item.Removal.Preferences.Sources = append(item.Removal.Preferences.Sources,
				ncprefs.SourceRef{Entry: e.Index, Source: s.Index})
		}
	}
	if len(gone) > 0 {
		item.set(StatusStaleSource, "The entry is kept, but this no longer exists: "+strings.Join(gone, ", ")+".")
	}
}

func (item *Item) selectEntries() {
	for _, e := range item.Entries {
		item.Removal.Preferences.Entries = append(item.Removal.Preferences.Entries, e.Index)
	}
}

// existence combines the recorded paths with the lookup of the id. Missing
// means that every check worked and found nothing.
func (item *Item) existence() locate.State {
	path, id := item.pathState(), item.Location.State()
	switch {
	case path == locate.Present || id == locate.Present:
		return locate.Present
	case id == locate.Missing && (path == locate.Missing || !item.hasPath()):
		return locate.Missing
	default:
		return locate.Unknown
	}
}

// pathState combines the recorded paths of the entries: Present if one exists,
// and Missing only if there are some and all are missing.
func (item *Item) pathState() locate.State {
	var checked, missing int
	for _, e := range item.Entries {
		if !usablePath(e.Path) {
			continue
		}
		checked++
		switch locate.CheckPath(e.Path) {
		case locate.Present:
			return locate.Present
		case locate.Missing:
			missing++
		}
	}
	if checked > 0 && missing == checked {
		return locate.Missing
	}
	return locate.Unknown
}

func (item *Item) hasPath() bool {
	return slices.ContainsFunc(item.Entries, func(e ncprefs.Entry) bool { return usablePath(e.Path) })
}

// usablePath excludes the temporary wrappers of iOS applications, which come
// and go while the application stays installed.
func usablePath(path string) bool {
	return path != "" &&
		!strings.HasPrefix(path, "/private/var/folders/") &&
		!strings.HasPrefix(path, "/var/folders/")
}

func (item *Item) isApple() bool {
	return strings.HasPrefix(strings.ToLower(item.ID), "com.apple.")
}

// located returns where the application was found on this Mac.
func (item *Item) located() []string {
	return slices.Concat(item.Location.LaunchServices.Paths, item.Location.Spotlight.Paths)
}

// isOwnPath tells whether a source is the entry's own application at an older
// place, rather than another program. Chromium keeps its helpers in a folder
// named after the version, so their old paths disappear with each update.
func (item *Item) isOwnPath(source string) bool {
	same := func(path string) bool { return strings.EqualFold(filepath.Base(path), filepath.Base(source)) }
	return slices.ContainsFunc(item.Entries, func(e ncprefs.Entry) bool { return e.Path != "" && same(e.Path) }) ||
		slices.ContainsFunc(item.located(), same)
}

// enclosingApp returns the application that contains the item, if every copy
// of the item that exists is inside one.
func (item *Item) enclosingApp() string {
	paths := item.located()
	for _, e := range item.Entries {
		if usablePath(e.Path) && locate.CheckPath(e.Path) == locate.Present {
			paths = append(paths, e.Path)
		}
	}
	parent := ""
	for _, p := range paths {
		outer := outermostApp(p)
		if outer == "" {
			return ""
		}
		parent = outer
	}
	return parent
}

// outermostApp returns the outermost .app directory that contains path. An iOS
// application is wrapped in a bundle with its own name; that is not a parent.
func outermostApp(path string) string {
	outer := ""
	for p := filepath.Dir(path); p != "/" && p != "."; p = filepath.Dir(p) {
		if filepath.Ext(p) == ".app" && filepath.Base(p) != filepath.Base(path) {
			outer = p
		}
	}
	return outer
}

func (item *Item) name() string {
	for _, e := range item.Entries {
		if e.Path != "" {
			return strings.TrimSuffix(filepath.Base(e.Path), ".app")
		}
	}
	if paths := item.located(); len(paths) > 0 {
		return strings.TrimSuffix(filepath.Base(paths[0]), ".app")
	}
	if item.Location.PhoneName != "" {
		return item.Location.PhoneName
	}
	return item.ID
}
