package lookup

import (
	"fmt"
	"strconv"

	"github.com/go-django-orm/go-django-orm/db/backend"
	"github.com/go-django-orm/go-django-orm/orm"
)

// String implements fmt.Stringer matching Django's Alarm.__str__.
func (m *Alarm) String() string {
	return fmt.Sprintf("%s (%s)", m.Time.String(), m.Desc)
}

// String implements fmt.Stringer matching Django's Article.__str__.
func (m *Article) String() string {
	return m.Headline
}

// String implements fmt.Stringer matching Django's Season.__str__.
func (m *Season) String() string {
	return strconv.FormatInt(m.Year, 10)
}

// NulledTextField ports Django's lookup.models.NulledTextField.
type NulledTextField struct {
	*orm.TextField
}

func newNulledTextField(base *orm.TextField) *NulledTextField {
	f := &NulledTextField{TextField: base}
	f.RegisterTransform("nulled", func(lhs orm.Expression) *orm.Transform {
		return &orm.Transform{
			BaseExpression: orm.BaseExpression{OutputField: orm.NewTextField("")},
			LookupName:     "nulled",
			Lhs:            lhs,
			Template:       "NULL",
		}
	})
	f.RegisterLookup("isnull_none_rhs", func(lhs orm.Expression, rhs any) orm.Lookup {
		return NewIsNullWithNoneAsRHS(lhs, rhs)
	})
	return f
}

func (f *NulledTextField) GetPrepValue(val any) (any, error) {
	p, err := f.TextField.GetPrepValue(val)
	if err != nil {
		return nil, err
	}
	if s, ok := p.(string); ok && s == "" {
		return nil, nil
	}
	return p, nil
}

func (f *NulledTextField) GetDBPrepValue(val any, b backend.Backend, prepared bool) (any, error) {
	if prepared {
		return f.TextField.GetDBPrepValue(val, b, true)
	}
	return f.GetPrepValue(val)
}

func (f *NulledTextField) GetDBPrepSave(val any, b backend.Backend) (any, error) {
	if _, ok := val.(orm.Expression); ok {
		return val, nil
	}
	return f.GetDBPrepValue(val, b, false)
}

func (f *NulledTextField) GetCol(alias string) *orm.Col {
	return orm.NewCol(alias, f, f)
}

func (f *NulledTextField) Clone() orm.Field {
	return &NulledTextField{TextField: f.TextField.Clone().(*orm.TextField)}
}

// IsNullWithNoneAsRHS ports Django's lookup.models.IsNullWithNoneAsRHS.
type IsNullWithNoneAsRHS struct {
	*orm.IsNullLookup
}

// NewIsNullWithNoneAsRHS constructs an IsNullWithNoneAsRHS lookup with CanUseNoneAsRHS=true.
func NewIsNullWithNoneAsRHS(lhs orm.Expression, rhs any) *IsNullWithNoneAsRHS {
	inner := orm.IsNull(lhs, rhs)
	inner.CanUseNoneAsRHSFlag = true
	return &IsNullWithNoneAsRHS{IsNullLookup: inner}
}

func init() {
	for i, f := range SeasonMeta.LocalFields {
		if f.Name() == "nulled_text_field" {
			if tf, ok := f.(*orm.TextField); ok {
				SeasonMeta.LocalFields[i] = newNulledTextField(tf)
			}
		}
	}
	hasStock := false
	for _, f := range FreebieMeta.LocalFields {
		if f.Name() == "stock" {
			hasStock = true
			break
		}
	}
	if !hasStock {
		FreebieMeta.LocalFields = append(FreebieMeta.LocalFields,
			orm.NewForeignObject("stock", "lookup.Stock", []string{"stock_id", "gift_product"}, []string{"id", "product"}),
		)
	}
}
