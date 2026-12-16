package admin

import (
	"encoding"
	"fmt"
	"maps"
	"math"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
)

var (
	timeType          = reflect.TypeFor[time.Time]()
	dateType          = reflect.TypeFor[date.Date]()
	textUnmarshalType = reflect.TypeFor[encoding.TextUnmarshaler]()
)

// Input layouts of the date and datetime-local inputs.
const (
	dateLayout     = time.DateOnly
	datetimeLayout = "2006-01-02T15:04"
	secondsLayout  = "2006-01-02T15:04:05"
)

// column is one database column of a model: the path to its struct field and
// the field's type.
type column struct {
	name  string
	index []int
	typ   reflect.Type
}

// schema holds the columns of a model type, read with db.Fields as the
// framework's models read them.
type schema struct {
	typ     reflect.Type
	key     column
	columns map[string]column
}

func schemaFor(t reflect.Type) (*schema, error) {
	keyField, err := model.KeyField(t)
	if err != nil {
		return nil, err
	}
	s := &schema{typ: t, columns: map[string]column{}}
	for _, f := range db.Fields(t) {
		c := column{name: f.Column, index: f.Index, typ: t.FieldByIndex(f.Index).Type}
		s.columns[f.Column] = c
		if slices.Equal(f.Index, keyField.Index) {
			s.key = c
		}
	}
	if s.key.index == nil {
		return nil, fmt.Errorf("admin: %s's ID field has no column", t)
	}

	return s, nil
}

func (s *schema) column(name string) (column, error) {
	c, ok := s.columns[name]
	if !ok {
		names := slices.Sorted(maps.Keys(s.columns))
		return column{}, fmt.Errorf("admin: %s has no column %q (its columns are %s)", s.typ, name, strings.Join(names, ", "))
	}

	return c, nil
}

// value returns the column's value in the model v, with pointers followed,
// or nil for a nil pointer.
func (c column) value(v reflect.Value) any {
	f, err := v.FieldByIndexErr(c.index)
	if err != nil {
		return nil
	}
	for f.Kind() == reflect.Pointer {
		if f.IsNil() {
			return nil
		}
		f = f.Elem()
	}

	return f.Interface()
}

// field returns the struct field of the column in v, allocating nil embedded
// pointers on the way.
func (c column) field(v reflect.Value) reflect.Value {
	for i, x := range c.index {
		if i > 0 && v.Kind() == reflect.Pointer {
			if v.IsNil() {
				v.Set(reflect.New(v.Type().Elem()))
			}
			v = v.Elem()
		}
		v = v.Field(x)
	}

	return v
}

// raw returns the column's field value as it is, for db.Values.
func (c column) raw(v reflect.Value) any {
	f, err := v.FieldByIndexErr(c.index)
	if err != nil {
		return nil
	}

	return f.Interface()
}

// base returns t without pointers.
func base(t reflect.Type) reflect.Type {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}

	return t
}

// display formats a value for the index table.
func display(value any) string {
	switch v := value.(type) {
	case nil:
		return ""
	case string:
		return v
	case bool:
		if v {
			return "Yes"
		}
		return "No"
	case time.Time:
		if v.IsZero() {
			return ""
		}
		return v.Format("Jan 2, 2006 15:04")
	case date.Date:
		if v.IsZero() {
			return ""
		}
		return v.Format("Jan 2, 2006")
	case fmt.Stringer:
		return v.String()
	}

	return fmt.Sprint(value)
}

// inputValue formats a value for a form input of kind.
func inputValue(k kind, value any) string {
	switch v := value.(type) {
	case nil:
		return ""
	case time.Time:
		if v.IsZero() {
			return ""
		}
		if k == kindDateTime {
			return v.UTC().Format(datetimeLayout)
		}
		return v.UTC().Format(dateLayout)
	case date.Date:
		if v.IsZero() {
			return ""
		}
		return v.String()
	case fmt.Stringer:
		return v.String()
	}

	return fmt.Sprint(value)
}

// formType returns the type of a form field that binds input for a model
// field of type t: *string, *int64, *float64, or bool.
func formType(k kind, t reflect.Type) (reflect.Type, error) {
	b := base(t)
	switch k {
	case kindBoolean:
		if b.Kind() != reflect.Bool {
			return nil, fmt.Errorf("is a %s, but a boolean field needs a bool", t)
		}
		return reflect.TypeFor[bool](), nil
	case kindDate, kindDateTime:
		if b != timeType && b != dateType {
			return nil, fmt.Errorf("is a %s, but a date field needs a time.Time or date.Date", t)
		}
		return reflect.TypeFor[*string](), nil
	case kindPassword:
		if b.Kind() != reflect.String {
			return nil, fmt.Errorf("is a %s, but a password field needs a string", t)
		}
		return reflect.TypeFor[*string](), nil
	}

	switch b.Kind() {
	case reflect.String:
		return reflect.TypeFor[*string](), nil
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return reflect.TypeFor[*int64](), nil
	case reflect.Float32, reflect.Float64:
		return reflect.TypeFor[*float64](), nil
	case reflect.Bool:
		return reflect.TypeFor[bool](), nil
	}
	if reflect.PointerTo(b).Implements(textUnmarshalType) {
		return reflect.TypeFor[*string](), nil
	}

	return nil, fmt.Errorf("is a %s, which the admin panel can't edit", t)
}

