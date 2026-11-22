// Package step is what a step works with: the Go types a sentence's placeholders
// deliver (Date, Size, Glob, Table, DocString), the rules that give a value to a
// parameter (Convert, Value), the table reader (Table.Read), and the data of the run so
// far that Sauron and its plugins share: the GitRef the repository recorded, the
// Workflow the engine started or found, and the Values the steps set.
//
// How a sentence is written is the business of the expression subpackage, which builds
// on this one.
package step
