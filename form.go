package admin

import (
	"context"
	"fmt"
	"net/url"
	"reflect"

	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"
)

// create answers GET /admin/{resource}/create with the empty form.
func (c *compiled[M]) create(a *Admin, r *web.Request) *web.Response {
	if err := c.authorize(r, ActionCreate, nil); err != nil {
		return web.Fail(err)
	}

	return c.form(a, r, nil)
}

// store answers POST /admin/{resource}: it validates the form and creates
// the record.
func (c *compiled[M]) store(a *Admin, r *web.Request) *web.Response {
	if err := c.authorize(r, ActionCreate, nil); err != nil {
		return web.Fail(err)
	}
	form, err := c.validate(r, nil, true)
	if err != nil {
		return web.Fail(err)
	}

	var record M
	if err := c.fill(r, form, reflect.ValueOf(&record).Elem(), true); err != nil {
		return web.Fail(err)
	}
	if c.res.Saving != nil {
		if err := c.res.Saving(r, &record, true); err != nil {
			return web.Fail(err)
		}
	}
	if err := model.Create(r, &record); err != nil {
		return web.Fail(err)
	}

	return web.Redirect(c.info.IndexURL).With(FlashKey, c.info.SingularLabel+" created.")
}

// edit answers GET /admin/{resource}/{id}/edit with the record's form.
func (c *compiled[M]) edit(a *Admin, r *web.Request) *web.Response {
	record, err := c.find(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := c.authorize(r, ActionUpdate, &record); err != nil {
		return web.Fail(err)
	}

	return c.form(a, r, &record)
}

// update answers PUT /admin/{resource}/{id}: it validates the form and
// writes the columns that changed.
func (c *compiled[M]) update(a *Admin, r *web.Request) *web.Response {
	record, err := c.find(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := c.authorize(r, ActionUpdate, &record); err != nil {
		return web.Fail(err)
	}
	form, err := c.validate(r, &record, false)
	if err != nil {
		return web.Fail(err)
	}

	changed := record
	next := reflect.ValueOf(&changed).Elem()
	if err := c.fill(r, form, next, false); err != nil {
		return web.Fail(err)
	}
	if c.res.Saving != nil {
		if err := c.res.Saving(r, &changed, false); err != nil {
			return web.Fail(err)
		}
	}

	current := reflect.ValueOf(&record).Elem()
	values := db.Values{}
	for name, col := range c.schema.columns {
		if name == c.schema.key.name {
			continue
		}
		if after := col.raw(next); !reflect.DeepEqual(col.raw(current), after) {
			values[name] = after
		}
	}
	if len(values) > 0 {
		if err := model.Update(r, &record, values); err != nil {
			return web.Fail(err)
		}
	}

	return web.Redirect(c.info.IndexURL).With(FlashKey, c.info.SingularLabel+" updated.")
}

// form renders admin::form for a new record (nil) or an existing one.
func (c *compiled[M]) form(a *Admin, r *web.Request, record *M) *web.Response {
	creating := record == nil
	title := "Create " + c.info.SingularLabel
	page := FormPage{
		Resource:  c.info,
		Creating:  creating,
		Action:    c.info.IndexURL,
		Method:    "POST",
		CancelURL: c.info.IndexURL,
	}
	var v reflect.Value
	if !creating {
		v = reflect.ValueOf(record).Elem()
		title = "Edit " + c.recordTitle(v)
		page.Action = c.info.IndexURL + "/" + url.PathEscape(c.key(v))
		page.Method = "PUT"
	}

	for _, f := range c.fields {
		if !f.shownOn(creating) {
			continue
		}
		value := f.def
		if !creating {
			value = f.col.value(v)
		}
		view, err := c.fieldView(r, f, value, creating)
		if err != nil {
			return web.Fail(err)
		}
		page.Fields = append(page.Fields, view)
	}

	layout, err := a.layout(r, title, c.info.Slug)
	if err != nil {
		return web.Fail(err)
	}
	page.Layout = layout

	return web.View("admin::form", page)
}

// fieldView describes a field's input, showing value.
func (c *compiled[M]) fieldView(ctx context.Context, f compiledField, value any, creating bool) (FieldView, error) {
	value = deref(value)
	view := FieldView{
		Name:        f.col.name,
		Label:       f.label,
		Type:        inputs[f.kind],
		Required:    f.required && (creating || f.kind != kindPassword),
		Help:        f.help,
		Placeholder: f.placeholder,
	}

	options := f.options
	switch f.kind {
	case kindBoolean:
		view.Checked, _ = value.(bool)
		return view, nil
	case kindPassword:
		return view, nil
	case kindNumber:
		view.Step = "1"
		if k := base(f.col.typ).Kind(); k == reflect.Float32 || k == reflect.Float64 {
			view.Step = "any"
		}
	case kindBelongsTo:
		var err error
		if options, err = f.rel.options(ctx); err != nil {
			return FieldView{}, err
		}
	}

	view.Value = inputValue(f.kind, value)
	for _, o := range options {
		option := fmt.Sprint(o.Value)
		view.Options = append(view.Options, OptionView{Value: option, Label: o.Label, Selected: value != nil && option == view.Value})
	}

	return view, nil
}

// validate binds the request into a form struct built from the fields shown
// on the form, and checks each field's rules. It returns the struct.
func (c *compiled[M]) validate(r *web.Request, record *M, creating bool) (reflect.Value, error) {
	form := reflect.New(c.formType)
	specs := make([]validation.FieldRules, 0, len(c.fields))
	for _, f := range c.fields {
		if !f.shownOn(creating) {
			continue
		}
		spec, err := fieldRules(form.Elem().Field(f.index).Addr().Interface(), c.rules(f, record, creating))
		if err != nil {
			return reflect.Value{}, err
		}
		specs = append(specs, spec.Label(f.label))
	}
	if err := r.ValidateInto(form.Interface(), specs...); err != nil {
		return reflect.Value{}, err
	}

	return form.Elem(), nil
}

// rules returns a field's rules on the create or the edit form.
func (c *compiled[M]) rules(f compiledField, record *M, creating bool) []validation.Rule {
	var rules []validation.Rule
	if f.required && (creating || f.kind != kindPassword) {
		rules = append(rules, rule.Required)
	}
	switch f.kind {
	case kindEmail:
		rules = append(rules, rule.Email)
	case kindSelect:
		rules = append(rules, oneOf(f.options))
	case kindDate:
		rules = append(rules, rule.Date)
	case kindDateTime:
		rules = append(rules, rule.DateFormat(datetimeLayout, secondsLayout))
	case kindBelongsTo:
		rules = append(rules, f.rel.exists)
	}
	if f.unique {
		rules = append(rules, model.Unique[M](f.col.name).Ignore(record))
	}
	rules = append(rules, f.rules...)
	if creating {
		return append(rules, f.creationRules...)
	}

	return append(rules, f.updateRules...)
}

// fieldRules attaches rules to a field of the form struct, whose type is
// one of those formType returns.
func fieldRules(ptr any, rules []validation.Rule) (rule.FieldRules, error) {
	switch p := ptr.(type) {
	case **string:
		return rule.Field(p, rules...), nil
	case **int64:
		return rule.Field(p, rules...), nil
	case **float64:
		return rule.Field(p, rules...), nil
	case *bool:
		return rule.Field(p, rules...), nil
	}

	return rule.FieldRules{}, fmt.Errorf("admin: a form field can't be a %T", ptr)
}

// fill copies the validated form into the record v.
func (c *compiled[M]) fill(ctx context.Context, form, v reflect.Value, creating bool) error {
	for _, f := range c.fields {
		if !f.shownOn(creating) {
			continue
		}
		var input any
		if in := form.Field(f.index); in.Kind() == reflect.Pointer {
			if !in.IsNil() {
				input = in.Elem().Interface()
			}
		} else {
			input = in.Interface()
		}

		if f.kind == kindPassword {
			if input == nil {
				continue
			}
			hashed, err := hash.Make(ctx, input.(string))
			if err != nil {
				return err
			}
			input = hashed
		}

		value, err := convert(f.kind, input, f.col.typ)
		if err != nil {
			return &web.InputError{Fields: validation.Errors{{
				Field:    f.col.name,
				Messages: []string{fmt.Sprintf("The %s field %s.", f.label, err)},
			}}}
		}
		f.col.field(v).Set(value)
	}

	return nil
}
