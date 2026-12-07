package orm

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"net/netip"
	"reflect"
	"strconv"
	"strings"
	"time"

	"github.com/jlmorton/gjango/db/backend"
	"github.com/jlmorton/gjango/db/dberr"
	"github.com/jlmorton/gjango/db/types"
)

// --- Shared scalar helpers ---

func dbTypeForVendor(internalType string, maxLength, maxDigits, decimalPlaces int, b backend.Backend) string {
	vendor := "sqlite"
	if b != nil && b.Vendor() != "" {
		vendor = b.Vendor()
	}
	switch vendor {
	case "postgresql":
		switch internalType {
		case "AutoField":
			return "integer"
		case "BigAutoField":
			return "bigint"
		case "SmallAutoField":
			return "smallint"
		case "BinaryField":
			return "bytea"
		case "BooleanField":
			return "boolean"
		case "CharField", "SlugField", "EmailField", "URLField", "FileField", "ImageField", "FilePathField":
			if maxLength > 0 {
				return fmt.Sprintf("varchar(%d)", maxLength)
			}
			return "varchar"
		case "DateField":
			return "date"
		case "DateTimeField":
			return "timestamp with time zone"
		case "DecimalField":
			return fmt.Sprintf("numeric(%d, %d)", maxDigits, decimalPlaces)
		case "DurationField":
			return "interval"
		case "FloatField":
			return "double precision"
		case "IntegerField", "PositiveIntegerField", "ForeignKey", "OneToOneField":
			return "integer"
		case "BigIntegerField", "PositiveBigIntegerField":
			return "bigint"
		case "SmallIntegerField", "PositiveSmallIntegerField":
			return "smallint"
		case "GenericIPAddressField":
			return "inet"
		case "JSONField":
			return "jsonb"
		case "TextField":
			return "text"
		case "TimeField":
			return "time"
		case "UUIDField":
			return "uuid"
		}
	case "mysql":
		switch internalType {
		case "AutoField":
			return "integer AUTO_INCREMENT"
		case "BigAutoField":
			return "bigint AUTO_INCREMENT"
		case "SmallAutoField":
			return "smallint AUTO_INCREMENT"
		case "BinaryField":
			return "longblob"
		case "BooleanField":
			return "bool"
		case "CharField", "SlugField", "EmailField", "URLField", "FileField", "ImageField", "FilePathField":
			if maxLength > 0 {
				return fmt.Sprintf("varchar(%d)", maxLength)
			}
			return "varchar(255)"
		case "DateField":
			return "date"
		case "DateTimeField":
			return "datetime(6)"
		case "DecimalField":
			return fmt.Sprintf("numeric(%d, %d)", maxDigits, decimalPlaces)
		case "DurationField":
			return "bigint"
		case "FloatField":
			return "double precision"
		case "IntegerField", "ForeignKey", "OneToOneField":
			return "integer"
		case "BigIntegerField":
			return "bigint"
		case "SmallIntegerField":
			return "smallint"
		case "PositiveIntegerField":
			return "integer UNSIGNED"
		case "PositiveBigIntegerField":
			return "bigint UNSIGNED"
		case "PositiveSmallIntegerField":
			return "smallint UNSIGNED"
		case "GenericIPAddressField":
			return "char(39)"
		case "JSONField":
			return "json"
		case "TextField":
			return "longtext"
		case "TimeField":
			return "time(6)"
		case "UUIDField":
			return "char(32)"
		}
	}
	// SQLite defaults
	switch internalType {
	case "AutoField", "BigAutoField", "SmallAutoField", "IntegerField", "ForeignKey", "OneToOneField":
		return "integer"
	case "BigIntegerField", "DurationField":
		return "bigint"
	case "SmallIntegerField":
		return "smallint"
	case "PositiveIntegerField":
		return "integer unsigned"
	case "PositiveBigIntegerField":
		return "bigint unsigned"
	case "PositiveSmallIntegerField":
		return "smallint unsigned"
	case "BinaryField":
		return "BLOB"
	case "BooleanField":
		return "bool"
	case "CharField", "SlugField", "EmailField", "URLField", "FileField", "ImageField", "FilePathField":
		if maxLength > 0 {
			return fmt.Sprintf("varchar(%d)", maxLength)
		}
		return "varchar"
	case "DateField":
		return "date"
	case "DateTimeField":
		return "datetime"
	case "DecimalField":
		return "decimal"
	case "FloatField":
		return "real"
	case "GenericIPAddressField":
		return "char(39)"
	case "JSONField", "TextField":
		return "text"
	case "TimeField":
		return "time"
	case "UUIDField":
		return "char(32)"
	default:
		return internalType
	}
}

func prepInt64(val any, unsigned bool) (any, error) {
	u, isNil, err := unwrapValue(val)
	if err != nil || isNil {
		return nil, err
	}
	var out int64
	switch v := u.(type) {
	case int:
		out = int64(v)
	case int8:
		out = int64(v)
	case int16:
		out = int64(v)
	case int32:
		out = int64(v)
	case int64:
		out = v
	case uint:
		out = int64(v)
	case uint8:
		out = int64(v)
	case uint16:
		out = int64(v)
	case uint32:
		out = int64(v)
	case uint64:
		out = int64(v)
	case float32:
		out = int64(v)
	case float64:
		out = int64(v)
	case bool:
		if v {
			out = 1
		}
	case string:
		parsed, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
		if err != nil {
			return nil, dberr.NewValidationError(fmt.Sprintf("invalid integer %q", v), "invalid", nil)
		}
		out = parsed
	case []byte:
		parsed, err := strconv.ParseInt(strings.TrimSpace(string(v)), 10, 64)
		if err != nil {
			return nil, dberr.NewValidationError(fmt.Sprintf("invalid integer %q", string(v)), "invalid", nil)
		}
		out = parsed
	default:
		return nil, dberr.NewValidationError(fmt.Sprintf("cannot convert %T to integer", val), "invalid", nil)
	}
	if unsigned && out < 0 {
		return nil, dberr.NewValidationError(fmt.Sprintf("positive integer cannot be negative (%d)", out), "min_value", nil)
	}
	return out, nil
}

func prepString(val any) (any, error) {
	u, isNil, err := unwrapValue(val)
	if err != nil || isNil {
		return nil, err
	}
	switch v := u.(type) {
	case string:
		return v, nil
	case []byte:
		return string(v), nil
	default:
		return fmt.Sprint(v), nil
	}
}

func fromDBString(val any) (any, error) {
	if val == nil {
		return nil, nil
	}
	switch v := val.(type) {
	case string:
		return v, nil
	case []byte:
		return string(v), nil
	default:
		return fmt.Sprint(v), nil
	}
}

// --- Integer & Auto Fields ---

type intField struct {
	BaseField
	internalType string
	isAuto       bool
	unsigned     bool
}

func (f *intField) InternalType() string { return f.internalType }
func (f *intField) IsAutoField() bool    { return f.isAuto }
func (f *intField) GetPrepValue(val any) (any, error) { return prepInt64(val, f.unsigned) }
func (f *intField) GetDBPrepValue(val any, _ backend.Backend, prepared bool) (any, error) {
	if prepared {
		u, isNil, err := unwrapValue(val)
		if err != nil || isNil {
			return nil, err
		}
		return u, nil
	}
	return f.GetPrepValue(val)
}
func (f *intField) GetDBPrepSave(val any, b backend.Backend) (any, error) {
	if _, ok := val.(Expression); ok {
		return val, nil
	}
	return f.GetDBPrepValue(val, b, false)
}
func (f *intField) FromDBValue(val any, _ Expression, _ backend.Backend) (any, error) {
	if val == nil {
		return nil, nil
	}
	return prepInt64(val, false)
}
func (f *intField) PreSave(model Model, add bool) (any, error) {
	return f.PreSaveValue(model, add)
}
func (f *intField) DBType(b backend.Backend) string {
	return dbTypeForVendor(f.internalType, 0, 0, 0, b)
}
func (f *intField) ColumnSpec(_ *Registry, b backend.Backend) (backend.ColumnSpec, error) {
	return f.buildColumnSpec(f, b), nil
}
func (f *intField) GetCol(alias string) *Col {
	return NewCol(alias, f, f)
}
func (f *intField) GetLookup(name string) (LookupConstructor, bool) {
	return f.defaultLookupFor(f.internalType, name)
}
func (f *intField) GetTransform(name string) (TransformConstructor, bool) {
	return f.defaultTransformFor(f.internalType, name)
}
func (f *intField) Clone() Field { cp := *f; return &cp }

// AutoField represents Django's AutoField.
type AutoField struct{ intField }

func withAutoDefaults() FieldOption {
	return func(bf *BaseField) {
		bf.PrimaryKey = true
		bf.Blank = true
		bf.Editable = false
	}
}

// NewAutoField constructs an AutoField (automatically PrimaryKey: true, Blank: true, Editable: false).
func NewAutoField(name string, opts ...FieldOption) *AutoField {
	bf := newBaseField(name, append([]FieldOption{withAutoDefaults()}, opts...)...)
	return &AutoField{intField{BaseField: bf, internalType: "AutoField", isAuto: true}}
}
func (f *AutoField) GetCol(alias string) *Col { return NewCol(alias, f, f) }
func (f *AutoField) Clone() Field             { cp := *f; return &cp }

// BigAutoField represents Django's BigAutoField.
type BigAutoField struct{ intField }

// NewBigAutoField constructs a BigAutoField.
func NewBigAutoField(name string, opts ...FieldOption) *BigAutoField {
	bf := newBaseField(name, append([]FieldOption{withAutoDefaults()}, opts...)...)
	return &BigAutoField{intField{BaseField: bf, internalType: "BigAutoField", isAuto: true}}
}
func (f *BigAutoField) GetCol(alias string) *Col { return NewCol(alias, f, f) }
func (f *BigAutoField) Clone() Field             { cp := *f; return &cp }

// SmallAutoField represents Django's SmallAutoField.
type SmallAutoField struct{ intField }

// NewSmallAutoField constructs a SmallAutoField.
func NewSmallAutoField(name string, opts ...FieldOption) *SmallAutoField {
	bf := newBaseField(name, append([]FieldOption{withAutoDefaults()}, opts...)...)
	return &SmallAutoField{intField{BaseField: bf, internalType: "SmallAutoField", isAuto: true}}
}
func (f *SmallAutoField) GetCol(alias string) *Col { return NewCol(alias, f, f) }
func (f *SmallAutoField) Clone() Field             { cp := *f; return &cp }

