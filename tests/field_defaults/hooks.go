package field_defaults

import (
	"time"

	"github.com/jlmorton/gjango/orm"
)

func init() {
	orm.RegisterDefault("field_defaults.Article", "pub_date", func() any { return time.Now().UTC() })

	// Configure backend-portable expression DB defaults on DBArticle and DBDefaultsFunction.
	setFieldDBDefaultExpr := func(meta *orm.ModelMeta, fieldName string, expr orm.Expression) {
		for _, f := range meta.LocalFields {
			if bf, ok := f.(*orm.DateTimeField); ok && bf.Name() == fieldName {
				bf.DBDefaultExpr = expr
				bf.HasDBDefaultVal = true
				return
			}
			if bf, ok := f.(*orm.FloatField); ok && bf.Name() == fieldName {
				bf.DBDefaultExpr = expr
				bf.HasDBDefaultVal = true
				return
			}
			if bf, ok := f.(*orm.IntegerField); ok && bf.Name() == fieldName {
				bf.DBDefaultExpr = expr
				bf.HasDBDefaultVal = true
				return
			}
		}
	}

	setFieldDBDefaultExpr(DBArticleMeta, "pub_date", orm.Now())

	setFieldDBDefaultExpr(DBDefaultsFunctionMeta, "number", orm.Pi())
	setFieldDBDefaultExpr(DBDefaultsFunctionMeta, "year", orm.ExtractYear(orm.Now()))
	setFieldDBDefaultExpr(DBDefaultsFunctionMeta, "added", orm.Pi().Add(4.5))
	setFieldDBDefaultExpr(DBDefaultsFunctionMeta, "multiple_subfunctions", orm.Coalesce(4.5, orm.Pi()))
	setFieldDBDefaultExpr(DBDefaultsFunctionMeta, "case_when", orm.NewCase(
		[]*orm.When{orm.NewWhen(orm.GreaterThan(2, 1), 3)},
		4,
		orm.NewIntegerField(""),
	))
}
