package orm

import (
	"fmt"
	"math"
	"reflect"
	"strings"
	"time"

	"github.com/jlmorton/gjango/db/backend"
	"github.com/jlmorton/gjango/db/types"
)

// --- Deprecated Field Types (matching Django historical migration stubs) ---

// NullBooleanField represents Django's removed NullBooleanField (fields.E903).
type NullBooleanField struct{ BooleanField }

// NewNullBooleanField constructs a deprecated NullBooleanField.
func NewNullBooleanField(name string, opts ...FieldOption) *NullBooleanField {
	base := []FieldOption{WithNull(), WithBlank()}
	bf := NewBooleanField(name, append(base, opts...)...)
	return &NullBooleanField{BooleanField: *bf}
}

func (f *NullBooleanField) Clone() Field { cp := *f; return &cp }

// PostgresJSONField represents Django's removed django.contrib.postgres.fields.JSONField (fields.E904).
type PostgresJSONField struct{ JSONField }

// NewPostgresJSONField constructs a deprecated django.contrib.postgres.fields.JSONField.
func NewPostgresJSONField(name string, opts ...FieldOption) *PostgresJSONField {
	return &PostgresJSONField{JSONField: *NewJSONField(name, opts...)}
}

func (f *PostgresJSONField) Clone() Field { cp := *f; return &cp }

// CICharField represents Django's removed django.contrib.postgres.fields.CICharField (fields.E905).
type CICharField struct{ CharField }

// NewCICharField constructs a deprecated CICharField.
func NewCICharField(name string, opts ...FieldOption) *CICharField {
	return &CICharField{CharField: *NewCharField(name, opts...)}
}

func (f *CICharField) Clone() Field { cp := *f; return &cp }

// CIEmailField represents Django's removed django.contrib.postgres.fields.CIEmailField (fields.E906).
type CIEmailField struct{ EmailField }

// NewCIEmailField constructs a deprecated CIEmailField.
func NewCIEmailField(name string, opts ...FieldOption) *CIEmailField {
	return &CIEmailField{EmailField: *NewEmailField(name, opts...)}
}

func (f *CIEmailField) Clone() Field { cp := *f; return &cp }

// CITextField represents Django's removed django.contrib.postgres.fields.CITextField (fields.E907).
type CITextField struct{ TextField }

// NewCITextField constructs a deprecated CITextField.
func NewCITextField(name string, opts ...FieldOption) *CITextField {
	return &CITextField{TextField: *NewTextField(name, opts...)}
}

func (f *CITextField) Clone() Field { cp := *f; return &cp }

// --- Raw / Explicit FieldOption helpers for system checks ---

func ensureExtra(f *BaseField) map[string]any {
	if f.Extra == nil {
		f.Extra = make(map[string]any)
	}
	return f.Extra
}

// WithRawMaxLength records a raw max_length argument (even non-int/negative/bool) for fields.E121 checks.
func WithRawMaxLength(val any) FieldOption {
	return func(f *BaseField) {
		ensureExtra(f)["raw_max_length"] = val
		if n, ok := val.(int); ok {
			f.MaxLength = n
		}
	}
}

// WithRawMaxDigits records a raw max_digits argument (even nil/non-int/negative) for fields.E132/E133 checks.
func WithRawMaxDigits(val any) FieldOption {
	return func(f *BaseField) {
		ensureExtra(f)["raw_max_digits"] = val
		if n, ok := val.(int); ok {
			f.MaxDigits = n
		}
	}
}

// WithRawDecimalPlaces records a raw decimal_places argument (even nil/non-int/negative) for fields.E130/E131 checks.
func WithRawDecimalPlaces(val any) FieldOption {
	return func(f *BaseField) {
		ensureExtra(f)["raw_decimal_places"] = val
		if n, ok := val.(int); ok {
			f.DecimalPlaces = n
		}
	}
}

// WithRawChoices records a raw choices argument for fields.E004/E005/E009 validation.
func WithRawChoices(val any) FieldOption {
	return func(f *BaseField) {
		ensureExtra(f)["raw_choices"] = val
		f.HasChoices = true
	}
}

// WithRawDBIndex records a raw db_index argument for fields.E006 validation.
func WithRawDBIndex(val any) FieldOption {
	return func(f *BaseField) {
		ensureExtra(f)["raw_db_index"] = val
		if b, ok := val.(bool); ok {
			f.DBIndex = b
			f.DBIndexSet = true
		}
	}
}

// WithRawValidators records raw validators (possibly non-callable items) for fields.E008 validation.
func WithRawValidators(vals ...any) FieldOption {
	return func(f *BaseField) {
		ensureExtra(f)["raw_validators"] = vals
		for _, v := range vals {
			if val, ok := v.(Validator); ok && val != nil {
				f.Validators = append(f.Validators, val)
			}
		}
	}
}

// WithExplicitPrimaryKey marks primary_key as explicitly passed (even when false, for FileField fields.E201).
func WithExplicitPrimaryKey(pk bool) FieldOption {
	return func(f *BaseField) {
		f.PrimaryKey = pk
		ensureExtra(f)["primary_key_set_explicitly"] = true
	}
}

// WithExplicitNull marks null as explicitly passed (for ManyToManyField fields.W340).
func WithExplicitNull(null bool) FieldOption {
	return func(f *BaseField) {
		f.Null = null
		ensureExtra(f)["has_null_arg"] = true
	}
}

// WithExplicitDBColumn sets DBColumn and marks db_column as explicitly provided.
func WithExplicitDBColumn(col string) FieldOption {
	return func(f *BaseField) {
		f.DBColumn = col
		ensureExtra(f)["db_column_set"] = true
	}
}

// WithCallableUploadTo marks upload_to as a callable (skipping FileField fields.E202 path check).
func WithCallableUploadTo() FieldOption {
	return func(f *BaseField) {
		ensureExtra(f)["upload_to_callable"] = true
	}
}

func isDBColumnExplicit(f Field) bool {
	if f == nil {
		return false
	}
	if bf := fieldBase(f); bf != nil {
		if bf.Extra != nil && bf.Extra["db_column_set"] == true {
			return true
		}
		if bf.DBColumn != "" && bf.FieldAttname != "" && bf.DBColumn != bf.FieldAttname {
			return true
		}
	}
	return false
}