// IntegerField represents Django's IntegerField.
type IntegerField struct{ intField }

func NewIntegerField(name string, opts ...FieldOption) *IntegerField {
	return &IntegerField{intField{BaseField: newBaseField(name, opts...), internalType: "IntegerField"}}
}
func (f *IntegerField) GetCol(alias string) *Col { return NewCol(alias, f, f) }
func (f *IntegerField) Clone() Field             { cp := *f; return &cp }

// BigIntegerField represents Django's BigIntegerField.
type BigIntegerField struct{ intField }

func NewBigIntegerField(name string, opts ...FieldOption) *BigIntegerField {
	return &BigIntegerField{intField{BaseField: newBaseField(name, opts...), internalType: "BigIntegerField"}}
}
func (f *BigIntegerField) GetCol(alias string) *Col { return NewCol(alias, f, f) }
func (f *BigIntegerField) Clone() Field             { cp := *f; return &cp }

// SmallIntegerField represents Django's SmallIntegerField.
type SmallIntegerField struct{ intField }

func NewSmallIntegerField(name string, opts ...FieldOption) *SmallIntegerField {
	return &SmallIntegerField{intField{BaseField: newBaseField(name, opts...), internalType: "SmallIntegerField"}}
}
func (f *SmallIntegerField) GetCol(alias string) *Col { return NewCol(alias, f, f) }
func (f *SmallIntegerField) Clone() Field             { cp := *f; return &cp }

// PositiveIntegerField represents Django's PositiveIntegerField.
type PositiveIntegerField struct{ intField }

func NewPositiveIntegerField(name string, opts ...FieldOption) *PositiveIntegerField {
	return &PositiveIntegerField{intField{BaseField: newBaseField(name, opts...), internalType: "PositiveIntegerField", unsigned: true}}
}
func (f *PositiveIntegerField) GetCol(alias string) *Col { return NewCol(alias, f, f) }
func (f *PositiveIntegerField) Clone() Field             { cp := *f; return &cp }

// PositiveBigIntegerField represents Django's PositiveBigIntegerField.
type PositiveBigIntegerField struct{ intField }

func NewPositiveBigIntegerField(name string, opts ...FieldOption) *PositiveBigIntegerField {
	return &PositiveBigIntegerField{intField{BaseField: newBaseField(name, opts...), internalType: "PositiveBigIntegerField", unsigned: true}}
}
func (f *PositiveBigIntegerField) GetCol(alias string) *Col { return NewCol(alias, f, f) }
func (f *PositiveBigIntegerField) Clone() Field             { cp := *f; return &cp }

// PositiveSmallIntegerField represents Django's PositiveSmallIntegerField.
type PositiveSmallIntegerField struct{ intField }

func NewPositiveSmallIntegerField(name string, opts ...FieldOption) *PositiveSmallIntegerField {
	return &PositiveSmallIntegerField{intField{BaseField: newBaseField(name, opts...), internalType: "PositiveSmallIntegerField", unsigned: true}}
}
func (f *PositiveSmallIntegerField) GetCol(alias string) *Col { return NewCol(alias, f, f) }
func (f *PositiveSmallIntegerField) Clone() Field             { cp := *f; return &cp }

// --- String Fields ---

type stringField struct {
	BaseField
	internalType string
}

func (f *stringField) InternalType() string             { return f.internalType }
func (f *stringField) GetPrepValue(val any) (any, error) { return prepString(val) }
func (f *stringField) GetDBPrepValue(val any, _ backend.Backend, prepared bool) (any, error) {
	if prepared {
		u, isNil, err := unwrapValue(val)
		if err != nil || isNil {
			return nil, err
		}
		return u, nil
	}
	return f.GetPrepValue(val)
}
func (f *stringField) GetDBPrepSave(val any, b backend.Backend) (any, error) {
	if _, ok := val.(Expression); ok {
		return val, nil
	}
	return f.GetDBPrepValue(val, b, false)
}
func (f *stringField) FromDBValue(val any, _ Expression, _ backend.Backend) (any, error) {
	return fromDBString(val)
}
func (f *stringField) PreSave(model Model, add bool) (any, error) {
	return f.PreSaveValue(model, add)
}
func (f *stringField) DBType(b backend.Backend) string {
	return dbTypeForVendor(f.internalType, f.MaxLength, 0, 0, b)
}
func (f *stringField) ColumnSpec(_ *Registry, b backend.Backend) (backend.ColumnSpec, error) {
	return f.buildColumnSpec(f, b), nil
}
func (f *stringField) GetCol(alias string) *Col {
	return NewCol(alias, f, f)
}
func (f *stringField) GetLookup(name string) (LookupConstructor, bool) {
	return f.defaultLookupFor(f.internalType, name)
}
func (f *stringField) GetTransform(name string) (TransformConstructor, bool) {
	return f.defaultTransformFor(f.internalType, name)
}
func (f *stringField) Clone() Field { cp := *f; return &cp }

// CharField represents Django's CharField.
type CharField struct{ stringField }

func NewCharField(name string, opts ...FieldOption) *CharField {
	return &CharField{stringField{BaseField: newBaseField(name, opts...), internalType: "CharField"}}
}
func (f *CharField) GetCol(alias string) *Col { return NewCol(alias, f, f) }
func (f *CharField) Clone() Field             { cp := *f; return &cp }

// TextField represents Django's TextField.
type TextField struct{ stringField }

func NewTextField(name string, opts ...FieldOption) *TextField {
	return &TextField{stringField{BaseField: newBaseField(name, opts...), internalType: "TextField"}}
}
func (f *TextField) GetCol(alias string) *Col { return NewCol(alias, f, f) }
func (f *TextField) Clone() Field             { cp := *f; return &cp }

// SlugField represents Django's SlugField (default MaxLength 50, DBIndex true).
type SlugField struct{ stringField }

func NewSlugField(name string, opts ...FieldOption) *SlugField {
	base := []FieldOption{WithMaxLength(50), WithDBIndex()}
	return &SlugField{stringField{BaseField: newBaseField(name, append(base, opts...)...), internalType: "SlugField"}}
}
func (f *SlugField) GetCol(alias string) *Col { return NewCol(alias, f, f) }
func (f *SlugField) Clone() Field             { cp := *f; return &cp }

// EmailField represents Django's EmailField (default MaxLength 254).
type EmailField struct{ stringField }

func NewEmailField(name string, opts ...FieldOption) *EmailField {
	base := []FieldOption{WithMaxLength(254)}
	return &EmailField{stringField{BaseField: newBaseField(name, append(base, opts...)...), internalType: "EmailField"}}
}
func (f *EmailField) GetCol(alias string) *Col { return NewCol(alias, f, f) }
func (f *EmailField) Clone() Field             { cp := *f; return &cp }

// URLField represents Django's URLField (default MaxLength 200).
type URLField struct{ stringField }

func NewURLField(name string, opts ...FieldOption) *URLField {
	base := []FieldOption{WithMaxLength(200)}
	return &URLField{stringField{BaseField: newBaseField(name, append(base, opts...)...), internalType: "URLField"}}
}
func (f *URLField) GetCol(alias string) *Col { return NewCol(alias, f, f) }
func (f *URLField) Clone() Field             { cp := *f; return &cp }

// FileField represents Django's FileField (default MaxLength 100).
type FileField struct {
	stringField
	UploadTo string
}

func WithUploadTo(uploadTo string) FieldOption {
	return func(f *BaseField) {
		if f.Extra == nil {
			f.Extra = make(map[string]any)
		}
		f.Extra["upload_to"] = uploadTo
	}
}

func WithWidthField(field string) FieldOption {
	return func(f *BaseField) {
		if f.Extra == nil {
			f.Extra = make(map[string]any)
		}
		f.Extra["width_field"] = field
	}
}

func WithHeightField(field string) FieldOption {
	return func(f *BaseField) {
		if f.Extra == nil {
			f.Extra = make(map[string]any)
		}
		f.Extra["height_field"] = field
	}
}

func WithFilePath(path string) FieldOption {
	return func(f *BaseField) {
		if f.Extra == nil {
			f.Extra = make(map[string]any)
		}
		f.Extra["path"] = path
	}
}

func WithFileMatch(match string) FieldOption {
	return func(f *BaseField) {
		if f.Extra == nil {
			f.Extra = make(map[string]any)
		}
		f.Extra["match"] = match
	}
}

func WithRecursive(recursive bool) FieldOption {
	return func(f *BaseField) {
		if f.Extra == nil {
			f.Extra = make(map[string]any)
		}
		f.Extra["recursive"] = recursive
	}
}

func WithAllowFiles(allow bool) FieldOption {
	return func(f *BaseField) {
		if f.Extra == nil {
			f.Extra = make(map[string]any)
		}
		f.Extra["allow_files"] = allow
	}
}

func WithAllowFolders(allow bool) FieldOption {
	return func(f *BaseField) {
		if f.Extra == nil {
			f.Extra = make(map[string]any)
		}
		f.Extra["allow_folders"] = allow
	}
}

func WithProtocol(protocol string) FieldOption {
	return func(f *BaseField) {
		if f.Extra == nil {
			f.Extra = make(map[string]any)
		}
		f.Extra["protocol"] = protocol
	}
}

func NewFileField(name string, opts ...FieldOption) *FileField {
	base := []FieldOption{WithMaxLength(100)}
	bf := newBaseField(name, append(base, opts...)...)
	ff := &FileField{stringField: stringField{BaseField: bf, internalType: "FileField"}}
	if v, ok := bf.Extra["upload_to"].(string); ok {
		ff.UploadTo = v
	}
	return ff
}
func (f *FileField) GetCol(alias string) *Col { return NewCol(alias, f, f) }
func (f *FileField) Clone() Field             { cp := *f; return &cp }
func (f *FileField) PreSave(model Model, add bool) (any, error) {
	v, err := f.PreSaveValue(model, add)
	if err != nil {
		return nil, err
	}
	_, isNil, err := unwrapValue(v)
	if err != nil {
		return nil, err
	}
	if isNil {
		return "", nil
	}
	return v, nil
}

