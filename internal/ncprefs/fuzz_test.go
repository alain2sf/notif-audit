package ncprefs_test

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"howett.net/plist"

	"github.com/alain2sf/notif-audit/internal/ncprefs"
)

// FuzzRemoveRestore checks, for any combination of entries and any selection,
// that a removal deletes exactly the selection, and that a restore returns the
// original. If something was added in between, the restore must keep it.
//
// Each byte of shape makes one entry, see composed. Each byte of picks selects
// from one entry, see pick.
func FuzzRemoveRestore(f *testing.F) {
	f.Add([]byte{0x30, 0x11, 0x22, 0x13}, []byte{0x04, 0x01})          // one source, whole entries
	f.Add([]byte{0x30, 0x30, 0x11, 0x11}, []byte{0x0e, 0x02, 1, 0x00}) // the same entries twice
	f.Add([]byte{0x02, 0x12, 0x06}, []byte{0x01})                      // everything
	f.Fuzz(func(t *testing.T, shape, picks []byte) {
		if len(shape) == 0 || len(shape) > 40 || len(picks) == 0 {
			return
		}
		sel := pick(composed(t, shape), picks)
		if len(sel.Entries)+len(sel.Sources) == 0 {
			return
		}
		original := document(t, composed(t, shape))
		verified := mustVerify(t, original)

		removed, err := verified.Remove(sel)
		if err != nil {
			t.Fatalf("Remove(%+v): %v", sel, err)
		}
		if want := document(t, reduced(composed(t, shape), sel)); !removed.Equal(want) {
			t.Fatalf("Remove(%+v) did not delete exactly the selection", sel)
		}
		if !original.Equal(document(t, composed(t, shape))) {
			t.Fatal("Remove changed the original")
		}

		restored, skipped, err := mustVerify(t, removed).Restore(verified, sel)
		if err != nil || len(skipped) != 0 {
			t.Fatalf("Restore(%+v): skipped %q, %v", sel, skipped, err)
		}
		if !restored.Equal(original) {
			t.Fatalf("Restore(%+v) did not return the original", sel)
		}

		// An application was added between the removal and the restore.
		later := reduced(composed(t, shape), sel)
		added := app(composed(t, []byte{editor}), 0)
		added["bundle-id"] = "com.example.added-later"
		later["apps"] = append(later["apps"].([]any), added)
		restored, skipped, err = mustVerify(t, document(t, later)).Restore(verified, sel)
		if err != nil {
			t.Fatalf("Restore(%+v) after a change: %v", sel, err)
		}
		mustVerify(t, restored)
		checkKept(t, raw(t, document(t, later)), raw(t, restored), len(sel.Entries), skipped)
	})
}

// checkKept checks that a restore kept every entry and source that was there,
// and added the removed entries, except those that it reports as skipped.
func checkKept(t *testing.T, before, after map[string]any, removed int, skipped []string) {
	t.Helper()
	old, all := before["apps"].([]any), after["apps"].([]any)
	for _, s := range skipped {
		if strings.HasPrefix(s, "entry ") {
			removed--
		}
	}
	if len(all) != len(old)+removed {
		t.Fatalf("%d entries after the restore, want %d + %d", len(all), len(old), removed)
	}
	for i := range old {
		was, is := app(before, i), app(after, i)
		wasSrc, _ := was["src"].([]any)
		isSrc, _ := is["src"].([]any)
		if len(isSrc) < len(wasSrc) || len(wasSrc) > 0 && !reflect.DeepEqual(wasSrc, isSrc[:len(wasSrc)]) {
			t.Fatalf("entry %d lost or changed a source", i)
		}
		delete(was, "src")
		delete(is, "src")
		if !reflect.DeepEqual(was, is) {
			t.Fatalf("entry %d changed", i)
		}
	}
}

// composed returns the fixture with other entries. The low four bits of a byte
// choose an entry of the fixture, the others how many of its sources to keep.
func composed(t testing.TB, shape []byte) map[string]any {
	t.Helper()
	var root map[string]any
	copyOf(t, &root)
	var apps []any
	for _, b := range shape {
		var fresh map[string]any // no entry shares memory with another
		copyOf(t, &fresh)
		a := app(fresh, int(b&0x0f)%entryCount)
		if src, _ := a["src"].([]any); int(b>>4) < len(src) {
			a["src"] = src[:b>>4]
			if b>>4 == 0 {
				delete(a, "src")
			}
		}
		apps = append(apps, a)
	}
	root["apps"] = apps
	return root
}

// pick selects from the entries, using the bytes in turn: an odd byte selects
// the whole entry, and otherwise the next bits select its sources.
func pick(root map[string]any, picks []byte) ncprefs.Selection {
	var sel ncprefs.Selection
	for i := range root["apps"].([]any) {
		p := picks[i%len(picks)]
		if p&1 == 1 {
			sel.Entries = append(sel.Entries, i)
			continue
		}
		src, _ := app(root, i)["src"].([]any)
		for j := range src {
			if p>>(j+1)&1 == 1 {
				sel.Sources = append(sel.Sources, ncprefs.SourceRef{Entry: i, Source: j})
			}
		}
	}
	return sel
}

// reduced deletes a selection of pick from raw values, from the last to the
// first so that the positions stay right. It is written without looking at how
// Remove works, to be compared with it.
func reduced(root map[string]any, sel ncprefs.Selection) map[string]any {
	for _, ref := range slices.Backward(sel.Sources) {
		a := app(root, ref.Entry)
		src := slices.Delete(a["src"].([]any), ref.Source, ref.Source+1)
		a["src"] = src
		if len(src) == 0 {
			delete(a, "src")
		}
	}
	apps := root["apps"].([]any)
	for _, i := range slices.Backward(sel.Entries) {
		apps = slices.Delete(apps, i, i+1)
	}
	root["apps"] = apps
	return root
}

func document(t testing.TB, root map[string]any) *ncprefs.Document {
	t.Helper()
	data, err := plist.Marshal(root, plist.BinaryFormat)
	if err != nil {
		t.Fatal(err)
	}
	return mustParse(t, data)
}

func raw(t testing.TB, d *ncprefs.Document) map[string]any {
	t.Helper()
	data, err := d.Binary()
	if err != nil {
		t.Fatal(err)
	}
	var root map[string]any
	if _, err := plist.Unmarshal(data, &root); err != nil {
		t.Fatal(err)
	}
	return root
}
