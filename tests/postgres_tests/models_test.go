package postgres_tests

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"strconv"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jlmorton/gjango/db/backend"
	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/db/dberr"
	"github.com/jlmorton/gjango/db/types"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

// Tag mirrors postgres_tests.models.Tag.
type Tag struct {
	TagID int64
}

// TagField mirrors postgres_tests.models.TagField(models.SmallIntegerField).
type TagField struct {
	*orm.SmallIntegerField
}

func NewTagField(name string, opts ...orm.FieldOption) *TagField {
	return &TagField{SmallIntegerField: orm.NewSmallIntegerField(name, opts...)}
}

func (f *TagField) FromDBValue(val any, expr orm.Expression, b backend.Backend) (any, error) {
	if val == nil {
		return nil, nil
	}
	base, err := f.SmallIntegerField.FromDBValue(val, expr, b)
	if err != nil {
		return nil, err
	}
	if base == nil {
		return nil, nil
	}
	return Tag{TagID: toInt64(base)}, nil
}

func (f *TagField) ToPython(val any) (any, error) {
	if val == nil {
		return nil, nil
	}
	if t, ok := val.(Tag); ok {
		return t, nil
	}
	if t, ok := val.(*Tag); ok {
		if t == nil {
			return nil, nil
		}
		return *t, nil
	}
	return Tag{TagID: toInt64(val)}, nil
}

func (f *TagField) GetPrepValue(val any) (any, error) {
	if val == nil {
		return nil, nil
	}
	switch t := val.(type) {
	case Tag:
		return t.TagID, nil
	case *Tag:
		if t == nil {
			return nil, nil
		}
		return t.TagID, nil
	}
	return f.SmallIntegerField.GetPrepValue(val)
}

func (f *TagField) GetDBPrepValue(val any, b backend.Backend, prepared bool) (any, error) {
	if !prepared {
		p, err := f.GetPrepValue(val)
		if err != nil {
			return nil, err
		}
		val = p
	}
	return f.SmallIntegerField.GetDBPrepValue(val, b, true)
}

func (f *TagField) GetDBPrepSave(val any, b backend.Backend) (any, error) {
	return f.GetDBPrepValue(val, b, false)
}

// TestEnum mirrors postgres_tests.test_array enum.Enum.
type TestEnum string

const TestEnumValue1 TestEnum = "value_1"

// EnumField mirrors postgres_tests.fields.EnumField(models.CharField).
type EnumField struct {
	*orm.CharField
}

func NewEnumField(name string, maxLen int, opts ...orm.FieldOption) *EnumField {
	opts = append([]orm.FieldOption{orm.WithMaxLength(maxLen)}, opts...)
	return &EnumField{CharField: orm.NewCharField(name, opts...)}
}

func (f *EnumField) GetPrepValue(val any) (any, error) {
	if e, ok := val.(TestEnum); ok {
		return string(e), nil
	}
	return f.CharField.GetPrepValue(val)
}

// OffByOneField mirrors postgres_tests.fields.OffByOneField(models.IntegerField).
type OffByOneField struct {
	*orm.IntegerField
}

func NewOffByOneField(name string, opts ...orm.FieldOption) *OffByOneField {
	return &OffByOneField{IntegerField: orm.NewIntegerField(name, opts...)}
}

func (f *OffByOneField) GetPlaceholder(val any, b backend.Backend) string {
	return "(%s + 1)"
}

// ArrayFieldSubclass mirrors postgres_tests.models.ArrayFieldSubclass.
func NewArrayFieldSubclass(name string) *orm.ArrayField {
	f := orm.NewArrayField(name, orm.NewIntegerField(""))
	f.Extra = map[string]any{"deconstruct_path": "postgres_tests.models.ArrayFieldSubclass"}
	return f
}

// --- Models ---

type IntegerArrayModel struct {
	orm.BaseModel
	ID    int64
	Field []int64
}

type NullableIntegerArrayModel struct {
	orm.BaseModel
	ID          int64
	Field       []int64
	FieldNested [][]int64
	Order       *int64
}

type CharArrayModel struct {
	orm.BaseModel
	ID    int64
	Field []string
}

type DateTimeArrayModel struct {
	orm.BaseModel
	ID        int64
	Datetimes []time.Time
	Dates     []time.Time
	Times     []time.Time
}

type WithSizeArrayModel struct {
	orm.BaseModel
	ID    int64
	Field []float64
}

type NestedIntegerArrayModel struct {
	orm.BaseModel
	ID    int64
	Field [][]int64
}

type OtherTypesArrayModel struct {
	orm.BaseModel
	ID           int64
	IPs          []string
	UUIDs        []uuid.UUID
	Decimals     []types.Decimal
	Tags         []Tag
	JSON         []map[string]any
	IntRanges    []orm.RangeValue
	BigintRanges []orm.RangeValue
}

type HStoreModel struct {
	orm.BaseModel
	ID         int64
	Field      map[string]any
	ArrayField []map[string]any
}

type ArrayEnumModel struct {
	orm.BaseModel
	ID           int64
	ArrayOfEnums []string
}

type CharFieldModel struct {
	orm.BaseModel
	ID    int64
	Field string
}

type TextFieldModel struct {
	orm.BaseModel
	ID    int64
	Field string
}

type SmallAutoFieldModel struct {
	orm.BaseModel
	ID int16
}

type BigAutoFieldModel struct {
	orm.BaseModel
	ID int64
}

type Scene struct {
	orm.BaseModel
	ID      int64
	Scene   string
	Setting string
}

type Character struct {
	orm.BaseModel
	ID   int64
	Name string
}

type Line struct {
	orm.BaseModel
	ID                   int64
	SceneID              int64
	Scene                *Scene
	CharacterID          int64
	Character            *Character
	Dialogue             *string
	DialogueSearchVector *string
	DialogueConfig       *string
}

type LineSavedSearch struct {
	orm.BaseModel
	ID     int64
	LineID int64
	Line   *Line
	Query  string
}

type RangesModel struct {
	orm.BaseModel
	ID                     int64
	Ints                   *orm.RangeValue
	Bigints                *orm.RangeValue
	Decimals               *orm.RangeValue
	Timestamps             *orm.RangeValue
	TimestampsInner        *orm.RangeValue
	TimestampsClosedBounds *orm.RangeValue
	Dates                  *orm.RangeValue
	DatesInner             *orm.RangeValue
}

type RangeLookupsModel struct {
	orm.BaseModel
	ID           int64
	ParentID     *int64
	Parent       *RangesModel
	Integer      *int64
	BigInteger   *int64
	Float        *float64
	Timestamp    *time.Time
	Date         *time.Time
	SmallInteger *int64
	DecimalField *types.Decimal
}

type AggregateTestModel struct {
	orm.BaseModel
	ID           int64
	CharField    string
	TextField    string
	IntegerField *int64
	BooleanField *bool
	JSONField    any
}

type StatTestModel struct {
	orm.BaseModel
	ID             int64
	Int1           int64
	Int2           int64
	RelatedFieldID *int64
	RelatedField   *AggregateTestModel
}

type NowTestModel struct {
	orm.BaseModel
	ID   int64
	When *time.Time
}

type UUIDTestModel struct {
	orm.BaseModel
	ID   int64
	UUID *uuid.UUID
}

type Room struct {
	orm.BaseModel
	ID     int64
	Number int64
}

type HotelReservation struct {
	orm.BaseModel
	ID           int64
	RoomID       int64
	Room         *Room
	Datespan     *orm.RangeValue
	Start        time.Time
	End          time.Time
	Cancelled    bool
	Requirements any
}

type OffByOneModel struct {
	orm.BaseModel
	ID     int64
	OneOff int64
}

// --- Metadata and Model implementations ---

var pgOnlyModels = map[string]bool{
	"IntegerArrayModel":         true,
	"NullableIntegerArrayModel": true,
	"CharArrayModel":            true,
	"DateTimeArrayModel":        true,
	"WithSizeArrayModel":        true,
	"NestedIntegerArrayModel":   true,
	"OtherTypesArrayModel":      true,
	"HStoreModel":               true,
	"ArrayEnumModel":            true,
	"Line":                      true,
	"LineSavedSearch":           true,
	"RangesModel":               true,
	"RangeLookupsModel":         true,
	"AggregateTestModel":        true,
	"StatTestModel":             true,
	"HotelReservation":          true,
	"OffByOneModel":             true,
}