// ImageField represents Django's ImageField (subclass of FileField).
type ImageField struct {
	FileField
	WidthField  string
	HeightField string
}

func NewImageField(name string, opts ...FieldOption) *ImageField {
	ff := NewFileField(name, opts...)
	ff.internalType = "ImageField"
	imf := &ImageField{FileField: *ff}
	if v, ok := ff.Extra["width_field"].(string); ok {
		imf.WidthField = v
	}
	if v, ok := ff.Extra["height_field"].(string); ok {
		imf.HeightField = v
	}
	return imf
}
func (f *ImageField) GetCol(alias string) *Col { return NewCol(alias, f, f) }
func (f *ImageField) Clone() Field             { cp := *f; return &cp }

// CommaSeparatedIntegerField represents Django's legacy CommaSeparatedIntegerField.
type CommaSeparatedIntegerField struct{ stringField }

func NewCommaSeparatedIntegerField(name string, opts ...FieldOption) *CommaSeparatedIntegerField {
	return &CommaSeparatedIntegerField{stringField: stringField{BaseField: newBaseField(name, opts...), internalType: "CharField"}}
}
func (f *CommaSeparatedIntegerField) GetCol(alias string) *Col { return NewCol(alias, f, f) }
func (f *CommaSeparatedIntegerField) Clone() Field             { cp := *f; return &cp }

// IPAddressField represents Django's legacy IPAddressField.
type IPAddressField struct{ BaseField }

func NewIPAddressField(name string, opts ...FieldOption) *IPAddressField {
	return &IPAddressField{BaseField: newBaseField(name, opts...)}
}
func (f *IPAddressField) InternalType() string { return "IPAddressField" }
func (f *IPAddressField) GetPrepValue(val any) (any, error) {
	u, isNil, err := unwrapValue(val)
	if err != nil || isNil {
		return nil, err
	}
	return fmt.Sprint(u), nil
}
func (f *IPAddressField) GetDBPrepValue(val any, _ backend.Backend, _ bool) (any, error) {
	return f.GetPrepValue(val)
}
func (f *IPAddressField) GetDBPrepSave(val any, _ backend.Backend) (any, error) { return val, nil }
func (f *IPAddressField) FromDBValue(val any, _ Expression, _ backend.Backend) (any, error) {
	return fromDBString(val)
}
func (f *IPAddressField) PreSave(model Model, add bool) (any, error) {
	return f.PreSaveValue(model, add)
}
func (f *IPAddressField) DBType(b backend.Backend) string {
	return dbTypeForVendor("GenericIPAddressField", 0, 0, 0, b)
}
func (f *IPAddressField) ColumnSpec(_ *Registry, b backend.Backend) (backend.ColumnSpec, error) {
	return f.buildColumnSpec(f, b), nil
}
func (f *IPAddressField) GetCol(alias string) *Col                          { return NewCol(alias, f, f) }
func (f *IPAddressField) GetLookup(name string) (LookupConstructor, bool)   { return f.defaultLookup(name) }
func (f *IPAddressField) GetTransform(name string) (TransformConstructor, bool) { return f.defaultTransform(name) }
func (f *IPAddressField) Clone() Field                                      { cp := *f; return &cp }

// FilePathField represents Django's FilePathField (default MaxLength 100).
type FilePathField struct {
	stringField
	Path         string
	Match        string
	Recursive    bool
	AllowFiles   bool
	AllowFolders bool
}

func NewFilePathField(name string, opts ...FieldOption) *FilePathField {
	base := []FieldOption{WithMaxLength(100)}
	bf := newBaseField(name, append(base, opts...)...)
	fp := &FilePathField{
		stringField: stringField{BaseField: bf, internalType: "FilePathField"},
		AllowFiles:  true,
	}
	if v, ok := bf.Extra["path"].(string); ok {
		fp.Path = v
	}
	if v, ok := bf.Extra["match"].(string); ok {
		fp.Match = v
	}
	if v, ok := bf.Extra["recursive"].(bool); ok {
		fp.Recursive = v
	}
	if v, ok := bf.Extra["allow_files"].(bool); ok {
		fp.AllowFiles = v
	}
	if v, ok := bf.Extra["allow_folders"].(bool); ok {
		fp.AllowFolders = v
	}
	return fp
}
func (f *FilePathField) GetCol(alias string) *Col { return NewCol(alias, f, f) }
func (f *FilePathField) Clone() Field             { cp := *f; return &cp }

// --- Float, Decimal, Boolean ---

// FloatField represents Django's FloatField.
type FloatField struct{ BaseField }

func NewFloatField(name string, opts ...FieldOption) *FloatField {
	return &FloatField{BaseField: newBaseField(name, opts...)}
}
func (f *FloatField) InternalType() string { return "FloatField" }
func (f *FloatField) GetPrepValue(val any) (any, error) {
	if m, ok := val.(Model); ok {
		return nil, dberr.NewFieldError(fmt.Sprintf("Tried to update field %s with a model instance, %v. Use a value compatible with FloatField.", FieldStr(f), m), nil)
	}
	u, isNil, err := unwrapValue(val)
	if err != nil || isNil {
		return nil, err
	}
	switch v := u.(type) {
	case float64:
		return v, nil
	case float32:
		return float64(v), nil
	case int:
		return float64(v), nil
	case int64:
		return float64(v), nil
	case string:
		parsed, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
		if err != nil {
			return nil, dberr.NewValidationError(fmt.Sprintf("Field '%s' expected a number but got %q.", f.FieldName, v), "invalid", nil)
		}
		return parsed, nil
	case []byte:
		parsed, err := strconv.ParseFloat(strings.TrimSpace(string(v)), 64)
		if err != nil {
			return nil, dberr.NewValidationError(fmt.Sprintf("Field '%s' expected a number but got %q.", f.FieldName, string(v)), "invalid", nil)
		}
		return parsed, nil
	case Model:
		return nil, dberr.NewFieldError(fmt.Sprintf("Tried to update field %s with a model instance, %v. Use a value compatible with FloatField.", FieldStr(f), v), nil)
	default:
		return nil, dberr.NewFieldError(fmt.Sprintf("Field '%s' expected a number but got %v.", f.FieldName, val), nil)
	}
}
func (f *FloatField) GetDBPrepValue(val any, _ backend.Backend, prepared bool) (any, error) {
	if prepared {
		u, isNil, err := unwrapValue(val)
		if err != nil || isNil {
			return nil, err
		}
		return u, nil
	}
	return f.GetPrepValue(val)
}
func (f *FloatField) GetDBPrepSave(val any, b backend.Backend) (any, error) {
	if _, ok := val.(Expression); ok {
		return val, nil
	}
	return f.GetDBPrepValue(val, b, false)
}
func (f *FloatField) FromDBValue(val any, _ Expression, _ backend.Backend) (any, error) {
	if val == nil {
		return nil, nil
	}
	return f.GetPrepValue(val)
}
func (f *FloatField) PreSave(model Model, add bool) (any, error) { return f.PreSaveValue(model, add) }
func (f *FloatField) DBType(b backend.Backend) string            { return dbTypeForVendor("FloatField", 0, 0, 0, b) }
func (f *FloatField) ColumnSpec(_ *Registry, b backend.Backend) (backend.ColumnSpec, error) {
	return f.buildColumnSpec(f, b), nil
}
func (f *FloatField) GetCol(alias string) *Col                          { return NewCol(alias, f, f) }
func (f *FloatField) GetLookup(name string) (LookupConstructor, bool)   { return f.defaultLookupFor("FloatField", name) }
func (f *FloatField) GetTransform(name string) (TransformConstructor, bool) { return f.defaultTransformFor("FloatField", name) }
func (f *FloatField) Clone() Field                                      { cp := *f; return &cp }

// DecimalField represents Django's DecimalField.
type DecimalField struct{ BaseField }

