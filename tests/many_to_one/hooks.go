package many_to_one

import "github.com/jlmorton/gjango/orm"

func init() {
	SchoolMeta.DefaultManagerFilter = func(qs *orm.QuerySet[orm.Model]) *orm.QuerySet[orm.Model] {
		return qs.Filter(orm.KV{"is_public": true})
	}
}
