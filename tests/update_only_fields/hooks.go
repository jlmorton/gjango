package update_only_fields

import "github.com/go-django-orm/go-django-orm/orm"

type nonConcreteField struct {
	*orm.IntegerField
}

func (f *nonConcreteField) IsConcrete() bool {
	return false
}

func (f *nonConcreteField) Clone() orm.Field {
	return &nonConcreteField{IntegerField: f.IntegerField.Clone().(*orm.IntegerField)}
}

func init() {
	ProfileMeta.LocalFields = append(ProfileMeta.LocalFields, &nonConcreteField{
		IntegerField: orm.NewIntegerField("non_concrete"),
	})
}