func NewDecimalField(name string, maxDigits, decimalPlaces int, opts ...FieldOption) *DecimalField {
	base := []FieldOption{WithMaxDigits(maxDigits), WithDecimalPlaces(decimalPlaces)}
	return &DecimalField{BaseField: newBaseField(name, append(base, opts...)...)}
}
func (f *DecimalField) InternalType() string { return "DecimalField" }
func (f *DecimalField) GetPrepValue(val any) (any, error) {
	u, isNil, err := unwrapValue(val)
	if err != nil || isNil {
		return nil, err
	}
	switch v := u.(type) {
	case types.Decimal:
		return v, nil
	case string:
		trimmed := strings.TrimSpace(v)
		parsed, perr := types.ParseDecimal(trimmed)
		if perr != nil {
			return nil, dberr.NewValidationError(fmt.Sprintf("“%s” value must be a decimal number.", v), "invalid", nil)
		}
		return parsed, nil
	case []byte:
		trimmed := strings.TrimSpace(string(v))
		parsed, perr := types.ParseDecimal(trimmed)
		if perr != nil {
			return nil, dberr.NewValidationError(fmt.Sprintf("“%s” value must be a decimal number.", string(v)), "invalid", nil)
		}
		return parsed, nil
	case int:
		return types.NewDecimalFromInt(int64(v), 0), nil
	case int64:
		return types.NewDecimalFromInt(v, 0), nil
	case float64:
		if math.IsNaN(v) {
			return nil, dberr.NewValidationError("“nan” value must be a decimal number.", "invalid", nil)
		}
		if math.IsInf(v, 1) {
			return nil, dberr.NewValidationError("“inf” value must be a decimal number.", "invalid", nil)
		}
		if math.IsInf(v, -1) {
			return nil, dberr.NewValidationError("“-inf” value must be a decimal number.", "invalid", nil)
		}
		return types.ParseDecimal(strconv.FormatFloat(v, 'f', -1, 64))
	default:
		return nil, dberr.NewValidationError(fmt.Sprintf("cannot convert %T to Decimal", val), "invalid", nil)
	}
}
func (f *DecimalField) GetDBPrepValue(val any, b backend.Backend, prepared bool) (any, error) {
	u, isNil, err := unwrapValue(val)
	if err != nil || isNil {
		return nil, err
	}
	dec, ok := u.(types.Decimal)
	if !ok {
		prepped, err := f.GetPrepValue(u)
		if err != nil || prepped == nil {
			return nil, err
		}
		dec = prepped.(types.Decimal)
	}
	if b != nil {
		return b.Operations().AdaptDecimalValue(dec, f.MaxDigits, f.DecimalPlaces)
	}
	if f.DecimalPlaces >= 0 {
		return dec.StringFixed(int32(f.DecimalPlaces)), nil
	}
	return dec.String(), nil
}
func (f *DecimalField) GetDBPrepSave(val any, b backend.Backend) (any, error) {
	if _, ok := val.(Expression); ok {
		return val, nil
	}
	return f.GetDBPrepValue(val, b, false)
}
func (f *DecimalField) FromDBValue(val any, _ Expression, b backend.Backend) (any, error) {
	if val == nil {
		return nil, nil
	}
	if b != nil && b.Vendor() == "sqlite" {
		var fv float64
		var isFloat bool
		switch x := val.(type) {
		case float64:
			fv, isFloat = x, true
		case float32:
			fv, isFloat = float64(x), true
		}
		if isFloat {
			dec, err := types.ParseDecimal(strconv.FormatFloat(fv, 'g', 15, 64))
			if err != nil {
				return nil, err
			}
			if f.DecimalPlaces > 0 && -dec.Exponent() < int32(f.DecimalPlaces) {
				return types.ParseDecimal(dec.StringFixed(int32(f.DecimalPlaces)))
			}
			return dec, nil
		}
	}
	res, err := f.GetPrepValue(val)
	if err != nil {
		return nil, err
	}
	if dec, ok := res.(types.Decimal); ok && f.DecimalPlaces > 0 && -dec.Exponent() < int32(f.DecimalPlaces) {
		return types.ParseDecimal(dec.StringFixed(int32(f.DecimalPlaces)))
	}
	return res, nil
}
func (f *DecimalField) PreSave(model Model, add bool) (any, error) { return f.PreSaveValue(model, add) }
func (f *DecimalField) DBType(b backend.Backend) string {
	return dbTypeForVendor("DecimalField", 0, f.MaxDigits, f.DecimalPlaces, b)
}
func (f *DecimalField) ColumnSpec(_ *Registry, b backend.Backend) (backend.ColumnSpec, error) {
	return f.buildColumnSpec(f, b), nil
}
func (f *DecimalField) GetCol(alias string) *Col                          { return NewCol(alias, f, f) }
func (f *DecimalField) GetLookup(name string) (LookupConstructor, bool)   { return f.defaultLookupFor("DecimalField", name) }
func (f *DecimalField) GetTransform(name string) (TransformConstructor, bool) { return f.defaultTransformFor("DecimalField", name) }
func (f *DecimalField) Clone() Field                                      { cp := *f; return &cp }

// BooleanField represents Django's BooleanField.
type BooleanField struct{ BaseField }

func NewBooleanField(name string, opts ...FieldOption) *BooleanField {
	return &BooleanField{BaseField: newBaseField(name, opts...)}
}
func (f *BooleanField) InternalType() string { return "BooleanField" }
func (f *BooleanField) GetPrepValue(val any) (any, error) {
	u, isNil, err := unwrapValue(val)
	if err != nil || isNil {
		return nil, err
	}
	switch v := u.(type) {
	case bool:
		return v, nil
	case int:
		return v != 0, nil
	case int64:
		return v != 0, nil
	case string:
		switch strings.ToLower(strings.TrimSpace(v)) {
		case "true", "t", "1", "yes":
			return true, nil
		case "false", "f", "0", "no":
			return false, nil
		}
		return nil, dberr.NewValidationError(fmt.Sprintf("invalid boolean %q", v), "invalid", nil)
	default:
		return nil, dberr.NewValidationError(fmt.Sprintf("cannot convert %T to bool", val), "invalid", nil)
	}
}
func (f *BooleanField) GetDBPrepValue(val any, _ backend.Backend, prepared bool) (any, error) {
	if prepared {
		u, isNil, err := unwrapValue(val)
		if err != nil || isNil {
			return nil, err
		}
		return u, nil
	}
	return f.GetPrepValue(val)
}
func (f *BooleanField) GetDBPrepSave(val any, b backend.Backend) (any, error) {
	if _, ok := val.(Expression); ok {
		return val, nil
	}
	return f.GetDBPrepValue(val, b, false)
}
func (f *BooleanField) FromDBValue(val any, _ Expression, _ backend.Backend) (any, error) {
	if val == nil {
		return nil, nil
	}
	return f.GetPrepValue(val)
}
func (f *BooleanField) PreSave(model Model, add bool) (any, error) { return f.PreSaveValue(model, add) }
func (f *BooleanField) DBType(b backend.Backend) string            { return dbTypeForVendor("BooleanField", 0, 0, 0, b) }
func (f *BooleanField) ColumnSpec(_ *Registry, b backend.Backend) (backend.ColumnSpec, error) {
	return f.buildColumnSpec(f, b), nil
}
func (f *BooleanField) GetCol(alias string) *Col                          { return NewCol(alias, f, f) }
func (f *BooleanField) GetLookup(name string) (LookupConstructor, bool)   { return f.defaultLookupFor("BooleanField", name) }
func (f *BooleanField) GetTransform(name string) (TransformConstructor, bool) { return f.defaultTransformFor("BooleanField", name) }
func (f *BooleanField) Clone() Field                                      { cp := *f; return &cp }

// --- Temporal Fields ---

// DateField represents Django's DateField.
type DateField struct{ BaseField }

func NewDateField(name string, opts ...FieldOption) *DateField {
	return &DateField{BaseField: newBaseField(name, opts...)}
}
func (f *DateField) InternalType() string { return "DateField" }
func (f *DateField) GetPrepValue(val any) (any, error) {
	u, isNil, err := unwrapValue(val)
	if err != nil || isNil {
		return nil, err
	}
	switch v := u.(type) {
	case types.Date:
		if v.IsZero() {
			return nil, nil
		}
		return v, nil
	case time.Time:
		if v.IsZero() {
			return nil, nil
		}
		if cfg := ActiveConfig(); cfg.UseTZ && !types.IsNaiveDateTime(v) {
			v = v.In(cfg.Location())
		}
		return types.DateFromTime(v), nil
	case string:
		if v == "" {
			return nil, nil
		}
		return types.ParseDate(v)
	case []byte:
		if len(v) == 0 {
			return nil, nil
		}
		return types.ParseDate(string(v))
	default:
		return nil, dberr.NewValidationError(fmt.Sprintf("cannot convert %T to Date", val), "invalid", nil)
	}
}
func (f *DateField) GetDBPrepValue(val any, b backend.Backend, prepared bool) (any, error) {
	prepped, err := f.GetPrepValue(val)
	if err != nil || prepped == nil {
		return nil, err
	}
	d := prepped.(types.Date)
	if b != nil {
		return b.Operations().AdaptDateValue(d)
	}
	return d.String(), nil
}
func (f *DateField) GetDBPrepSave(val any, b backend.Backend) (any, error) {
	if _, ok := val.(Expression); ok {
		return val, nil
	}
	return f.GetDBPrepValue(val, b, false)
}
func (f *DateField) FromDBValue(val any, _ Expression, _ backend.Backend) (any, error) {
	if val == nil {
		return nil, nil
	}
	return f.GetPrepValue(val)
}
func (f *DateField) PreSave(model Model, add bool) (any, error) {
	if f.AutoNow || (add && f.AutoNowAdd) {
		val := types.DateFromTime(time.Now().UTC())
		if err := model.SetFieldValue(f.Attname(), val); err != nil {
			return nil, err
		}
		return val, nil
	}
	return f.PreSaveValue(model, add)
}
func (f *DateField) DBType(b backend.Backend) string { return dbTypeForVendor("DateField", 0, 0, 0, b) }
func (f *DateField) ColumnSpec(_ *Registry, b backend.Backend) (backend.ColumnSpec, error) {
	return f.buildColumnSpec(f, b), nil
}
func (f *DateField) GetCol(alias string) *Col                          { return NewCol(alias, f, f) }
func (f *DateField) GetLookup(name string) (LookupConstructor, bool)   { return f.defaultLookupFor("DateField", name) }
func (f *DateField) GetTransform(name string) (TransformConstructor, bool) { return f.defaultTransformFor("DateField", name) }
func (f *DateField) Clone() Field                                      { cp := *f; return &cp }

// DateTimeField represents Django's DateTimeField.
type DateTimeField struct{ BaseField }

