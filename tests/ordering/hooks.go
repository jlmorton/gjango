package ordering

import "github.com/go-django-orm/go-django-orm/orm"

func init() {
	OrderedByFArticleMeta.OrderingExprs = []any{
		orm.F("author").Asc(orm.WithNullsFirst()),
		"id",
	}
}
