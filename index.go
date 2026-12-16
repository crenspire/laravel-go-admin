package admin

import (
	"fmt"
	"net/url"
	"reflect"
	"strings"

	"go.laravel.com/model"
	"go.laravel.com/web"
)

// index answers GET /admin/{resource}: the table of records, with search,
// filters, sorting, and pagination from the query string.
func (c *compiled[M]) index(a *Admin, r *web.Request) *web.Response {
	if err := c.authorize(r, ActionView, nil); err != nil {
		return web.Fail(err)
	}
	query := r.URL.Query()
	q := c.query()

	search := strings.TrimSpace(query.Get("search"))
	if search != "" && len(c.search) > 0 {
		q = q.WhereGroup(func(g *model.Builder[M]) *model.Builder[M] {
			g = g.WhereLike(c.search[0], "%"+search+"%", false)
			for _, name := range c.search[1:] {
				g = g.OrWhereGroup(func(or *model.Builder[M]) *model.Builder[M] {
					return or.WhereLike(name, "%"+search+"%", false)
				})
			}
			return g
		})
	}

	filters := make([]FilterView, len(c.filters))
	for i, f := range c.filters {
		chosen := query.Get(f.param())
		if chosen != "" {
			value, err := convertText(chosen, f.col.typ)
			if err != nil {
				chosen = ""
			} else {
				q = q.WhereEq(f.col.name, value)
			}
		}
		view := FilterView{Param: f.param(), Label: f.label}
		for _, o := range f.options {
			value := fmt.Sprint(o.Value)
			view.Options = append(view.Options, OptionView{Value: value, Label: o.Label, Selected: chosen != "" && value == chosen})
		}
		filters[i] = view
	}

	sort, desc := c.sort, c.desc
	if requested := query.Get("sort"); requested != "" && c.sortable(requested) {
		sort, desc = requested, query.Get("direction") == "desc"
	}
	if desc {
		q = q.OrderByDesc(sort)
	} else {
		q = q.OrderBy(sort)
	}
	if sort != c.schema.key.name {
		q = q.OrderBy(c.schema.key.name)
	}

	paginator, err := q.Paginate(r, r.Page(c.perPage))
	if err != nil {
		return web.Fail(err)
	}
	paginator = paginator.WithQueryString()
	items := paginator.Items()

	labels := make(map[string]map[string]string)
	for _, col := range c.columns {
		if col.field == nil || col.field.rel == nil || col.Format != nil {
			continue
		}
		var keys []any
		for i := range items {
			if key := col.field.col.value(reflect.ValueOf(&items[i]).Elem()); key != nil {
				keys = append(keys, key)
			}
		}
		if labels[col.Name], err = col.field.rel.labels(r, keys); err != nil {
			return web.Fail(err)
		}
	}

	rows := make([]Row, len(items))
	for i := range items {
		v := reflect.ValueOf(&items[i]).Elem()
		key := c.key(v)
		row := Row{
			Key:       key,
			EditURL:   c.info.IndexURL + "/" + url.PathEscape(key) + "/edit",
			DeleteURL: c.info.IndexURL + "/" + url.PathEscape(key) + "/delete",
		}
		if row.CanUpdate, err = c.can(r, ActionUpdate, &items[i]); err != nil {
			return web.Fail(err)
		}
		if row.CanDelete, err = c.can(r, ActionDelete, &items[i]); err != nil {
			return web.Fail(err)
		}
		for _, col := range c.columns {
			row.Cells = append(row.Cells, c.cell(col, v, labels[col.Name]))
		}
		rows[i] = row
	}

	headers := make([]Header, len(c.columns))
	for i, col := range c.columns {
		h := Header{Label: col.Label, Sortable: col.Sortable, Sorted: col.Name == sort, Descending: col.Name == sort && desc}
		if col.Sortable {
			values := url.Values{}
			for k, v := range query {
				values[k] = v
			}
			values.Set("sort", col.Name)
			values.Set("direction", "asc")
			if h.Sorted && !desc {
				values.Set("direction", "desc")
			}
			values.Del("page")
			h.SortURL = c.info.IndexURL + "?" + values.Encode()
		}
		headers[i] = h
	}

	layout, err := a.layout(r, c.info.Label, c.info.Slug)
	if err != nil {
		return web.Fail(err)
	}
	canCreate, err := c.can(r, ActionCreate, nil)
	if err != nil {
		return web.Fail(err)
	}

	page := IndexPage{
		Layout:     layout,
		Resource:   c.info,
		Search:     search,
		Searchable: len(c.search) > 0,
		Filters:    filters,
		Headers:    headers,
		Rows:       rows,
		Links:      paginator.Links(),
		Paginated:  paginator.LastPage() > 1,
		Total:      paginator.Total(),
		CanCreate:  canCreate,
		CreateURL:  c.info.IndexURL + "/create",
		ResetURL:   c.info.IndexURL,
	}
	if query.Get("sort") != "" {
		page.Sort = sort
		page.Direction = "asc"
		if desc {
			page.Direction = "desc"
		}
	}
	if len(rows) > 0 {
		page.From = (paginator.CurrentPage()-1)*paginator.PerPage() + 1
		page.To = page.From + len(rows) - 1
	}

	return web.View("admin::index", page)
}

// sortable reports whether the user may sort by the column.
func (c *compiled[M]) sortable(name string) bool {
	if name == c.sort {
		return true
	}
	for _, col := range c.columns {
		if col.Name == name && col.Sortable {
			return true
		}
	}

	return false
}

// cell formats a record's value for an index column.
func (c *compiled[M]) cell(col compiledColumn, v reflect.Value, labels map[string]string) string {
	s := c.schema.columns[col.Name]
	value := s.value(v)
	switch {
	case col.Format != nil:
		return col.Format(value)
	case value == nil:
		return ""
	case col.field != nil && col.field.rel != nil:
		if label, ok := labels[fmt.Sprint(value)]; ok {
			return label
		}
	case col.field != nil && col.field.kind == kindSelect:
		if label, ok := optionLabel(col.field.options, value); ok {
			return label
		}
	case col.field != nil && col.field.kind == kindPassword:
		return "••••••"
	}

	return display(value)
}
