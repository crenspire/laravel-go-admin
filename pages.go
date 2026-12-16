package admin

import "go.laravel.com/pagination"

// The types in this file are the data each admin view receives. If you
// override a view by placing a copy in resources/views/vendor/admin/, read
// these fields. Every page embeds [Layout], which admin::layout reads.

// Layout is what the panel's layout needs on every page.
type Layout struct {
	// Title is the panel's title, from Config.Title.
	Title string
	// PageTitle is the title of the current page.
	PageTitle string
	// HomeURL links to the dashboard.
	HomeURL string
	// Navigation lists the resources the user may view.
	Navigation []NavItem
}

// NavItem is one link of the navigation.
type NavItem struct {
	Label  string
	URL    string
	Active bool
}

// ResourceInfo names a resource.
type ResourceInfo struct {
	// Slug is the resource's URL segment, such as posts.
	Slug string
	// Label is its plural label, such as Posts.
	Label string
	// SingularLabel is its singular label, such as Post.
	SingularLabel string
	// IndexURL links to the resource's index page.
	IndexURL string
}

// DashboardPage is the data of admin::dashboard.
type DashboardPage struct {
	Layout
	Cards []Card
}

// Card is one resource on the dashboard.
type Card struct {
	Label string
	Count int
	URL   string
}

// IndexPage is the data of admin::index.
type IndexPage struct {
	Layout
	Resource ResourceInfo
	// Search is the current search text, and Searchable reports whether
	// the resource has searchable columns.
	Search     string
	Searchable bool
	// Filters are the resource's filters with the current choices.
	Filters []FilterView
	// Sort and Direction are the current sort, for hidden inputs that keep
	// it when the search form is submitted.
	Sort      string
	Direction string
	Headers   []Header
	Rows      []Row
	// Links are the pagination links, as pagination.Paginator.Links
	// returns them, and Paginated reports whether there is more than one
	// page.
	Links     []pagination.Link
	Paginated bool
	// From and To are the positions of the first and last row on the page,
	// and Total counts every matching row.
	From, To, Total int
	CanCreate       bool
	CreateURL       string
	// ResetURL links to the index page without search, filters, or sort.
	ResetURL string
}

// FilterView is a filter on the index page.
type FilterView struct {
	// Param is the query string parameter, such as filter[status].
	Param   string
	Label   string
	Options []OptionView
}

// OptionView is an option of a select input or a filter.
type OptionView struct {
	Value    string
	Label    string
	Selected bool
}

// Header is a heading of the index table.
type Header struct {
	Label    string
	Sortable bool
	// SortURL sorts by the column, ascending, or descending if the table
	// is already sorted ascending by it.
	SortURL    string
	Sorted     bool
	Descending bool
}

// Row is one record in the index table.
type Row struct {
	Key       string
	Cells     []string
	EditURL   string
	DeleteURL string
	CanUpdate bool
	CanDelete bool
}

// FormPage is the data of admin::form, which serves both the create and the
// edit form.
type FormPage struct {
	Layout
	Resource ResourceInfo
	Creating bool
	// Action is the URL the form submits to, and Method is POST or PUT, for
	// methodField.
	Action    string
	Method    string
	CancelURL string
	Fields    []FieldView
}

// FieldView is one input of a form.
type FieldView struct {
	// Name is the input's name: the database column.
	Name  string
	Label string
	// Type is the input type: text, textarea, number, email, password,
	// select, checkbox, date, or datetime-local.
	Type string
	// Value is the current value as the input shows it. Views pass it to
	// old as the fallback, so the input shows what the user typed after a
	// failed submission.
	Value string
	// Checked is the current state of a checkbox.
	Checked     bool
	Options     []OptionView
	Step        string
	Required    bool
	Help        string
	Placeholder string
}

// DeletePage is the data of admin::delete, the page that confirms a delete.
type DeletePage struct {
	Layout
	Resource ResourceInfo
	// RecordTitle names the record about to be deleted.
	RecordTitle string
	Action      string
	CancelURL   string
}
