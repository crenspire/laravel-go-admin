package admin

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/model"
	"go.laravel.com/str"
	"go.laravel.com/web"
)

// Action is what a user does with a resource, for [Resource.Can].
type Action string

// The actions the panel checks.
const (
	// ActionView lists the resource's records: its dashboard card, its
	// navigation link, and its index page. The record is nil.
	ActionView Action = "view"
	// ActionCreate shows the create form and stores a new record. The
	// record is nil.
	ActionCreate Action = "create"
	// ActionUpdate shows the edit form and saves a record.
	ActionUpdate Action = "update"
	// ActionDelete deletes a record.
	ActionDelete Action = "delete"
)

// Definition is a resource the panel manages. [Resource] is the only
// implementation: list resources in [Config.Resources].
type Definition interface {
	compile(cfg *Config) (handler, error)
}

// Resource describes how the panel manages the records of model M.
//
//	admin.Resource[models.Post]{
//		Columns: []admin.Column{{Name: "title", Sortable: true, Searchable: true}},
//		Fields:  []admin.Field{admin.Text("title").Required().Rules(rule.Max(255))},
//		Filters: []admin.Filter{admin.BooleanFilter("published")},
//		DefaultSort: "-created_at",
//	}
type Resource[M any] struct {
	// Slug is the resource's URL segment. It is M's name in plural kebab
	// case (blog-posts for BlogPost) unless set.
	Slug string
	// Label is the plural name shown in the navigation and headings. It is
	// M's name in plural headline case (Blog Posts) unless set.
	Label string
	// SingularLabel names one record, as in "Blog Post created.". It is
	// M's name in headline case unless set.
	SingularLabel string
	// TitleColumn names a record on the delete page. It is the first of
	// name, title, label, or email that M has, or its key, unless set.
	TitleColumn string
	// Columns are the index table's columns. Unless set, the table shows
	// the key and the title column.
	Columns []Column
	// Fields are the inputs of the create and edit forms. Only these
	// columns can be written from the panel.
	Fields []Field
	// Filters narrow the index page.
	Filters []Filter
	// DefaultSort is the column the index page sorts by until the user
	// picks one. Start it with - to sort descending. It is -<key> unless
	// set, so the newest records come first.
	DefaultSort string
	// PerPage is the number of rows on each index page. It is
	// Config.PerPage unless set.
	PerPage int
	// Query scopes every query the panel runs for the resource, such as
	// one that hides archived records. Records outside the scope can't be
	// edited or deleted from the panel either.
	Query func(q *model.Builder[M]) *model.Builder[M]
	// Can decides whether the user in ctx may perform action, on record for
	// ActionUpdate and ActionDelete. It returns nil to allow, an
	// *auth.Denial to deny, or another error for an unexpected failure.
	// Unless set, every user who passes the panel's Gate may do everything.
	// [Policy] builds one from your application's abilities.
	Can func(ctx context.Context, action Action, record *M) error
	// Saving runs before a record is created or updated, after the form's
	// values are copied into it, such as to set the author of a new post.
	// Returning an error stops the save and fails the request.
	Saving func(ctx context.Context, record *M, creating bool) error
}

// Policy checks the panel's actions with your application's abilities. A
// nil ability allows its action:
//
//	Can: admin.Policy[models.User, models.Post]{
//		Update: policies.UpdatePost,
//		Delete: policies.DeletePost,
//	}.Can,
type Policy[U, M any] struct {
	ViewAny func() auth.Ability[U]
	Create  func() auth.Ability[U]
	Update  func(record *M) auth.Ability[U]
	Delete  func(record *M) auth.Ability[U]
}

// Can checks the ability for action with auth.Authorize. It fits
// [Resource.Can].
func (p Policy[U, M]) Can(ctx context.Context, action Action, record *M) error {
	var ability auth.Ability[U]
	switch {
	case action == ActionView && p.ViewAny != nil:
		ability = p.ViewAny()
	case action == ActionCreate && p.Create != nil:
		ability = p.Create()
	case action == ActionUpdate && p.Update != nil:
		ability = p.Update(record)
	case action == ActionDelete && p.Delete != nil:
		ability = p.Delete(record)
	default:
		return nil
	}

	return auth.Authorize[U](ctx, ability)
}

// handler serves one compiled resource's pages.
type handler interface {
	meta() ResourceInfo
	allowed(ctx context.Context, action Action) (bool, error)
	count(ctx context.Context) (int, error)
	index(a *Admin, r *web.Request) *web.Response
	create(a *Admin, r *web.Request) *web.Response
	store(a *Admin, r *web.Request) *web.Response
	edit(a *Admin, r *web.Request) *web.Response
	update(a *Admin, r *web.Request) *web.Response
	confirmDelete(a *Admin, r *web.Request) *web.Response
	destroy(a *Admin, r *web.Request) *web.Response
}

// compiled is a Resource checked against its model when the application
// starts.
type compiled[M any] struct {
	res      Resource[M]
	info     ResourceInfo
	schema   *schema
	title    column
	columns  []compiledColumn
	fields   []compiledField
	filters  []compiledFilter
	search   []string
	sort     string
	desc     bool
	perPage  int
	formType reflect.Type
}

type compiledColumn struct {
	Column
	field *compiledField
}

type compiledField struct {
	Field
	col   column
	index int
	rel   *relation
}

type compiledFilter struct {
	Filter
	col column
}

