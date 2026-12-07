package backends

import (
	"github.com/jlmorton/gjango/db/types"
	"github.com/jlmorton/gjango/orm"
)

type backendsModels struct {
	Square              *orm.ModelMeta
	Person              *orm.ModelMeta
	SchoolClass         *orm.ModelMeta
	SchoolBus           *orm.ModelMeta
	VeryLongModel       *orm.ModelMeta
	Tag                 *orm.ModelMeta
	Post                *orm.ModelMeta
	Reporter            *orm.ModelMeta
	ReporterProxy       *orm.ModelMeta
	Article             *orm.ModelMeta
	Item                *orm.ModelMeta
	Object              *orm.ModelMeta
	ObjectReference     *orm.ModelMeta
	ObjectSelfReference *orm.ModelMeta
	CircularA           *orm.ModelMeta
	CircularB           *orm.ModelMeta
	RawData             *orm.ModelMeta
	Author              *orm.ModelMeta
	Book                *orm.ModelMeta
	SQLKeywordsModel    *orm.ModelMeta
	Registry            *orm.Registry
}

func buildBackendsModels() *backendsModels {
	reg := orm.NewRegistry()
	if err := orm.RegisterContentType(reg); err != nil {
		panic(err)
	}

	square := &orm.ModelMeta{
		AppLabel:   "backends",
		ModelName:  "square",
		ObjectName: "Square",
		DBTable:    "backends_square",
		LocalFields: []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey()),
			orm.NewIntegerField("root"),
			orm.NewPositiveIntegerField("square"),
		},
	}

	person := &orm.ModelMeta{
		AppLabel:   "backends",
		ModelName:  "person",
		ObjectName: "Person",
		DBTable:    "backends_person",
		LocalFields: []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey()),
			orm.NewCharField("first_name", orm.WithMaxLength(20)),
			orm.NewCharField("last_name", orm.WithMaxLength(20)),
		},
	}

	schoolClass := &orm.ModelMeta{
		AppLabel:   "backends",
		ModelName:  "schoolclass",
		ObjectName: "SchoolClass",
		DBTable:    "backends_schoolclass",
		LocalFields: []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey()),
			orm.NewPositiveIntegerField("year"),
			orm.NewCharField("day", orm.WithMaxLength(9), orm.WithBlank(), orm.WithDefault("")),
			orm.NewDateTimeField("last_updated"),
		},
		DefaultManagerFilter: func(qs *orm.QuerySet[orm.Model]) *orm.QuerySet[orm.Model] {
			return qs.Exclude(orm.Q(orm.KV{"year": 1000}))
		},
	}

	schoolBus := &orm.ModelMeta{
		AppLabel:               "backends",
		ModelName:              "schoolbus",
		ObjectName:             "SchoolBus",
		DBTable:                "backends_schoolbus",
		BaseManagerUsesDefault: true,
		LocalFields: []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey()),
			orm.NewIntegerField("number"),
			orm.NewManyToManyField("schoolclasses", "backends.SchoolClass"),
		},
		DefaultManagerFilter: func(qs *orm.QuerySet[orm.Model]) *orm.QuerySet[orm.Model] {
			return qs.PrefetchRelated("schoolclasses")
		},
	}

	veryLong := &orm.ModelMeta{
		AppLabel:   "backends",
		ModelName:  "verylongmodelnamezzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzz",
		ObjectName: "VeryLongModelNameZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZ",
		DBTable:    "backends_verylongmodelnamezzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzz",
		LocalFields: []orm.Field{
			orm.NewAutoField("primary_key_is_quite_long_zzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzz", orm.WithPrimaryKey()),
			orm.NewCharField("charfield_is_quite_long_zzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzz", orm.WithMaxLength(100)),
			orm.NewManyToManyField("m2m_also_quite_long_zzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzz", "backends.Person", orm.WithRelFieldOption(orm.WithBlank())),
		},
	}

	tag := &orm.ModelMeta{
		AppLabel:   "backends",
		ModelName:  "tag",
		ObjectName: "Tag",
		DBTable:    "backends_tag",
		LocalFields: []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey()),
			orm.NewCharField("name", orm.WithMaxLength(30)),
			orm.NewForeignKey("content_type", "contenttypes.ContentType", orm.WithOnDelete(types.CASCADE), orm.WithRelatedName("backend_tags")),
			orm.NewPositiveIntegerField("object_id"),
		},
		GenericForeignKeys: []*orm.GenericForeignKey{
			orm.NewGenericForeignKey("content_object", "content_type", "object_id"),
		},
	}

	post := &orm.ModelMeta{
		AppLabel:   "backends",
		ModelName:  "post",
		ObjectName: "Post",
		DBTable:    "CaseSensitive_Post",
		LocalFields: []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey()),
			orm.NewCharField("name", orm.WithMaxLength(30)),
			orm.NewTextField("text"),
		},
		GenericRelations: []*orm.GenericRelation{
			orm.NewGenericRelation("tags", "backends.Tag"),
		},
	}

	reporter := &orm.ModelMeta{
		AppLabel:   "backends",
		ModelName:  "reporter",
		ObjectName: "Reporter",
		DBTable:    "backends_reporter",
		LocalFields: []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey()),
			orm.NewCharField("first_name", orm.WithMaxLength(30)),
			orm.NewCharField("last_name", orm.WithMaxLength(30)),
		},
	}

	reporterProxy := &orm.ModelMeta{
		AppLabel:      "backends",
		ModelName:     "reporterproxy",
		ObjectName:    "ReporterProxy",
		DBTable:       "backends_reporter",
		Proxy:         true,
		ProxyForModel: reporter,
	}

	article := &orm.ModelMeta{
		AppLabel:   "backends",
		ModelName:  "article",
		ObjectName: "Article",
		DBTable:    "backends_article",
		LocalFields: []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey()),
			orm.NewCharField("headline", orm.WithMaxLength(100)),
			orm.NewDateField("pub_date"),
			orm.NewForeignKey("reporter", "backends.Reporter", orm.WithOnDelete(types.CASCADE)),
			orm.NewForeignKey("reporter_proxy", "backends.ReporterProxy", orm.WithOnDelete(types.SET_NULL), orm.WithRelFieldOption(orm.WithNull()), orm.WithRelatedName("reporter_proxy")),
		},
	}

	item := &orm.ModelMeta{
		AppLabel:   "backends",
		ModelName:  "item",
		ObjectName: "Item",
		DBTable:    "backends_item",
		LocalFields: []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey()),
			orm.NewCharField("name", orm.WithMaxLength(30)),
			orm.NewDateField("date"),
			orm.NewTimeField("time"),
			orm.NewDateTimeField("last_modified"),
		},
	}

	obj := &orm.ModelMeta{
		AppLabel:   "backends",
		ModelName:  "object",
		ObjectName: "Object",
		DBTable:    "backends_object",
		LocalFields: []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey()),
			orm.NewForeignKey("obj_ref", "backends.ObjectReference", orm.WithOnDelete(types.CASCADE), orm.WithRelFieldOption(orm.WithNull())),
			orm.NewManyToManyField("related_objects", "self", orm.WithDBConstraint(false), orm.WithSymmetrical(false)),
		},
	}

	objRef := &orm.ModelMeta{
		AppLabel:   "backends",
		ModelName:  "objectreference",
		ObjectName: "ObjectReference",
		DBTable:    "backends_objectreference",
		LocalFields: []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey()),
			orm.NewForeignKey("obj", "backends.Object", orm.WithOnDelete(types.CASCADE), orm.WithDBConstraint(false)),
		},
	}

	objSelfRef := &orm.ModelMeta{
		AppLabel:   "backends",
		ModelName:  "objectselfreference",
		ObjectName: "ObjectSelfReference",
		DBTable:    "backends_objectselfreference",
		LocalFields: []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey()),
			orm.NewCharField("key", orm.WithMaxLength(3), orm.WithUnique()),
			orm.NewForeignKey("obj", "backends.ObjectSelfReference", orm.WithOnDelete(types.SET_NULL), orm.WithRelFieldOption(orm.WithNull())),
		},
	}

	circularA := &orm.ModelMeta{
		AppLabel:   "backends",
		ModelName:  "circulara",
		ObjectName: "CircularA",
		DBTable:    "backends_circulara",
		LocalFields: []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey()),
			orm.NewCharField("key", orm.WithMaxLength(3), orm.WithUnique()),
			orm.NewForeignKey("obj", "backends.CircularB", orm.WithOnDelete(types.SET_NULL), orm.WithRelFieldOption(orm.WithNull())),
		},
	}

	circularB := &orm.ModelMeta{
		AppLabel:   "backends",
		ModelName:  "circularb",
		ObjectName: "CircularB",
		DBTable:    "backends_circularb",
		LocalFields: []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey()),
			orm.NewCharField("key", orm.WithMaxLength(3), orm.WithUnique()),
			orm.NewForeignKey("obj", "backends.CircularA", orm.WithOnDelete(types.SET_NULL), orm.WithRelFieldOption(orm.WithNull())),
		},
	}

	rawData := &orm.ModelMeta{
		AppLabel:   "backends",
		ModelName:  "rawdata",
		ObjectName: "RawData",
		DBTable:    "backends_rawdata",
		LocalFields: []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey()),
			orm.NewBinaryField("raw_data"),
		},
	}

	author := &orm.ModelMeta{
		AppLabel:   "backends",
		ModelName:  "author",
		ObjectName: "Author",
		DBTable:    "backends_author",
		LocalFields: []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey()),
			orm.NewCharField("name", orm.WithMaxLength(255), orm.WithUnique()),
		},
	}

	book := &orm.ModelMeta{
		AppLabel:   "backends",
		ModelName:  "book",
		ObjectName: "Book",
		DBTable:    "backends_book",
		LocalFields: []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey()),
			orm.NewForeignKey("author", "backends.Author", orm.WithOnDelete(types.CASCADE), orm.WithToField("name")),
		},
	}

	sqlKeywords := &orm.ModelMeta{
		AppLabel:   "backends",
		ModelName:  "sqlkeywordsmodel",
		ObjectName: "SQLKeywordsModel",
		DBTable:    "order",
		LocalFields: []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithColumn("select")),
			orm.NewForeignKey("reporter", "backends.Reporter", orm.WithOnDelete(types.CASCADE), orm.WithRelFieldOption(orm.WithColumn("where"))),
		},
	}

	for _, m := range []*orm.ModelMeta{
		square, person, schoolClass, schoolBus, veryLong,
		tag, post, reporter, reporterProxy, article, item,
		obj, objRef, objSelfRef, circularA, circularB,
		rawData, author, book, sqlKeywords,
	} {
		mm := m
		if mm.New == nil {
			mm.New = func() orm.Model { return orm.NewDynamicModel(mm) }
		}
		if err := reg.Register(mm); err != nil {
			panic(err)
		}
	}
	if err := reg.Finalize(); err != nil {
		panic(err)
	}

	return &backendsModels{
		Square:              square,
		Person:              person,
		SchoolClass:         schoolClass,
		SchoolBus:           schoolBus,
		VeryLongModel:       veryLong,
		Tag:                 tag,
		Post:                post,
		Reporter:            reporter,
		ReporterProxy:       reporterProxy,
		Article:             article,
		Item:                item,
		Object:              obj,
		ObjectReference:     objRef,
		ObjectSelfReference: objSelfRef,
		CircularA:           circularA,
		CircularB:           circularB,
		RawData:             rawData,
		Author:              author,
		Book:                book,
		SQLKeywordsModel:    sqlKeywords,
		Registry:            reg,
	}
}
