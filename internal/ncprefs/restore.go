package ncprefs

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
)

// Restore returns a copy of the document with a selection put back that was
// removed from an earlier version of it. The selection refers to positions in
// that earlier version.
//
// If nothing else has changed since, the entries get their old places.
// Otherwise they go to the end, and later changes are kept. What is there
// again already is left alone and named in skipped: an entry with the same
// bundle id, a source with the same uuid, or a source whose entry is gone.
func (v *Verified) Restore(earlier *Verified, sel Selection) (doc *Document, skipped []string, err error) {
	removed, err := earlier.Remove(sel) // also checks the selection
	if err != nil {
		return nil, nil, fmt.Errorf("restore ncprefs: %w", err)
	}
	copied, err := clone(v.doc.root)
	if err != nil {
		return nil, nil, fmt.Errorf("restore ncprefs: %w", err)
	}
	// The copies below keep the result independent of the earlier document.
	old, err := clone(earlier.doc.root["apps"])
	if err != nil {
		return nil, nil, fmt.Errorf("restore ncprefs: %w", err)
	}
	// Verify has established these types, here and below.
	root, oldApps := copied.(map[string]any), old.([]any)
	if reflect.DeepEqual(root["apps"], removed.root["apps"]) {
		root["apps"] = oldApps
		return &Document{root: root}, nil, nil
	}

	current := root["apps"].([]any)
	apps := slices.Clone(current)
	// find looks only at what was there before, so that two removed entries
	// with the same bundle id both return.
	find := func(id string) map[string]any {
		for _, a := range current {
			if app := a.(map[string]any); strings.EqualFold(app["bundle-id"].(string), id) {
				return app
			}
		}
		return nil
	}
	for _, ref := range sel.Sources {
		from := oldApps[ref.Entry].(map[string]any)
		source := from["src"].([]any)[ref.Source].(map[string]any)
		id := from["bundle-id"].(string)
		app := find(id)
		src, _ := app["src"].([]any)
		if app == nil || slices.ContainsFunc(src, func(s any) bool { return s.(map[string]any)["uuid"] == source["uuid"] }) {
			path, _ := source["path"].(string)
			skipped = append(skipped, fmt.Sprintf("source %s of %s", path, id))
			continue
		}
		app["src"] = append(src, source)
	}
	for _, i := range slices.Sorted(slices.Values(sel.Entries)) {
		app := oldApps[i].(map[string]any)
		if id := app["bundle-id"].(string); find(id) != nil {
			if id == "" {
				id = "(no bundle id)"
			}
			skipped = append(skipped, "entry "+id)
			continue
		}
		apps = append(apps, app)
	}
	root["apps"] = apps
	return &Document{root: root}, skipped, nil
}
