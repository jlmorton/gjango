package one_to_one

import "github.com/go-django-orm/go-django-orm/orm"

func init() {
	SchoolMeta.DefaultManagerFilter = func(qs *orm.QuerySet[orm.Model]) *orm.QuerySet[orm.Model] {
		return qs.Filter(orm.KV{"is_public": true})
	}
	DirectorMeta.DefaultManagerFilter = func(qs *orm.QuerySet[orm.Model]) *orm.QuerySet[orm.Model] {
		return qs.Filter(orm.KV{"is_temp": false})
	}
}