var (
	pgRegistry = orm.NewRegistry()

	IntegerArrayModelMeta = &orm.ModelMeta{
		AppLabel:   "postgres_tests",
		ModelName:  "integerarraymodel",
		ObjectName: "IntegerArrayModel",
		DBTable:    "postgres_tests_integerarraymodel",
		Managed:    true,
		ManagedSet: true,
		LocalFields: []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
			orm.NewArrayField("field", orm.NewIntegerField(""), orm.WithDefaultFunc(func() any { return []int64{} }), orm.WithBlank()),
		},
		New: func() orm.Model { return NewIntegerArrayModel() },
	}

	NullableIntegerArrayModelMeta = &orm.ModelMeta{
		AppLabel:   "postgres_tests",
		ModelName:  "nullableintegerarraymodel",
		ObjectName: "NullableIntegerArrayModel",
		DBTable:    "postgres_tests_nullableintegerarraymodel",
		Managed:    true,
		ManagedSet: true,
		LocalFields: []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
			orm.NewArrayField("field", orm.NewIntegerField(""), orm.WithBlank(), orm.WithNull()),
			orm.NewArrayField("field_nested", orm.NewArrayField("", orm.NewIntegerField("", orm.WithNull())), orm.WithNull()),
			orm.NewIntegerField("order", orm.WithNull()),
		},
		New: func() orm.Model { return NewNullableIntegerArrayModel() },
	}

	CharArrayModelMeta = &orm.ModelMeta{
		AppLabel:   "postgres_tests",
		ModelName:  "chararraymodel",
		ObjectName: "CharArrayModel",
		DBTable:    "postgres_tests_chararraymodel",
		Managed:    true,
		ManagedSet: true,
		LocalFields: []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
			orm.NewArrayField("field", orm.NewCharField("", orm.WithMaxLength(10))),
		},
		New: func() orm.Model { return NewCharArrayModel() },
	}

	DateTimeArrayModelMeta = &orm.ModelMeta{
		AppLabel:   "postgres_tests",
		ModelName:  "datetimearraymodel",
		ObjectName: "DateTimeArrayModel",
		DBTable:    "postgres_tests_datetimearraymodel",
		Managed:    true,
		ManagedSet: true,
		LocalFields: []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
			orm.NewArrayField("datetimes", orm.NewDateTimeField("")),
			orm.NewArrayField("dates", orm.NewDateField("")),
			orm.NewArrayField("times", orm.NewTimeField("")),
		},
		New: func() orm.Model { return NewDateTimeArrayModel() },
	}

	WithSizeArrayModelMeta = &orm.ModelMeta{
		AppLabel:   "postgres_tests",
		ModelName:  "withsizearraymodel",
		ObjectName: "WithSizeArrayModel",
		DBTable:    "postgres_tests_withsizearraymodel",
		Managed:    true,
		ManagedSet: true,
		LocalFields: []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
			orm.NewArrayField("field", orm.NewFloatField(""), orm.WithArraySize(3)),
		},
		New: func() orm.Model { return NewWithSizeArrayModel() },
	}

	NestedIntegerArrayModelMeta = &orm.ModelMeta{
		AppLabel:   "postgres_tests",
		ModelName:  "nestedintegerarraymodel",
		ObjectName: "NestedIntegerArrayModel",
		DBTable:    "postgres_tests_nestedintegerarraymodel",
		Managed:    true,
		ManagedSet: true,
		LocalFields: []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
			orm.NewArrayField("field", orm.NewArrayField("", orm.NewIntegerField(""))),
		},
		New: func() orm.Model { return NewNestedIntegerArrayModel() },
	}

	OtherTypesArrayModelMeta = &orm.ModelMeta{
		AppLabel:   "postgres_tests",
		ModelName:  "othertypesarraymodel",
		ObjectName: "OtherTypesArrayModel",
		DBTable:    "postgres_tests_othertypesarraymodel",
		Managed:    true,
		ManagedSet: true,
		LocalFields: []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
			orm.NewArrayField("ips", orm.NewGenericIPAddressField(""), orm.WithDefaultFunc(func() any { return []string{} })),
			orm.NewArrayField("uuids", orm.NewUUIDField(""), orm.WithDefaultFunc(func() any { return []uuid.UUID{} })),
			orm.NewArrayField("decimals", orm.NewDecimalField("", 5, 2), orm.WithDefaultFunc(func() any { return []types.Decimal{} })),
			orm.NewArrayField("tags", NewTagField(""), orm.WithBlank(), orm.WithNull()),
			orm.NewArrayField("json", orm.NewJSONField("", orm.WithDefaultFunc(func() any { return map[string]any{} })), orm.WithDefaultFunc(func() any { return []map[string]any{} })),
			orm.NewArrayField("int_ranges", orm.NewIntegerRangeField(""), orm.WithBlank(), orm.WithNull()),
			orm.NewArrayField("bigint_ranges", orm.NewBigIntegerRangeField(""), orm.WithBlank(), orm.WithNull()),
		},
		New: func() orm.Model { return NewOtherTypesArrayModel() },
	}

	HStoreModelMeta = &orm.ModelMeta{
		AppLabel:   "postgres_tests",
		ModelName:  "hstoremodel",
		ObjectName: "HStoreModel",
		DBTable:    "postgres_tests_hstoremodel",
		Managed:    true,
		ManagedSet: true,
		LocalFields: []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
			orm.NewHStoreField("field", orm.WithBlank(), orm.WithNull()),
			orm.NewArrayField("array_field", orm.NewHStoreField(""), orm.WithNull()),
		},
		New: func() orm.Model { return NewHStoreModel() },
	}

	ArrayEnumModelMeta = &orm.ModelMeta{
		AppLabel:   "postgres_tests",
		ModelName:  "arrayenummodel",
		ObjectName: "ArrayEnumModel",
		DBTable:    "postgres_tests_arrayenummodel",
		Managed:    true,
		ManagedSet: true,
		LocalFields: []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
			orm.NewArrayField("array_of_enums", NewEnumField("", 20)),
		},
		New: func() orm.Model { return NewArrayEnumModel() },
	}

	CharFieldModelMeta = &orm.ModelMeta{
		AppLabel:   "postgres_tests",
		ModelName:  "charfieldmodel",
		ObjectName: "CharFieldModel",
		DBTable:    "postgres_tests_charfieldmodel",
		Managed:    true,
		ManagedSet: true,
		LocalFields: []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
			orm.NewCharField("field", orm.WithMaxLength(64)),
		},
		New: func() orm.Model { return NewCharFieldModel() },
	}

	TextFieldModelMeta = &orm.ModelMeta{
		AppLabel:   "postgres_tests",
		ModelName:  "textfieldmodel",
		ObjectName: "TextFieldModel",
		DBTable:    "postgres_tests_textfieldmodel",
		Managed:    true,
		ManagedSet: true,
		LocalFields: []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
			orm.NewTextField("field"),
		},
		New: func() orm.Model { return NewTextFieldModel() },
	}

	SmallAutoFieldModelMeta = &orm.ModelMeta{
		AppLabel:   "postgres_tests",
		ModelName:  "smallautofieldmodel",
		ObjectName: "SmallAutoFieldModel",
		DBTable:    "postgres_tests_smallautofieldmodel",
		Managed:    true,
		ManagedSet: true,
		LocalFields: []orm.Field{
			orm.NewSmallAutoField("id", orm.WithPrimaryKey(), orm.WithBlank(), orm.WithUnique()),
		},
		New: func() orm.Model { return NewSmallAutoFieldModel() },
	}

	BigAutoFieldModelMeta = &orm.ModelMeta{
		AppLabel:   "postgres_tests",
		ModelName:  "bigautofieldmodel",
		ObjectName: "BigAutoFieldModel",
		DBTable:    "postgres_tests_bigautofieldmodel",
		Managed:    true,
		ManagedSet: true,
		LocalFields: []orm.Field{
			orm.NewBigAutoField("id", orm.WithPrimaryKey(), orm.WithBlank(), orm.WithUnique()),
		},
		New: func() orm.Model { return NewBigAutoFieldModel() },
	}

	SceneMeta = &orm.ModelMeta{
		AppLabel:   "postgres_tests",
		ModelName:  "scene",
		ObjectName: "Scene",
		DBTable:    "postgres_tests_scene",
		Managed:    true,
		ManagedSet: true,
		LocalFields: []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
			orm.NewTextField("scene"),
			orm.NewCharField("setting", orm.WithMaxLength(255)),
		},
		New: func() orm.Model { return NewScene() },
	}

	CharacterMeta = &orm.ModelMeta{
		AppLabel:   "postgres_tests",
		ModelName:  "character",
		ObjectName: "Character",
		DBTable:    "postgres_tests_character",
		Managed:    true,
		ManagedSet: true,
		LocalFields: []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
			orm.NewCharField("name", orm.WithMaxLength(255)),
		},
		New: func() orm.Model { return NewCharacter() },
	}

	LineMeta = &orm.ModelMeta{
		AppLabel:   "postgres_tests",
		ModelName:  "line",
		ObjectName: "Line",
		DBTable:    "postgres_tests_line",
		Managed:    true,
		ManagedSet: true,
		LocalFields: []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
			orm.NewForeignKey("scene", "postgres_tests.Scene", orm.WithTargetMeta(SceneMeta), orm.WithOnDelete(types.CASCADE)),
			orm.NewForeignKey("character", "postgres_tests.Character", orm.WithTargetMeta(CharacterMeta), orm.WithOnDelete(types.CASCADE)),
			orm.NewTextField("dialogue", orm.WithBlank(), orm.WithNull()),
			orm.NewSearchVectorField("dialogue_search_vector", orm.WithBlank(), orm.WithNull()),
			orm.NewCharField("dialogue_config", orm.WithMaxLength(100), orm.WithBlank(), orm.WithNull()),
		},
		New: func() orm.Model { return NewLine() },
	}

	LineSavedSearchMeta = &orm.ModelMeta{
		AppLabel:   "postgres_tests",
		ModelName:  "linesavedsearch",
		ObjectName: "LineSavedSearch",
		DBTable:    "postgres_tests_linesavedsearch",
		Managed:    true,
		ManagedSet: true,
		LocalFields: []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
			orm.NewForeignKey("line", "postgres_tests.Line", orm.WithTargetMeta(LineMeta), orm.WithOnDelete(types.CASCADE)),
			orm.NewCharField("query", orm.WithMaxLength(100)),
		},
		New: func() orm.Model { return NewLineSavedSearch() },
	}

	RangesModelMeta = &orm.ModelMeta{
		AppLabel:   "postgres_tests",
		ModelName:  "rangesmodel",
		ObjectName: "RangesModel",
		DBTable:    "postgres_tests_rangesmodel",
		Managed:    true,
		ManagedSet: true,
		LocalFields: []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
			orm.NewIntegerRangeField("ints", orm.WithBlank(), orm.WithNull(), orm.WithDBDefault("'[5,10)'::int4range")),
			orm.NewBigIntegerRangeField("bigints", orm.WithBlank(), orm.WithNull()),
			orm.NewDecimalRangeField("decimals", orm.WithBlank(), orm.WithNull()),
			orm.NewDateTimeRangeField("timestamps", orm.WithBlank(), orm.WithNull()),
			orm.NewDateTimeRangeField("timestamps_inner", orm.WithBlank(), orm.WithNull()),
			orm.NewDateTimeRangeField("timestamps_closed_bounds", orm.WithBlank(), orm.WithNull(), orm.WithDefaultBounds("[]")),
			orm.NewDateRangeField("dates", orm.WithBlank(), orm.WithNull()),
			orm.NewDateRangeField("dates_inner", orm.WithBlank(), orm.WithNull()),
		},
		New: func() orm.Model { return NewRangesModel() },
	}

	RangeLookupsModelMeta = &orm.ModelMeta{
		AppLabel:   "postgres_tests",
		ModelName:  "rangelookupsmodel",
		ObjectName: "RangeLookupsModel",
		DBTable:    "postgres_tests_rangelookupsmodel",
		Managed:    true,
		ManagedSet: true,
		LocalFields: []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
			orm.NewForeignKey("parent", "postgres_tests.RangesModel", orm.WithTargetMeta(RangesModelMeta), orm.WithOnDelete(types.SET_NULL), orm.WithRelFieldOption(orm.WithBlank()), orm.WithRelFieldOption(orm.WithNull())),
			orm.NewIntegerField("integer", orm.WithBlank(), orm.WithNull()),
			orm.NewBigIntegerField("big_integer", orm.WithBlank(), orm.WithNull()),
			orm.NewFloatField("float", orm.WithBlank(), orm.WithNull()),
			orm.NewDateTimeField("timestamp", orm.WithBlank(), orm.WithNull()),
			orm.NewDateField("date", orm.WithBlank(), orm.WithNull()),
			orm.NewSmallIntegerField("small_integer", orm.WithBlank(), orm.WithNull()),
			orm.NewDecimalField("decimal_field", 5, 2, orm.WithBlank(), orm.WithNull()),
		},
		New: func() orm.Model { return NewRangeLookupsModel() },
	}

	AggregateTestModelMeta = &orm.ModelMeta{
		AppLabel:   "postgres_tests",
		ModelName:  "aggregatetestmodel",
		ObjectName: "AggregateTestModel",
		DBTable:    "postgres_tests_aggregatetestmodel",
		Managed:    true,
		ManagedSet: true,
		LocalFields: []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
			orm.NewCharField("char_field", orm.WithMaxLength(30), orm.WithBlank()),
			orm.NewTextField("text_field", orm.WithBlank()),
			orm.NewIntegerField("integer_field", orm.WithNull()),
			orm.NewBooleanField("boolean_field", orm.WithNull()),
			orm.NewJSONField("json_field", orm.WithNull()),
		},
		New: func() orm.Model { return NewAggregateTestModel() },
	}

	StatTestModelMeta = &orm.ModelMeta{
		AppLabel:   "postgres_tests",
		ModelName:  "stattestmodel",
		ObjectName: "StatTestModel",
		DBTable:    "postgres_tests_stattestmodel",
		Managed:    true,
		ManagedSet: true,
		LocalFields: []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
			orm.NewIntegerField("int1"),
			orm.NewIntegerField("int2"),
			orm.NewForeignKey("related_field", "postgres_tests.AggregateTestModel", orm.WithTargetMeta(AggregateTestModelMeta), orm.WithOnDelete(types.SET_NULL), orm.WithRelFieldOption(orm.WithNull())),
		},
		New: func() orm.Model { return NewStatTestModel() },
	}

	NowTestModelMeta = &orm.ModelMeta{
		AppLabel:   "postgres_tests",
		ModelName:  "nowtestmodel",
		ObjectName: "NowTestModel",
		DBTable:    "postgres_tests_nowtestmodel",
		Managed:    true,
		ManagedSet: true,
		LocalFields: []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
			orm.NewDateTimeField("when", orm.WithNull(), orm.WithDefault(nil)),
		},
		New: func() orm.Model { return NewNowTestModel() },
	}

	UUIDTestModelMeta = &orm.ModelMeta{
		AppLabel:   "postgres_tests",
		ModelName:  "uuidtestmodel",
		ObjectName: "UUIDTestModel",
		DBTable:    "postgres_tests_uuidtestmodel",
		Managed:    true,
		ManagedSet: true,
		LocalFields: []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
			orm.NewUUIDField("uuid", orm.WithNull(), orm.WithDefault(nil)),
		},
		New: func() orm.Model { return NewUUIDTestModel() },
	}

	RoomMeta = &orm.ModelMeta{
		AppLabel:   "postgres_tests",
		ModelName:  "room",
		ObjectName: "Room",
		DBTable:    "postgres_tests_room",
		Managed:    true,
		ManagedSet: true,
		LocalFields: []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
			orm.NewIntegerField("number", orm.WithUnique()),
		},
		New: func() orm.Model { return NewRoom() },
	}

	HotelReservationMeta = &orm.ModelMeta{
		AppLabel:   "postgres_tests",
		ModelName:  "hotelreservation",
		ObjectName: "HotelReservation",
		DBTable:    "postgres_tests_hotelreservation",
		Managed:    true,
		ManagedSet: true,
		LocalFields: []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
			orm.NewForeignKey("room", "postgres_tests.Room", orm.WithTargetMeta(RoomMeta), orm.WithOnDelete(types.CASCADE)),
			orm.NewDateRangeField("datespan"),
			orm.NewDateTimeField("start"),
			orm.NewDateTimeField("end"),
			orm.NewBooleanField("cancelled", orm.WithDefault(false)),
			orm.NewJSONField("requirements", orm.WithBlank(), orm.WithNull()),
		},
		New: func() orm.Model { return NewHotelReservation() },
	}

	OffByOneModelMeta = &orm.ModelMeta{
		AppLabel:   "postgres_tests",
		ModelName:  "offbyonemodel",
		ObjectName: "OffByOneModel",
		DBTable:    "postgres_tests_offbyonemodel",
		Managed:    true,
		ManagedSet: true,
		LocalFields: []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
			NewOffByOneField("one_off"),
		},
		New: func() orm.Model { return NewOffByOneModel() },
	}
)

