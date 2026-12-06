// Package ir defines pure, ORM-independent Intermediate Representation (IR)
// structs describing Django 5.2 model schemas extracted for Go code generation.
package ir

import (
	"encoding/json"
	"strings"
)

// SchemaVersion is the current IR schema format version emitted by gjango_compiler.
const SchemaVersion = "1.0"

// SchemaIR is the root IR document emitted by the Python Django model introspector.
type SchemaIR struct {
	Version       string  `json:"version"`
	DjangoVersion string  `json:"django_version"`
	GeneratedAt   string  `json:"generated_at"`
	Apps          []AppIR `json:"apps"`
}

// AppIR represents a single Django AppConfig and its models.
type AppIR struct {
	Label  string    `json:"label"`
	Name   string    `json:"name"`
	Models []ModelIR `json:"models"`
}

// ModelIR represents a single Django model (concrete, proxy, or auto-created M2M through table).
type ModelIR struct {
	AppLabel           string            `json:"app_label"`
	ModelName          string            `json:"model_name"`
	ObjectName         string            `json:"object_name"`
	DBTable            string            `json:"db_table"`
	Abstract           bool              `json:"abstract"`
	Proxy              bool              `json:"proxy"`
	Managed            bool              `json:"managed"`
	AutoCreated        bool              `json:"auto_created"`
	Swapped            string            `json:"swapped,omitempty"`
	PKField            string            `json:"pk_field"`
	CompositePKFields  []string          `json:"composite_pk_fields,omitempty"`
	Ordering           []string          `json:"ordering,omitempty"`
	GetLatestBy        []string          `json:"get_latest_by,omitempty"`
	OrderWithRespectTo string            `json:"order_with_respect_to,omitempty"`
	UniqueTogether     [][]string        `json:"unique_together,omitempty"`
	IndexTogether      [][]string        `json:"index_together,omitempty"`
	Parents            map[string]string `json:"parents,omitempty"`
	DefaultRelatedName string            `json:"default_related_name,omitempty"`
	SelectOnSave       bool              `json:"select_on_save,omitempty"`
	RequiredDBVendor   string            `json:"required_db_vendor,omitempty"`
	Fields             []FieldIR         `json:"fields"`
	Indexes            []IndexIR         `json:"indexes,omitempty"`
	Constraints        []ConstraintIR    `json:"constraints,omitempty"`
}

// FieldIR represents a forward field on a Django model (column, M2M, GeneratedField,
// CompositePrimaryKey, ArrayField, or custom models.Field subclass).
type FieldIR struct {
	Name                string      `json:"name"`
	Attname             string      `json:"attname"`
	Column              string      `json:"column"`
	FieldClass          string      `json:"field_class"`
	InternalType        string      `json:"internal_type"`
	GoTypeHint          string      `json:"go_type_hint"`
	Null                bool        `json:"null"`
	Blank               bool        `json:"blank"`
	PrimaryKey          bool        `json:"primary_key"`
	AutoCreated         bool        `json:"auto_created"`
	Unique              bool        `json:"unique"`
	DBIndex             bool        `json:"db_index"`
	Editable            bool        `json:"editable"`
	Virtual             bool        `json:"virtual,omitempty"`
	MaxLength           *int        `json:"max_length,omitempty"`
	MaxDigits           *int        `json:"max_digits,omitempty"`
	DecimalPlaces       *int        `json:"decimal_places,omitempty"`
	AutoNow             bool        `json:"auto_now,omitempty"`
	AutoNowAdd          bool        `json:"auto_now_add,omitempty"`
	HasDefault          bool        `json:"has_default"`
	Default             *DefaultIR  `json:"default,omitempty"`
	DefaultIsCallable   bool        `json:"default_is_callable,omitempty"`
	DefaultCallableName string      `json:"default_callable_name,omitempty"`
	HasDBDefault        bool        `json:"has_db_default,omitempty"`
	DBDefaultSQL        string      `json:"db_default_sql,omitempty"`
	Generated           bool        `json:"generated,omitempty"`
	GeneratedSQL        string      `json:"generated_sql,omitempty"`
	GeneratedPersist    bool        `json:"generated_persist,omitempty"`
	BaseField           *FieldIR    `json:"base_field,omitempty"`
	ArraySize           *int        `json:"array_size,omitempty"`
	Choices             []ChoiceIR  `json:"choices,omitempty"`
	Relation            *RelationIR `json:"relation,omitempty"`
	DBComment           string      `json:"db_comment,omitempty"`
	DBCollation         string      `json:"db_collation,omitempty"`
}

