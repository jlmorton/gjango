package ordering

import "github.com/jlmorton/gjango/orm"

func init() {
	OrderedByFArticleMeta.OrderingExprs = []any{
		orm.F("author").Asc(orm.WithNullsFirst()),
		"id",
	}
}