// convert turns a bound form value (string, int64, float64, or bool) into a
// value of type t, which may be a pointer. A nil input gives t's zero value,
// so a nullable column becomes NULL.
func convert(k kind, input any, t reflect.Type) (reflect.Value, error) {
	if input == nil {
		return reflect.Zero(t), nil
	}
	b := base(t)
	v := reflect.New(b).Elem()

	switch in := input.(type) {
	case string:
		switch {
		case b == timeType || b == dateType:
			parsed, err := parseTime(k, in)
			if err != nil {
				return reflect.Value{}, err
			}
			if b == dateType {
				v.Set(reflect.ValueOf(date.Of(parsed)))
			} else {
				v.Set(reflect.ValueOf(parsed))
			}
		case b.Kind() == reflect.String:
			v.SetString(in)
		default:
			if err := setText(v, in); err != nil {
				return reflect.Value{}, err
			}
		}
	case int64:
		switch b.Kind() {
		case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
			if v.OverflowInt(in) {
				return reflect.Value{}, fmt.Errorf("is out of range")
			}
			v.SetInt(in)
		case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
			if in < 0 || v.OverflowUint(uint64(in)) {
				return reflect.Value{}, fmt.Errorf("is out of range")
			}
			v.SetUint(uint64(in))
		default:
			return reflect.Value{}, fmt.Errorf("can't hold a whole number")
		}
	case float64:
		if b.Kind() != reflect.Float32 && b.Kind() != reflect.Float64 || v.OverflowFloat(in) || math.IsNaN(in) {
			return reflect.Value{}, fmt.Errorf("is out of range")
		}
		v.SetFloat(in)
	case bool:
		if b.Kind() != reflect.Bool {
			return reflect.Value{}, fmt.Errorf("can't hold a boolean")
		}
		v.SetBool(in)
	default:
		return reflect.Value{}, fmt.Errorf("can't hold a %T", input)
	}

	if t.Kind() != reflect.Pointer {
		return v, nil
	}
	p := reflect.New(b)
	p.Elem().Set(v)

	return p, nil
}

// convertText converts query string text, such as a filter's value, into a
// value of type t's base type.
func convertText(text string, t reflect.Type) (any, error) {
	b := base(t)
	v := reflect.New(b).Elem()
	switch b.Kind() {
	case reflect.String:
		v.SetString(text)
		return v.Interface(), nil
	case reflect.Bool:
		truth, err := strconv.ParseBool(text)
		if err != nil {
			return nil, err
		}
		v.SetBool(truth)
		return v.Interface(), nil
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		n, err := strconv.ParseInt(text, 10, 64)
		if err != nil || v.OverflowInt(n) {
			return nil, fmt.Errorf("%q isn't a whole number", text)
		}
		v.SetInt(n)
		return v.Interface(), nil
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		n, err := strconv.ParseUint(text, 10, 64)
		if err != nil || v.OverflowUint(n) {
			return nil, fmt.Errorf("%q isn't a whole number", text)
		}
		v.SetUint(n)
		return v.Interface(), nil
	case reflect.Float32, reflect.Float64:
		n, err := strconv.ParseFloat(text, 64)
		if err != nil {
			return nil, err
		}
		v.SetFloat(n)
		return v.Interface(), nil
	}
	if err := setText(v, text); err != nil {
		return nil, err
	}

	return v.Interface(), nil
}

func setText(v reflect.Value, text string) error {
	u, ok := v.Addr().Interface().(encoding.TextUnmarshaler)
	if !ok {
		return fmt.Errorf("can't hold text")
	}

	return u.UnmarshalText([]byte(text))
}

func parseTime(k kind, text string) (time.Time, error) {
	if k == kindDateTime {
		if t, err := time.ParseInLocation(datetimeLayout, text, time.UTC); err == nil {
			return t, nil
		}
		return time.ParseInLocation(secondsLayout, text, time.UTC)
	}

	return time.ParseInLocation(dateLayout, text, time.UTC)
}

// deref returns what v points to, or nil for a nil pointer; values that
// aren't pointers are returned as they are.
func deref(v any) any {
	rv := reflect.ValueOf(v)
	for rv.IsValid() && rv.Kind() == reflect.Pointer {
		if rv.IsNil() {
			return nil
		}
		rv = rv.Elem()
	}
	if !rv.IsValid() {
		return nil
	}

	return rv.Interface()
}