// RelationIR describes a ForeignKey ("fk"), OneToOneField ("o2o"), or ManyToManyField ("m2m").
type RelationIR struct {
	Kind               string   `json:"kind"`
	TargetApp          string   `json:"target_app"`
	TargetModel        string   `json:"target_model"`
	ToFields           []string `json:"to_fields,omitempty"`
	FromFields         []string `json:"from_fields,omitempty"`
	OnDelete           string   `json:"on_delete,omitempty"`
	RelatedName        string   `json:"related_name,omitempty"`
	RelatedQueryName   string   `json:"related_query_name,omitempty"`
	ThroughApp         string   `json:"through_app,omitempty"`
	ThroughModel       string   `json:"through_model,omitempty"`
	ThroughFields      []string `json:"through_fields,omitempty"`
	Symmetrical        bool     `json:"symmetrical,omitempty"`
	DBConstraint       bool     `json:"db_constraint"`
	ParentLink         bool     `json:"parent_link,omitempty"`
	LimitChoicesToDesc string   `json:"limit_choices_to_desc,omitempty"`
	ContentTypeField   string   `json:"content_type_field,omitempty"`
	ObjectIDField      string   `json:"object_id_field,omitempty"`
	ForConcreteModel   *bool    `json:"for_concrete_model,omitempty"`
}

// DefaultIR captures a static field default value in a JSON-safe, type-tagged form.
type DefaultIR struct {
	Kind  string `json:"kind"`
	Value any    `json:"value"`
	Raw   string `json:"raw,omitempty"`
}

// ChoiceIR represents a single choice item (optionally grouped).
type ChoiceIR struct {
	Value any    `json:"value"`
	Label string `json:"label"`
	Group string `json:"group,omitempty"`
}

// IndexIR represents a Django Meta.indexes entry (field-based or expression-based).
type IndexIR struct {
	Name         string   `json:"name"`
	Fields       []string `json:"fields,omitempty"`
	Expressions  []string `json:"expressions,omitempty"`
	ConditionSQL string   `json:"condition_sql,omitempty"`
	Include      []string `json:"include,omitempty"`
	Opclasses    []string `json:"opclasses,omitempty"`
	DBTablespace string   `json:"db_tablespace,omitempty"`
}

// ConstraintIR represents a Django Meta.constraints entry
// (UniqueConstraint, CheckConstraint, or ExclusionConstraint).
type ConstraintIR struct {
	Kind                  string   `json:"kind"`
	Name                  string   `json:"name"`
	Fields                []string `json:"fields,omitempty"`
	Expressions           []string `json:"expressions,omitempty"`
	ConditionSQL          string   `json:"condition_sql,omitempty"`
	Include               []string `json:"include,omitempty"`
	Opclasses             []string `json:"opclasses,omitempty"`
	NullsDistinct         *bool    `json:"nulls_distinct,omitempty"`
	Deferrable            string   `json:"deferrable,omitempty"`
	IndexType             string   `json:"index_type,omitempty"`
	ViolationErrorCode    string   `json:"violation_error_code,omitempty"`
	ViolationErrorMessage string   `json:"violation_error_message,omitempty"`
}

// ParseSchemaIR unmarshals a JSON-encoded SchemaIR payload.
func ParseSchemaIR(data []byte) (*SchemaIR, error) {
	var schema SchemaIR
	if err := json.Unmarshal(data, &schema); err != nil {
		return nil, err
	}
	return &schema, nil
}

// FindApp looks up an AppIR by its app label.
func (s *SchemaIR) FindApp(label string) (*AppIR, bool) {
	for i := range s.Apps {
		if s.Apps[i].Label == label {
			return &s.Apps[i], true
		}
	}
	return nil, false
}

// FindModel looks up a ModelIR by model_name (case-insensitive) or object_name.
func (a *AppIR) FindModel(name string) (*ModelIR, bool) {
	lower := strings.ToLower(name)
	for i := range a.Models {
		if a.Models[i].ModelName == lower || a.Models[i].ObjectName == name {
			return &a.Models[i], true
		}
	}
	return nil, false
}

// FindField looks up a FieldIR by its Django field name.
func (m *ModelIR) FindField(name string) (*FieldIR, bool) {
	for i := range m.Fields {
		if m.Fields[i].Name == name {
			return &m.Fields[i], true
		}
	}
	return nil, false
}
