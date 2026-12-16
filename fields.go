package admin

import (
	"context"
	"fmt"
	"reflect"
	"strings"

	"go.laravel.com/model"
	"go.laravel.com/str"
	"go.laravel.com/validation"
)

// kind is what a field edits, which decides its input and how its value is
// bound and stored.
type kind int

const (
	kindText kind = iota
	kindTextarea
	kindNumber
	kindEmail
	kindPassword
	kindSelect
	kindBoolean
	kindDate
	kindDateTime
	kindBelongsTo
)

// inputs names the HTML input type of each kind; views switch on it.
var inputs = map[kind]string{
	kindText:      "text",
	kindTextarea:  "textarea",
	kindNumber:    "number",
	kindEmail:     "email",
	kindPassword:  "password",
	kindSelect:    "select",
	kindBoolean:   "checkbox",
	kindDate:      "date",
	kindDateTime:  "datetime-local",
	kindBelongsTo: "select",
}

// RelationOptionsLimit caps how many related records a belongs-to select
// lists. Records past the limit can't be picked from the form.
const RelationOptionsLimit = 1000

// Option is one choice of a select field or a select filter. Value is
// compared with the column's value as text, so 3 matches "3".
type Option struct {
	Value any
	Label string
}

// Choices returns an option for each value, labelled with the value as a
// headline ("in_review" becomes "In Review"):
//
//	admin.Select("status", admin.Choices("draft", "published")...)
func Choices(values ...string) []Option {
	options := make([]Option, len(values))
	for i, v := range values {
		options[i] = Option{Value: v, Label: str.Headline(v)}
	}

	return options
}

// Field is one input of a resource's create and edit forms. Build fields with
// [Text], [Textarea], [Number], [Email], [Password], [Select], [Boolean],
// [Date], [DateTime], and [BelongsTo], then chain the methods that change
// them. Each method returns a changed copy.
type Field struct {
	column        string
	label         string
	kind          kind
	rules         []validation.Rule
	creationRules []validation.Rule
	updateRules   []validation.Rule
	required      bool
	unique        bool
	options       []Option
	help          string
	placeholder   string
	def           any
	hideOnCreate  bool
	hideOnUpdate  bool
	relation      func() (*relation, error)
}

// relation loads the records a belongs-to field links to.
type relation struct {
	options func(ctx context.Context) ([]Option, error)
	labels  func(ctx context.Context, keys []any) (map[string]string, error)
	exists  validation.Rule
}

func newField(column string, k kind) Field {
	return Field{column: column, kind: k, label: str.Headline(column)}
}

// Text is a single-line text input for a string column.
func Text(column string) Field { return newField(column, kindText) }

// Textarea is a multi-line text input for a string column.
func Textarea(column string) Field { return newField(column, kindTextarea) }

// Number is a number input for an integer or floating-point column. The
// column's Go type decides whether decimals are accepted.
func Number(column string) Field { return newField(column, kindNumber) }

// Email is an email input. It adds rule.Email to the field's rules.
func Email(column string) Field { return newField(column, kindEmail) }

// Password is a password input for a string column. The panel hashes what
// the user types with hash.Make before storing it, never shows the stored
// value, and on the edit form keeps the current password when the input is
// left blank. Use CreationRules(rule.Required) to require one for new
// records.
func Password(column string) Field { return newField(column, kindPassword) }

// Select is a select menu of fixed options. The panel rejects a value that
// isn't one of the options, and the index table shows an option's label in
// place of its value.
func Select(column string, options ...Option) Field {
	f := newField(column, kindSelect)
	f.options = options

	return f
}

// Boolean is a checkbox for a bool column.
func Boolean(column string) Field { return newField(column, kindBoolean) }

// Date is a date input for a time.Time or date.Date column. Dates are read
// as midnight UTC.
func Date(column string) Field { return newField(column, kindDate) }

// DateTime is a datetime-local input for a time.Time column. Times are read
// and shown in UTC.
func DateTime(column string) Field { return newField(column, kindDateTime) }