func (res Resource[M]) compile(cfg *Config) (handler, error) {
	t := reflect.TypeFor[M]()
	s, err := schemaFor(t)
	if err != nil {
		return nil, fmt.Errorf("admin: Resource[%s]: %w", t, err)
	}
	c := &compiled[M]{res: res, schema: s, perPage: cmp.Or(res.PerPage, cfg.PerPage)}
	fail := func(format string, args ...any) (handler, error) {
		return nil, fmt.Errorf("admin: Resource[%s]: %s", t, fmt.Sprintf(format, args...))
	}

	slug := cmp.Or(res.Slug, str.Kebab(str.Plural(t.Name())))
	if slug == "" || strings.ContainsAny(slug, "/?#% ") {
		return fail("the slug %q can't be a URL segment: set Slug", slug)
	}
	c.info = ResourceInfo{
		Slug:          slug,
		Label:         cmp.Or(res.Label, str.Headline(str.Plural(t.Name()))),
		SingularLabel: cmp.Or(res.SingularLabel, str.Headline(t.Name())),
		IndexURL:      cfg.Path + "/" + slug,
	}

	c.title = s.key
	if res.TitleColumn != "" {
		if c.title, err = s.column(res.TitleColumn); err != nil {
			return fail("TitleColumn: %v", err)
		}
	} else {
		for _, name := range []string{"name", "title", "label", "email"} {
			if col, ok := s.columns[name]; ok {
				c.title = col
				break
			}
		}
	}

	structFields := make([]reflect.StructField, 0, len(res.Fields))
	for i, f := range res.Fields {
		col, err := s.column(f.column)
		if err != nil {
			return fail("field %q: %v", f.column, err)
		}
		if col.name == s.key.name {
			return fail("field %q is the key, which the database sets", f.column)
		}
		if slices.ContainsFunc(c.fields, func(other compiledField) bool { return other.col.name == col.name }) {
			return fail("two fields edit the column %q", f.column)
		}
		if f.kind == kindSelect && len(f.options) == 0 {
			return fail("select field %q has no options", f.column)
		}
		typ, err := formType(f.kind, col.typ)
		if err != nil {
			return fail("field %q %v", f.column, err)
		}
		cf := compiledField{Field: f, col: col, index: i}
		if f.relation != nil {
			if cf.rel, err = f.relation(); err != nil {
				return fail("field %q: %v", f.column, err)
			}
		}
		c.fields = append(c.fields, cf)
		structFields = append(structFields, reflect.StructField{
			Name: fmt.Sprintf("F%d", i),
			Type: typ,
			Tag:  reflect.StructTag(`json:"` + col.name + `"`),
		})
	}
	c.formType = reflect.StructOf(structFields)

	columns := res.Columns
	if len(columns) == 0 {
		columns = []Column{{Name: s.key.name, Label: "ID", Sortable: true}}
		if c.title.name != s.key.name {
			columns = append(columns, Column{Name: c.title.name, Sortable: true, Searchable: true})
		}
	}
	for _, col := range columns {
		if _, err := s.column(col.Name); err != nil {
			return fail("column %q: %v", col.Name, err)
		}
		cc := compiledColumn{Column: col}
		for i := range c.fields {
			if c.fields[i].col.name == col.Name {
				cc.field = &c.fields[i]
			}
		}
		if cc.Label == "" {
			cc.Label = str.Headline(col.Name)
			if cc.field != nil {
				cc.Label = cc.field.label
			}
		}
		if col.Searchable && !slices.Contains(c.search, col.Name) {
			c.search = append(c.search, col.Name)
		}
		c.columns = append(c.columns, cc)
	}

	for _, f := range res.Filters {
		col, err := s.column(f.column)
		if err != nil {
			return fail("filter %q: %v", f.column, err)
		}
		c.filters = append(c.filters, compiledFilter{Filter: f, col: col})
	}

	sort := cmp.Or(res.DefaultSort, "-"+s.key.name)
	c.sort, c.desc = strings.TrimPrefix(sort, "-"), strings.HasPrefix(sort, "-")
	if _, err := s.column(c.sort); err != nil {
		return fail("DefaultSort: %v", err)
	}

	return c, nil
}

func (c *compiled[M]) meta() ResourceInfo {
	return c.info
}

// query starts a query for the resource's records, in its scope.
func (c *compiled[M]) query() *model.Builder[M] {
	q := model.Query[M]()
	if c.res.Query != nil {
		q = c.res.Query(q)
	}

	return q
}

func (c *compiled[M]) count(ctx context.Context) (int, error) {
	return c.query().Count(ctx)
}

// authorize checks action with the resource's Can function.
func (c *compiled[M]) authorize(ctx context.Context, action Action, record *M) error {
	if c.res.Can == nil {
		return nil
	}

	return c.res.Can(ctx, action, record)
}

// can reports whether action is allowed, treating a denial as false.
func (c *compiled[M]) can(ctx context.Context, action Action, record *M) (bool, error) {
	err := c.authorize(ctx, action, record)
	if _, denied := errors.AsType[*auth.Denial](err); denied {
		return false, nil
	}

	return err == nil, err
}

func (c *compiled[M]) allowed(ctx context.Context, action Action) (bool, error) {
	return c.can(ctx, action, nil)
}

// find loads the record that the route's id names, in the resource's scope.
func (c *compiled[M]) find(r *web.Request) (M, error) {
	return c.query().Find(r, r.PathValue("id"))
}

// key returns the record's key as text.
func (c *compiled[M]) key(v reflect.Value) string {
	return fmt.Sprint(c.schema.key.value(v))
}

// recordTitle names the record for headings.
func (c *compiled[M]) recordTitle(v reflect.Value) string {
	return cmp.Or(display(c.title.value(v)), c.info.SingularLabel+" "+c.key(v))
}
