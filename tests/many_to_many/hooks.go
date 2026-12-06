package many_to_many

import "github.com/go-django-orm/go-django-orm/orm"

func init() {
	ArticleMeta.DefaultManagerFilter = func(qs *orm.QuerySet[orm.Model]) *orm.QuerySet[orm.Model] {
		return qs.Exclude(orm.KV{"headline": "deleted"})
	}
}