func NewDateTimeField(name string, opts ...FieldOption) *DateTimeField {
	return &DateTimeField{BaseField: newBaseField(name, opts...)}
}
func (f *DateTimeField) InternalType() string { return "DateTimeField" }
func (f *DateTimeField) GetPrepValue(val any) (any, error) {
	u, isNil, err := unwrapValue(val)
	if err != nil || isNil {
		return nil, err
	}
	switch v := u.(type) {
	case time.Time:
		if v.IsZero() {
			return nil, nil
		}
		return v, nil
	case types.Date:
		if v.IsZero() {
			return nil, nil
		}
		if cfg := ActiveConfig(); cfg.UseTZ {
			return time.Date(v.Year, v.Month, v.Day, 0, 0, 0, 0, cfg.Location()), nil
		}
		return v.Time(), nil
	case string:
		if v == "" {
			return nil, nil
		}
		return parseDateTimeString(v)
	case []byte:
		if len(v) == 0 {
			return nil, nil
		}
		return parseDateTimeString(string(v))
	default:
		return nil, dberr.NewValidationError(fmt.Sprintf("cannot convert %T to time.Time", val), "invalid", nil)
	}
}
func (f *DateTimeField) GetDBPrepValue(val any, b backend.Backend, prepared bool) (any, error) {
	prepped, err := f.GetPrepValue(val)
	if err != nil || prepped == nil {
		return nil, err
	}
	cfg := ActiveConfig()
	t := prepped.(time.Time)
	if cfg.UseTZ {
		if types.IsNaiveDateTime(t) {
			t = time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), cfg.Location())
		}
		if b != nil && !b.Features().SupportsTimezones() && cfg.ConnTimeZone != nil {
			l := t.In(cfg.ConnTimeZone)
			t = time.Date(l.Year(), l.Month(), l.Day(), l.Hour(), l.Minute(), l.Second(), l.Nanosecond(), time.UTC)
		} else {
			t = t.UTC()
		}
	} else {
		if types.IsNaiveDateTime(t) {
			if b != nil && b.Features().SupportsTimezones() {
				t = time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), cfg.Location()).UTC()
			} else {
				t = time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), time.UTC)
			}
		} else {
			if b != nil && !b.Features().SupportsTimezones() && t.Location() != time.UTC {
				return nil, dberr.NewValidationError(fmt.Sprintf("%s backend does not support timezone-aware datetimes when USE_TZ is False.", b.Vendor()), "invalid", nil)
			}
			t = t.UTC()
		}
	}
	if b != nil {
		return b.Operations().AdaptDatetimeValue(t)
	}
	return t, nil
}
func (f *DateTimeField) GetDBPrepSave(val any, b backend.Backend) (any, error) {
	if _, ok := val.(Expression); ok {
		return val, nil
	}
	return f.GetDBPrepValue(val, b, false)
}
func (f *DateTimeField) FromDBValue(val any, _ Expression, b backend.Backend) (any, error) {
	if val == nil {
		return nil, nil
	}
	prepped, err := f.GetPrepValue(val)
	if err != nil || prepped == nil {
		return prepped, err
	}
	t, ok := prepped.(time.Time)
	if !ok {
		return prepped, nil
	}
	cfg := ActiveConfig()
	if cfg.UseTZ {
		if b != nil && !b.Features().SupportsTimezones() && cfg.ConnTimeZone != nil {
			return time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), cfg.ConnTimeZone).UTC(), nil
		}
		return t.UTC(), nil
	}
	if cfg.Location().String() != "UTC" {
		if types.IsNaiveDateTime(t) {
			return t, nil
		}
		l := t.In(cfg.Location())
		if b != nil && !b.Features().SupportsTimezones() {
			l = t
		}
		return time.Date(l.Year(), l.Month(), l.Day(), l.Hour(), l.Minute(), l.Second(), l.Nanosecond(), types.NaiveLocation), nil
	}
	return t.UTC(), nil
}
func (f *DateTimeField) PreSave(model Model, add bool) (any, error) {
	if f.AutoNow || (add && f.AutoNowAdd) {
		cfg := ActiveConfig()
		val := time.Now().UTC()
		if !cfg.UseTZ {
			l := val.In(cfg.Location())
			if cfg.Location().String() != "UTC" {
				val = time.Date(l.Year(), l.Month(), l.Day(), l.Hour(), l.Minute(), l.Second(), l.Nanosecond(), types.NaiveLocation)
			} else {
				val = l
			}
		}
		if err := model.SetFieldValue(f.Attname(), val); err != nil {
			return nil, err
		}
		return val, nil
	}
	return f.PreSaveValue(model, add)
}
func (f *DateTimeField) DBType(b backend.Backend) string {
	return dbTypeForVendor("DateTimeField", 0, 0, 0, b)
}
func (f *DateTimeField) ColumnSpec(_ *Registry, b backend.Backend) (backend.ColumnSpec, error) {
	return f.buildColumnSpec(f, b), nil
}
func (f *DateTimeField) GetCol(alias string) *Col                          { return NewCol(alias, f, f) }
func (f *DateTimeField) GetLookup(name string) (LookupConstructor, bool)   { return f.defaultLookupFor("DateTimeField", name) }
func (f *DateTimeField) GetTransform(name string) (TransformConstructor, bool) { return f.defaultTransformFor("DateTimeField", name) }
func (f *DateTimeField) Clone() Field                                      { cp := *f; return &cp }

func parseDateTimeString(s string) (time.Time, error) {
	s = strings.TrimSpace(s)
	layouts := []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02 15:04:05.999999999-07:00",
		"2006-01-02 15:04:05.999999999-0700",
		"2006-01-02 15:04:05.999999999-07",
		"2006-01-02 15:04:05-07:00",
		"2006-01-02 15:04:05-0700",
		"2006-01-02 15:04:05-07",
		"2006-01-02 15:04:05.999999999",
		"2006-01-02 15:04:05",
		"2006-01-02T15:04:05.999999999",
		"2006-01-02T15:04:05",
		"2006-01-02",
	}
	for _, layout := range layouts {
		if t, err := time.ParseInLocation(layout, s, time.UTC); err == nil {
			return t.UTC(), nil
		}
	}
	return time.Time{}, dberr.NewValidationError(fmt.Sprintf("invalid datetime %q", s), "invalid", nil)
}

// TimeField represents Django's TimeField.
type TimeField struct{ BaseField }

func NewTimeField(name string, opts ...FieldOption) *TimeField {
	return &TimeField{BaseField: newBaseField(name, opts...)}
}
func (f *TimeField) InternalType() string { return "TimeField" }
func (f *TimeField) GetPrepValue(val any) (any, error) {
	u, isNil, err := unwrapValue(val)
	if err != nil || isNil {
		return nil, err
	}
	switch v := u.(type) {
	case types.Time:
		return v, nil
	case time.Time:
		return types.TimeFromTime(v), nil
	case string:
		if v == "" {
			return nil, nil
		}
		return types.ParseTime(v)
	case []byte:
		if len(v) == 0 {
			return nil, nil
		}
		return types.ParseTime(string(v))
	default:
		return nil, dberr.NewValidationError(fmt.Sprintf("cannot convert %T to Time", val), "invalid", nil)
	}
}
func (f *TimeField) GetDBPrepValue(val any, b backend.Backend, prepared bool) (any, error) {
	u, isNil, _ := unwrapValue(val)
	if !isNil {
		if t, ok := u.(time.Time); ok && !t.IsZero() && !types.IsNaiveDateTime(t) && t.Location() != time.UTC {
			if b != nil && !b.Features().SupportsTimezones() {
				return nil, dberr.NewValidationError(fmt.Sprintf("%s backend does not support timezone-aware times.", b.Vendor()), "invalid", nil)
			}
		}
	}
	prepped, err := f.GetPrepValue(val)
	if err != nil || prepped == nil {
		return nil, err
	}
	tm := prepped.(types.Time)
	if b != nil {
		return b.Operations().AdaptTimeValue(tm)
	}
	return tm.String(), nil
}
func (f *TimeField) GetDBPrepSave(val any, b backend.Backend) (any, error) {
	if _, ok := val.(Expression); ok {
		return val, nil
	}
	return f.GetDBPrepValue(val, b, false)
}
func (f *TimeField) FromDBValue(val any, _ Expression, _ backend.Backend) (any, error) {
	if val == nil {
		return nil, nil
	}
	return f.GetPrepValue(val)
}
func (f *TimeField) PreSave(model Model, add bool) (any, error) {
	if f.AutoNow || (add && f.AutoNowAdd) {
		val := types.TimeFromTime(time.Now().UTC())
		if err := model.SetFieldValue(f.Attname(), val); err != nil {
			return nil, err
		}
		return val, nil
	}
	return f.PreSaveValue(model, add)
}
func (f *TimeField) DBType(b backend.Backend) string { return dbTypeForVendor("TimeField", 0, 0, 0, b) }
func (f *TimeField) ColumnSpec(_ *Registry, b backend.Backend) (backend.ColumnSpec, error) {
	return f.buildColumnSpec(f, b), nil
}
func (f *TimeField) GetCol(alias string) *Col                          { return NewCol(alias, f, f) }
func (f *TimeField) GetLookup(name string) (LookupConstructor, bool)   { return f.defaultLookupFor("TimeField", name) }
func (f *TimeField) GetTransform(name string) (TransformConstructor, bool) { return f.defaultTransformFor("TimeField", name) }
func (f *TimeField) Clone() Field                                      { cp := *f; return &cp }

// DurationField represents Django's DurationField.
type DurationField struct{ BaseField }

func NewDurationField(name string, opts ...FieldOption) *DurationField {
	return &DurationField{BaseField: newBaseField(name, opts...)}
}
func (f *DurationField) InternalType() string { return "DurationField" }
func (f *DurationField) GetPrepValue(val any) (any, error) {
	u, isNil, err := unwrapValue(val)
	if err != nil || isNil {
		return nil, err
	}
	switch v := u.(type) {
	case types.Duration:
		return v, nil
	case time.Duration:
		return types.Duration(v), nil
	case int64:
		return types.DurationFromMicroseconds(v), nil
	case int:
		return types.DurationFromMicroseconds(int64(v)), nil
	case float64:
		return types.DurationFromMicroseconds(int64(math.Round(v))), nil
	case float32:
		return types.DurationFromMicroseconds(int64(math.Round(float64(v)))), nil
	case string:
		var d types.Duration
		if err := d.Scan(v); err != nil {
			return nil, err
		}
		return d, nil
	default:
		var d types.Duration
		if err := d.Scan(u); err != nil {
			return nil, err
		}
		return d, nil
	}
}
func (f *DurationField) GetDBPrepValue(val any, b backend.Backend, prepared bool) (any, error) {
	prepped, err := f.GetPrepValue(val)
	if err != nil || prepped == nil {
		return nil, err
	}
	d := prepped.(types.Duration)
	if b != nil {
		return b.Operations().AdaptDurationValue(d)
	}
	return d.Microseconds(), nil
}
func (f *DurationField) GetDBPrepSave(val any, b backend.Backend) (any, error) {
	if _, ok := val.(Expression); ok {
		return val, nil
	}
	return f.GetDBPrepValue(val, b, false)
}
func (f *DurationField) FromDBValue(val any, _ Expression, _ backend.Backend) (any, error) {
	if val == nil {
		return nil, nil
	}
	return f.GetPrepValue(val)
}
func (f *DurationField) PreSave(model Model, add bool) (any, error) { return f.PreSaveValue(model, add) }
func (f *DurationField) DBType(b backend.Backend) string {
	return dbTypeForVendor("DurationField", 0, 0, 0, b)
}
func (f *DurationField) ColumnSpec(_ *Registry, b backend.Backend) (backend.ColumnSpec, error) {
	return f.buildColumnSpec(f, b), nil
}
func (f *DurationField) GetCol(alias string) *Col                          { return NewCol(alias, f, f) }
func (f *DurationField) GetLookup(name string) (LookupConstructor, bool)   { return f.defaultLookupFor("DurationField", name) }
func (f *DurationField) GetTransform(name string) (TransformConstructor, bool) { return f.defaultTransformFor("DurationField", name) }
func (f *DurationField) Clone() Field                                      { cp := *f; return &cp }

