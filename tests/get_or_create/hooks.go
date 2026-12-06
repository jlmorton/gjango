package get_or_create

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/go-django-orm/go-django-orm/db/dberr"
	"github.com/go-django-orm/go-django-orm/orm"
)

func init() {
	ThingMeta.PropertySetters = map[string]func(orm.Model, any) error{
		"capitalized_name_property": func(model orm.Model, val any) error {
			t, ok := model.(*Thing)
			if !ok {
				return dberr.NewFieldError(fmt.Sprintf("expected *Thing, got %T", model), nil)
			}
			if val == nil {
				t.SetCapitalizedNameProperty("")
				return nil
			}
			s, err := _dgoToString(val)
			if err != nil {
				return err
			}
			t.SetCapitalizedNameProperty(s)
			return nil
		},
	}
}

// CapitalizedNameProperty returns Thing.Name (matching Django's @property).
func (m *Thing) CapitalizedNameProperty() string {
	return m.Name
}

// SetCapitalizedNameProperty capitalizes val (matching Python's str.capitalize()) and assigns Thing.Name.
func (m *Thing) SetCapitalizedNameProperty(val string) {
	if val == "" {
		m.Name = ""
		return
	}
	r, size := utf8.DecodeRuneInString(val)
	m.Name = string(unicode.ToUpper(r)) + strings.ToLower(val[size:])
}

// NameInAllCaps returns Thing.Name in upper case (read-only property without setter).
func (m *Thing) NameInAllCaps() string {
	return strings.ToUpper(m.Name)
}
