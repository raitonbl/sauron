package step

import (
	"fmt"
	"reflect"
	"time"
)

// Date is a calendar date, with no time of day or zone.
type Date struct {
	Year  int
	Month time.Month
	Day   int
}

func (d Date) String() string { return fmt.Sprintf("%04d-%02d-%02d", d.Year, d.Month, d.Day) }

// Size is a number of bytes.
type Size int64

// Table is a data table: its first row names the columns.
type Table struct {
	Header []string
	Rows   [][]string
}

// DocString is a doc string and its media type, empty when the step names none.
type DocString struct {
	Content   string
	MediaType string
}

var (
	typeOfString   = reflect.TypeFor[string]()
	typeOfInt      = reflect.TypeFor[int64]()
	typeOfFloat    = reflect.TypeFor[float64]()
	typeOfBool     = reflect.TypeFor[bool]()
	typeOfDuration = reflect.TypeFor[time.Duration]()
	typeOfTime     = reflect.TypeFor[time.Time]()
	typeOfDate     = reflect.TypeFor[Date]()
	typeOfSize     = reflect.TypeFor[Size]()
)