// --- Binary, UUID, JSON, GenericIPAddress, Generated ---

// BinaryField represents Django's BinaryField (default Editable: false).
type BinaryField struct{ BaseField }

func NewBinaryField(name string, opts ...FieldOption) *BinaryField {
	base := []FieldOption{WithEditable(false)}
	return &BinaryField{BaseField: newBaseField(name, append(base, opts...)...)}
}
func (f *BinaryField) InternalType() string { return "BinaryField" }
func (f *BinaryField) GetPrepValue(val any) (any, error) {
	u, isNil, err := unwrapValue(val)
	if err != nil || isNil {
		return nil, err
	}
	switch v := u.(type) {
	case []byte:
		return v, nil
	case string:
		return []byte(v), nil
	default:
		return nil, dberr.NewValidationError(fmt.Sprintf("cannot convert %T to []byte", val), "invalid", nil)
	}
}
func (f *BinaryField) GetDBPrepValue(val any, b backend.Backend, prepared bool) (any, error) {
	return f.GetPrepValue(val)
}
func (f *BinaryField) GetDBPrepSave(val any, b backend.Backend) (any, error) {
	if _, ok := val.(Expression); ok {
		return val, nil
	}
	return f.GetDBPrepValue(val, b, false)
}
func (f *BinaryField) FromDBValue(val any, _ Expression, _ backend.Backend) (any, error) {
	if val == nil {
		return nil, nil
	}
	return f.GetPrepValue(val)
}
func (f *BinaryField) PreSave(model Model, add bool) (any, error) { return f.PreSaveValue(model, add) }
func (f *BinaryField) DBType(b backend.Backend) string            { return dbTypeForVendor("BinaryField", 0, 0, 0, b) }
func (f *BinaryField) ColumnSpec(_ *Registry, b backend.Backend) (backend.ColumnSpec, error) {
	return f.buildColumnSpec(f, b), nil
}
func (f *BinaryField) GetCol(alias string) *Col                          { return NewCol(alias, f, f) }
func (f *BinaryField) GetLookup(name string) (LookupConstructor, bool)   { return f.defaultLookupFor("BinaryField", name) }
func (f *BinaryField) GetTransform(name string) (TransformConstructor, bool) { return f.defaultTransformFor("BinaryField", name) }
func (f *BinaryField) Clone() Field                                      { cp := *f; return &cp }

// UUIDField represents Django's UUIDField.
type UUIDField struct{ BaseField }

func NewUUIDField(name string, opts ...FieldOption) *UUIDField {
	return &UUIDField{BaseField: newBaseField(name, opts...)}
}
func (f *UUIDField) InternalType() string { return "UUIDField" }
func (f *UUIDField) GetPrepValue(val any) (any, error) {
	u, isNil, err := unwrapValue(val)
	if err != nil || isNil {
		return nil, err
	}
	switch v := u.(type) {
	case types.UUID:
		if f.Null && v == (types.UUID{}) {
			return nil, nil
		}
		return v, nil
	case string:
		if v == "" {
			return nil, nil
		}
		if parsed, err := types.ParseUUID(v); err == nil {
			return parsed, nil
		}
		// Match Python uuid.UUID(): accept hyphens placed anywhere as long as 32 hex digits remain.
		stripped := strings.ReplaceAll(v, "-", "")
		if len(stripped) == 32 {
			if parsed, err := types.ParseUUID(stripped); err == nil {
				return parsed, nil
			}
		}
		return nil, dberr.NewValidationError(fmt.Sprintf("“%s” is not a valid UUID.", v), "invalid", nil)
	case []byte:
		if len(v) == 16 {
			var out types.UUID
			copy(out[:], v)
			return out, nil
		}
		s := string(v)
		if parsed, err := types.ParseUUID(s); err == nil {
			return parsed, nil
		}
		stripped := strings.ReplaceAll(s, "-", "")
		if len(stripped) == 32 {
			if parsed, err := types.ParseUUID(stripped); err == nil {
				return parsed, nil
			}
		}
		return nil, dberr.NewValidationError(fmt.Sprintf("“%s” is not a valid UUID.", s), "invalid", nil)
	default:
		return nil, dberr.NewValidationError(fmt.Sprintf("“%v” is not a valid UUID.", val), "invalid", nil)
	}
}
func (f *UUIDField) GetDBPrepValue(val any, b backend.Backend, prepared bool) (any, error) {
	prepped, err := f.GetPrepValue(val)
	if err != nil || prepped == nil {
		return nil, err
	}
	id := prepped.(types.UUID)
	if b != nil {
		return b.Operations().AdaptUUIDValue(id)
	}
	return types.UUIDCompact(id), nil
}
func (f *UUIDField) GetDBPrepSave(val any, b backend.Backend) (any, error) {
	if _, ok := val.(Expression); ok {
		return val, nil
	}
	return f.GetDBPrepValue(val, b, false)
}
func (f *UUIDField) FromDBValue(val any, _ Expression, _ backend.Backend) (any, error) {
	if val == nil {
		return nil, nil
	}
	return f.GetPrepValue(val)
}
func (f *UUIDField) PreSave(model Model, add bool) (any, error) { return f.PreSaveValue(model, add) }
func (f *UUIDField) DBType(b backend.Backend) string            { return dbTypeForVendor("UUIDField", 0, 0, 0, b) }
func (f *UUIDField) ColumnSpec(_ *Registry, b backend.Backend) (backend.ColumnSpec, error) {
	return f.buildColumnSpec(f, b), nil
}
func (f *UUIDField) GetCol(alias string) *Col                          { return NewCol(alias, f, f) }
func (f *UUIDField) GetLookup(name string) (LookupConstructor, bool)   { return f.defaultLookupFor("UUIDField", name) }
func (f *UUIDField) GetTransform(name string) (TransformConstructor, bool) { return f.defaultTransformFor("UUIDField", name) }
func (f *UUIDField) Clone() Field                                      { cp := *f; return &cp }

// JSONField represents Django's JSONField.
type JSONField struct {
	BaseField
	Encoder     func(any) ([]byte, error)
	Decoder     func([]byte) (any, error)
	EncoderName string
	DecoderName string
}

// WithJSONEncoder configures a custom JSON encoding function on JSONField.
func WithJSONEncoder(name string, fn func(any) ([]byte, error)) FieldOption {
	return func(bf *BaseField) {
		if bf.Extra == nil {
			bf.Extra = make(map[string]any)
		}
		bf.Extra["encoder"] = fn
		bf.Extra["encoder_name"] = name
	}
}

// WithJSONDecoder configures a custom JSON decoding function on JSONField.
func WithJSONDecoder(name string, fn func([]byte) (any, error)) FieldOption {
	return func(bf *BaseField) {
		if bf.Extra == nil {
			bf.Extra = make(map[string]any)
		}
		bf.Extra["decoder"] = fn
		bf.Extra["decoder_name"] = name
	}
}

func NewJSONField(name string, opts ...FieldOption) *JSONField {
	bf := newBaseField(name, opts...)
	jf := &JSONField{BaseField: bf}
	if bf.Extra != nil {
		if fn, ok := bf.Extra["encoder"].(func(any) ([]byte, error)); ok {
			jf.Encoder = fn
		}
		if s, ok := bf.Extra["encoder_name"].(string); ok {
			jf.EncoderName = s
		}
		if fn, ok := bf.Extra["decoder"].(func([]byte) (any, error)); ok {
			jf.Decoder = fn
		}
		if s, ok := bf.Extra["decoder_name"].(string); ok {
			jf.DecoderName = s
		}
	}
	return jf
}
func (f *JSONField) InternalType() string { return "JSONField" }

func checkJSONSerializable(v any) error {
	if v == nil {
		return nil
	}
	switch x := v.(type) {
	case types.UUID:
		return fmt.Errorf("Object of type UUID is not JSON serializable")
	case *types.UUID:
		if x != nil {
			return fmt.Errorf("Object of type UUID is not JSON serializable")
		}
		return nil
	case json.RawMessage:
		if !json.Valid(x) {
			return fmt.Errorf("Value must be valid JSON.")
		}
		return nil
	case float64:
		if math.IsNaN(x) || math.IsInf(x, 0) {
			return fmt.Errorf("Out of range float values are not JSON compliant")
		}
		return nil
	case float32:
		if math.IsNaN(float64(x)) || math.IsInf(float64(x), 0) {
			return fmt.Errorf("Out of range float values are not JSON compliant")
		}
		return nil
	case string, bool, int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64, json.Number:
		return nil
	}
	rv := reflect.ValueOf(v)
	switch rv.Kind() {
	case reflect.Ptr, reflect.Interface:
		if rv.IsNil() {
			return nil
		}
		return checkJSONSerializable(rv.Elem().Interface())
	case reflect.Slice, reflect.Array:
		for i := 0; i < rv.Len(); i++ {
			if err := checkJSONSerializable(rv.Index(i).Interface()); err != nil {
				return err
			}
		}
		return nil
	case reflect.Map:
		iter := rv.MapRange()
		for iter.Next() {
			if err := checkJSONSerializable(iter.Value().Interface()); err != nil {
				return err
			}
		}
		return nil
	case reflect.Func, reflect.Chan, reflect.Complex64, reflect.Complex128, reflect.UnsafePointer:
		return fmt.Errorf("Object of type %T is not JSON serializable", v)
	}
	return nil
}

func (f *JSONField) encodeJSON(v any) ([]byte, error) {
	if f.Encoder != nil {
		return f.Encoder(v)
	}
	if err := checkJSONSerializable(v); err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(buf.Bytes(), []byte("\n")), nil
}

// ValidateJSONValue verifies val can be serialized by f's configured encoder.
func (f *JSONField) ValidateJSONValue(val any) error {
	u, isNil, err := unwrapValue(val)
	if err != nil {
		return err
	}
	if isNil {
		return nil
	}
	_, err = f.encodeJSON(u)
	return err
}