func fieldClassName(f Field) string {
	switch f.(type) {
	case *AutoField:
		return "AutoField"
	case *BigAutoField:
		return "BigAutoField"
	case *SmallAutoField:
		return "SmallAutoField"
	case *IntegerField:
		return "IntegerField"
	case *BigIntegerField:
		return "BigIntegerField"
	case *SmallIntegerField:
		return "SmallIntegerField"
	case *PositiveIntegerField:
		return "PositiveIntegerField"
	case *PositiveBigIntegerField:
		return "PositiveBigIntegerField"
	case *PositiveSmallIntegerField:
		return "PositiveSmallIntegerField"
	case *CharField:
		return "CharField"
	case *TextField:
		return "TextField"
	case *SlugField:
		return "SlugField"
	case *EmailField:
		return "EmailField"
	case *URLField:
		return "URLField"
	case *FileField:
		return "FileField"
	case *ImageField:
		return "ImageField"
	case *CommaSeparatedIntegerField:
		return "CommaSeparatedIntegerField"
	case *IPAddressField:
		return "IPAddressField"
	case *FilePathField:
		return "FilePathField"
	case *FloatField:
		return "FloatField"
	case *DecimalField:
		return "DecimalField"
	case *BooleanField:
		return "BooleanField"
	case *NullBooleanField:
		return "NullBooleanField"
	case *DateField:
		return "DateField"
	case *DateTimeField:
		return "DateTimeField"
	case *TimeField:
		return "TimeField"
	case *DurationField:
		return "DurationField"
	case *BinaryField:
		return "BinaryField"
	case *UUIDField:
		return "UUIDField"
	case *JSONField:
		return "JSONField"
	case *PostgresJSONField:
		return "JSONField"
	case *CICharField:
		return "CICharField"
	case *CIEmailField:
		return "CIEmailField"
	case *CITextField:
		return "CITextField"
	case *GenericIPAddressField:
		return "GenericIPAddressField"
	case *GeneratedField:
		return "GeneratedField"
	case *ArrayField:
		return "ArrayField"
	case *CompositePrimaryKey:
		return "CompositePrimaryKey"
	case *ForeignKey:
		return "ForeignKey"
	case *OneToOneField:
		return "OneToOneField"
	case *ForeignObject:
		return "ForeignObject"
	case *ManyToManyField:
		return "ManyToManyField"
	default:
		return f.InternalType()
	}
}

func checkFieldInternal(f Field, meta *ModelMeta, reg *Registry, opts *CheckOptions) []CheckMessage {
	if f == nil {
		return nil
	}
	if opts != nil {
		if fn, ok := opts.CustomFieldChecks[f]; ok && fn != nil {
			return fn(f, meta, reg, opts)
		}
	}

	// Base Field.check()
	var errors []CheckMessage
	errors = append(errors, checkFieldName(f)...)
	errors = append(errors, checkFieldChoices(f)...)
	errors = append(errors, checkFieldDBDefault(f, meta, opts)...)
	errors = append(errors, checkFieldDBIndex(f, meta, opts)...)
	errors = append(errors, checkFieldDBComment(f, meta, opts)...)
	errors = append(errors, checkFieldNullForPrimaryKey(f, opts)...)
	errors = append(errors, checkBackendSpecificField(f, meta, opts)...)
	errors = append(errors, checkFieldValidators(f)...)
	errors = append(errors, checkFieldDeprecation(f)...)

	// Subclass-specific checks.
	switch fld := f.(type) {
	case *AutoField, *BigAutoField, *SmallAutoField:
		errors = append(errors, checkMaxLengthWarning(fld)...)
		if !fld.IsPrimaryKey() {
			errors = append(errors, CheckMessage{
				ID:      "fields.E100",
				Message: "AutoFields must set primary_key=True.",
				Obj:     fld,
			})
		}
	case *IntegerField, *BigIntegerField, *SmallIntegerField,
		*PositiveIntegerField, *PositiveBigIntegerField, *PositiveSmallIntegerField:
		errors = append(errors, checkMaxLengthWarning(fld)...)
	case *CharField:
		errors = append(errors, checkCharFieldDBCollation(fld, meta, opts)...)
		errors = append(errors, checkCharFieldMaxLength(fld, meta, opts)...)
	case *SlugField:
		errors = append(errors, checkCharFieldDBCollation(fld, meta, opts)...)
		errors = append(errors, checkCharFieldMaxLength(fld, meta, opts)...)
	case *EmailField:
		errors = append(errors, checkCharFieldDBCollation(fld, meta, opts)...)
		errors = append(errors, checkCharFieldMaxLength(fld, meta, opts)...)
	case *URLField:
		errors = append(errors, checkCharFieldDBCollation(fld, meta, opts)...)
		errors = append(errors, checkCharFieldMaxLength(fld, meta, opts)...)
	case *CommaSeparatedIntegerField:
		errors = append(errors, checkCharFieldDBCollation(fld, meta, opts)...)
		errors = append(errors, checkCharFieldMaxLength(fld, meta, opts)...)
	case *CICharField:
		errors = append(errors, checkCharFieldDBCollation(fld, meta, opts)...)
		errors = append(errors, checkCharFieldMaxLength(fld, meta, opts)...)
	case *CIEmailField:
		errors = append(errors, checkCharFieldDBCollation(fld, meta, opts)...)
		errors = append(errors, checkCharFieldMaxLength(fld, meta, opts)...)
	case *TextField:
		errors = append(errors, checkTextFieldDBCollation(fld, meta, opts)...)
	case *CITextField:
		errors = append(errors, checkTextFieldDBCollation(fld, meta, opts)...)
	case *DateField:
		errors = append(errors, checkDateTimeMutuallyExclusive(fld)...)
		errors = append(errors, checkDateFieldFixedDefault(fld)...)
	case *DateTimeField:
		errors = append(errors, checkDateTimeMutuallyExclusive(fld)...)
		errors = append(errors, checkDateTimeFieldFixedDefault(fld)...)
	case *TimeField:
		errors = append(errors, checkDateTimeMutuallyExclusive(fld)...)
		errors = append(errors, checkTimeFieldFixedDefault(fld)...)
	case *DecimalField:
		errors = append(errors, checkDecimalField(fld)...)
	case *FilePathField:
		errors = append(errors, checkFilePathField(fld)...)
	case *FileField:
		errors = append(errors, checkFileFieldPrimaryKey(fld, "FileField")...)
		errors = append(errors, checkFileFieldUploadTo(fld, "FileField")...)
	case *ImageField:
		errors = append(errors, checkFileFieldPrimaryKey(fld, "ImageField")...)
		errors = append(errors, checkFileFieldUploadTo(fld, "ImageField")...)
		errors = append(errors, checkImageFieldPillow(fld, opts)...)
	case *GenericIPAddressField:
		errors = append(errors, checkGenericIPAddressBlankNull(fld)...)
	case *BinaryField:
		errors = append(errors, checkBinaryFieldDefault(fld)...)
	case *JSONField:
		errors = append(errors, checkJSONFieldDefault(fld)...)
		errors = append(errors, checkJSONFieldSupported(fld, meta, opts)...)
	case *PostgresJSONField:
		errors = append(errors, checkJSONFieldDefault(&fld.JSONField)...)
		errors = append(errors, checkJSONFieldSupported(&fld.JSONField, meta, opts)...)
	case *GeneratedField:
		errors = append(errors, checkGeneratedField(fld, meta, reg, opts)...)
	case *ArrayField:
		errors = append(errors, checkArrayField(fld, meta, reg, opts)...)
	case *ForeignKey:
		errors = append(errors, checkRelatedFieldBase(fld, &fld.BaseField, meta, reg, opts)...)
		errors = append(errors, checkForeignObject(fld, meta, reg)...)
		errors = append(errors, checkFKOnDelete(fld)...)
		errors = append(errors, checkFKUnique(fld)...)
	case *OneToOneField:
		errors = append(errors, checkRelatedFieldBase(fld, &fld.BaseField, meta, reg, opts)...)
		errors = append(errors, checkForeignObject(fld, meta, reg)...)
		errors = append(errors, checkFKOnDelete(&fld.ForeignKey)...)
	case *ForeignObject:
		errors = append(errors, checkRelatedFieldBase(fld, &fld.BaseField, meta, reg, opts)...)
		errors = append(errors, checkForeignObject(fld, meta, reg)...)
	case *ManyToManyField:
		errors = append(errors, checkRelatedFieldBase(fld, &fld.BaseField, meta, reg, opts)...)
		errors = append(errors, checkManyToMany(fld, meta, reg, opts)...)
	}

	return errors
}