func init() {
	pgRegistry.Register(
		IntegerArrayModelMeta,
		NullableIntegerArrayModelMeta,
		CharArrayModelMeta,
		DateTimeArrayModelMeta,
		WithSizeArrayModelMeta,
		NestedIntegerArrayModelMeta,
		OtherTypesArrayModelMeta,
		HStoreModelMeta,
		ArrayEnumModelMeta,
		CharFieldModelMeta,
		TextFieldModelMeta,
		SmallAutoFieldModelMeta,
		BigAutoFieldModelMeta,
		SceneMeta,
		CharacterMeta,
		LineMeta,
		LineSavedSearchMeta,
		RangesModelMeta,
		RangeLookupsModelMeta,
		AggregateTestModelMeta,
		StatTestModelMeta,
		NowTestModelMeta,
		UUIDTestModelMeta,
		RoomMeta,
		HotelReservationMeta,
		OffByOneModelMeta,
	)
}

func pgModelFilter(b backend.Backend, m *orm.ModelMeta) bool {
	if b != nil && b.Vendor() != "postgresql" && pgOnlyModels[m.ObjectName] {
		return false
	}
	return true
}

func ensurePGExtensions(t *testing.T) {
	t.Helper()
	db, err := ormtest.OpenTestDB()
	if err != nil {
		t.Fatalf("OpenTestDB failed: %v", err)
	}
	defer db.Close()
	if db.Backend() == nil || db.Backend().Vendor() != "postgresql" {
		return
	}
	ctx := context.Background()
	for _, ext := range []string{"bloom", "btree_gin", "btree_gist", "citext", "hstore", "pg_trgm", "unaccent"} {
		if _, err := db.ExecContext(ctx, "CREATE EXTENSION IF NOT EXISTS "+db.Backend().Operations().QuoteName(ext)); err != nil {
			t.Fatalf("CREATE EXTENSION IF NOT EXISTS %s failed: %v", ext, err)
		}
	}
	orm.ClearOIDCache()
}

