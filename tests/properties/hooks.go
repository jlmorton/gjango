package properties

import (
	"fmt"
	"strings"

	"github.com/jlmorton/gjango/orm"
)

func (m *Person) FullName() string {
	return m.FirstName + " " + m.LastName
}

func (m *Person) FullName2() string {
	return m.FullName()
}

func (m *Person) SetFullName2(combinedName string) {
	first, last, _ := strings.Cut(combinedName, " ")
	m.FirstName = first
	m.LastName = last
}

func init() {
	PersonMeta.PropertyGetters = map[string]func(orm.Model) (any, error){
		"full_name": func(m orm.Model) (any, error) {
			return m.(*Person).FullName(), nil
		},
		"full_name_2": func(m orm.Model) (any, error) {
			return m.(*Person).FullName2(), nil
		},
	}
	PersonMeta.PropertySetters = map[string]func(orm.Model, any) error{
		"full_name_2": func(m orm.Model, val any) error {
			s, ok := val.(string)
			if !ok {
				s = fmt.Sprint(val)
			}
			m.(*Person).SetFullName2(s)
			return nil
		},
	}
}