func checkFieldName(f Field) []CheckMessage {
	name := f.Name()
	if name == "" {
		return nil
	}
	if _, isCPK := f.(*CompositePrimaryKey); isCPK {
		if name != "pk" {
			return []CheckMessage{{
				ID:      "fields.E013",
				Message: "'CompositePrimaryKey' must be named 'pk'.",
				Obj:     f,
			}}
		}
		return nil
	}
	if strings.HasSuffix(name, "_") {
		return []CheckMessage{{
			ID:      "fields.E001",
			Message: "Field names must not end with an underscore.",
			Obj:     f,
		}}
	}
	if strings.Contains(name, LookupSep) {
		return []CheckMessage{{
			ID:      "fields.E002",
			Message: fmt.Sprintf("Field names must not contain %q.", LookupSep),
			Obj:     f,
		}}
	}
	if name == "pk" {
		return []CheckMessage{{
			ID:      "fields.E003",
			Message: "'pk' is a reserved word that cannot be used as a field name.",
			Obj:     f,
		}}
	}
	return nil
}

func isChoiceScalarValue(v any, allowSlice bool) bool {
	if v == nil {
		return true
	}
	switch v.(type) {
	case string, bool, int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64, float32, float64, types.UUID, types.Decimal, types.Date, types.Time, types.Duration:
		return true
	}
	rv := reflect.ValueOf(v)
	k := rv.Kind()
	if k == reflect.Slice || k == reflect.Array {
		return allowSlice
	}
	return k != reflect.Map && k != reflect.Chan && k != reflect.Func
}