func setupPostgresSuite(t *testing.T) *ormtest.Suite {
	t.Helper()
	ensurePGExtensions(t)
	return ormtest.NewSuite(t, ormtest.Config{
		Registry:    pgRegistry,
		ModelFilter: pgModelFilter,
	})
}

func requirePostgres(t *testing.T, db *conn.DB) {
	t.Helper()
	if db == nil || db.Backend() == nil || db.Backend().Vendor() != "postgresql" {
		t.Skip("PostgreSQL specific test")
	}
}

// --- Constructors and Model interface implementations ---

func NewIntegerArrayModel() *IntegerArrayModel {
	m := &IntegerArrayModel{Field: []int64{}}
	m.State().Adding = true
	return m
}
func (m *IntegerArrayModel) ModelMeta() *orm.ModelMeta { return IntegerArrayModelMeta }
func (m *IntegerArrayModel) PK() any                   { return m.ID }
func (m *IntegerArrayModel) SetPK(v any) error         { return m.SetFieldValue("id", v) }
func (m *IntegerArrayModel) GetFieldValue(att string) (any, error) {
	switch att {
	case "id":
		return m.ID, nil
	case "field":
		return m.Field, nil
	}
	return nil, dberr.NewFieldDoesNotExistError("IntegerArrayModel", att, "", nil)
}
func (m *IntegerArrayModel) SetFieldValue(att string, val any) error {
	switch att {
	case "id":
		m.ID = toInt64(val)
		return nil
	case "field":
		m.Field = toInt64Slice(val)
		return nil
	}
	return dberr.NewFieldDoesNotExistError("IntegerArrayModel", att, "", nil)
}

func NewNullableIntegerArrayModel() *NullableIntegerArrayModel {
	m := &NullableIntegerArrayModel{}
	m.State().Adding = true
	return m
}
func (m *NullableIntegerArrayModel) ModelMeta() *orm.ModelMeta { return NullableIntegerArrayModelMeta }
func (m *NullableIntegerArrayModel) PK() any                   { return m.ID }
func (m *NullableIntegerArrayModel) SetPK(v any) error         { return m.SetFieldValue("id", v) }
func (m *NullableIntegerArrayModel) GetFieldValue(att string) (any, error) {
	switch att {
	case "id":
		return m.ID, nil
	case "field":
		return m.Field, nil
	case "field_nested":
		return m.FieldNested, nil
	case "order":
		return m.Order, nil
	}
	return nil, dberr.NewFieldDoesNotExistError("NullableIntegerArrayModel", att, "", nil)
}
func (m *NullableIntegerArrayModel) SetFieldValue(att string, val any) error {
	switch att {
	case "id":
		m.ID = toInt64(val)
		return nil
	case "field":
		m.Field = toInt64Slice(val)
		return nil
	case "field_nested":
		m.FieldNested = toNestedInt64Slice(val)
		return nil
	case "order":
		m.Order = toInt64Ptr(val)
		return nil
	}
	return dberr.NewFieldDoesNotExistError("NullableIntegerArrayModel", att, "", nil)
}

func NewCharArrayModel() *CharArrayModel {
	m := &CharArrayModel{}
	m.State().Adding = true
	return m
}
func (m *CharArrayModel) ModelMeta() *orm.ModelMeta { return CharArrayModelMeta }
func (m *CharArrayModel) PK() any                   { return m.ID }
func (m *CharArrayModel) SetPK(v any) error         { return m.SetFieldValue("id", v) }
func (m *CharArrayModel) GetFieldValue(att string) (any, error) {
	switch att {
	case "id":
		return m.ID, nil
	case "field":
		return m.Field, nil
	}
	return nil, dberr.NewFieldDoesNotExistError("CharArrayModel", att, "", nil)
}
func (m *CharArrayModel) SetFieldValue(att string, val any) error {
	switch att {
	case "id":
		m.ID = toInt64(val)
		return nil
	case "field":
		m.Field = toStringSlice(val)
		return nil
	}
	return dberr.NewFieldDoesNotExistError("CharArrayModel", att, "", nil)
}

func NewDateTimeArrayModel() *DateTimeArrayModel {
	m := &DateTimeArrayModel{}
	m.State().Adding = true
	return m
}
func (m *DateTimeArrayModel) ModelMeta() *orm.ModelMeta { return DateTimeArrayModelMeta }
func (m *DateTimeArrayModel) PK() any                   { return m.ID }
func (m *DateTimeArrayModel) SetPK(v any) error         { return m.SetFieldValue("id", v) }
func (m *DateTimeArrayModel) GetFieldValue(att string) (any, error) {
	switch att {
	case "id":
		return m.ID, nil
	case "datetimes":
		return m.Datetimes, nil
	case "dates":
		return m.Dates, nil
	case "times":
		return m.Times, nil
	}
	return nil, dberr.NewFieldDoesNotExistError("DateTimeArrayModel", att, "", nil)
}
func (m *DateTimeArrayModel) SetFieldValue(att string, val any) error {
	switch att {
	case "id":
		m.ID = toInt64(val)
		return nil
	case "datetimes":
		m.Datetimes = toTimeSlice(val)
		return nil
	case "dates":
		m.Dates = toTimeSlice(val)
		return nil
	case "times":
		m.Times = toTimeSlice(val)
		return nil
	}
	return dberr.NewFieldDoesNotExistError("DateTimeArrayModel", att, "", nil)
}

func NewWithSizeArrayModel() *WithSizeArrayModel {
	m := &WithSizeArrayModel{}
	m.State().Adding = true
	return m
}
func (m *WithSizeArrayModel) ModelMeta() *orm.ModelMeta { return WithSizeArrayModelMeta }
func (m *WithSizeArrayModel) PK() any                   { return m.ID }
func (m *WithSizeArrayModel) SetPK(v any) error         { return m.SetFieldValue("id", v) }
func (m *WithSizeArrayModel) GetFieldValue(att string) (any, error) {
	switch att {
	case "id":
		return m.ID, nil
	case "field":
		return m.Field, nil
	}
	return nil, dberr.NewFieldDoesNotExistError("WithSizeArrayModel", att, "", nil)
}
func (m *WithSizeArrayModel) SetFieldValue(att string, val any) error {
	switch att {
	case "id":
		m.ID = toInt64(val)
		return nil
	case "field":
		m.Field = toFloat64Slice(val)
		return nil
	}
	return dberr.NewFieldDoesNotExistError("WithSizeArrayModel", att, "", nil)
}

func NewNestedIntegerArrayModel() *NestedIntegerArrayModel {
	m := &NestedIntegerArrayModel{}
	m.State().Adding = true
	return m
}
func (m *NestedIntegerArrayModel) ModelMeta() *orm.ModelMeta { return NestedIntegerArrayModelMeta }
func (m *NestedIntegerArrayModel) PK() any                   { return m.ID }
func (m *NestedIntegerArrayModel) SetPK(v any) error         { return m.SetFieldValue("id", v) }
func (m *NestedIntegerArrayModel) GetFieldValue(att string) (any, error) {
	switch att {
	case "id":
		return m.ID, nil
	case "field":
		return m.Field, nil
	}
	return nil, dberr.NewFieldDoesNotExistError("NestedIntegerArrayModel", att, "", nil)
}
func (m *NestedIntegerArrayModel) SetFieldValue(att string, val any) error {
	switch att {
	case "id":
		m.ID = toInt64(val)
		return nil
	case "field":
		m.Field = toNestedInt64Slice(val)
		return nil
	}
	return dberr.NewFieldDoesNotExistError("NestedIntegerArrayModel", att, "", nil)
}

