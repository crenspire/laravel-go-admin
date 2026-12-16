package admin

import (
	"fmt"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/str"
)

// Column is one column of a resource's index table.
//
//	admin.Column{Name: "title", Sortable: true, Searchable: true, Format: admin.Limit(60)}
type Column struct {
	// Name is the database column to show.
	Name string
	// Label is the column's heading. It is Name as a headline unless set.
	Label string
	// Sortable lets the user sort the table by the column.
	Sortable bool
	// Searchable includes the column in the index page's search, which
	// matches a substring of the column, ignoring case.
	Searchable bool
	// Format turns the column's value into the text the cell shows. The
	// value has its pointers followed, and is nil for NULL. Unless set,
	// times show as "Jan 2, 2006 15:04", booleans as Yes or No, select
	// fields as their option's label, and belongs-to fields as the related
	// record's title.
	Format func(value any) string
}

// DateFormat returns a Format function that shows a time.Time or date.Date
// in layout, and nothing for a zero or NULL value.
func DateFormat(layout string) func(value any) string {
	return func(value any) string {
		switch v := value.(type) {
		case time.Time:
			if v.IsZero() {
				return ""
			}
			return v.Format(layout)
		case date.Date:
			if v.IsZero() {
				return ""
			}
			return v.Format(layout)
		}

		return display(value)
	}
}

// Limit returns a Format function that shortens text to n characters,
// ending it with "...".
func Limit(n int) func(value any) string {
	return func(value any) string {
		return str.Limit(display(value), n)
	}
}

// BoolLabels returns a Format function that shows yes for true and no for
// false.
func BoolLabels(yes, no string) func(value any) string {
	return func(value any) string {
		switch v := value.(type) {
		case bool:
			if v {
				return yes
			}
			return no
		case nil:
			return ""
		}

		return fmt.Sprint(value)
	}
}

// OptionLabels returns a Format function that shows the label of the option
// whose value matches, or the value itself when none does.
func OptionLabels(options ...Option) func(value any) string {
	return func(value any) string {
		if label, ok := optionLabel(options, value); ok {
			return label
		}

		return display(value)
	}
}