func checkFieldChoices(f Field) []CheckMessage {
	bf := fieldBase(f)
	if bf == nil {
		return nil
	}
	_, allowSlice := f.(*ArrayField)
	maxLen := bf.MaxLength

	if bf.Extra != nil {
		if raw, hasRaw := bf.Extra["raw_choices"]; hasRaw {
			if raw == nil {
				return nil
			}
			rv := reflect.ValueOf(raw)
			if rv.Kind() == reflect.String || (rv.Kind() != reflect.Slice && rv.Kind() != reflect.Array && rv.Kind() != reflect.Map) {
				return []CheckMessage{{
					ID:      "fields.E004",
					Message: "'choices' must be a mapping (e.g. a dictionary) or an iterable (e.g. a list or tuple).",
					Obj:     f,
				}}
			}
			if rv.Kind() == reflect.Map {
				// Map of value->label or group->pairs/map.
				iter := rv.MapRange()
				choiceMaxLen := 0
				for iter.Next() {
					k := iter.Key().Interface()
					v := iter.Value().Interface()
					if isChoiceScalarValue(v, false) {
						if s, ok := k.(string); ok && len(s) > choiceMaxLen {
							choiceMaxLen = len(s)
						}
						continue
					}
					vrv := reflect.ValueOf(v)
					if vrv.Kind() == reflect.Map {
						sub := vrv.MapRange()
						for sub.Next() {
							sk := sub.Key().Interface()
							sv := sub.Value().Interface()
							if !isChoiceScalarValue(sk, allowSlice) || !isChoiceScalarValue(sv, false) {
								return []CheckMessage{{
									ID:      "fields.E005",
									Message: "'choices' must be a mapping of actual values to human readable names or an iterable containing (actual value, human readable name) tuples.",
									Obj:     f,
								}}
							}
							if s, ok := sk.(string); ok && len(s) > choiceMaxLen {
								choiceMaxLen = len(s)
							}
						}
						continue
					}
					return []CheckMessage{{
						ID:      "fields.E005",
						Message: "'choices' must be a mapping of actual values to human readable names or an iterable containing (actual value, human readable name) tuples.",
						Obj:     f,
					}}
				}
				if maxLen > 0 && choiceMaxLen > maxLen {
					return []CheckMessage{{
						ID:      "fields.E009",
						Message: fmt.Sprintf("'max_length' is too small to fit the longest value in 'choices' (%d characters).", choiceMaxLen),
						Obj:     f,
					}}
				}
				return nil
			}

			choiceMaxLen := 0
			n := rv.Len()
			for i := 0; i < n; i++ {
				item := rv.Index(i).Interface()
				irv := reflect.ValueOf(item)
				if item == nil || (irv.Kind() != reflect.Slice && irv.Kind() != reflect.Array) || irv.Len() != 2 {
					return []CheckMessage{{
						ID:      "fields.E005",
						Message: "'choices' must be a mapping of actual values to human readable names or an iterable containing (actual value, human readable name) tuples.",
						Obj:     f,
					}}
				}
				first := irv.Index(0).Interface()
				second := irv.Index(1).Interface()
				srv := reflect.ValueOf(second)
				if second != nil && (srv.Kind() == reflect.Slice || srv.Kind() == reflect.Array) {
					// Named group: [group_name, [[val, label], ...]]
					gn := srv.Len()
					for j := 0; j < gn; j++ {
						subItem := srv.Index(j).Interface()
						subRV := reflect.ValueOf(subItem)
						if subItem == nil || (subRV.Kind() != reflect.Slice && subRV.Kind() != reflect.Array) || subRV.Len() != 2 {
							return []CheckMessage{{
								ID:      "fields.E005",
								Message: "'choices' must be a mapping of actual values to human readable names or an iterable containing (actual value, human readable name) tuples.",
								Obj:     f,
							}}
						}
						sv := subRV.Index(0).Interface()
						sl := subRV.Index(1).Interface()
						if !isChoiceScalarValue(sv, allowSlice) || !isChoiceScalarValue(sl, false) {
							return []CheckMessage{{
								ID:      "fields.E005",
								Message: "'choices' must be a mapping of actual values to human readable names or an iterable containing (actual value, human readable name) tuples.",
								Obj:     f,
							}}
						}
						if s, ok := sv.(string); ok && len(s) > choiceMaxLen {
							choiceMaxLen = len(s)
						}
					}
					continue
				}
				if !isChoiceScalarValue(first, allowSlice) || !isChoiceScalarValue(second, false) {
					return []CheckMessage{{
						ID:      "fields.E005",
						Message: "'choices' must be a mapping of actual values to human readable names or an iterable containing (actual value, human readable name) tuples.",
						Obj:     f,
					}}
				}
				if s, ok := first.(string); ok && len(s) > choiceMaxLen {
					choiceMaxLen = len(s)
				}
			}
			if maxLen > 0 && choiceMaxLen > maxLen {
				return []CheckMessage{{
					ID:      "fields.E009",
					Message: fmt.Sprintf("'max_length' is too small to fit the longest value in 'choices' (%d characters).", choiceMaxLen),
					Obj:     f,
				}}
			}
			return nil
		}
	}

	var choices []Choice
	if bf.ChoicesFunc != nil {
		choices = bf.ChoicesFunc()
	} else {
		choices = bf.Choices
	}
	if len(choices) == 0 {
		return nil
	}
	choiceMaxLen := 0
	for _, ch := range choices {
		if s, ok := ch.Value.(string); ok && len(s) > choiceMaxLen {
			choiceMaxLen = len(s)
		}
	}
	if maxLen > 0 && choiceMaxLen > maxLen {
		return []CheckMessage{{
			ID:      "fields.E009",
			Message: fmt.Sprintf("'max_length' is too small to fit the longest value in 'choices' (%d characters).", choiceMaxLen),
			Obj:     f,
		}}
	}
	return nil
}

func checkFieldDBDefault(f Field, meta *ModelMeta, opts *CheckOptions) []CheckMessage {
	bf := fieldBase(f)
	if bf == nil || !bf.HasDBDefaultVal || bf.DBDefaultExpr == nil {
		return nil
	}
	if _, isVal := bf.DBDefaultExpr.(*Value); isVal {
		return nil
	}
	active := opts.activeDatabases(meta)
	if len(active) == 0 {
		return nil
	}
	var errors []CheckMessage
	allowed := IsAllowedDefault(bf.DBDefaultExpr)
	reqExprDefault := opts.hasRequiredFeature(meta, "supports_expression_defaults")
	for _, db := range active {
		b := db.Backend
		supportsExprDefault := backendHasFeature(b, "supports_expression_defaults")
		if !allowed && supportsExprDefault {
			errors = append(errors, CheckMessage{
				ID:      "fields.E012",
				Message: fmt.Sprintf("%s cannot be used in db_default.", formatExprForCheck(bf.DBDefaultExpr)),
				Obj:     f,
			})
		}
		if !(supportsExprDefault || reqExprDefault) {
			errors = append(errors, CheckMessage{
				ID:      "fields.E011",
				Message: fmt.Sprintf("%s does not support default database values with expressions (db_default).", b.DisplayName()),
				Obj:     f,
			})
		}
	}
	return errors
}

func formatExprForCheck(expr Expression) string {
	if s, ok := expr.(fmt.Stringer); ok {
		return s.String()
	}
	return fmt.Sprintf("%T", expr)
}

func checkFieldDBIndex(f Field, meta *ModelMeta, opts *CheckOptions) []CheckMessage {
	bf := fieldBase(f)
	if bf != nil && bf.Extra != nil {
		if raw, has := bf.Extra["raw_db_index"]; has && raw != nil {
			if _, ok := raw.(bool); !ok {
				return []CheckMessage{{
					ID:      "fields.E006",
					Message: "'db_index' must be None, True or False.",
					Obj:     f,
				}}
			}
		}
	}
	if f.IsDBIndex() && !f.IsRelation() {
		if _, isText := f.(*TextField); isText {
			var warnings []CheckMessage
			for _, db := range opts.activeDatabases(meta) {
				b := db.Backend
				if !backendHasFeature(b, "supports_index_on_text_field") {
					warnings = append(warnings, CheckMessage{
						ID:      "fields.W162",
						Message: fmt.Sprintf("%s does not support a database index on %s columns.", b.DisplayName(), f.DBType(b)),
						Hint:    "An index won't be created. Silence this warning if you don't care about it.",
						Obj:     f,
					})
				}
			}
			return warnings
		}
	}
	return nil
}

