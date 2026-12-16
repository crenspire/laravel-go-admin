package admin

import "go.laravel.com/str"

// Filter narrows a resource's index page to the rows whose column equals the
// value the user picks. Build filters with [SelectFilter] and
// [BooleanFilter]. The chosen value travels in the query string as
// filter[<column>].
type Filter struct {
	column  string
	label   string
	boolean bool
	options []Option
}

// SelectFilter filters by one of options.
//
//	admin.SelectFilter("status", admin.Choices("draft", "published")...)
func SelectFilter(column string, options ...Option) Filter {
	return Filter{column: column, label: str.Headline(column), options: options}
}

// BooleanFilter filters a bool column by Yes or No.
func BooleanFilter(column string) Filter {
	return Filter{
		column:  column,
		label:   str.Headline(column),
		boolean: true,
		options: []Option{{Value: "1", Label: "Yes"}, {Value: "0", Label: "No"}},
	}
}

// Label sets the filter's label. It is the column's name as a headline
// unless set.
func (f Filter) Label(label string) Filter {
	f.label = label

	return f
}

func (f Filter) param() string {
	return "filter[" + f.column + "]"
}
