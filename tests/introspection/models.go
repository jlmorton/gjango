package introspection

import (
	"github.com/jlmorton/gjango/db/backend"
	"github.com/jlmorton/gjango/db/types"
	"github.com/jlmorton/gjango/orm"
)

type introModels struct {
	City            *orm.ModelMeta
	Country         *orm.ModelMeta
	District        *orm.ModelMeta
	Reporter        *orm.ModelMeta
	Article         *orm.ModelMeta
	ArticleReporter *orm.ModelMeta
	Comment         *orm.ModelMeta
	CheckConstraint *orm.ModelMeta
	UniqueCond      *orm.ModelMeta
	DbComment       *orm.ModelMeta
	Registry        *orm.Registry
}

func buildIntroModels() *introModels {
	reg := orm.NewRegistry()

	city := &orm.ModelMeta{
		AppLabel:   "introspection",
		ModelName:  "city",
		ObjectName: "City",
		DBTable:    "introspection_city",
		LocalFields: []orm.Field{
			orm.NewBigAutoField("id", orm.WithPrimaryKey()),
			orm.NewCharField("name", orm.WithMaxLength(50)),
		},
	}

	country := &orm.ModelMeta{
		AppLabel:   "introspection",
		ModelName:  "country",
		ObjectName: "Country",
		DBTable:    "introspection_country",
		LocalFields: []orm.Field{
			orm.NewSmallAutoField("id", orm.WithPrimaryKey()),
			orm.NewCharField("name", orm.WithMaxLength(50)),
		},
	}

	district := &orm.ModelMeta{
		AppLabel:   "introspection",
		ModelName:  "district",
		ObjectName: "District",
		DBTable:    "introspection_district",
		LocalFields: []orm.Field{
			orm.NewForeignKey("city", "introspection.City", orm.WithOnDelete(types.CASCADE), orm.WithRelFieldOption(orm.WithPrimaryKey())),
			orm.NewCharField("name", orm.WithMaxLength(50)),
		},
	}

	reporter := &orm.ModelMeta{
		AppLabel:   "introspection",
		ModelName:  "reporter",
		ObjectName: "Reporter",
		DBTable:    "introspection_reporter",
		LocalFields: []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey()),
			orm.NewCharField("first_name", orm.WithMaxLength(30)),
			orm.NewCharField("last_name", orm.WithMaxLength(30)),
			orm.NewEmailField("email", orm.WithMaxLength(254)),
			orm.NewBigIntegerField("facebook_user_id", orm.WithNull()),
			orm.NewBinaryField("raw_data", orm.WithNull()),
			orm.NewSmallIntegerField("small_int"),
			orm.NewDurationField("interval"),
		},
		UniqueTogether: [][]string{{"first_name", "last_name"}},
	}

	articleReporter := &orm.ModelMeta{
		AppLabel:   "introspection",
		ModelName:  "articlereporter",
		ObjectName: "ArticleReporter",
		DBTable:    "introspection_articlereporter",
		Managed:    false,
		ManagedSet: true,
		LocalFields: []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey()),
			orm.NewForeignKey("article", "introspection.Article", orm.WithOnDelete(types.CASCADE)),
			orm.NewForeignKey("reporter", "introspection.Reporter", orm.WithOnDelete(types.CASCADE)),
		},
	}

	article := &orm.ModelMeta{
		AppLabel:   "introspection",
		ModelName:  "article",
		ObjectName: "Article",
		DBTable:    "introspection_article",
		Ordering:   []string{"headline"},
		LocalFields: []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey()),
			orm.NewCharField("headline", orm.WithMaxLength(100)),
			orm.NewDateField("pub_date"),
			orm.NewTextField("body", orm.WithDefault("")),
			orm.NewForeignKey("reporter", "introspection.Reporter", orm.WithOnDelete(types.CASCADE)),
			orm.NewForeignKey("response_to", "self", orm.WithOnDelete(types.SET_NULL), orm.WithRelFieldOption(orm.WithNull())),
			orm.NewManyToManyField("unmanaged_reporters", "introspection.Reporter", orm.WithThrough("introspection.ArticleReporter"), orm.WithRelatedName("+")),
		},
		Indexes: []orm.IndexDef{
			orm.Index([]string{"headline", "pub_date"}),
			orm.Index([]string{"headline", "response_to", "pub_date", "reporter"}),
		},
	}

	comment := &orm.ModelMeta{
		AppLabel:   "introspection",
		ModelName:  "comment",
		ObjectName: "Comment",
		DBTable:    "introspection_comment",
		LocalFields: []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey()),
			orm.NewUUIDField("ref", orm.WithUnique()),
			orm.NewForeignKey("article", "introspection.Article", orm.WithOnDelete(types.CASCADE), orm.WithRelFieldOption(orm.WithDBIndex())),
			orm.NewEmailField("email", orm.WithMaxLength(254)),
			orm.NewDateTimeField("pub_date"),
			orm.NewTextField("body"),
		},
		Constraints: []orm.ConstraintDef{
			orm.UniqueConstraint("article_email_pub_date_uniq", []string{"article", "email", "pub_date"}),
		},
		Indexes: []orm.IndexDef{
			orm.Index([]string{"email", "pub_date"}, orm.WithIndexName("email_pub_date_idx")),
		},
	}

	checkModel := &orm.ModelMeta{
		AppLabel:   "introspection",
		ModelName:  "checkconstraintmodel",
		ObjectName: "CheckConstraintModel",
		DBTable:    "introspection_checkconstraintmodel",
		LocalFields: []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey()),
			orm.NewPositiveIntegerField("up_votes"),
			orm.NewPositiveIntegerField("voting_number", orm.WithUnique()),
		},
		Constraints: []orm.ConstraintDef{
			orm.CheckConstraint("up_votes_gte_0_check", orm.Q(orm.KV{"up_votes__gte": 0})),
		},
	}

	uniqueCondModel := &orm.ModelMeta{
		AppLabel:   "introspection",
		ModelName:  "uniqueconstraintconditionmodel",
		ObjectName: "UniqueConstraintConditionModel",
		DBTable:    "introspection_uniqueconstraintconditionmodel",
		LocalFields: []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey()),
			orm.NewCharField("name", orm.WithMaxLength(255)),
			orm.NewCharField("color", orm.WithMaxLength(32), orm.WithNull()),
		},
		Constraints: []orm.ConstraintDef{
			orm.UniqueConstraint("cond_name_without_color_uniq", []string{"name"}, orm.WithCondition(orm.Q(orm.KV{"color__isnull": true}))),
		},
	}

	dbCommentModel := &orm.ModelMeta{
		AppLabel:       "introspection",
		ModelName:      "dbcommentmodel",
		ObjectName:     "DbCommentModel",
		DBTable:        "introspection_dbcommentmodel",
		DBTableComment: "Custom table comment",
		LocalFields: []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey()),
			orm.NewCharField("name", orm.WithMaxLength(15), orm.WithComment("'Name' column comment")),
		},
	}

	if err := reg.Register(
		city, country, district, reporter, articleReporter, article,
		comment, checkModel, uniqueCondModel, dbCommentModel,
	); err != nil {
		panic(err)
	}
	if err := reg.Finalize(); err != nil {
		panic(err)
	}
	return &introModels{
		City:            city,
		Country:         country,
		District:        district,
		Reporter:        reporter,
		Article:         article,
		ArticleReporter: articleReporter,
		Comment:         comment,
		CheckConstraint: checkModel,
		UniqueCond:      uniqueCondModel,
		DbComment:       dbCommentModel,
		Registry:        reg,
	}
}

func introModelFilter(b backend.Backend, m *orm.ModelMeta) bool {
	if b == nil || b.Features() == nil || m == nil {
		return true
	}
	f := b.Features()
	switch m.ObjectName {
	case "CheckConstraintModel":
		return f.SupportsTableCheckConstraints()
	case "UniqueConstraintConditionModel":
		return f.SupportsPartialIndexes()
	case "DbCommentModel":
		return f.SupportsComments()
	}
	return true
}