func checkFieldDBComment(f Field, meta *ModelMeta, opts *CheckOptions) []CheckMessage {
	if f.IsManyToMany() {
		return nil
	}
	bf := fieldBase(f)
	if bf == nil || bf.DBComment == "" {
		return nil
	}
	active := opts.activeDatabases(meta)
	if len(active) == 0 {
		return nil
	}
	reqComments := opts.hasRequiredFeature(meta, "supports_comments")
	var warnings []CheckMessage
	for _, db := range active {
		b := db.Backend
		if !(backendHasFeature(b, "supports_comments") || reqComments) {
			warnings = append(warnings, CheckMessage{
				ID:      "fields.W163",
				Message: fmt.Sprintf("%s does not support comments on columns (db_comment).", b.DisplayName()),
				Obj:     f,
			})
		}
	}
	return warnings
}

func checkFieldNullForPrimaryKey(f Field, opts *CheckOptions) []CheckMessage {
	if !f.IsPrimaryKey() || !f.IsNull() {
		return nil
	}
	if opts != nil && opts.DefaultBackend != nil && backendHasFeature(opts.DefaultBackend, "interprets_empty_strings_as_nulls") {
		return nil
	}
	return []CheckMessage{{
		ID:      "fields.E007",
		Message: "Primary keys must not have null=True.",
		Hint:    "Set null=False on the field, or remove primary_key=True argument.",
		Obj:     f,
	}}
}

func checkBackendSpecificField(f Field, meta *ModelMeta, opts *CheckOptions) []CheckMessage {
	if opts == nil || len(opts.FieldValidators) == 0 {
		return nil
	}
	active := opts.activeDatabases(meta)
	if len(active) == 0 {
		return nil
	}
	var errors []CheckMessage
	for _, db := range active {
		for _, fn := range opts.FieldValidators {
			if fn != nil {
				errors = append(errors, fn(db.Backend, f, meta)...)
			}
		}
	}
	return errors
}

func checkFieldValidators(f Field) []CheckMessage {
	bf := fieldBase(f)
	if bf == nil || bf.Extra == nil {
		return nil
	}
	raw, ok := bf.Extra["raw_validators"].([]any)
	if !ok {
		return nil
	}
	var errors []CheckMessage
	for i, v := range raw {
		if val, ok := v.(Validator); ok && val != nil {
			continue
		}
		if fn, ok := v.(func(any) error); ok && fn != nil {
			continue
		}
		errors = append(errors, CheckMessage{
			ID:      "fields.E008",
			Message: "All 'validators' must be callable.",
			Hint:    fmt.Sprintf("validators[%d] (%v) isn't a function or instance of a validator class.", i, v),
			Obj:     f,
		})
	}
	return errors
}

func checkFieldDeprecation(f Field) []CheckMessage {
	switch f.(type) {
	case *IPAddressField:
		return []CheckMessage{{
			ID:      "fields.E900",
			Message: "IPAddressField has been removed except for support in historical migrations.",
			Hint:    "Use GenericIPAddressField instead.",
			Obj:     f,
		}}
	case *CommaSeparatedIntegerField:
		return []CheckMessage{{
			ID:      "fields.E901",
			Message: "CommaSeparatedIntegerField is removed except for support in historical migrations.",
			Hint:    "Use CharField(validators=[validate_comma_separated_integer_list]) instead.",
			Obj:     f,
		}}
	case *NullBooleanField:
		return []CheckMessage{{
			ID:      "fields.E903",
			Message: "NullBooleanField is removed except for support in historical migrations.",
			Hint:    "Use BooleanField(null=True, blank=True) instead.",
			Obj:     f,
		}}
	case *PostgresJSONField:
		return []CheckMessage{{
			ID:      "fields.E904",
			Message: "django.contrib.postgres.fields.JSONField is removed except for support in historical migrations.",
			Hint:    "Use django.db.models.JSONField instead.",
			Obj:     f,
		}}
	case *CICharField:
		return []CheckMessage{{
			ID:      "fields.E905",
			Message: "django.contrib.postgres.fields.CICharField is removed except for support in historical migrations.",
			Hint:    `Use CharField(db_collation="…") with a case-insensitive non-deterministic collation instead.`,
			Obj:     f,
		}}
	case *CIEmailField:
		return []CheckMessage{{
			ID:      "fields.E906",
			Message: "django.contrib.postgres.fields.CIEmailField is removed except for support in historical migrations.",
			Hint:    `Use EmailField(db_collation="…") with a case-insensitive non-deterministic collation instead.`,
			Obj:     f,
		}}
	case *CITextField:
		return []CheckMessage{{
			ID:      "fields.E907",
			Message: "django.contrib.postgres.fields.CITextField is removed except for support in historical migrations.",
			Hint:    `Use TextField(db_collation="…") with a case-insensitive non-deterministic collation instead.`,
			Obj:     f,
		}}
	}
	return nil
}

func checkMaxLengthWarning(f Field) []CheckMessage {
	bf := fieldBase(f)
	if bf == nil {
		return nil
	}
	hasRaw := bf.Extra != nil && bf.Extra["raw_max_length"] != nil
	if bf.MaxLength != 0 || hasRaw {
		return []CheckMessage{{
			ID:      "fields.W122",
			Message: fmt.Sprintf("'max_length' is ignored when used with %s.", fieldClassName(f)),
			Hint:    "Remove 'max_length' from field",
			Obj:     f,
		}}
	}
	return nil
}