func NewOtherTypesArrayModel() *OtherTypesArrayModel {
	m := &OtherTypesArrayModel{
		IPs:      []string{},
		UUIDs:    []uuid.UUID{},
		Decimals: []types.Decimal{},
		JSON:     []map[string]any{},
	}
	m.State().Adding = true
	return m
}
func (m *OtherTypesArrayModel) ModelMeta() *orm.ModelMeta { return OtherTypesArrayModelMeta }
func (m *OtherTypesArrayModel) PK() any                   { return m.ID }
func (m *OtherTypesArrayModel) SetPK(v any) error         { return m.SetFieldValue("id", v) }
func (m *OtherTypesArrayModel) GetFieldValue(att string) (any, error) {
	switch att {
	case "id":
		return m.ID, nil
	case "ips":
		return m.IPs, nil
	case "uuids":
		return m.UUIDs, nil
	case "decimals":
		return m.Decimals, nil
	case "tags":
		return m.Tags, nil
	case "json":
		return m.JSON, nil
	case "int_ranges":
		return m.IntRanges, nil
	case "bigint_ranges":
		return m.BigintRanges, nil
	}
	return nil, dberr.NewFieldDoesNotExistError("OtherTypesArrayModel", att, "", nil)
}
func (m *OtherTypesArrayModel) SetFieldValue(att string, val any) error {
	switch att {
	case "id":
		m.ID = toInt64(val)
		return nil
	case "ips":
		m.IPs = toStringSlice(val)
		return nil
	case "uuids":
		m.UUIDs = toUUIDSlice(val)
		return nil
	case "decimals":
		m.Decimals = toDecimalSlice(val)
		return nil
	case "tags":
		m.Tags = toTagSlice(val)
		return nil
	case "json":
		m.JSON = toMapSlice(val)
		return nil
	case "int_ranges":
		m.IntRanges = toRangeSlice(val)
		return nil
	case "bigint_ranges":
		m.BigintRanges = toRangeSlice(val)
		return nil
	}
	return dberr.NewFieldDoesNotExistError("OtherTypesArrayModel", att, "", nil)
}

func NewHStoreModel() *HStoreModel {
	m := &HStoreModel{}
	m.State().Adding = true
	return m
}
func (m *HStoreModel) ModelMeta() *orm.ModelMeta { return HStoreModelMeta }
func (m *HStoreModel) PK() any                   { return m.ID }
func (m *HStoreModel) SetPK(v any) error         { return m.SetFieldValue("id", v) }
func (m *HStoreModel) GetFieldValue(att string) (any, error) {
	switch att {
	case "id":
		return m.ID, nil
	case "field":
		return m.Field, nil
	case "array_field":
		return m.ArrayField, nil
	}
	return nil, dberr.NewFieldDoesNotExistError("HStoreModel", att, "", nil)
}
func (m *HStoreModel) SetFieldValue(att string, val any) error {
	switch att {
	case "id":
		m.ID = toInt64(val)
		return nil
	case "field":
		m.Field = toStringAnyMap(val)
		return nil
	case "array_field":
		m.ArrayField = toMapSlice(val)
		return nil
	}
	return dberr.NewFieldDoesNotExistError("HStoreModel", att, "", nil)
}

func NewArrayEnumModel() *ArrayEnumModel {
	m := &ArrayEnumModel{}
	m.State().Adding = true
	return m
}
func (m *ArrayEnumModel) ModelMeta() *orm.ModelMeta { return ArrayEnumModelMeta }
func (m *ArrayEnumModel) PK() any                   { return m.ID }
func (m *ArrayEnumModel) SetPK(v any) error         { return m.SetFieldValue("id", v) }
func (m *ArrayEnumModel) GetFieldValue(att string) (any, error) {
	switch att {
	case "id":
		return m.ID, nil
	case "array_of_enums":
		return m.ArrayOfEnums, nil
	}
	return nil, dberr.NewFieldDoesNotExistError("ArrayEnumModel", att, "", nil)
}
func (m *ArrayEnumModel) SetFieldValue(att string, val any) error {
	switch att {
	case "id":
		m.ID = toInt64(val)
		return nil
	case "array_of_enums":
		m.ArrayOfEnums = toStringSlice(val)
		return nil
	}
	return dberr.NewFieldDoesNotExistError("ArrayEnumModel", att, "", nil)
}

func NewCharFieldModel() *CharFieldModel {
	m := &CharFieldModel{}
	m.State().Adding = true
	return m
}
func (m *CharFieldModel) ModelMeta() *orm.ModelMeta { return CharFieldModelMeta }
func (m *CharFieldModel) PK() any                   { return m.ID }
func (m *CharFieldModel) SetPK(v any) error         { return m.SetFieldValue("id", v) }
func (m *CharFieldModel) GetFieldValue(att string) (any, error) {
	switch att {
	case "id":
		return m.ID, nil
	case "field":
		return m.Field, nil
	}
	return nil, dberr.NewFieldDoesNotExistError("CharFieldModel", att, "", nil)
}
func (m *CharFieldModel) SetFieldValue(att string, val any) error {
	switch att {
	case "id":
		m.ID = toInt64(val)
		return nil
	case "field":
		m.Field = toString(val)
		return nil
	}
	return dberr.NewFieldDoesNotExistError("CharFieldModel", att, "", nil)
}

func NewTextFieldModel() *TextFieldModel {
	m := &TextFieldModel{}
	m.State().Adding = true
	return m
}
func (m *TextFieldModel) ModelMeta() *orm.ModelMeta { return TextFieldModelMeta }
func (m *TextFieldModel) PK() any                   { return m.ID }
func (m *TextFieldModel) SetPK(v any) error         { return m.SetFieldValue("id", v) }
func (m *TextFieldModel) GetFieldValue(att string) (any, error) {
	switch att {
	case "id":
		return m.ID, nil
	case "field":
		return m.Field, nil
	}
	return nil, dberr.NewFieldDoesNotExistError("TextFieldModel", att, "", nil)
}
func (m *TextFieldModel) SetFieldValue(att string, val any) error {
	switch att {
	case "id":
		m.ID = toInt64(val)
		return nil
	case "field":
		m.Field = toString(val)
		return nil
	}
	return dberr.NewFieldDoesNotExistError("TextFieldModel", att, "", nil)
}

func NewSmallAutoFieldModel() *SmallAutoFieldModel {
	m := &SmallAutoFieldModel{}
	m.State().Adding = true
	return m
}
func (m *SmallAutoFieldModel) ModelMeta() *orm.ModelMeta { return SmallAutoFieldModelMeta }
func (m *SmallAutoFieldModel) PK() any                   { return m.ID }
func (m *SmallAutoFieldModel) SetPK(v any) error         { return m.SetFieldValue("id", v) }
func (m *SmallAutoFieldModel) GetFieldValue(att string) (any, error) {
	if att == "id" {
		return m.ID, nil
	}
	return nil, dberr.NewFieldDoesNotExistError("SmallAutoFieldModel", att, "", nil)
}
func (m *SmallAutoFieldModel) SetFieldValue(att string, val any) error {
	if att == "id" {
		m.ID = int16(toInt64(val))
		return nil
	}
	return dberr.NewFieldDoesNotExistError("SmallAutoFieldModel", att, "", nil)
}

func NewBigAutoFieldModel() *BigAutoFieldModel {
	m := &BigAutoFieldModel{}
	m.State().Adding = true
	return m
}
func (m *BigAutoFieldModel) ModelMeta() *orm.ModelMeta { return BigAutoFieldModelMeta }
func (m *BigAutoFieldModel) PK() any                   { return m.ID }
func (m *BigAutoFieldModel) SetPK(v any) error         { return m.SetFieldValue("id", v) }
func (m *BigAutoFieldModel) GetFieldValue(att string) (any, error) {
	if att == "id" {
		return m.ID, nil
	}
	return nil, dberr.NewFieldDoesNotExistError("BigAutoFieldModel", att, "", nil)
}
func (m *BigAutoFieldModel) SetFieldValue(att string, val any) error {
	if att == "id" {
		m.ID = toInt64(val)
		return nil
	}
	return dberr.NewFieldDoesNotExistError("BigAutoFieldModel", att, "", nil)
}

func NewScene() *Scene {
	m := &Scene{}
	m.State().Adding = true
	return m
}
func (m *Scene) ModelMeta() *orm.ModelMeta { return SceneMeta }
func (m *Scene) PK() any                   { return m.ID }
func (m *Scene) SetPK(v any) error         { return m.SetFieldValue("id", v) }
func (m *Scene) GetFieldValue(att string) (any, error) {
	switch att {
	case "id":
		return m.ID, nil
	case "scene":
		return m.Scene, nil
	case "setting":
		return m.Setting, nil
	}
	return nil, dberr.NewFieldDoesNotExistError("Scene", att, "", nil)
}
func (m *Scene) SetFieldValue(att string, val any) error {
	switch att {
	case "id":
		m.ID = toInt64(val)
		return nil
	case "scene":
		m.Scene = toString(val)
		return nil
	case "setting":
		m.Setting = toString(val)
		return nil
	}
	return dberr.NewFieldDoesNotExistError("Scene", att, "", nil)
}

