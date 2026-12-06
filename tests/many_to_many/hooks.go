package many_to_many

import "github.com/jlmorton/gjango/orm"

func init() {
	ArticleMeta.DefaultManagerFilter = func(qs *orm.QuerySet[orm.Model]) *orm.QuerySet[orm.Model] {
		return qs.Exclude(orm.KV{"headline": "deleted"})
	}
}