func checkCharFieldDBCollation(f Field, meta *ModelMeta, opts *CheckOptions) []CheckMessage {
	bf := fieldBase(f)
	if bf == nil || bf.DBCollation == "" {
		return nil
	}
	req := opts.hasRequiredFeature(meta, "supports_collation_on_charfield")
	var errors []CheckMessage
	for _, db := range opts.activeDatabases(meta) {
		b := db.Backend
		if !(req || backendHasFeature(b, "supports_collation_on_charfield")) {
			errors = append(errors, CheckMessage{
				ID:      "fields.E190",
				Message: fmt.Sprintf("%s does not support a database collation on CharFields.", b.DisplayName()),
				Obj:     f,
			})
		}
	}
	return errors
}

func checkTextFieldDBCollation(f Field, meta *ModelMeta, opts *CheckOptions) []CheckMessage {
	bf := fieldBase(f)
	if bf == nil || bf.DBCollation == "" {
		return nil
	}
	req := opts.hasRequiredFeature(meta, "supports_collation_on_textfield")
	var errors []CheckMessage
	for _, db := range opts.activeDatabases(meta) {
		b := db.Backend
		if !(req || backendHasFeature(b, "supports_collation_on_textfield")) {
			errors = append(errors, CheckMessage{
				ID:      "fields.E190",
				Message: fmt.Sprintf("%s does not support a database collation on TextFields.", b.DisplayName()),
				Obj:     f,
			})
		}
	}
	return errors
}

func checkCharFieldMaxLength(f Field, meta *ModelMeta, opts *CheckOptions) []CheckMessage {
	bf := fieldBase(f)
	if bf == nil {
		return nil
	}
	if bf.Extra != nil {
		if raw, hasRaw := bf.Extra["raw_max_length"]; hasRaw {
			if raw == nil {
				if (opts != nil && opts.DefaultBackend != nil && backendHasFeature(opts.DefaultBackend, "supports_unlimited_charfield")) ||
					opts.hasRequiredFeature(meta, "supports_unlimited_charfield") {
					return nil
				}
				return []CheckMessage{{
					ID:      "fields.E120",
					Message: "CharFields must define a 'max_length' attribute.",
					Obj:     f,
				}}
			}
			n, ok := raw.(int)
			if !ok || n <= 0 {
				return []CheckMessage{{
					ID:      "fields.E121",
					Message: "'max_length' must be a positive integer.",
					Obj:     f,
				}}
			}
			return nil
		}
	}
	if bf.MaxLength == 0 {
		if (opts != nil && opts.DefaultBackend != nil && backendHasFeature(opts.DefaultBackend, "supports_unlimited_charfield")) ||
			opts.hasRequiredFeature(meta, "supports_unlimited_charfield") {
			return nil
		}
		return []CheckMessage{{
			ID:      "fields.E120",
			Message: "CharFields must define a 'max_length' attribute.",
			Obj:     f,
		}}
	}
	if bf.MaxLength < 0 {
		return []CheckMessage{{
			ID:      "fields.E121",
			Message: "'max_length' must be a positive integer.",
			Obj:     f,
		}}
	}
	return nil
}

func checkDateTimeMutuallyExclusive(f Field) []CheckMessage {
	bf := fieldBase(f)
	if bf == nil {
		return nil
	}
	enabled := 0
	if bf.AutoNowAdd {
		enabled++
	}
	if bf.AutoNow {
		enabled++
	}
	if bf.HasDefaultVal || bf.DefaultFunc != nil {
		enabled++
	}
	if enabled > 1 {
		return []CheckMessage{{
			ID:      "fields.E160",
			Message: "The options auto_now, auto_now_add, and default are mutually exclusive. Only one of these options may be present.",
			Obj:     f,
		}}
	}
	return nil
}

func fixedDefaultWarning(f Field) CheckMessage {
	return CheckMessage{
		ID:      "fields.W161",
		Message: "Fixed default value provided.",
		Hint:    "It seems you set a fixed date / time / datetime value as default for this field. This may not be what you want. If you want to have the current date as default, use `django.utils.timezone.now`",
		Obj:     f,
	}
}

func isWithinTenSeconds(a, b time.Time) bool {
	diff := math.Abs(a.Sub(b).Seconds())
	return diff <= 10.0
}

func checkDateFieldFixedDefault(f *DateField) []CheckMessage {
	if !f.HasDefaultVal || f.DefaultFunc != nil {
		return nil
	}
	nowDate := time.Now().UTC().Format("2006-01-02")
	switch v := f.Default.(type) {
	case time.Time:
		valDate := v.UTC().Format("2006-01-02")
		if valDate == nowDate {
			return []CheckMessage{fixedDefaultWarning(f)}
		}
		// Check 10s boundary around midnight.
		if tParsed, err := time.Parse("2006-01-02", valDate); err == nil {
			nowDay, _ := time.Parse("2006-01-02", nowDate)
			if math.Abs(nowDay.Sub(tParsed).Seconds()) <= 10 {
				return []CheckMessage{fixedDefaultWarning(f)}
			}
		}
	case types.Date:
		if !v.IsZero() && v.String() == nowDate {
			return []CheckMessage{fixedDefaultWarning(f)}
		}
	}
	return nil
}

func checkDateTimeFieldFixedDefault(f *DateTimeField) []CheckMessage {
	if !f.HasDefaultVal || f.DefaultFunc != nil {
		return nil
	}
	now := time.Now().UTC()
	switch v := f.Default.(type) {
	case time.Time:
		if isWithinTenSeconds(now, v.UTC()) {
			return []CheckMessage{fixedDefaultWarning(f)}
		}
	case types.Date:
		if !v.IsZero() {
			lowerDate := now.Add(-10 * time.Second).Format("2006-01-02")
			upperDate := now.Add(10 * time.Second).Format("2006-01-02")
			valDate := v.String()
			if valDate >= lowerDate && valDate <= upperDate {
				return []CheckMessage{fixedDefaultWarning(f)}
			}
		}
	}
	return nil
}

