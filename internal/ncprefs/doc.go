// Package ncprefs reads the com.apple.ncprefs preferences domain, where macOS
// keeps one entry per application that may post notifications, and plans
// removals from it.
//
// The format is undocumented, so the package fails closed. Parse accepts any
// property list, and Document.Entries reads what a report needs. Removal is a
// method of Verified only, and the only way to get a Verified is Verify, which
// checks every key and type against the layout recorded for that macOS build.
//
// Writing needs a Verified too, replaces nothing but the entries, and must be
// checked by the caller by loading the domain again.
package ncprefs