func (f *JSONField) GetPrepValue(val any) (any, error) {
	u, isNil, err := unwrapValue(val)
	if err != nil || isNil {
		return nil, err
	}
	return u, nil
}
func (f *JSONField) GetDBPrepValue(val any, _ backend.Backend, prepared bool) (any, error) {
	if prepared {
		return val, nil
	}
	u, err := f.GetPrepValue(val)
	if err != nil {
		return nil, err
	}
	if u == nil {
		return nil, nil
	}
	if _, ok := u.(Expression); ok {
		return u, nil
	}
	if raw, ok := u.(json.RawMessage); ok {
		return string(raw), nil
	}
	b, err := f.encodeJSON(u)
	if err != nil {
		return nil, err
	}
	return string(b), nil
}
func (f *JSONField) GetDBPrepSave(val any, b backend.Backend) (any, error) {
	if val == nil {
		return nil, nil
	}
	if _, ok := val.(Expression); ok {
		return val, nil
	}
	return f.GetDBPrepValue(val, b, false)
}
func (f *JSONField) FromDBValue(val any, expr Expression, _ backend.Backend) (any, error) {
	if val == nil {
		return nil, nil
	}
	if _, isTr := isJSONKeyTransform(expr); isTr {
		if _, isStr := val.(string); !isStr {
			if _, isBytes := val.([]byte); !isBytes {
				return val, nil
			}
		}
	}
	var data []byte
	switch v := val.(type) {
	case string:
		data = []byte(v)
	case []byte:
		data = v
	default:
		return v, nil
	}
	if f.Decoder != nil {
		out, err := f.Decoder(data)
		if err != nil {
			if _, isTr := isJSONKeyTransform(expr); isTr {
				return val, nil
			}
			return nil, err
		}
		return out, nil
	}
	var out any
	if err := json.Unmarshal(data, &out); err != nil {
		if _, isTr := isJSONKeyTransform(expr); isTr {
			return val, nil
		}
		return nil, err
	}
	return out, nil
}
func (f *JSONField) PreSave(model Model, add bool) (any, error) { return f.PreSaveValue(model, add) }
func (f *JSONField) DBType(b backend.Backend) string            { return dbTypeForVendor("JSONField", 0, 0, 0, b) }
func (f *JSONField) ColumnSpec(_ *Registry, b backend.Backend) (backend.ColumnSpec, error) {
	return f.buildColumnSpec(f, b), nil
}
func (f *JSONField) GetCol(alias string) *Col { return NewCol(alias, f, f) }
func (f *JSONField) GetLookup(name string) (LookupConstructor, bool) {
	if f.BaseField.CustomLookups != nil {
		if c, ok := f.BaseField.CustomLookups[name]; ok {
			return c, true
		}
	}
	switch name {
	case "exact":
		return newJSONExactLookup, true
	case "has_key", "has_keys", "has_any_keys":
		return func(lhs Expression, rhs any) Lookup {
			return newJSONHasKeyLookup(name, lhs, rhs)
		}, true
	case "contains", "contained_by":
		return func(lhs Expression, rhs any) Lookup {
			return newJSONContainsLookup(name, lhs, rhs)
		}, true
	}
	return f.defaultLookupFor("JSONField", name)
}
func (f *JSONField) GetTransform(name string) (TransformConstructor, bool) {
	if f.BaseField.CustomTransforms != nil {
		if c, ok := f.BaseField.CustomTransforms[name]; ok {
			return c, true
		}
	}
	if tr, ok := f.defaultTransformFor("JSONField", name); ok {
		return tr, true
	}
	return func(lhs Expression) *Transform {
		return KeyTransform(name, lhs)
	}, true
}
func (f *JSONField) Clone() Field { cp := *f; return &cp }

// WithUnpackIPv4 configures whether IPv4-mapped IPv6 addresses are unpacked by GenericIPAddressField.
func WithUnpackIPv4(enabled bool) FieldOption {
	return func(f *BaseField) {
		if f.Extra == nil {
			f.Extra = make(map[string]any)
		}
		f.Extra["unpack_ipv4"] = enabled
	}
}

// GenericIPAddressField represents Django's GenericIPAddressField.
type GenericIPAddressField struct {
	BaseField
	Protocol   string // "both", "IPv4", "IPv6"
	UnpackIPv4 bool
}

func NewGenericIPAddressField(name string, opts ...FieldOption) *GenericIPAddressField {
	bf := newBaseField(name, opts...)
	proto := "both"
	if v, ok := bf.Extra["protocol"].(string); ok && v != "" {
		proto = v
	}
	unpack := false
	if v, ok := bf.Extra["unpack_ipv4"].(bool); ok {
		unpack = v
	}
	return &GenericIPAddressField{
		BaseField:  bf,
		Protocol:   proto,
		UnpackIPv4: unpack,
	}
}
func (f *GenericIPAddressField) InternalType() string { return "GenericIPAddressField" }
func (f *GenericIPAddressField) ipErrorMessage() string {
	switch strings.ToLower(f.Protocol) {
	case "ipv4":
		return "Enter a valid IPv4 address."
	case "ipv6":
		return "Enter a valid IPv6 address."
	default:
		return "Enter a valid IPv4 or IPv6 address."
	}
}
func (f *GenericIPAddressField) GetPrepValue(val any) (any, error) {
	u, isNil, err := unwrapValue(val)
	if err != nil || isNil {
		return nil, err
	}
	var raw string
	switch v := u.(type) {
	case string:
		raw = v
	case []byte:
		raw = string(v)
	default:
		return nil, dberr.NewValidationError(f.ipErrorMessage(), "invalid", nil)
	}
	s := strings.TrimSpace(raw)
	if s == "" {
		if f.Null {
			return nil, nil
		}
		return "", nil
	}
	addr, parseErr := netip.ParseAddr(s)
	if parseErr != nil {
		return nil, dberr.NewValidationError(f.ipErrorMessage(), "invalid", nil)
	}
	switch strings.ToLower(f.Protocol) {
	case "ipv4":
		if !addr.Is4() {
			return nil, dberr.NewValidationError(f.ipErrorMessage(), "invalid", nil)
		}
	case "ipv6":
		if !addr.Is6() {
			return nil, dberr.NewValidationError(f.ipErrorMessage(), "invalid", nil)
		}
	}
	if f.UnpackIPv4 && addr.Is4In6() {
		return addr.Unmap().String(), nil
	}
	return addr.String(), nil
}
func (f *GenericIPAddressField) GetDBPrepValue(val any, _ backend.Backend, prepared bool) (any, error) {
	if prepared {
		return val, nil
	}
	return f.GetPrepValue(val)
}
func (f *GenericIPAddressField) GetDBPrepSave(val any, b backend.Backend) (any, error) {
	if _, ok := val.(Expression); ok {
		return val, nil
	}
	return f.GetDBPrepValue(val, b, false)
}
func (f *GenericIPAddressField) FromDBValue(val any, _ Expression, _ backend.Backend) (any, error) {
	return fromDBString(val)
}
func (f *GenericIPAddressField) PreSave(model Model, add bool) (any, error) { return f.PreSaveValue(model, add) }
func (f *GenericIPAddressField) DBType(b backend.Backend) string {
	return dbTypeForVendor("GenericIPAddressField", 0, 0, 0, b)
}
func (f *GenericIPAddressField) ColumnSpec(_ *Registry, b backend.Backend) (backend.ColumnSpec, error) {
	return f.buildColumnSpec(f, b), nil
}
func (f *GenericIPAddressField) GetCol(alias string) *Col                          { return NewCol(alias, f, f) }
func (f *GenericIPAddressField) GetLookup(name string) (LookupConstructor, bool)   { return f.defaultLookupFor("GenericIPAddressField", name) }
func (f *GenericIPAddressField) GetTransform(name string) (TransformConstructor, bool) { return f.defaultTransformFor("GenericIPAddressField", name) }
func (f *GenericIPAddressField) Clone() Field                                      { cp := *f; return &cp }

// GeneratedField represents Django 5.2's GeneratedField.
type GeneratedField struct {
	BaseField
	Expression  Expression
	OutputField Field
	DBPersist   bool
	RawSQL      string
}

func NewGeneratedField(name string, expr Expression, outputField Field, dbPersist bool, opts ...FieldOption) *GeneratedField {
	base := []FieldOption{WithEditable(false)}
	return &GeneratedField{
		BaseField:   newBaseField(name, append(base, opts...)...),
		Expression:  expr,
		OutputField: outputField,
		DBPersist:   dbPersist,
	}
}
func (f *GeneratedField) InternalType() string {
	if f.OutputField != nil {
		return f.OutputField.InternalType()
	}
	return "GeneratedField"
}
func (f *GeneratedField) IsGenerated() bool { return true }
func (f *GeneratedField) IsEditable() bool  { return false }
func (f *GeneratedField) GetPrepValue(val any) (any, error) {
	if f.OutputField != nil {
		return f.OutputField.GetPrepValue(val)
	}
	return val, nil
}
func (f *GeneratedField) GetDBPrepValue(val any, b backend.Backend, prepared bool) (any, error) {
	if f.OutputField != nil {
		return f.OutputField.GetDBPrepValue(val, b, prepared)
	}
	return val, nil
}
func (f *GeneratedField) GetDBPrepSave(val any, b backend.Backend) (any, error) {
	return f.GetDBPrepValue(val, b, false)
}
func (f *GeneratedField) FromDBValue(val any, expr Expression, b backend.Backend) (any, error) {
	if f.OutputField != nil {
		return f.OutputField.FromDBValue(val, expr, b)
	}
	return val, nil
}
func (f *GeneratedField) PreSave(model Model, add bool) (any, error) {
	return f.PreSaveValue(model, add)
}
func (f *GeneratedField) DBType(b backend.Backend) string {
	if f.OutputField != nil {
		return f.OutputField.DBType(b)
	}
	return ""
}
func (f *GeneratedField) ColumnSpec(_ *Registry, b backend.Backend) (backend.ColumnSpec, error) {
	spec := f.buildColumnSpec(f, b)
	if f.OutputField != nil {
		spec.Type = f.OutputField.InternalType()
		if outSpec, err := f.OutputField.ColumnSpec(nil, b); err == nil {
			if outSpec.Type != "" {
				spec.Type = outSpec.Type
			}
			spec.MaxLength = outSpec.MaxLength
			spec.MaxDigits = outSpec.MaxDigits
			spec.DecimalPlaces = outSpec.DecimalPlaces
		}
	}
	genSQL := f.RawSQL
	if genSQL == "" && f.Expression != nil && f.Meta != nil {
		q := NewQuery(f.Meta)
		q.AliasCols = false
		resolved, err := f.Expression.ResolveExpression(q, false, nil, false, false)
		if err != nil {
			return spec, err
		}
		compiler := NewSQLCompiler(q, b)
		sqlStr, _, err := resolved.AsSQL(compiler, b)
		if err != nil {
			return spec, err
		}
		genSQL = sqlStr
	}
	spec.GeneratedSQL = genSQL
	spec.GeneratedPersisted = f.DBPersist
	return spec, nil
}
func (f *GeneratedField) GetCol(alias string) *Col {
	if f.OutputField != nil {
		return NewCol(alias, f, f.OutputField)
	}
	return NewCol(alias, f, f)
}
func (f *GeneratedField) GetLookup(name string) (LookupConstructor, bool) {
	if f.OutputField != nil {
		if ctor, ok := f.OutputField.GetLookup(name); ok {
			return ctor, true
		}
	}
	return f.defaultLookupFor("GeneratedField", name)
}
func (f *GeneratedField) GetTransform(name string) (TransformConstructor, bool) {
	if f.OutputField != nil {
		if ctor, ok := f.OutputField.GetTransform(name); ok {
			return ctor, true
		}
	}
	return f.defaultTransformFor("GeneratedField", name)
}
func (f *GeneratedField) Clone() Field                                      { cp := *f; return &cp }