func checkTimeFieldFixedDefault(f *TimeField) []CheckMessage {
	if !f.HasDefaultVal || f.DefaultFunc != nil {
		return nil
	}
	now := time.Now().UTC()
	switch v := f.Default.(type) {
	case time.Time:
		if isWithinTenSeconds(now, v.UTC()) {
			return []CheckMessage{fixedDefaultWarning(f)}
		}
	case types.Time:
		dt := time.Date(now.Year(), now.Month(), now.Day(), v.Hour, v.Minute, v.Second, v.Microsecond*1000, time.UTC)
		if isWithinTenSeconds(now, dt) {
			return []CheckMessage{fixedDefaultWarning(f)}
		}
	}
	return nil
}

func checkDecimalField(f *DecimalField) []CheckMessage {
	var dpErrs []CheckMessage
	var mdErrs []CheckMessage

	dpVal := f.DecimalPlaces
	dpMissing := false
	if f.Extra != nil {
		if raw, has := f.Extra["raw_decimal_places"]; has {
			if raw == nil {
				dpMissing = true
			} else if n, ok := raw.(int); ok {
				dpVal = n
			} else {
				dpErrs = append(dpErrs, CheckMessage{
					ID:      "fields.E131",
					Message: "'decimal_places' must be a non-negative integer.",
					Obj:     f,
				})
			}
		}
	}
	if dpMissing {
		dpErrs = append(dpErrs, CheckMessage{
			ID:      "fields.E130",
			Message: "DecimalFields must define a 'decimal_places' attribute.",
			Obj:     f,
		})
	} else if len(dpErrs) == 0 && dpVal < 0 {
		dpErrs = append(dpErrs, CheckMessage{
			ID:      "fields.E131",
			Message: "'decimal_places' must be a non-negative integer.",
			Obj:     f,
		})
	}

	mdVal := f.MaxDigits
	mdMissing := false
	if f.Extra != nil {
		if raw, has := f.Extra["raw_max_digits"]; has {
			if raw == nil {
				mdMissing = true
			} else if n, ok := raw.(int); ok {
				mdVal = n
			} else {
				mdErrs = append(mdErrs, CheckMessage{
					ID:      "fields.E133",
					Message: "'max_digits' must be a positive integer.",
					Obj:     f,
				})
			}
		}
	}
	if mdMissing {
		mdErrs = append(mdErrs, CheckMessage{
			ID:      "fields.E132",
			Message: "DecimalFields must define a 'max_digits' attribute.",
			Obj:     f,
		})
	} else if len(mdErrs) == 0 && mdVal <= 0 {
		mdErrs = append(mdErrs, CheckMessage{
			ID:      "fields.E133",
			Message: "'max_digits' must be a positive integer.",
			Obj:     f,
		})
	}

	var digitsErrs []CheckMessage
	digitsErrs = append(digitsErrs, dpErrs...)
	digitsErrs = append(digitsErrs, mdErrs...)
	if len(digitsErrs) > 0 {
		return digitsErrs
	}
	if dpVal > mdVal {
		return []CheckMessage{{
			ID:      "fields.E134",
			Message: "'max_digits' must be greater or equal to 'decimal_places'.",
			Obj:     f,
		}}
	}
	return nil
}

func checkFilePathField(f *FilePathField) []CheckMessage {
	allowFiles := true
	allowFolders := false
	if f.Extra != nil {
		if v, ok := f.Extra["allow_files"].(bool); ok {
			allowFiles = v
		}
		if v, ok := f.Extra["allow_folders"].(bool); ok {
			allowFolders = v
		}
	}
	if !allowFiles && !allowFolders {
		return []CheckMessage{{
			ID:      "fields.E140",
			Message: "FilePathFields must have either 'allow_files' or 'allow_folders' set to True.",
			Obj:     f,
		}}
	}
	return nil
}

func checkFileFieldPrimaryKey(f Field, className string) []CheckMessage {
	bf := fieldBase(f)
	if bf == nil {
		return nil
	}
	explicit := bf.Extra != nil && bf.Extra["primary_key_set_explicitly"] == true
	if bf.PrimaryKey || explicit {
		return []CheckMessage{{
			ID:      "fields.E201",
			Message: fmt.Sprintf("'primary_key' is not a valid argument for a %s.", className),
			Obj:     f,
		}}
	}
	return nil
}

func checkFileFieldUploadTo(f Field, className string) []CheckMessage {
	bf := fieldBase(f)
	if bf != nil && bf.Extra != nil && bf.Extra["upload_to_callable"] == true {
		return nil
	}
	var uploadTo string
	switch ff := f.(type) {
	case *FileField:
		uploadTo = ff.UploadTo
	case *ImageField:
		uploadTo = ff.UploadTo
	}
	if strings.HasPrefix(uploadTo, "/") {
		return []CheckMessage{{
			ID:      "fields.E202",
			Message: fmt.Sprintf("%s's 'upload_to' argument must be a relative path, not an absolute path.", className),
			Hint:    "Remove the leading slash.",
			Obj:     f,
		}}
	}
	return nil
}

func checkImageFieldPillow(f *ImageField, opts *CheckOptions) []CheckMessage {
	if opts != nil && opts.ImageLibraryInstalled != nil && !*opts.ImageLibraryInstalled {
		return []CheckMessage{{
			ID:      "fields.E210",
			Message: "Cannot use ImageField because Pillow is not installed.",
			Hint:    `Get Pillow at https://pypi.org/project/Pillow/ or run command "python -m pip install Pillow".`,
			Obj:     f,
		}}
	}
	return nil
}

func checkGenericIPAddressBlankNull(f *GenericIPAddressField) []CheckMessage {
	if !f.IsNull() && f.IsBlank() {
		return []CheckMessage{{
			ID:      "fields.E150",
			Message: "GenericIPAddressFields cannot have blank=True if null=False, as blank values are stored as nulls.",
			Obj:     f,
		}}
	}
	return nil
}

func checkBinaryFieldDefault(f *BinaryField) []CheckMessage {
	if f.HasDefaultVal && f.DefaultFunc == nil {
		if _, isStr := f.Default.(string); isStr {
			return []CheckMessage{{
				ID:      "fields.E170",
				Message: "BinaryField's default cannot be a string. Use bytes content instead.",
				Obj:     f,
			}}
		}
	}
	return nil
}