// BelongsTo is a select menu of the records of model R, for a foreign key
// column such as user_id. Each option shows R's title column (such as
// "name"), and the panel checks that the chosen record exists. The index
// table shows the related record's title in place of the key.
//
//	admin.BelongsTo[models.User]("user_id", "name")
//
// The menu lists at most [RelationOptionsLimit] records, ordered by title.
func BelongsTo[R any](column, title string) Field {
	f := newField(column, kindBelongsTo)
	f.label = str.Headline(strings.TrimSuffix(column, "_id"))
	f.relation = func() (*relation, error) {
		s, err := schemaFor(reflect.TypeFor[R]())
		if err != nil {
			return nil, err
		}
		titleColumn, err := s.column(title)
		if err != nil {
			return nil, err
		}
		label := func(row reflect.Value) string {
			if text := display(titleColumn.value(row)); text != "" {
				return text
			}
			return fmt.Sprint(s.key.value(row))
		}

		return &relation{
			options: func(ctx context.Context) ([]Option, error) {
				rows, err := model.Query[R]().OrderBy(title).Limit(RelationOptionsLimit).Get(ctx)
				if err != nil {
					return nil, err
				}
				options := make([]Option, len(rows))
				for i := range rows {
					row := reflect.ValueOf(&rows[i]).Elem()
					options[i] = Option{Value: s.key.value(row), Label: label(row)}
				}
				return options, nil
			},
			labels: func(ctx context.Context, keys []any) (map[string]string, error) {
				labels := map[string]string{}
				if len(keys) == 0 {
					return labels, nil
				}
				rows, err := model.Query[R]().WhereIn(s.key.name, keys).Get(ctx)
				if err != nil {
					return nil, err
				}
				for i := range rows {
					row := reflect.ValueOf(&rows[i]).Elem()
					labels[fmt.Sprint(s.key.value(row))] = label(row)
				}
				return labels, nil
			},
			exists: model.Exists[R](s.key.name),
		}, nil
	}

	return f
}

// Label sets the text shown beside the input and in validation messages.
// It is the column's name as a headline unless set.
func (f Field) Label(label string) Field {
	f.label = label

	return f
}

// Rules adds validation rules that run on both the create and the edit form,
// such as rule.Max(255). The panel adds the rules that a field's kind needs
// (rule.Email for Email, the options for Select, and so on) by itself.
func (f Field) Rules(rules ...validation.Rule) Field {
	f.rules = append(append([]validation.Rule(nil), f.rules...), rules...)

	return f
}

// CreationRules adds validation rules that run only on the create form.
func (f Field) CreationRules(rules ...validation.Rule) Field {
	f.creationRules = append(append([]validation.Rule(nil), f.creationRules...), rules...)

	return f
}

// UpdateRules adds validation rules that run only on the edit form.
func (f Field) UpdateRules(rules ...validation.Rule) Field {
	f.updateRules = append(append([]validation.Rule(nil), f.updateRules...), rules...)

	return f
}

// Required makes the field required on both forms, and marks the input as
// required. For a Password field, it requires a password only on the create
// form, since a blank password on the edit form keeps the current one.
func (f Field) Required() Field {
	f.required = true

	return f
}

// Unique checks that no other record of the resource has the same value in
// the column, ignoring the record being edited.
func (f Field) Unique() Field {
	f.unique = true

	return f
}

// Help sets a hint shown below the input.
func (f Field) Help(text string) Field {
	f.help = text

	return f
}

// Placeholder sets the input's placeholder text.
func (f Field) Placeholder(text string) Field {
	f.placeholder = text

	return f
}

// Default sets the value the create form starts with.
func (f Field) Default(value any) Field {
	f.def = value

	return f
}

// HideOnCreate leaves the field off the create form.
func (f Field) HideOnCreate() Field {
	f.hideOnCreate = true

	return f
}

// HideOnUpdate leaves the field off the edit form, so a record's value can't
// change after it is created.
func (f Field) HideOnUpdate() Field {
	f.hideOnUpdate = true

	return f
}

// Column returns the database column the field edits.
func (f Field) Column() string {
	return f.column
}

func (f Field) shownOn(creating bool) bool {
	if creating {
		return !f.hideOnCreate
	}

	return !f.hideOnUpdate
}

// optionLabel returns the label of the option whose value displays as value.
func optionLabel(options []Option, value any) (string, bool) {
	text := fmt.Sprint(value)
	for _, o := range options {
		if fmt.Sprint(o.Value) == text {
			return o.Label, true
		}
	}

	return "", false
}

// oneOf is the rule of select fields: the value must be one of the options.
type oneOf []Option

// Validate implements validation.Rule.
func (o oneOf) Validate(_ context.Context, f validation.Field) error {
	if _, ok := optionLabel(o, deref(f.Value)); !ok {
		return &validation.Failure{Rule: "in"}
	}

	return nil
}