// ArrayField represents Django's PostgreSQL ArrayField.
type ArrayField struct {
	BaseField
	BaseFieldElem Field
}

// NewArrayField constructs an ArrayField wrapping baseField.
func NewArrayField(name string, baseField Field, opts ...FieldOption) *ArrayField {
	return &ArrayField{
		BaseField:     newBaseField(name, opts...),
		BaseFieldElem: baseField,
	}
}

func (f *ArrayField) InternalType() string { return "ArrayField" }

func (f *ArrayField) GetPrepValue(val any) (any, error) {
	u, isNil, err := unwrapValue(val)
	if err != nil || isNil {
		return nil, err
	}
	if rv := reflect.ValueOf(u); rv.IsValid() && rv.Kind() == reflect.Slice && rv.IsNil() {
		return nil, nil
	}
	elems, err := f.extractElems(u)
	if err != nil {
		return nil, err
	}
	if f.BaseFieldElem == nil {
		return elems, nil
	}
	out := make([]any, len(elems))
	for i, elem := range elems {
		if elem == nil {
			out[i] = nil
			continue
		}
		v, err := f.BaseFieldElem.GetPrepValue(elem)
		if err != nil {
			return nil, err
		}
		out[i] = v
	}
	return out, nil
}

func (f *ArrayField) GetDBPrepValue(val any, b backend.Backend, prepared bool) (any, error) {
	u, isNil, err := unwrapValue(val)
	if err != nil || isNil {
		return nil, err
	}
	if rv := reflect.ValueOf(u); rv.IsValid() && rv.Kind() == reflect.Slice && rv.IsNil() {
		return nil, nil
	}
	if _, ok := u.(Expression); ok {
		return u, nil
	}
	elems, err := f.extractElems(u)
	if err != nil {
		return nil, err
	}
	prepped := make([]any, len(elems))
	for i, elem := range elems {
		if elem == nil {
			prepped[i] = nil
			continue
		}
		if f.BaseFieldElem != nil {
			v, err := f.BaseFieldElem.GetDBPrepValue(elem, b, prepared)
			if err != nil {
				return nil, err
			}
			prepped[i] = v
		} else {
			prepped[i] = elem
		}
	}
	if b != nil && b.Vendor() == "postgresql" {
		return formatPGArrayLiteralWithBase(prepped, f.BaseFieldElem), nil
	}
	raw, err := json.Marshal(prepped)
	if err != nil {
		return nil, err
	}
	return string(raw), nil
}

func (f *ArrayField) GetDBPrepSave(val any, b backend.Backend) (any, error) {
	if _, ok := val.(Expression); ok {
		return val, nil
	}
	return f.GetDBPrepValue(val, b, false)
}

func (f *ArrayField) FromDBValue(val any, expr Expression, b backend.Backend) (any, error) {
	if val == nil {
		return nil, nil
	}
	elems, err := f.extractElems(val)
	if err != nil {
		return nil, err
	}
	if f.BaseFieldElem == nil {
		return elems, nil
	}
	out := make([]any, len(elems))
	for i, elem := range elems {
		if elem == nil {
			out[i] = nil
			continue
		}
		v, err := f.BaseFieldElem.FromDBValue(elem, expr, b)
		if err != nil {
			return nil, err
		}
		out[i] = v
	}
	return out, nil
}

func (f *ArrayField) PreSave(model Model, add bool) (any, error) { return f.PreSaveValue(model, add) }

func (f *ArrayField) DBType(b backend.Backend) string {
	if b != nil && b.Vendor() == "postgresql" && f.BaseFieldElem != nil {
		baseType := f.BaseFieldElem.DBType(b)
		if baseType != "" {
			if f.ArraySize > 0 {
				return fmt.Sprintf("%s[%d]", baseType, f.ArraySize)
			}
			return baseType + "[]"
		}
		return "text[]"
	}
	return "text"
}

func (f *ArrayField) ColumnSpec(_ *Registry, b backend.Backend) (backend.ColumnSpec, error) {
	spec := f.buildColumnSpec(f, b)
	if b != nil && b.Vendor() == "postgresql" {
		spec.Type = f.DBType(b)
	} else {
		spec.Type = "TextField"
	}
	return spec, nil
}

func (f *ArrayField) GetCol(alias string) *Col                          { return NewCol(alias, f, f) }
func (f *ArrayField) GetLookup(name string) (LookupConstructor, bool)   { return f.pgArrayGetLookup(name) }
func (f *ArrayField) GetTransform(name string) (TransformConstructor, bool) { return f.pgArrayGetTransform(name) }
func (f *ArrayField) Clone() Field                                      { cp := *f; return &cp }

func (f *ArrayField) extractElems(val any) ([]any, error) {
	switch v := val.(type) {
	case string:
		return parseArrayString(v)
	case []byte:
		return parseArrayString(string(v))
	case []any:
		return v, nil
	}
	rv := reflect.ValueOf(val)
	if rv.Kind() == reflect.Slice || rv.Kind() == reflect.Array {
		out := make([]any, rv.Len())
		for i := 0; i < rv.Len(); i++ {
			out[i] = rv.Index(i).Interface()
		}
		return out, nil
	}
	return nil, dberr.NewValidationError(fmt.Sprintf("cannot convert %T to array", val), "invalid", nil)
}

func parseArrayString(s string) ([]any, error) {
	trimmed := strings.TrimSpace(s)
	if trimmed == "" {
		return nil, nil
	}
	if strings.HasPrefix(trimmed, "[") {
		var out []any
		if err := json.Unmarshal([]byte(trimmed), &out); err != nil {
			return nil, err
		}
		return out, nil
	}
	if strings.HasPrefix(trimmed, "{") && strings.HasSuffix(trimmed, "}") {
		return parsePGArrayLiteral(trimmed)
	}
	return nil, dberr.NewValidationError(fmt.Sprintf("invalid array literal %q", s), "invalid", nil)
}

func parsePGArrayLiteral(s string) ([]any, error) {
	if len(s) < 2 || s[0] != '{' || s[len(s)-1] != '}' {
		return nil, dberr.NewValidationError(fmt.Sprintf("invalid postgres array %q", s), "invalid", nil)
	}
	inner := s[1 : len(s)-1]
	if inner == "" {
		return []any{}, nil
	}
	var out []any
	i := 0
	for i < len(inner) {
		if inner[i] == '"' {
			i++
			var buf strings.Builder
			closed := false
			for i < len(inner) {
				ch := inner[i]
				if ch == '\\' && i+1 < len(inner) {
					buf.WriteByte(inner[i+1])
					i += 2
					continue
				}
				if ch == '"' {
					i++
					closed = true
					break
				}
				buf.WriteByte(ch)
				i++
			}
			if !closed {
				return nil, dberr.NewValidationError(fmt.Sprintf("unterminated quoted element in postgres array %q", s), "invalid", nil)
			}
			out = append(out, buf.String())
			if i < len(inner) {
				if inner[i] != ',' {
					return nil, dberr.NewValidationError(fmt.Sprintf("expected ',' in postgres array %q", s), "invalid", nil)
				}
				i++
			}
		} else if inner[i] == '{' {
			depth := 0
			start := i
			inQuote := false
			for i < len(inner) {
				ch := inner[i]
				if ch == '\\' && inQuote && i+1 < len(inner) {
					i += 2
					continue
				}
				if ch == '"' {
					inQuote = !inQuote
				} else if !inQuote {
					if ch == '{' {
						depth++
					} else if ch == '}' {
						depth--
						if depth == 0 {
							i++
							break
						}
					}
				}
				i++
			}
			out = append(out, inner[start:i])
			if i < len(inner) && inner[i] == ',' {
				i++
			}
		} else {
			start := i
			for i < len(inner) && inner[i] != ',' {
				i++
			}
			token := inner[start:i]
			if strings.EqualFold(token, "NULL") {
				out = append(out, nil)
			} else {
				out = append(out, token)
			}
			if i < len(inner) && inner[i] == ',' {
				i++
				if i == len(inner) {
					out = append(out, "")
				}
			}
		}
	}
	return out, nil
}

func formatPGArrayLiteral(elems []any) string {
	var b strings.Builder
	b.WriteByte('{')
	for i, elem := range elems {
		if i > 0 {
			b.WriteByte(',')
		}
		if elem == nil {
			b.WriteString("NULL")
			continue
		}
		var str string
		switch v := elem.(type) {
		case string:
			str = v
		case []byte:
			str = string(v)
		default:
			str = fmt.Sprint(v)
		}
		b.WriteByte('"')
		for j := 0; j < len(str); j++ {
			if str[j] == '\\' || str[j] == '"' {
				b.WriteByte('\\')
			}
			b.WriteByte(str[j])
		}
		b.WriteByte('"')
	}
	b.WriteByte('}')
	return b.String()
}
