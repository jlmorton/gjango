package custom_pk

import (
	"crypto/rand"
	"fmt"
	"math/big"

	"github.com/go-django-orm/go-django-orm/db/backend"
	"github.com/go-django-orm/go-django-orm/orm"
)

// MyWrapper mirrors Django's custom_pk.fields.MyWrapper.
type MyWrapper struct {
	Value any
}

func (w MyWrapper) String() string {
	return fmt.Sprint(w.Value)
}

type myWrapperField struct {
	*orm.CharField
}

func (f *myWrapperField) Clone() orm.Field {
	return &myWrapperField{CharField: f.CharField.Clone().(*orm.CharField)}
}

func randomLower10() string {
	const letters = "abcdefghijklmnopqrstuvwxyz"
	buf := make([]byte, 10)
	for i := range buf {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(len(letters))))
		if err != nil {
			buf[i] = letters[i%len(letters)]
			continue
		}
		buf[i] = letters[n.Int64()]
	}
	return string(buf)
}

func (f *myWrapperField) GetPKValueOnSave(model orm.Model) any {
	val, err := model.GetFieldValue(f.Attname())
	if err == nil {
		if s, ok := val.(string); ok && s != "" {
			return s
		}
	}
	return randomLower10()
}

func (f *myWrapperField) PreSave(model orm.Model, add bool) (any, error) {
	val, err := model.GetFieldValue(f.Attname())
	if err != nil {
		return nil, err
	}
	if s, ok := val.(string); !ok || s == "" {
		gen := randomLower10()
		if err := model.SetFieldValue(f.Attname(), gen); err != nil {
			return nil, err
		}
		return gen, nil
	}
	return val, nil
}

func (f *myWrapperField) GetPrepValue(val any) (any, error) {
	if w, ok := val.(MyWrapper); ok {
		val = w.Value
	}
	return f.CharField.GetPrepValue(val)
}

func (f *myWrapperField) GetDBPrepValue(val any, b backend.Backend, prepared bool) (any, error) {
	if w, ok := val.(MyWrapper); ok {
		val = w.Value
	}
	return f.CharField.GetDBPrepValue(val, b, prepared)
}

func (f *myWrapperField) GetDBPrepSave(val any, b backend.Backend) (any, error) {
	if w, ok := val.(MyWrapper); ok {
		val = w.Value
	}
	return f.CharField.GetDBPrepSave(val, b)
}

type myAutoField struct {
	*orm.BigAutoField
}

func (f *myAutoField) Clone() orm.Field {
	return &myAutoField{BigAutoField: f.BigAutoField.Clone().(*orm.BigAutoField)}
}

func (f *myAutoField) GetPrepValue(val any) (any, error) {
	if w, ok := val.(MyWrapper); ok {
		val = w.Value
	}
	return f.BigAutoField.GetPrepValue(val)
}

func (f *myAutoField) GetDBPrepValue(val any, b backend.Backend, prepared bool) (any, error) {
	if w, ok := val.(MyWrapper); ok {
		val = w.Value
	}
	return f.BigAutoField.GetDBPrepValue(val, b, prepared)
}

func (f *myAutoField) WrapValue(val int64) MyWrapper {
	return MyWrapper{Value: val}
}

func init() {
	if len(BarMeta.LocalFields) > 0 {
		if cf, ok := BarMeta.LocalFields[0].(*orm.CharField); ok {
			BarMeta.LocalFields[0] = &myWrapperField{CharField: cf}
		}
	}
	if len(CustomAutoFieldModelMeta.LocalFields) > 0 {
		if bf, ok := CustomAutoFieldModelMeta.LocalFields[0].(*orm.BigAutoField); ok {
			CustomAutoFieldModelMeta.LocalFields[0] = &myAutoField{BigAutoField: bf}
		}
	}
}

// String implements fmt.Stringer matching Django's Employee.__str__.
func (m *Employee) String() string {
	return fmt.Sprintf("%s %s", m.FirstName, m.LastName)
}

// WrapperID returns the wrapped primary key matching MyAutoField.from_db_value.
func (m *CustomAutoFieldModel) WrapperID() MyWrapper {
	return MyWrapper{Value: m.ID}
}