func NewCharacter() *Character {
	m := &Character{}
	m.State().Adding = true
	return m
}
func (m *Character) ModelMeta() *orm.ModelMeta { return CharacterMeta }
func (m *Character) PK() any                   { return m.ID }
func (m *Character) SetPK(v any) error         { return m.SetFieldValue("id", v) }
func (m *Character) GetFieldValue(att string) (any, error) {
	switch att {
	case "id":
		return m.ID, nil
	case "name":
		return m.Name, nil
	}
	return nil, dberr.NewFieldDoesNotExistError("Character", att, "", nil)
}
func (m *Character) SetFieldValue(att string, val any) error {
	switch att {
	case "id":
		m.ID = toInt64(val)
		return nil
	case "name":
		m.Name = toString(val)
		return nil
	}
	return dberr.NewFieldDoesNotExistError("Character", att, "", nil)
}

func NewLine() *Line {
	m := &Line{}
	m.State().Adding = true
	return m
}
func (m *Line) ModelMeta() *orm.ModelMeta { return LineMeta }
func (m *Line) PK() any                   { return m.ID }
func (m *Line) SetPK(v any) error         { return m.SetFieldValue("id", v) }
func (m *Line) GetFieldValue(att string) (any, error) {
	switch att {
	case "id":
		return m.ID, nil
	case "scene_id":
		return m.SceneID, nil
	case "scene":
		return m.Scene, nil
	case "character_id":
		return m.CharacterID, nil
	case "character":
		return m.Character, nil
	case "dialogue":
		return m.Dialogue, nil
	case "dialogue_search_vector":
		return m.DialogueSearchVector, nil
	case "dialogue_config":
		return m.DialogueConfig, nil
	}
	return nil, dberr.NewFieldDoesNotExistError("Line", att, "", nil)
}
func (m *Line) SetFieldValue(att string, val any) error {
	switch att {
	case "id":
		m.ID = toInt64(val)
		return nil
	case "scene_id":
		m.SceneID = toInt64(val)
		return nil
	case "scene":
		if val == nil {
			m.Scene = nil
			m.SceneID = 0
			return nil
		}
		if s, ok := val.(*Scene); ok {
			m.Scene = s
			if s != nil {
				m.SceneID = s.ID
			}
			return nil
		}
		m.SceneID = toInt64(val)
		return nil
	case "character_id":
		m.CharacterID = toInt64(val)
		return nil
	case "character":
		if val == nil {
			m.Character = nil
			m.CharacterID = 0
			return nil
		}
		if c, ok := val.(*Character); ok {
			m.Character = c
			if c != nil {
				m.CharacterID = c.ID
			}
			return nil
		}
		m.CharacterID = toInt64(val)
		return nil
	case "dialogue":
		m.Dialogue = toStringPtr(val)
		return nil
	case "dialogue_search_vector":
		m.DialogueSearchVector = toStringPtr(val)
		return nil
	case "dialogue_config":
		m.DialogueConfig = toStringPtr(val)
		return nil
	}
	return dberr.NewFieldDoesNotExistError("Line", att, "", nil)
}

func NewLineSavedSearch() *LineSavedSearch {
	m := &LineSavedSearch{}
	m.State().Adding = true
	return m
}
func (m *LineSavedSearch) ModelMeta() *orm.ModelMeta { return LineSavedSearchMeta }
func (m *LineSavedSearch) PK() any                   { return m.ID }
func (m *LineSavedSearch) SetPK(v any) error         { return m.SetFieldValue("id", v) }
func (m *LineSavedSearch) GetFieldValue(att string) (any, error) {
	switch att {
	case "id":
		return m.ID, nil
	case "line_id":
		return m.LineID, nil
	case "line":
		return m.Line, nil
	case "query":
		return m.Query, nil
	}
	return nil, dberr.NewFieldDoesNotExistError("LineSavedSearch", att, "", nil)
}
func (m *LineSavedSearch) SetFieldValue(att string, val any) error {
	switch att {
	case "id":
		m.ID = toInt64(val)
		return nil
	case "line_id":
		m.LineID = toInt64(val)
		return nil
	case "line":
		if val == nil {
			m.Line = nil
			m.LineID = 0
			return nil
		}
		if l, ok := val.(*Line); ok {
			m.Line = l
			if l != nil {
				m.LineID = l.ID
			}
			return nil
		}
		m.LineID = toInt64(val)
		return nil
	case "query":
		m.Query = toString(val)
		return nil
	}
	return dberr.NewFieldDoesNotExistError("LineSavedSearch", att, "", nil)
}

func NewRangesModel() *RangesModel {
	m := &RangesModel{}
	m.State().Adding = true
	return m
}
func (m *RangesModel) ModelMeta() *orm.ModelMeta { return RangesModelMeta }
func (m *RangesModel) PK() any                   { return m.ID }
func (m *RangesModel) SetPK(v any) error         { return m.SetFieldValue("id", v) }
func (m *RangesModel) GetFieldValue(att string) (any, error) {
	switch att {
	case "id":
		return m.ID, nil
	case "ints":
		return m.Ints, nil
	case "bigints":
		return m.Bigints, nil
	case "decimals":
		return m.Decimals, nil
	case "timestamps":
		return m.Timestamps, nil
	case "timestamps_inner":
		return m.TimestampsInner, nil
	case "timestamps_closed_bounds":
		return m.TimestampsClosedBounds, nil
	case "dates":
		return m.Dates, nil
	case "dates_inner":
		return m.DatesInner, nil
	}
	return nil, dberr.NewFieldDoesNotExistError("RangesModel", att, "", nil)
}
func (m *RangesModel) SetFieldValue(att string, val any) error {
	switch att {
	case "id":
		m.ID = toInt64(val)
		return nil
	case "ints":
		m.Ints = toRangePtr(val)
		return nil
	case "bigints":
		m.Bigints = toRangePtr(val)
		return nil
	case "decimals":
		m.Decimals = toRangePtr(val)
		return nil
	case "timestamps":
		m.Timestamps = toRangePtr(val)
		return nil
	case "timestamps_inner":
		m.TimestampsInner = toRangePtr(val)
		return nil
	case "timestamps_closed_bounds":
		m.TimestampsClosedBounds = toRangePtr(val)
		return nil
	case "dates":
		m.Dates = toRangePtr(val)
		return nil
	case "dates_inner":
		m.DatesInner = toRangePtr(val)
		return nil
	}
	return dberr.NewFieldDoesNotExistError("RangesModel", att, "", nil)
}

func NewRangeLookupsModel() *RangeLookupsModel {
	m := &RangeLookupsModel{}
	m.State().Adding = true
	return m
}
func (m *RangeLookupsModel) ModelMeta() *orm.ModelMeta { return RangeLookupsModelMeta }
func (m *RangeLookupsModel) PK() any                   { return m.ID }
func (m *RangeLookupsModel) SetPK(v any) error         { return m.SetFieldValue("id", v) }
func (m *RangeLookupsModel) GetFieldValue(att string) (any, error) {
	switch att {
	case "id":
		return m.ID, nil
	case "parent_id":
		return m.ParentID, nil
	case "parent":
		return m.Parent, nil
	case "integer":
		return m.Integer, nil
	case "big_integer":
		return m.BigInteger, nil
	case "float":
		return m.Float, nil
	case "timestamp":
		return m.Timestamp, nil
	case "date":
		return m.Date, nil
	case "small_integer":
		return m.SmallInteger, nil
	case "decimal_field":
		return m.DecimalField, nil
	}
	return nil, dberr.NewFieldDoesNotExistError("RangeLookupsModel", att, "", nil)
}
func (m *RangeLookupsModel) SetFieldValue(att string, val any) error {
	switch att {
	case "id":
		m.ID = toInt64(val)
		return nil
	case "parent_id":
		m.ParentID = toInt64Ptr(val)
		return nil
	case "parent":
		if val == nil {
			m.Parent = nil
			m.ParentID = nil
			return nil
		}
		if p, ok := val.(*RangesModel); ok {
			m.Parent = p
			if p != nil {
				id := p.ID
				m.ParentID = &id
			} else {
				m.ParentID = nil
			}
			return nil
		}
		m.ParentID = toInt64Ptr(val)
		return nil
	case "integer":
		m.Integer = toInt64Ptr(val)
		return nil
	case "big_integer":
		m.BigInteger = toInt64Ptr(val)
		return nil
	case "float":
		m.Float = toFloat64Ptr(val)
		return nil
	case "timestamp":
		m.Timestamp = toTimePtr(val)
		return nil
	case "date":
		m.Date = toTimePtr(val)
		return nil
	case "small_integer":
		m.SmallInteger = toInt64Ptr(val)
		return nil
	case "decimal_field":
		m.DecimalField = toDecimalPtr(val)
		return nil
	}
	return dberr.NewFieldDoesNotExistError("RangeLookupsModel", att, "", nil)
}

