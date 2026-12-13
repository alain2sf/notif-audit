package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/alain2sf/notif-audit/internal/audit"
	"github.com/alain2sf/notif-audit/internal/view"
)

// writeJSON prints the complete report for other programs.
func writeJSON(w io.Writer, r *audit.Report) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(view.NewReport(r, Version))
}

// writeText prints the report for a person: the items that need attention, or
// all of them. Everything read from the stores goes through view.Printable.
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
			fmt.Fprintf(&b, "== %s\n\n", view.Label(item.Status))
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
			fmt.Fprintf(&b, "  %-12s %d\n", view.Label(s), counts[s])
		}
	}
	b.WriteString("\n")
	for _, warning := range r.Warnings {
		fmt.Fprintf(&b, "Warning: %s\n", view.Printable(warning))
	}
	if len(r.ReadOnly) == 0 {
		fmt.Fprintf(&b, "Formats verified for macOS build %s.\n", view.Printable(r.Build))
	}
	for _, reason := range r.ReadOnly {
		fmt.Fprintf(&b, "Read-only: %s\n", view.Printable(reason))
	}
	if counts[audit.StatusMissing] > 0 {
		b.WriteString("Apps on a disk that is not connected can look missing: connect it and run this again.\n")
	}
	fmt.Fprintf(&b, "%s could be removed. Nothing was changed.\n", view.Plural(removable, "item"))
	_, err := w.Write(b.Bytes())
	return err
}

func writeStore(b *bytes.Buffer, name string, s audit.Store, unit string) {
	if s.Err != nil {
		fmt.Fprintf(b, "  %-12s could not be read: %s\n", name, view.Printable(s.Err.Error()))
		return
	}
	fmt.Fprintf(b, "  %-12s %d %s\n", name, s.Count, unit)
}

func writeItem(b *bytes.Buffer, item audit.Item) {
	fmt.Fprintf(b, "  %s\n      %s\n", view.Title(item), view.Printable(item.Reason))
	if parts := view.RemovalParts(item.Removal); len(parts) > 0 {
		fmt.Fprintf(b, "      Removal would delete: %s.\n", strings.Join(parts, ", "))
	}
	b.WriteString("\n")
}
