package main

import (
	"bytes"
	"fmt"
	"io"
	"strconv"
	"strings"
	"unicode"

	"github.com/alain2sf/notif-audit/internal/audit"
)

var headings = map[audit.Status]string{
	audit.StatusMissing:     "Missing app",
	audit.StatusStaleSource: "Stale source",
	audit.StatusBroken:      "Broken entry",
	audit.StatusUnknown:     "Unknown",
	audit.StatusMoved:       "Moved",
	audit.StatusHelper:      "Helper",
	audit.StatusPhone:       "iPhone app",
	audit.StatusSystem:      "System",
	audit.StatusOK:          "OK",
}

// writeText prints the report for a person: the items that need attention, or
// all of them. Everything read from the stores goes through printable.
func writeText(w io.Writer, r *audit.Report, all bool) error {
	var b bytes.Buffer
	counts := make(map[audit.Status]int)
	removable := 0
	for _, item := range r.Items {
		counts[item.Status]++
		if !item.Removal.Empty() {
			removable++
		}
		if !all && !item.Status.NeedsAttention() {
			continue
		}
		if counts[item.Status] == 1 { // items are ordered by status
			fmt.Fprintf(&b, "== %s\n\n", headings[item.Status])
		}
		writeItem(&b, item)
	}

	b.WriteString("== Summary\n\n")
	writeStore(&b, "Preferences", r.Preferences, "entries")
	writeStore(&b, "Database", r.Database, "apps")
	if r.Database.Err != nil {
		b.WriteString("               The terminal needs Full Disk Access (System Settings > Privacy & Security).\n")
	}
	for _, s := range audit.Statuses {
		if counts[s] > 0 {
			fmt.Fprintf(&b, "  %-12s %d\n", headings[s], counts[s])
		}
	}
	b.WriteString("\n")
	for _, warning := range r.Warnings {
		fmt.Fprintf(&b, "Warning: %s\n", printable(warning))
	}
	if len(r.ReadOnly) == 0 {
		fmt.Fprintf(&b, "Formats verified for macOS build %s.\n", printable(r.Build))
	}
	for _, reason := range r.ReadOnly {
		fmt.Fprintf(&b, "Read-only: %s\n", printable(reason))
	}
	if counts[audit.StatusMissing] > 0 {
		b.WriteString("Apps on a disk that is not connected can look missing: connect it and run this again.\n")
	}
	fmt.Fprintf(&b, "%s could be removed. Nothing was changed.\n", plural(removable, "item"))
	_, err := w.Write(b.Bytes())
	return err
}

func writeStore(b *bytes.Buffer, name string, s audit.Store, unit string) {
	if s.Err != nil {
		fmt.Fprintf(b, "  %-12s could not be read: %s\n", name, printable(s.Err.Error()))
		return
	}
	fmt.Fprintf(b, "  %-12s %d %s\n", name, s.Count, unit)
}

// title names an item for a person. It is safe to print.
func title(item audit.Item) string {
	t := item.Name
	if item.ID == "" {
		t = strings.TrimSpace(t + " (no bundle id)")
	} else if item.ID != item.Name {
		t += " (" + item.ID + ")"
	}
	return printable(t)
}

func writeItem(b *bytes.Buffer, item audit.Item) {
	fmt.Fprintf(b, "  %s\n      %s\n", title(item), printable(item.Reason))
	if parts := removalParts(item.Removal); len(parts) > 0 {
		fmt.Fprintf(b, "      Removal would delete: %s.\n", strings.Join(parts, ", "))
	}
	b.WriteString("\n")
}

func removalParts(rm audit.Removal) []string {
	var parts []string
	add := func(n int, what string) {
		if n > 0 {
			parts = append(parts, plural(n, what))
		}
	}
	add(len(rm.Preferences.Entries), "preferences entry")
	add(len(rm.Preferences.Sources), "source")
	add(len(rm.Apps), "database app")
	add(int(notifications(rm)), "stored notification")
	return parts
}

// notifications counts the stored notifications that a removal deletes.
func notifications(rm audit.Removal) int64 {
	var n int64
	for _, a := range rm.Apps {
		n += a.Records
	}
	return n
}

func plural(n int, what string) string {
	if n != 1 {
		if stem, ok := strings.CutSuffix(what, "y"); ok {
			what = stem + "ies"
		} else {
			what += "s"
		}
	}
	return strconv.Itoa(n) + " " + what
}

// printable escapes the characters that could change how a terminal shows the
// text, such as control codes, line breaks and text direction marks. Names and
// paths in the stores are chosen by other programs.
func printable(s string) string {
	var b strings.Builder
	for _, r := range s {
		if unicode.IsPrint(r) {
			b.WriteRune(r)
		} else {
			b.WriteString(strings.Trim(strconv.QuoteRuneToASCII(r), "'"))
		}
	}
	return b.String()
}