func NewAggregateTestModel() *AggregateTestModel {
	m := &AggregateTestModel{}
	m.State().Adding = true
	return m
}
func (m *AggregateTestModel) ModelMeta() *orm.ModelMeta { return AggregateTestModelMeta }
func (m *AggregateTestModel) PK() any                   { return m.ID }
func (m *AggregateTestModel) SetPK(v any) error         { return m.SetFieldValue("id", v) }
func (m *AggregateTestModel) GetFieldValue(att string) (any, error) {
	switch att {
	case "id":
		return m.ID, nil
	case "char_field":
		return m.CharField, nil
	case "text_field":
		return m.TextField, nil
	case "integer_field":
		return m.IntegerField, nil
	case "boolean_field":
		return m.BooleanField, nil
	case "json_field":
		return m.JSONField, nil
	}
	return nil, dberr.NewFieldDoesNotExistError("AggregateTestModel", att, "", nil)
}
func (m *AggregateTestModel) SetFieldValue(att string, val any) error {
	switch att {
	case "id":
		m.ID = toInt64(val)
		return nil
	case "char_field":
		m.CharField = toString(val)
		return nil
	case "text_field":
		m.TextField = toString(val)
		return nil
	case "integer_field":
		m.IntegerField = toInt64Ptr(val)
		return nil
	case "boolean_field":
		m.BooleanField = toBoolPtr(val)
		return nil
	case "json_field":
		m.JSONField = decodeJSONValue(val)
		return nil
	}
	return dberr.NewFieldDoesNotExistError("AggregateTestModel", att, "", nil)
}

func NewStatTestModel() *StatTestModel {
	m := &StatTestModel{}
	m.State().Adding = true
	return m
}
func (m *StatTestModel) ModelMeta() *orm.ModelMeta { return StatTestModelMeta }
func (m *StatTestModel) PK() any                   { return m.ID }
func (m *StatTestModel) SetPK(v any) error         { return m.SetFieldValue("id", v) }
func (m *StatTestModel) GetFieldValue(att string) (any, error) {
	switch att {
	case "id":
		return m.ID, nil
	case "int1":
		return m.Int1, nil
	case "int2":
		return m.Int2, nil
	case "related_field_id":
		return m.RelatedFieldID, nil
	case "related_field":
		return m.RelatedField, nil
	}
	return nil, dberr.NewFieldDoesNotExistError("StatTestModel", att, "", nil)
}
func (m *StatTestModel) SetFieldValue(att string, val any) error {
	switch att {
	case "id":
		m.ID = toInt64(val)
		return nil
	case "int1":
		m.Int1 = toInt64(val)
		return nil
	case "int2":
		m.Int2 = toInt64(val)
		return nil
	case "related_field_id":
		m.RelatedFieldID = toInt64Ptr(val)
		return nil
	case "related_field":
		if val == nil {
			m.RelatedField = nil
			m.RelatedFieldID = nil
			return nil
		}
		if r, ok := val.(*AggregateTestModel); ok {
			m.RelatedField = r
			if r != nil {
				id := r.ID
				m.RelatedFieldID = &id
			} else {
				m.RelatedFieldID = nil
			}
			return nil
		}
		m.RelatedFieldID = toInt64Ptr(val)
		return nil
	}
	return dberr.NewFieldDoesNotExistError("StatTestModel", att, "", nil)
}

func NewNowTestModel() *NowTestModel {
	m := &NowTestModel{}
	m.State().Adding = true
	return m
}
func (m *NowTestModel) ModelMeta() *orm.ModelMeta { return NowTestModelMeta }
func (m *NowTestModel) PK() any                   { return m.ID }
func (m *NowTestModel) SetPK(v any) error         { return m.SetFieldValue("id", v) }
func (m *NowTestModel) GetFieldValue(att string) (any, error) {
	switch att {
	case "id":
		return m.ID, nil
	case "when":
		return m.When, nil
	}
	return nil, dberr.NewFieldDoesNotExistError("NowTestModel", att, "", nil)
}
func (m *NowTestModel) SetFieldValue(att string, val any) error {
	switch att {
	case "id":
		m.ID = toInt64(val)
		return nil
	case "when":
		m.When = toTimePtr(val)
		return nil
	}
	return dberr.NewFieldDoesNotExistError("NowTestModel", att, "", nil)
}

func NewUUIDTestModel() *UUIDTestModel {
	m := &UUIDTestModel{}
	m.State().Adding = true
	return m
}
func (m *UUIDTestModel) ModelMeta() *orm.ModelMeta { return UUIDTestModelMeta }
func (m *UUIDTestModel) PK() any                   { return m.ID }
func (m *UUIDTestModel) SetPK(v any) error         { return m.SetFieldValue("id", v) }
func (m *UUIDTestModel) GetFieldValue(att string) (any, error) {
	switch att {
	case "id":
		return m.ID, nil
	case "uuid":
		return m.UUID, nil
	}
	return nil, dberr.NewFieldDoesNotExistError("UUIDTestModel", att, "", nil)
}
func (m *UUIDTestModel) SetFieldValue(att string, val any) error {
	switch att {
	case "id":
		m.ID = toInt64(val)
		return nil
	case "uuid":
		m.UUID = toUUIDPtr(val)
		return nil
	}
	return dberr.NewFieldDoesNotExistError("UUIDTestModel", att, "", nil)
}

func NewRoom() *Room {
	m := &Room{}
	m.State().Adding = true
	return m
}
func (m *Room) ModelMeta() *orm.ModelMeta { return RoomMeta }
func (m *Room) PK() any                   { return m.ID }
func (m *Room) SetPK(v any) error         { return m.SetFieldValue("id", v) }
func (m *Room) GetFieldValue(att string) (any, error) {
	switch att {
	case "id":
		return m.ID, nil
	case "number":
		return m.Number, nil
	}
	return nil, dberr.NewFieldDoesNotExistError("Room", att, "", nil)
}
func (m *Room) SetFieldValue(att string, val any) error {
	switch att {
	case "id":
		m.ID = toInt64(val)
		return nil
	case "number":
		m.Number = toInt64(val)
		return nil
	}
	return dberr.NewFieldDoesNotExistError("Room", att, "", nil)
}

func NewHotelReservation() *HotelReservation {
	m := &HotelReservation{}
	m.State().Adding = true
	return m
}
func (m *HotelReservation) ModelMeta() *orm.ModelMeta { return HotelReservationMeta }
func (m *HotelReservation) PK() any                   { return m.ID }
func (m *HotelReservation) SetPK(v any) error         { return m.SetFieldValue("id", v) }
func (m *HotelReservation) GetFieldValue(att string) (any, error) {
	switch att {
	case "id":
		return m.ID, nil
	case "room_id":
		return m.RoomID, nil
	case "room":
		return m.Room, nil
	case "datespan":
		return m.Datespan, nil
	case "start":
		return m.Start, nil
	case "end":
		return m.End, nil
	case "cancelled":
		return m.Cancelled, nil
	case "requirements":
		return m.Requirements, nil
	}
	return nil, dberr.NewFieldDoesNotExistError("HotelReservation", att, "", nil)
}
func (m *HotelReservation) SetFieldValue(att string, val any) error {
	switch att {
	case "id":
		m.ID = toInt64(val)
		return nil
	case "room_id":
		m.RoomID = toInt64(val)
		return nil
	case "room":
		if val == nil {
			m.Room = nil
			m.RoomID = 0
			return nil
		}
		if r, ok := val.(*Room); ok {
			m.Room = r
			if r != nil {
				m.RoomID = r.ID
			}
			return nil
		}
		m.RoomID = toInt64(val)
		return nil
	case "datespan":
		m.Datespan = toRangePtr(val)
		return nil
	case "start":
		m.Start = toTime(val)
		return nil
	case "end":
		m.End = toTime(val)
		return nil
	case "cancelled":
		m.Cancelled = toBool(val)
		return nil
	case "requirements":
		m.Requirements = decodeJSONValue(val)
		return nil
	}
	return dberr.NewFieldDoesNotExistError("HotelReservation", att, "", nil)
}

func NewOffByOneModel() *OffByOneModel {
	m := &OffByOneModel{}
	m.State().Adding = true
	return m
}
func (m *OffByOneModel) ModelMeta() *orm.ModelMeta { return OffByOneModelMeta }
func (m *OffByOneModel) PK() any                   { return m.ID }
func (m *OffByOneModel) SetPK(v any) error         { return m.SetFieldValue("id", v) }
func (m *OffByOneModel) GetFieldValue(att string) (any, error) {
	switch att {
	case "id":
		return m.ID, nil
	case "one_off":
		return m.OneOff, nil
	}
	return nil, dberr.NewFieldDoesNotExistError("OffByOneModel", att, "", nil)
}
func (m *OffByOneModel) SetFieldValue(att string, val any) error {
	switch att {
	case "id":
		m.ID = toInt64(val)
		return nil
	case "one_off":
		m.OneOff = toInt64(val)
		return nil
	}
	return dberr.NewFieldDoesNotExistError("OffByOneModel", att, "", nil)
}

// --- Value conversion helpers ---

func toInt64(val any) int64 {
	switch v := val.(type) {
	case nil:
		return 0
	case int:
		return int64(v)
	case int16:
		return int64(v)
	case int32:
		return int64(v)
	case int64:
		return v
	case *int64:
		if v == nil {
			return 0
		}
		return *v
	case float64:
		return int64(v)
	case string:
		n, _ := strconv.ParseInt(v, 10, 64)
		return n
	}
	return 0
}

