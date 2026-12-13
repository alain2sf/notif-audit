// Package view turns a report into what people and other programs see: words,
// safe text and the JSON form. The command line and the application share it.
//
// Its types are separate from those of the packages it reads from, so that
// those can change without changing the JSON output.
package view
