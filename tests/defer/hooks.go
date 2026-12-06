package defer_pkg

import (
	"context"

	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/orm"
)

func init() {
	RefreshPrimaryProxyMeta.CustomRefreshFromDB = func(ctx context.Context, db *conn.DB, model orm.Model, opts ...orm.RefreshOption) error {
		fields, hasFields := orm.ExtractRefreshFields(opts...)
		if hasFields {
			fieldSet := make(map[string]struct{}, len(fields))
			for _, f := range fields {
				fieldSet[f] = struct{}{}
			}
			deferred := model.State().DeferredFields
			intersect := false
			for df := range deferred {
				if _, ok := fieldSet[df]; ok {
					intersect = true
					break
				}
			}
			if intersect {
				for df := range deferred {
					if _, ok := fieldSet[df]; !ok {
						fields = append(fields, df)
					}
				}
				return orm.RefreshFromDBBase(ctx, db, model, orm.WithRefreshFields(fields...))
			}
		}
		return orm.RefreshFromDBBase(ctx, db, model, opts...)
	}
}