func toInt64Ptr(val any) *int64 {
	if val == nil {
		return nil
	}
	if p, ok := val.(*int64); ok {
		return p
	}
	v := toInt64(val)
	return &v
}

func toFloat64Ptr(val any) *float64 {
	if val == nil {
		return nil
	}
	if p, ok := val.(*float64); ok {
		return p
	}
	switch v := val.(type) {
	case float64:
		return &v
	case float32:
		f := float64(v)
		return &f
	case int:
		f := float64(v)
		return &f
	case int64:
		f := float64(v)
		return &f
	case string:
		f, _ := strconv.ParseFloat(v, 64)
		return &f
	}
	return nil
}

func toString(val any) string {
	switch v := val.(type) {
	case nil:
		return ""
	case string:
		return v
	case []byte:
		return string(v)
	case *string:
		if v == nil {
			return ""
		}
		return *v
	default:
		return fmt.Sprint(v)
	}
}

func toStringPtr(val any) *string {
	if val == nil {
		return nil
	}
	if p, ok := val.(*string); ok {
		return p
	}
	s := toString(val)
	return &s
}

func toBool(val any) bool {
	if b, ok := val.(bool); ok {
		return b
	}
	if b, ok := val.(*bool); ok && b != nil {
		return *b
	}
	return false
}

func toBoolPtr(val any) *bool {
	if val == nil {
		return nil
	}
	if p, ok := val.(*bool); ok {
		return p
	}
	b := toBool(val)
	return &b
}

func toTime(val any) time.Time {
	switch v := val.(type) {
	case time.Time:
		return v
	case *time.Time:
		if v != nil {
			return *v
		}
	case types.Date:
		if v.Year == 0 && v.Month == 0 && v.Day == 0 {
			return time.Time{}
		}
		return time.Date(v.Year, v.Month, v.Day, 0, 0, 0, 0, time.UTC)
	case *types.Date:
		if v != nil {
			return toTime(*v)
		}
	case types.Time:
		return time.Date(2000, 1, 1, v.Hour, v.Minute, v.Second, v.Microsecond*1000, time.UTC)
	case *types.Time:
		if v != nil {
			return toTime(*v)
		}
	case string:
		if t, err := time.Parse(time.RFC3339Nano, v); err == nil {
			return t
		}
		if t, err := time.Parse("2006-01-02", v); err == nil {
			return t
		}
	}
	return time.Time{}
}

func toTimePtr(val any) *time.Time {
	if val == nil {
		return nil
	}
	if p, ok := val.(*time.Time); ok {
		return p
	}
	t := toTime(val)
	return &t
}

func toUUIDPtr(val any) *uuid.UUID {
	if val == nil {
		return nil
	}
	switch v := val.(type) {
	case *uuid.UUID:
		return v
	case uuid.UUID:
		return &v
	case string:
		u, err := uuid.Parse(v)
		if err == nil {
			return &u
		}
	case []byte:
		if len(v) == 16 {
			if u, err := uuid.FromBytes(v); err == nil {
				return &u
			}
		} else if u, err := uuid.Parse(string(v)); err == nil {
			return &u
		}
	}
	return nil
}

func toDecimalPtr(val any) *types.Decimal {
	if val == nil {
		return nil
	}
	switch v := val.(type) {
	case *types.Decimal:
		return v
	case types.Decimal:
		return &v
	case string:
		d, err := types.ParseDecimal(v)
		if err == nil {
			return &d
		}
	}
	return nil
}

func decodeJSONValue(val any) any {
	if val == nil {
		return nil
	}
	switch v := val.(type) {
	case []byte:
		var out any
		if err := json.Unmarshal(v, &out); err == nil {
			return out
		}
		return string(v)
	case string:
		if v == "" {
			return nil
		}
		var out any
		if err := json.Unmarshal([]byte(v), &out); err == nil {
			return out
		}
		return v
	default:
		return val
	}
}

func toInt64Slice(val any) []int64 {
	if val == nil {
		return nil
	}
	switch v := val.(type) {
	case []int64:
		return v
	case []int:
		out := make([]int64, len(v))
		for i, n := range v {
			out[i] = int64(n)
		}
		return out
	case []any:
		out := make([]int64, len(v))
		for i, it := range v {
			out[i] = toInt64(it)
		}
		return out
	}
	return nil
}

func toNestedInt64Slice(val any) [][]int64 {
	if val == nil {
		return nil
	}
	switch v := val.(type) {
	case [][]int64:
		return v
	case []any:
		out := make([][]int64, len(v))
		for i, it := range v {
			out[i] = toInt64Slice(it)
		}
		return out
	}
	return nil
}

func toStringSlice(val any) []string {
	if val == nil {
		return nil
	}
	switch v := val.(type) {
	case []string:
		return v
	case []any:
		out := make([]string, len(v))
		for i, it := range v {
			out[i] = toString(it)
		}
		return out
	}
	return nil
}

func toFloat64Slice(val any) []float64 {
	if val == nil {
		return nil
	}
	switch v := val.(type) {
	case []float64:
		return v
	case []any:
		out := make([]float64, len(v))
		for i, it := range v {
			if p := toFloat64Ptr(it); p != nil {
				out[i] = *p
			}
		}
		return out
	}
	return nil
}

func toTimeSlice(val any) []time.Time {
	if val == nil {
		return nil
	}
	switch v := val.(type) {
	case []time.Time:
		return v
	case []any:
		out := make([]time.Time, len(v))
		for i, it := range v {
			out[i] = toTime(it)
		}
		return out
	}
	return nil
}

func toUUIDSlice(val any) []uuid.UUID {
	if val == nil {
		return nil
	}
	switch v := val.(type) {
	case []uuid.UUID:
		return v
	case []any:
		out := make([]uuid.UUID, 0, len(v))
		for _, it := range v {
			if u := toUUIDPtr(it); u != nil {
				out = append(out, *u)
			}
		}
		return out
	}
	return nil
}

func toDecimalSlice(val any) []types.Decimal {
	if val == nil {
		return nil
	}
	switch v := val.(type) {
	case []types.Decimal:
		return v
	case []any:
		out := make([]types.Decimal, 0, len(v))
		for _, it := range v {
			if d := toDecimalPtr(it); d != nil {
				out = append(out, *d)
			}
		}
		return out
	}
	return nil
}

func toTagSlice(val any) []Tag {
	if val == nil {
		return nil
	}
	switch v := val.(type) {
	case []Tag:
		return v
	case []any:
		out := make([]Tag, 0, len(v))
		for _, it := range v {
			switch t := it.(type) {
			case Tag:
				out = append(out, t)
			case *Tag:
				if t != nil {
					out = append(out, *t)
				}
			default:
				out = append(out, Tag{TagID: toInt64(it)})
			}
		}
		return out
	}
	return nil
}

func toMapSlice(val any) []map[string]any {
	if val == nil {
		return nil
	}
	switch v := val.(type) {
	case []map[string]any:
		return v
	case []any:
		out := make([]map[string]any, len(v))
		for i, it := range v {
			out[i] = toStringAnyMap(it)
		}
		return out
	}
	return nil
}

func toStringAnyMap(val any) map[string]any {
	if val == nil {
		return nil
	}
	if m, ok := val.(map[string]any); ok {
		return m
	}
	rv := reflect.ValueOf(val)
	if rv.Kind() == reflect.Map {
		out := make(map[string]any, rv.Len())
		iter := rv.MapRange()
		for iter.Next() {
			k := fmt.Sprint(iter.Key().Interface())
			out[k] = iter.Value().Interface()
		}
		return out
	}
	return nil
}

func toRangePtr(val any) *orm.RangeValue {
	if val == nil {
		return nil
	}
	switch r := val.(type) {
	case *orm.RangeValue:
		return r
	case orm.RangeValue:
		return &r
	case [2]any:
		rv := orm.RangeValue{Lower: r[0], Upper: r[1]}
		return &rv
	case []any:
		if len(r) == 2 {
			rv := orm.RangeValue{Lower: r[0], Upper: r[1]}
			return &rv
		}
	default:
		rv := reflect.ValueOf(val)
		if (rv.Kind() == reflect.Slice || rv.Kind() == reflect.Array) && rv.Len() == 2 {
			out := orm.RangeValue{Lower: rv.Index(0).Interface(), Upper: rv.Index(1).Interface()}
			return &out
		}
	}
	return nil
}

func toRangeSlice(val any) []orm.RangeValue {
	if val == nil {
		return nil
	}
	switch v := val.(type) {
	case []orm.RangeValue:
		return v
	case []any:
		out := make([]orm.RangeValue, 0, len(v))
		for _, it := range v {
			if r := toRangePtr(it); r != nil {
				out = append(out, *r)
			}
		}
		return out
	}
	return nil
}