func checkJSONFieldDefault(f *JSONField) []CheckMessage {
	if !f.HasDefaultVal || f.DefaultFunc != nil || f.Default == nil {
		return nil
	}
	rv := reflect.ValueOf(f.Default)
	if rv.Kind() == reflect.Func {
		return nil
	}
	return []CheckMessage{{
		ID:      "fields.E010",
		Message: "JSONField default should be a callable instead of an instance so that it's not shared between all field instances.",
		Hint:    "Use a callable instead, e.g., use `dict` instead of `{}`.",
		Obj:     f,
	}}
}

func checkJSONFieldSupported(f *JSONField, meta *ModelMeta, opts *CheckOptions) []CheckMessage {
	reqJSON := opts.hasRequiredFeature(meta, "supports_json_field")
	reqVendor := ""
	if opts != nil {
		reqVendor = opts.ModelRequiredDBVendor[meta]
	}
	var errors []CheckMessage
	for _, db := range opts.activeDatabases(meta) {
		b := db.Backend
		if reqVendor != "" && reqVendor != b.Vendor() {
			continue
		}
		if !(reqJSON || backendHasFeature(b, "supports_json_field")) {
			errors = append(errors, CheckMessage{
				ID:      "fields.E180",
				Message: fmt.Sprintf("%s does not support JSONFields.", b.DisplayName()),
				Obj:     meta,
			})
		}
	}
	return errors
}

func checkGeneratedField(f *GeneratedField, meta *ModelMeta, reg *Registry, opts *CheckOptions) []CheckMessage {
	var errors []CheckMessage
	reqVendor := ""
	if opts != nil {
		reqVendor = opts.ModelRequiredDBVendor[meta]
	}
	reqStored := opts.hasRequiredFeature(meta, "supports_stored_generated_columns")
	reqVirtual := opts.hasRequiredFeature(meta, "supports_virtual_generated_columns")

	active := opts.activeDatabases(meta)
	for _, db := range active {
		b := db.Backend
		if reqVendor != "" && reqVendor != b.Vendor() {
			continue
		}
		supVirtual := backendHasFeature(b, "supports_virtual_generated_columns")
		supStored := backendHasFeature(b, "supports_stored_generated_columns")
		if !(supVirtual || reqStored) && !(supStored || reqVirtual) {
			errors = append(errors, CheckMessage{
				ID:      "fields.E220",
				Message: fmt.Sprintf("%s does not support GeneratedFields.", b.DisplayName()),
				Obj:     f,
			})
		}
	}

	for _, db := range active {
		b := db.Backend
		if reqVendor != "" && reqVendor != b.Vendor() {
			continue
		}
		supVirtual := backendHasFeature(b, "supports_virtual_generated_columns")
		supStored := backendHasFeature(b, "supports_stored_generated_columns")
		if !f.DBPersist && !(supVirtual || reqVirtual) {
			errors = append(errors, CheckMessage{
				ID:      "fields.E221",
				Message: fmt.Sprintf("%s does not support non-persisted GeneratedFields.", b.DisplayName()),
				Hint:    "Set db_persist=True on the field.",
				Obj:     f,
			})
		}
		if f.DBPersist && !(supStored || reqStored) {
			errors = append(errors, CheckMessage{
				ID:      "fields.E222",
				Message: fmt.Sprintf("%s does not support persisted GeneratedFields.", b.DisplayName()),
				Hint:    "Set db_persist=False on the field.",
				Obj:     f,
			})
		}
	}

	if f.OutputField != nil {
		outClone := f.OutputField.Clone()
		outClone.SetModelMeta(meta)
		outChecks := checkFieldInternal(outClone, meta, reg, opts)
		if len(outChecks) > 0 {
			const sep = "\n    "
			var errMsgs, warnMsgs []string
			for _, oc := range outChecks {
				if oc.IsWarning() {
					warnMsgs = append(warnMsgs, fmt.Sprintf("%s (%s)", oc.Message, oc.ID))
				} else {
					errMsgs = append(errMsgs, fmt.Sprintf("%s (%s)", oc.Message, oc.ID))
				}
			}
			if len(errMsgs) > 0 {
				errors = append(errors, CheckMessage{
					ID:      "fields.E223",
					Message: "GeneratedField.output_field has errors:" + sep + strings.Join(errMsgs, sep),
					Obj:     f,
				})
			}
			if len(warnMsgs) > 0 {
				errors = append(errors, CheckMessage{
					ID:      "fields.W224",
					Message: "GeneratedField.output_field has warnings:" + sep + strings.Join(warnMsgs, sep),
					Obj:     f,
				})
			}
		}
	}

	return errors
}

func checkArrayField(f *ArrayField, meta *ModelMeta, reg *Registry, opts *CheckOptions) []CheckMessage {
	if f.BaseFieldElem == nil {
		return nil
	}
	if f.BaseFieldElem.IsRelation() {
		return []CheckMessage{{
			ID:      "postgres.E002",
			Message: "Base field for array cannot be a related field.",
			Obj:     f,
		}}
	}
	baseClone := f.BaseFieldElem.Clone()
	baseClone.SetModelMeta(meta)
	baseChecks := checkFieldInternal(baseClone, meta, reg, opts)
	if len(baseChecks) == 0 {
		return nil
	}
	const sep = "\n    "
	var errMsgs, warnMsgs []string
	for _, bc := range baseChecks {
		if bc.IsWarning() {
			warnMsgs = append(warnMsgs, fmt.Sprintf("%s (%s)", bc.Message, bc.ID))
		} else {
			errMsgs = append(errMsgs, fmt.Sprintf("%s (%s)", bc.Message, bc.ID))
		}
	}
	var out []CheckMessage
	if len(errMsgs) > 0 {
		out = append(out, CheckMessage{
			ID:      "postgres.E001",
			Message: "Base field for array has errors:" + sep + strings.Join(errMsgs, sep),
			Obj:     f,
		})
	}
	if len(warnMsgs) > 0 {
		out = append(out, CheckMessage{
			ID:      "postgres.W004",
			Message: "Base field for array has warnings:" + sep + strings.Join(warnMsgs, sep),
			Obj:     f,
		})
	}
	return out
}

// Keep unused backend import guarded if needed.
var _ backend.Backend
