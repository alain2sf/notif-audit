package view

import (
	"strconv"
	"strings"
	"unicode"

	"github.com/alain2sf/notif-audit/internal/audit"
)

var labels = map[audit.Status]string{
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

// Label names a status for a person.
func Label(s audit.Status) string { return labels[s] }

// Title names an item for a person. It is safe to print.
func Title(item audit.Item) string {
	t := item.Name
	if item.ID == "" {
		t = strings.TrimSpace(t + " " + noID)
	} else if item.ID != item.Name {
		t += " (" + item.ID + ")"
	}
	return Printable(t)
}

const noID = "(no bundle id)"

// BundleID returns the id, or words for an empty one. It is safe to print.
func BundleID(id string) string {
	if id == "" {
		return noID
	}
	return Printable(id)
}

// RemovalParts lists what a removal deletes, such as "1 database app".
func RemovalParts(rm audit.Removal) []string {
	var parts []string
	add := func(n int, what string) {
		if n > 0 {
			parts = append(parts, Plural(n, what))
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

// Plural puts a number before a word, in the plural if needed.
func Plural(n int, what string) string {
	if n != 1 {
		if stem, ok := strings.CutSuffix(what, "y"); ok {
			what = stem + "ies"
		} else {
			what += "s"
		}
	}
	return strconv.Itoa(n) + " " + what
}

// Printable escapes the characters that could change how a terminal shows the
// text, such as control codes, line breaks and text direction marks. Names and
// paths in the stores are chosen by other programs.
func Printable(s string) string {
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
