package inspectdb

import (
	"github.com/jlmorton/gjango/db/backend"
	"github.com/jlmorton/gjango/db/types"
	"github.com/jlmorton/gjango/orm"
)

type inspectModels struct {
	People                 *orm.ModelMeta
	Message                *orm.ModelMeta
	PeopleData             *orm.ModelMeta
	PeopleMoreData         *orm.ModelMeta
	ForeignKeyToField      *orm.ModelMeta
	DigitsInColumnName     *orm.ModelMeta
	SpecialName            *orm.ModelMeta
	PascalCaseName         *orm.ModelMeta
	ColumnTypes            *orm.ModelMeta
	JSONFieldColumnType    *orm.ModelMeta
	CharFieldDbCollation   *orm.ModelMeta
	TextFieldDbCollation   *orm.ModelMeta
	CharFieldUnlimited     *orm.ModelMeta
	UniqueTogether         *orm.ModelMeta
	FuncUniqueConstraint   *orm.ModelMeta
	DbComment              *orm.ModelMeta
	CompositePKModel       *orm.ModelMeta
	TestCollation          string
	Registry               *orm.Registry
}

func buildInspectModels(testCollation string) *inspectModels {
	reg := orm.NewRegistry()

	people := &orm.ModelMeta{
		AppLabel:   "inspectdb",
		ModelName:  "people",
		ObjectName: "People",
		DBTable:    "inspectdb_people",
		LocalFields: []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey()),
			orm.NewCharField("name", orm.WithMaxLength(255)),
			orm.NewForeignKey("parent", "self", orm.WithOnDelete(types.CASCADE)),
		},
	}

	message := &orm.ModelMeta{
		AppLabel:   "inspectdb",
		ModelName:  "message",
		ObjectName: "Message",
		DBTable:    "inspectdb_message",
		LocalFields: []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey()),
			orm.NewForeignKey("from_field", "inspectdb.People", orm.WithOnDelete(types.CASCADE), orm.WithRelFieldOption(orm.WithColumn("from_id"))),
			orm.NewForeignKey("author", "inspectdb.People", orm.WithOnDelete(types.CASCADE), orm.WithRelatedName("message_authors")),
		},
	}

	peopleData := &orm.ModelMeta{
		AppLabel:   "inspectdb",
		ModelName:  "peopledata",
		ObjectName: "PeopleData",
		DBTable:    "inspectdb_peopledata",
		LocalFields: []orm.Field{
			orm.NewForeignKey("people_pk", "inspectdb.People", orm.WithOnDelete(types.CASCADE), orm.WithRelFieldOption(orm.WithPrimaryKey())),
			orm.NewCharField("ssn", orm.WithMaxLength(11)),
		},
	}

	peopleMoreData := &orm.ModelMeta{
		AppLabel:   "inspectdb",
		ModelName:  "peoplemoredata",
		ObjectName: "PeopleMoreData",
		DBTable:    "inspectdb_peoplemoredata",
		LocalFields: []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey()),
			orm.NewForeignKey("people_unique", "inspectdb.People", orm.WithOnDelete(types.CASCADE), orm.WithRelFieldOption(orm.WithUnique())),
			orm.NewForeignKey("message", "inspectdb.Message", orm.WithOnDelete(types.CASCADE), orm.WithRelFieldOption(orm.WithNull()), orm.WithRelFieldOption(orm.WithBlank())),
			orm.NewCharField("license", orm.WithMaxLength(255)),
		},
	}

	fkToField := &orm.ModelMeta{
		AppLabel:   "inspectdb",
		ModelName:  "foreignkeytofield",
		ObjectName: "ForeignKeyToField",
		DBTable:    "inspectdb_foreignkeytofield",
		LocalFields: []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey()),
			orm.NewForeignKey("to_field_fk", "inspectdb.PeopleMoreData", orm.WithOnDelete(types.CASCADE), orm.WithToField("people_unique")),
		},
	}

	digitsInCol := &orm.ModelMeta{
		AppLabel:   "inspectdb",
		ModelName:  "digitsincolumnname",
		ObjectName: "DigitsInColumnName",
		DBTable:    "inspectdb_digitsincolumnname",
		LocalFields: []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey()),
			orm.NewCharField("all_digits", orm.WithMaxLength(11), orm.WithColumn("123")),
			orm.NewCharField("leading_digit", orm.WithMaxLength(11), orm.WithColumn("4extra")),
			orm.NewCharField("leading_digits", orm.WithMaxLength(11), orm.WithColumn("45extra")),
		},
	}

	specialName := &orm.ModelMeta{
		AppLabel:   "inspectdb",
		ModelName:  "specialname",
		ObjectName: "SpecialName",
		DBTable:    "inspectdb_special.table name",
		LocalFields: []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey()),
			orm.NewIntegerField("field", orm.WithColumn("field")),
			orm.NewIntegerField("field_field_0", orm.WithColumn("Field_")),
			orm.NewIntegerField("field_field_1", orm.WithColumn("Field__")),
			orm.NewIntegerField("field_field_2", orm.WithColumn("__field")),
			orm.NewIntegerField("prc_x", orm.WithColumn("prc(%) x")),
			orm.NewIntegerField("non_ascii", orm.WithColumn("tamaño")),
		},
	}

	pascalCaseName := &orm.ModelMeta{
		AppLabel:   "inspectdb",
		ModelName:  "pascalcasename",
		ObjectName: "PascalCaseName",
		DBTable:    "inspectdb_pascal.PascalCase",
		LocalFields: []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey()),
		},
	}

	columnTypes := &orm.ModelMeta{
		AppLabel:   "inspectdb",
		ModelName:  "columntypes",
		ObjectName: "ColumnTypes",
		DBTable:    "inspectdb_columntypes",
		LocalFields: []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey()),
			orm.NewBigIntegerField("big_int_field"),
			orm.NewBooleanField("bool_field", orm.WithDefault(false)),
			orm.NewBooleanField("null_bool_field", orm.WithNull()),
			orm.NewCharField("char_field", orm.WithMaxLength(10)),
			orm.NewCharField("null_char_field", orm.WithMaxLength(10), orm.WithNull(), orm.WithBlank()),
			orm.NewDateField("date_field"),
			orm.NewDateTimeField("date_time_field"),
			orm.NewDecimalField("decimal_field", 6, 1),
			orm.NewEmailField("email_field", orm.WithMaxLength(254)),
			orm.NewFileField("file_field", orm.WithMaxLength(100)),
			orm.NewFilePathField("file_path_field", orm.WithMaxLength(100)),
			orm.NewFloatField("float_field"),
			orm.NewIntegerField("int_field"),
			orm.NewGenericIPAddressField("gen_ip_address_field"),
			orm.NewPositiveBigIntegerField("pos_big_int_field"),
			orm.NewPositiveIntegerField("pos_int_field"),
			orm.NewPositiveSmallIntegerField("pos_small_int_field"),
			orm.NewSlugField("slug_field", orm.WithMaxLength(50)),
			orm.NewSmallIntegerField("small_int_field"),
			orm.NewTextField("text_field"),
			orm.NewTimeField("time_field"),
			orm.NewURLField("url_field", orm.WithMaxLength(200)),
			orm.NewUUIDField("uuid_field"),
		},
	}

	jsonCol := &orm.ModelMeta{
		AppLabel:   "inspectdb",
		ModelName:  "jsonfieldcolumntype",
		ObjectName: "JSONFieldColumnType",
		DBTable:    "inspectdb_jsonfieldcolumntype",
		LocalFields: []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey()),
			orm.NewJSONField("json_field"),
			orm.NewJSONField("null_json_field", orm.WithNull(), orm.WithBlank()),
		},
	}

	charCollation := &orm.ModelMeta{
		AppLabel:   "inspectdb",
		ModelName:  "charfielddbcollation",
		ObjectName: "CharFieldDbCollation",
		DBTable:    "inspectdb_charfielddbcollation",
		LocalFields: []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey()),
			orm.NewCharField("char_field", orm.WithMaxLength(10), orm.WithCollation(testCollation)),
		},
	}

	textCollation := &orm.ModelMeta{
		AppLabel:   "inspectdb",
		ModelName:  "textfielddbcollation",
		ObjectName: "TextFieldDbCollation",
		DBTable:    "inspectdb_textfielddbcollation",
		LocalFields: []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey()),
			orm.NewTextField("text_field", orm.WithCollation(testCollation)),
		},
	}

	charUnlimited := &orm.ModelMeta{
		AppLabel:   "inspectdb",
		ModelName:  "charfieldunlimited",
		ObjectName: "CharFieldUnlimited",
		DBTable:    "inspectdb_charfieldunlimited",
		LocalFields: []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey()),
			orm.NewCharField("char_field"),
		},
	}

	uniqueTogether := &orm.ModelMeta{
		AppLabel:   "inspectdb",
		ModelName:  "uniquetogether",
		ObjectName: "UniqueTogether",
		DBTable:    "inspectdb_uniquetogether",
		LocalFields: []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey()),
			orm.NewIntegerField("field1"),
			orm.NewCharField("field2", orm.WithMaxLength(10)),
			orm.NewIntegerField("from_field", orm.WithColumn("from")),
			orm.NewIntegerField("non_unique", orm.WithColumn("non__unique_column")),
			orm.NewIntegerField("non_unique_0", orm.WithColumn("non_unique__column")),
		},
		UniqueTogether: [][]string{
			{"field1", "field2"},
			{"from_field", "field1"},
			{"non_unique", "non_unique_0"},
		},
	}

	funcUniqueConstraint := &orm.ModelMeta{
		AppLabel:   "inspectdb",
		ModelName:  "funcuniqueconstraint",
		ObjectName: "FuncUniqueConstraint",
		DBTable:    "inspectdb_funcuniqueconstraint",
		LocalFields: []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey()),
			orm.NewCharField("name", orm.WithMaxLength(255)),
			orm.NewIntegerField("rank"),
		},
		Constraints: []orm.ConstraintDef{
			orm.UniqueConstraintExpr("index_lower_name", []orm.Expression{orm.Lower("name"), orm.F("rank")}),
		},
	}

	dbComment := &orm.ModelMeta{
		AppLabel:       "inspectdb",
		ModelName:      "dbcomment",
		ObjectName:     "DbComment",
		DBTable:        "inspectdb_dbcomment",
		DBTableComment: "Custom table comment",
		LocalFields: []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey()),
			orm.NewIntegerField("rank", orm.WithComment("'Rank' column comment")),
		},
	}

	cpkField, err := orm.NewCompositePrimaryKey([]string{"column_1", "column_2"})
	if err != nil {
		panic(err)
	}
	compositePK := &orm.ModelMeta{
		AppLabel:   "inspectdb",
		ModelName:  "compositepkmodel",
		ObjectName: "CompositePKModel",
		DBTable:    "inspectdb_compositepkmodel",
		LocalFields: []orm.Field{
			cpkField,
			orm.NewIntegerField("column_1"),
			orm.NewIntegerField("column_2"),
		},
	}

	if err := reg.Register(
		people, message, peopleData, peopleMoreData, fkToField,
		digitsInCol, specialName, pascalCaseName, columnTypes,
		jsonCol, charCollation, textCollation, charUnlimited,
		uniqueTogether, funcUniqueConstraint, dbComment, compositePK,
	); err != nil {
		panic(err)
	}
	if err := reg.Finalize(); err != nil {
		panic(err)
	}

	return &inspectModels{
		People:               people,
		Message:              message,
		PeopleData:           peopleData,
		PeopleMoreData:       peopleMoreData,
		ForeignKeyToField:    fkToField,
		DigitsInColumnName:   digitsInCol,
		SpecialName:          specialName,
		PascalCaseName:       pascalCaseName,
		ColumnTypes:          columnTypes,
		JSONFieldColumnType:  jsonCol,
		CharFieldDbCollation: charCollation,
		TextFieldDbCollation: textCollation,
		CharFieldUnlimited:   charUnlimited,
		UniqueTogether:       uniqueTogether,
		FuncUniqueConstraint: funcUniqueConstraint,
		DbComment:            dbComment,
		CompositePKModel:     compositePK,
		TestCollation:        testCollation,
		Registry:             reg,
	}
}

func inspectModelFilter(b backend.Backend, m *orm.ModelMeta) bool {
	if b == nil || b.Features() == nil || m == nil {
		return true
	}
	f := b.Features()
	switch m.ObjectName {
	case "JSONFieldColumnType":
		return f.CanIntrospectJSONField() && f.SupportsJSONField()
	case "CharFieldDbCollation":
		return f.SupportsCollationOnCharField() && f.TestCollations()["non_default"] != ""
	case "TextFieldDbCollation":
		return f.SupportsCollationOnTextField() && f.TestCollations()["non_default"] != ""
	case "CharFieldUnlimited":
		return f.SupportsUnlimitedCharField()
	case "FuncUniqueConstraint":
		return f.SupportsExpressionIndexes()
	case "DbComment":
		return f.SupportsComments()
	}
	return true
}
