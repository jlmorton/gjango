package migrations

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
)

// --- Serializer Types ---

// BaseSerializer serializes a Go/Django migration value to code and required imports.
type BaseSerializer interface {
	Serialize() (code string, imports []string, err error)
}

// SerializerFactory creates a BaseSerializer for a value.
type SerializerFactory func(value any) BaseSerializer

var (
	customSerializersMu sync.RWMutex
	customSerializers   = make(map[reflect.Type]SerializerFactory)
)

// RegisterSerializer registers a custom BaseSerializer factory for typ.
func RegisterSerializer(typ reflect.Type, factory SerializerFactory) error {
	if typ == nil || factory == nil {
		return errors.New("serializer type and factory must not be nil")
	}
	customSerializersMu.Lock()
	customSerializers[typ] = factory
	customSerializersMu.Unlock()
	return nil
}

// RegisterSerializerChecked validates that serializerType implements BaseSerializer
// (matching Django's ValueError "'...' must inherit from 'BaseSerializer'.").
func RegisterSerializerChecked(targetType, serializerType reflect.Type) error {
	baseType := reflect.TypeOf((*BaseSerializer)(nil)).Elem()
	if serializerType == nil || (!serializerType.Implements(baseType) && !reflect.PointerTo(serializerType).Implements(baseType)) {
		name := "<nil>"
		if serializerType != nil {
			name = serializerType.Name()
		}
		return fmt.Errorf("'%s' must inherit from 'BaseSerializer'.", name)
	}
	return RegisterSerializer(targetType, func(v any) BaseSerializer {
		ptr := reflect.New(serializerType)
		valField := ptr.Elem().FieldByName("Value")
		if valField.IsValid() && valField.CanSet() && v != nil {
			vv := reflect.ValueOf(v)
			if vv.Type().AssignableTo(valField.Type()) {
				valField.Set(vv)
			}
		}
		return ptr.Interface().(BaseSerializer)
	})
}

// UnregisterSerializer removes a custom serializer registered for typ.
func UnregisterSerializer(typ reflect.Type) {
	customSerializersMu.Lock()
	delete(customSerializers, typ)
	customSerializersMu.Unlock()
}

// DecimalValue represents a decimal.Decimal value for migration serialization.
type DecimalValue struct {
	Value string
}

// SettingsReference represents a django.conf.SettingsReference(value, setting_name).
type SettingsReference struct {
	Value       any
	SettingName string
}

// PurePathValue represents a pathlib.PurePath / Path for migration serialization.
type PurePathValue struct {
	Class string // e.g. "PurePosixPath", "PureWindowsPath"
	Path  string
}

// RangeValue represents a Python range(start, stop) or built-in range type.
type RangeValue struct {
	Start int
	Stop  int
}

// BuiltinRef represents a built-in Python/Django type or constant reference (e.g. list, models.Model).
type BuiltinRef struct {
	Code    string
	Imports []string
}

// EnumValue represents an enum member for migration serialization.
type EnumValue struct {
	Module     string
	Qualname   string
	MemberName string
}

// EnumFlagsValue represents combined IntFlag enum members.
type EnumFlagsValue struct {
	Module   string
	Qualname string
	Members  []string
}

// SetValue represents a Python set literal / set() for migration serialization.
type SetValue []any

// FrozensetValue represents a Python frozenset([...]) for migration serialization.
type FrozensetValue []any

// DateValue represents a calendar date (datetime.date) without time.
type DateValue struct {
	Year, Month, Day int
}

// TimeOfDayValue represents a time without date (datetime.time).
type TimeOfDayValue struct {
	Hour, Minute, Second, Microsecond int
}

// FunctionRef represents a callable or unbound method reference for serialization.
type FunctionRef struct {
	Module   string
	Qualname string
	IsLambda bool
	IsLocal  bool
	FuncName string
}

// PartialMethodFunc represents functools.partialmethod.
type PartialMethodFunc struct {
	Func   any
	Args   []any
	Kwargs map[string]any
}

// ModelManagerValue represents a Manager or QuerySet.as_manager() for serialization.
type ModelManagerValue struct {
	AsManager   bool
	ManagerPath string
	QSPath      string
	Args        []any
	Kwargs      map[string]any
}

// LazyValue wraps a lazy object resolved at serialization time.
type LazyValue struct {
	Resolve func() any
}

// CustomDeconstructible represents a Deconstructible with positional arg names and module path.
type CustomDeconstructible struct {
	Path      string
	Args      []any
	Kwargs    map[string]any
	ImportErr string
	ObjectErr string
}

func (c CustomDeconstructible) Deconstruct() (string, []any, map[string]any) {
	return c.Path, c.Args, c.Kwargs
}

// WriterOperation is an optional extension on Operation for custom module/arg formatting.
type WriterOperation interface {
	Operation
	OperationModule() string
	OperationArgNames() []string
	SerializationExpandArgs() []string
}

// --- Value Serialization ---

func serializeValue(v any) (string, map[string]struct{}, error) {
	imports := make(map[string]struct{})
	addImports := func(list []string) {
		for _, imp := range list {
			if imp != "" {
				imports[imp] = struct{}{}
			}
		}
	}

	if v == nil {
		return "None", imports, nil
	}

	if lv, ok := v.(LazyValue); ok && lv.Resolve != nil {
		v = lv.Resolve()
	}

	// Custom serializer registry check.
	rv := reflect.ValueOf(v)
	customSerializersMu.RLock()
	factory, hasCustom := customSerializers[rv.Type()]
	customSerializersMu.RUnlock()
	if hasCustom {
		code, imps, err := factory(v).Serialize()
		if err != nil {
			return "", nil, err
		}
		addImports(imps)
		return code, imports, nil
	}

	switch val := v.(type) {
	case BuiltinRef:
		addImports(val.Imports)
		return val.Code, imports, nil
	case bool:
		if val {
			return "True", imports, nil
		}
		return "False", imports, nil
	case int:
		return strconv.Itoa(val), imports, nil
	case int64:
		return strconv.FormatInt(val, 10), imports, nil
	case float64:
		if math.IsNaN(val) {
			return `float("nan")`, imports, nil
		}
		if math.IsInf(val, 1) {
			return `float("inf")`, imports, nil
		}
		if math.IsInf(val, -1) {
			return `float("-inf")`, imports, nil
		}
		return strconv.FormatFloat(val, 'g', -1, 64), imports, nil
	case float32:
		return serializeValue(float64(val))
	case string:
		return pythonReprString(val), imports, nil
	case []byte:
		return "b" + pythonReprString(string(val)), imports, nil
	case DecimalValue:
		imports["from decimal import Decimal"] = struct{}{}
		return fmt.Sprintf("Decimal(%s)", pythonReprString(val.Value)), imports, nil
	case SettingsReference:
		imports["from django.conf import settings"] = struct{}{}
		return "settings." + val.SettingName, imports, nil
	case uuid.UUID:
		imports["import uuid"] = struct{}{}
		return fmt.Sprintf("uuid.UUID('%s')", val.String()), imports, nil
	case PurePathValue:
		imports["import pathlib"] = struct{}{}
		cls := val.Class
		if cls == "" {
			cls = "PurePosixPath"
		}
		p := strings.ReplaceAll(val.Path, "\\", "/")
		if p == "" {
			return fmt.Sprintf("pathlib.%s()", cls), imports, nil
		}
		return fmt.Sprintf("pathlib.%s(%s)", cls, pythonReprString(p)), imports, nil
	case RangeValue:
		return fmt.Sprintf("range(%d, %d)", val.Start, val.Stop), imports, nil
	case EnumValue:
		imports["import "+val.Module] = struct{}{}
		return fmt.Sprintf("%s.%s[%s]", val.Module, val.Qualname, pythonReprString(val.MemberName)), imports, nil
	case EnumFlagsValue:
		imports["import "+val.Module] = struct{}{}
		parts := make([]string, len(val.Members))
		for i, m := range val.Members {
			parts[i] = fmt.Sprintf("%s.%s[%s]", val.Module, val.Qualname, pythonReprString(m))
		}
		return strings.Join(parts, " | "), imports, nil
	case DateValue:
		imports["import datetime"] = struct{}{}
		return fmt.Sprintf("datetime.date(%d, %d, %d)", val.Year, val.Month, val.Day), imports, nil
	case TimeOfDayValue:
		imports["import datetime"] = struct{}{}
		return fmt.Sprintf("datetime.time(%d, %d, %d)", val.Hour, val.Minute, val.Second), imports, nil
	case TimedeltaValue:
		imports["import datetime"] = struct{}{}
		var parts []string
		if val.Days != 0 {
			parts = append(parts, fmt.Sprintf("days=%d", val.Days))
		}
		if val.Seconds != 0 {
			parts = append(parts, fmt.Sprintf("seconds=%d", val.Seconds))
		}
		if val.Microseconds != 0 {
			parts = append(parts, fmt.Sprintf("microseconds=%d", val.Microseconds))
		}
		return fmt.Sprintf("datetime.timedelta(%s)", strings.Join(parts, ", ")), imports, nil
	case time.Duration:
		imports["import datetime"] = struct{}{}
		secs := int(val.Seconds())
		us := int((val - time.Duration(secs)*time.Second) / time.Microsecond)
		if secs == 0 && us == 0 {
			return "datetime.timedelta(0)", imports, nil
		}
		var parts []string
		if secs != 0 {
			parts = append(parts, fmt.Sprintf("seconds=%d", secs))
		}
		if us != 0 {
			parts = append(parts, fmt.Sprintf("microseconds=%d", us))
		}
		return fmt.Sprintf("datetime.timedelta(%s)", strings.Join(parts, ", ")), imports, nil
	case time.Time:
		imports["import datetime"] = struct{}{}
		t := val
		hasTZ := t.Location() != nil && t.Location().String() != "" && t.Location().String() != "Local"
		_, offset := t.Zone()
		if t.Location() == time.UTC || (hasTZ && offset != 0) || t.Location().String() != "Local" {
			t = t.UTC()
			if t.Nanosecond() != 0 {
				return fmt.Sprintf("datetime.datetime(%d, %d, %d, %d, %d, %d, %d, tzinfo=datetime.timezone.utc)",
					t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second(), t.Nanosecond()/1000), imports, nil
			}
			if t.Second() != 0 {
				return fmt.Sprintf("datetime.datetime(%d, %d, %d, %d, %d, %d, tzinfo=datetime.timezone.utc)",
					t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second()), imports, nil
			}
			return fmt.Sprintf("datetime.datetime(%d, %d, %d, %d, %d, tzinfo=datetime.timezone.utc)",
				t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute()), imports, nil
		}
		if t.Second() != 0 {
			return fmt.Sprintf("datetime.datetime(%d, %d, %d, %d, %d, %d)",
				t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second()), imports, nil
		}
		return fmt.Sprintf("datetime.datetime(%d, %d, %d, %d, %d)",
			t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute()), imports, nil
	case RegexObject:
		imports["import re"] = struct{}{}
		patStr, patImps, err := serializeValue(val.Pattern)
		if err != nil {
			return "", nil, err
		}
		for imp := range patImps {
			imports[imp] = struct{}{}
		}
		if val.Flags != 0 {
			flagStr, flagImps, err := serializeValue(val.Flags)
			if err != nil {
				return "", nil, err
			}
			for imp := range flagImps {
				imports[imp] = struct{}{}
			}
			return fmt.Sprintf("re.compile(%s, %s)", patStr, flagStr), imports, nil
		}
		return fmt.Sprintf("re.compile(%s)", patStr), imports, nil
	case FunctionRef:
		if val.IsLambda {
			return "", nil, errors.New("Cannot serialize function: lambda")
		}
		if val.Module == "" {
			return "", nil, fmt.Errorf("Cannot serialize function %s: No module", val.FuncName)
		}
		if val.IsLocal || strings.Contains(val.Qualname, "<") {
			name := val.FuncName
			if name == "" {
				name = val.Qualname
			}
			return "", nil, fmt.Errorf("Could not find function %s in %s.", name, val.Module)
		}
		imports["import "+val.Module] = struct{}{}
		return val.Module + "." + val.Qualname, imports, nil
	case PartialFunc:
		imports["import functools"] = struct{}{}
		fnStr, fnImps, err := serializeValue(FunctionRef{Module: "datetime", Qualname: val.Func})
		if strings.Contains(val.Func, ".") {
			dot := strings.LastIndex(val.Func, ".")
			fnStr, fnImps, err = serializeValue(FunctionRef{Module: val.Func[:dot], Qualname: val.Func[dot+1:]})
		}
		if err != nil {
			return "", nil, err
		}
		argsStr, argImps, err := serializeValue(TupleValue(val.Args))
		if err != nil {
			return "", nil, err
		}
		kwMap := val.Kwargs
		if kwMap == nil {
			kwMap = map[string]any{}
		}
		kwStr, kwImps, err := serializeValue(kwMap)
		if err != nil {
			return "", nil, err
		}
		for _, m := range []map[string]struct{}{fnImps, argImps, kwImps} {
			for k := range m {
				imports[k] = struct{}{}
			}
		}
		return fmt.Sprintf("functools.partial(%s, *%s, **%s)", fnStr, argsStr, kwStr), imports, nil
	case PartialMethodFunc:
		imports["import functools"] = struct{}{}
		fnStr, fnImps, err := serializeValue(val.Func)
		if err != nil {
			return "", nil, err
		}
		argsStr, argImps, err := serializeValue(TupleValue(val.Args))
		if err != nil {
			return "", nil, err
		}
		kwMap := val.Kwargs
		if kwMap == nil {
			kwMap = map[string]any{}
		}
		kwStr, kwImps, err := serializeValue(kwMap)
		if err != nil {
			return "", nil, err
		}
		for _, m := range []map[string]struct{}{fnImps, argImps, kwImps} {
			for k := range m {
				imports[k] = struct{}{}
			}
		}
		return fmt.Sprintf("functools.partialmethod(%s, *%s, **%s)", fnStr, argsStr, kwStr), imports, nil
	case ModelManagerValue:
		if val.AsManager {
			name, imps := serializeDeconstructPath(val.QSPath)
			for k := range imps {
				imports[k] = struct{}{}
			}
			return name + ".as_manager()", imports, nil
		}
		return serializeDeconstructed(val.ManagerPath, val.Args, val.Kwargs)
	case SetValue:
		if len(val) == 0 {
			return "set()", imports, nil
		}
		items := make([]string, len(val))
		for i, it := range val {
			s, imps, err := serializeValue(it)
			if err != nil {
				return "", nil, err
			}
			items[i] = s
			for k := range imps {
				imports[k] = struct{}{}
			}
		}
		sort.Strings(items)
		return "{" + strings.Join(items, ", ") + "}", imports, nil
	case FrozensetValue:
		items := make([]string, len(val))
		for i, it := range val {
			s, imps, err := serializeValue(it)
			if err != nil {
				return "", nil, err
			}
			items[i] = s
			for k := range imps {
				imports[k] = struct{}{}
			}
		}
		sort.Strings(items)
		return "frozenset([" + strings.Join(items, ", ") + "])", imports, nil
	case TupleValue:
		return serializeTuple(val)
	case CustomDeconstructible:
		if val.ImportErr != "" {
			return "", nil, &ImportError{Message: val.ImportErr}
		}
		if val.ObjectErr != "" {
			return "", nil, errors.New(val.ObjectErr)
		}
		return serializeDeconstructed(val.Path, val.Args, val.Kwargs)
	case ModelOptions:
		m := extractAlterableOptions(val)
		if val.DBTable != "" {
			m["db_table"] = val.DBTable
		}
		if val.DBTableComment != "" {
			m["db_table_comment"] = val.DBTableComment
		}
		if len(val.UniqueTogether) > 0 {
			ut := make(SetValue, len(val.UniqueTogether))
			for i, g := range val.UniqueTogether {
				tup := make(TupleValue, len(g))
				for j, fn := range g {
					tup[j] = fn
				}
				ut[i] = tup
			}
			m["unique_together"] = ut
		}
		if len(val.Indexes) > 0 {
			m["indexes"] = val.Indexes
		}
		if len(val.Constraints) > 0 {
			m["constraints"] = val.Constraints
		}
		return serializeValue(m)
	case *ModelOptions:
		if val == nil {
			return "{}", imports, nil
		}
		return serializeValue(*val)
	case []FieldState:
		items := make([]string, len(val))
		for i, f := range val {
			s, imps, err := serializeValue(TupleValue{f.Name, f})
			if err != nil {
				return "", nil, err
			}
			items[i] = s
			for k := range imps {
				imports[k] = struct{}{}
			}
		}
		return "[" + strings.Join(items, ", ") + "]", imports, nil
	case FieldState:
		return serializeFieldState(val)
	case *FieldState:
		if val == nil {
			return "None", imports, nil
		}
		return serializeFieldState(*val)
	case IndexState:
		return serializeIndexState(val)
	case ConstraintState:
		return serializeConstraintState(val)
	case Operation:
		ow := NewOperationWriter(val, 0)
		s, imps, err := ow.Serialize()
		if err != nil {
			return "", nil, err
		}
		return strings.TrimSuffix(s, ","), imps, nil
	case Deconstructible:
		path, args, kwargs := val.Deconstruct()
		return serializeDeconstructed(path, args, kwargs)
	case interface {
		Deconstruct() (string, string, []any, map[string]any)
	}:
		_, path, args, kwargs := val.Deconstruct()
		return serializeDeconstructed(path, args, kwargs)
	}

	// Generic slice/map handling.
	switch rv.Kind() {
	case reflect.Slice:
		items := make([]string, rv.Len())
		for i := 0; i < rv.Len(); i++ {
			s, imps, err := serializeValue(rv.Index(i).Interface())
			if err != nil {
				return "", nil, err
			}
			items[i] = s
			for k := range imps {
				imports[k] = struct{}{}
			}
		}
		return "[" + strings.Join(items, ", ") + "]", imports, nil
	case reflect.Array:
		tup := make(TupleValue, rv.Len())
		for i := 0; i < rv.Len(); i++ {
			tup[i] = rv.Index(i).Interface()
		}
		return serializeTuple(tup)
	case reflect.Map:
		type kv struct {
			kStr string
			vStr string
		}
		pairs := make([]kv, 0, rv.Len())
		iter := rv.MapRange()
		for iter.Next() {
			ks, kImps, err := serializeValue(iter.Key().Interface())
			if err != nil {
				return "", nil, err
			}
			vs, vImps, err := serializeValue(iter.Value().Interface())
			if err != nil {
				return "", nil, err
			}
			for k := range kImps {
				imports[k] = struct{}{}
			}
			for k := range vImps {
				imports[k] = struct{}{}
			}
			pairs = append(pairs, kv{kStr: ks, vStr: vs})
		}
		sort.Slice(pairs, func(i, j int) bool {
			return pairs[i].kStr < pairs[j].kStr
		})
		parts := make([]string, len(pairs))
		for i, p := range pairs {
			parts[i] = p.kStr + ": " + p.vStr
		}
		return "{" + strings.Join(parts, ", ") + "}", imports, nil
	}

	return "", nil, fmt.Errorf("Cannot serialize: %v", v)
}

func serializeTuple(val TupleValue) (string, map[string]struct{}, error) {
	imports := make(map[string]struct{})
	items := make([]string, len(val))
	for i, it := range val {
		s, imps, err := serializeValue(it)
		if err != nil {
			return "", nil, err
		}
		items[i] = s
		for k := range imps {
			imports[k] = struct{}{}
		}
	}
	if len(items) == 1 {
		return "(" + items[0] + ",)", imports, nil
	}
	return "(" + strings.Join(items, ", ") + ")", imports, nil
}

func serializeDeconstructPath(path string) (string, map[string]struct{}) {
	imports := make(map[string]struct{})
	dot := strings.LastIndex(path, ".")
	if dot <= 0 {
		return path, imports
	}
	mod := path[:dot]
	name := path[dot+1:]
	if mod == "django.db.models" {
		imports["from django.db import models"] = struct{}{}
		return "models." + name, imports
	}
	imports["import "+mod] = struct{}{}
	return path, imports
}

func serializeDeconstructed(path string, args []any, kwargs map[string]any) (string, map[string]struct{}, error) {
	name, imports := serializeDeconstructPath(path)
	var parts []string
	for _, a := range args {
		s, imps, err := serializeValue(a)
		if err != nil {
			return "", nil, err
		}
		parts = append(parts, s)
		for k := range imps {
			imports[k] = struct{}{}
		}
	}
	if len(kwargs) > 0 {
		keys := make([]string, 0, len(kwargs))
		for k := range kwargs {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			s, imps, err := serializeValue(kwargs[k])
			if err != nil {
				return "", nil, err
			}
			parts = append(parts, fmt.Sprintf("%s=%s", k, s))
			for imp := range imps {
				imports[imp] = struct{}{}
			}
		}
	}
	return fmt.Sprintf("%s(%s)", name, strings.Join(parts, ", ")), imports, nil
}

func serializeFieldState(f FieldState) (string, map[string]struct{}, error) {
	path := "django.db.models." + f.Type
	if f.Type == "" {
		path = "django.db.models.Field"
	}
	var args []any
	kwargs := make(map[string]any)
	if f.Type == "CompositePrimaryKey" {
		for _, cf := range f.CompositeFields {
			args = append(args, cf)
		}
	} else {
		if f.Blank {
			kwargs["blank"] = true
		}
		if f.Null {
			kwargs["null"] = true
		}
		if f.PrimaryKey {
			kwargs["primary_key"] = true
		}
		if f.Unique && !f.PrimaryKey && f.Type != "OneToOneField" {
			kwargs["unique"] = true
		}
		if f.MaxLength > 0 {
			kwargs["max_length"] = f.MaxLength
		}
		if len(f.Choices) > 0 {
			ch := make([]TupleValue, len(f.Choices))
			for i, c := range f.Choices {
				ch[i] = TupleValue{c.Value, c.Label}
			}
			kwargs["choices"] = ch
		}
		if f.HasDefault {
			kwargs["default"] = f.Default
		}
		if f.VerboseName != "" {
			kwargs["verbose_name"] = f.VerboseName
		}
		if f.UploadTo != nil {
			kwargs["upload_to"] = f.UploadTo
		}
		if f.Relation != nil && f.Relation.TargetModel != "" {
			kwargs["to"] = f.Relation.TargetModel
		}
	}
	return serializeDeconstructed(path, args, kwargs)
}

func serializeIndexState(idx IndexState) (string, map[string]struct{}, error) {
	var args []any
	for _, expr := range idx.Expressions {
		args = append(args, BuiltinRef{Code: expr, Imports: []string{"from django.db import models"}})
	}
	kwargs := make(map[string]any)
	if len(idx.Fields) > 0 {
		kwargs["fields"] = idx.Fields
	}
	if idx.Name != "" {
		kwargs["name"] = idx.Name
	}
	return serializeDeconstructed("django.db.models.Index", args, kwargs)
}

func serializeConstraintState(c ConstraintState) (string, map[string]struct{}, error) {
	kwargs := make(map[string]any)
	if c.Name != "" {
		kwargs["name"] = c.Name
	}
	if len(c.Fields) > 0 {
		kwargs["fields"] = c.Fields
	}
	cls := "CheckConstraint"
	if c.Kind == "unique" {
		cls = "UniqueConstraint"
	}
	return serializeDeconstructed("django.db.models."+cls, nil, kwargs)
}

func pythonReprString(s string) string {
	var sb strings.Builder
	sb.WriteByte('\'')
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch c {
		case '\\':
			sb.WriteString(`\\`)
		case '\'':
			sb.WriteString(`\'`)
		case '\n':
			sb.WriteString(`\n`)
		case '\r':
			sb.WriteString(`\r`)
		case '\t':
			sb.WriteString(`\t`)
		default:
			sb.WriteByte(c)
		}
	}
	sb.WriteByte('\'')
	return sb.String()
}

// --- OperationWriter ---

// OperationWriter serializes an Operation into Python/Django migration code with imports.
type OperationWriter struct {
	Operation   Operation
	Indentation int
	buff        []string
}

// NewOperationWriter constructs an OperationWriter with the given base indentation (default 2 in MigrationWriter).
func NewOperationWriter(op Operation, indentation int) *OperationWriter {
	return &OperationWriter{
		Operation:   op,
		Indentation: indentation,
	}
}

func (w *OperationWriter) indent()   { w.Indentation++ }
func (w *OperationWriter) unindent() { w.Indentation-- }
func (w *OperationWriter) feed(line string) {
	w.buff = append(w.buff, strings.Repeat("    ", w.Indentation)+line)
}

// Serialize formats w.Operation and returns (code, importSet, err).
func (w *OperationWriter) Serialize() (string, map[string]struct{}, error) {
	w.buff = nil
	imports := make(map[string]struct{})
	if w.Operation == nil {
		return "", imports, nil
	}

	name, args, kwargs := w.Operation.Deconstruct()

	var argNames []string
	expandSet := make(map[string]bool)
	module := "django.db.migrations"
	if wo, ok := w.Operation.(WriterOperation); ok {
		if m := wo.OperationModule(); m != "" {
			module = m
		}
		argNames = wo.OperationArgNames()
		for _, ea := range wo.SerializationExpandArgs() {
			expandSet[ea] = true
		}
	} else {
		switch w.Operation.(type) {
		case *CreateModel:
			expandSet["fields"] = true
			expandSet["managers"] = true
		case *AlterModelManagers:
			expandSet["managers"] = true
		}
	}

	if module == "django.db.migrations" {
		w.feed("migrations." + name + "(")
	} else {
		imports["import "+module] = struct{}{}
		w.feed(module + "." + name + "(")
	}
	w.indent()

	writeArg := func(argName string, argVal any) error {
		if expandSet[argName] {
			rv := reflect.ValueOf(argVal)
			if rv.IsValid() && rv.Kind() == reflect.Map {
				w.feed(argName + "={")
				w.indent()
				keys := make([]string, 0, rv.Len())
				vals := make(map[string]any, rv.Len())
				iter := rv.MapRange()
				for iter.Next() {
					ks := fmt.Sprint(iter.Key().Interface())
					keys = append(keys, ks)
					vals[ks] = iter.Value().Interface()
				}
				sort.Strings(keys)
				for _, k := range keys {
					kStr, kImps, err := serializeValue(k)
					if err != nil {
						return err
					}
					vStr, vImps, err := serializeValue(vals[k])
					if err != nil {
						return err
					}
					lines := strings.Split(vStr, "\n")
					if len(lines) > 1 {
						w.feed(kStr + ": " + lines[0])
						for _, mid := range lines[1 : len(lines)-1] {
							w.feed(mid)
						}
						w.feed(lines[len(lines)-1] + ",")
					} else {
						w.feed(kStr + ": " + vStr + ",")
					}
					for imp := range kImps {
						imports[imp] = struct{}{}
					}
					for imp := range vImps {
						imports[imp] = struct{}{}
					}
				}
				w.unindent()
				w.feed("},")
				return nil
			}
			if rv.IsValid() && (rv.Kind() == reflect.Slice || rv.Kind() == reflect.Array) {
				w.feed(argName + "=[")
				w.indent()
				for i := 0; i < rv.Len(); i++ {
					elem := rv.Index(i).Interface()
					if argName == "fields" {
						if fs, ok := elem.(FieldState); ok {
							elem = TupleValue{fs.Name, fs}
						}
					} else if argName == "bases" {
						if bs, ok := elem.(string); ok && bs == "models.Model" {
							elem = BuiltinRef{Code: "models.Model", Imports: []string{"from django.db import models"}}
						}
					}
					s, imps, err := serializeValue(elem)
					if err != nil {
						return err
					}
					lines := strings.Split(s, "\n")
					if len(lines) > 1 {
						for _, line := range lines[:len(lines)-1] {
							w.feed(line)
						}
						w.feed(lines[len(lines)-1] + ",")
					} else {
						w.feed(s + ",")
					}
					for imp := range imps {
						imports[imp] = struct{}{}
					}
				}
				w.unindent()
				w.feed("],")
				return nil
			}
		}

		s, imps, err := serializeValue(argVal)
		if err != nil {
			return err
		}
		lines := strings.Split(s, "\n")
		if len(lines) > 1 {
			w.feed(argName + "=" + lines[0])
			for _, mid := range lines[1 : len(lines)-1] {
				w.feed(mid)
			}
			w.feed(lines[len(lines)-1] + ",")
		} else {
			w.feed(argName + "=" + s + ",")
		}
		for imp := range imps {
			imports[imp] = struct{}{}
		}
		return nil
	}

	for i, arg := range args {
		aName := fmt.Sprintf("arg%d", i+1)
		if i < len(argNames) {
			aName = argNames[i]
		}
		if err := writeArg(aName, arg); err != nil {
			return "", nil, err
		}
	}

	if len(argNames) > len(args) {
		emitted := make(map[string]bool)
		for _, aName := range argNames[len(args):] {
			if v, ok := kwargs[aName]; ok {
				emitted[aName] = true
				if err := writeArg(aName, v); err != nil {
					return "", nil, err
				}
			}
		}
		var rem []string
		for k := range kwargs {
			if !emitted[k] {
				rem = append(rem, k)
			}
		}
		sort.Strings(rem)
		for _, k := range rem {
			if err := writeArg(k, kwargs[k]); err != nil {
				return "", nil, err
			}
		}
	} else if len(kwargs) > 0 {
		keys := make([]string, 0, len(kwargs))
		for k := range kwargs {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			if err := writeArg(k, kwargs[k]); err != nil {
				return "", nil, err
			}
		}
	}

	w.unindent()
	w.feed("),")
	return strings.Join(w.buff, "\n"), imports, nil
}

// --- MigrationWriter ---

// MigrationWriter generates migration file contents and resolves output paths from a Migration.
type MigrationWriter struct {
	Migration          *Migration
	IncludeHeader      bool
	NeedsManualPorting bool
	DjangoVersion      string
	NowFn              func() time.Time
	AppBaseDirs        map[string]string
	MigrationModules   map[string]MigrationModuleSpec
}

// NewMigrationWriter constructs a MigrationWriter.
func NewMigrationWriter(migration *Migration, includeHeader bool) *MigrationWriter {
	return &MigrationWriter{
		Migration:     migration,
		IncludeHeader: includeHeader,
		DjangoVersion: "5.2",
		NowFn:         time.Now,
	}
}

// Serialize delegates to the value serializer and returns (code, imports, err).
func (MigrationWriter) Serialize(value any) (string, map[string]struct{}, error) {
	return serializeValue(value)
}

var migImportRE = regexp.MustCompile(`^import (.*)\.\d+[^\s]*$`)

// AsString renders the migration file content string.
func (w *MigrationWriter) AsString() (string, error) {
	if w.Migration == nil {
		return "", errors.New("Migration is nil")
	}

	imports := make(map[string]struct{})
	var opsOut []string
	for _, op := range w.Migration.Operations {
		opStr, opImps, err := NewOperationWriter(op, 2).Serialize()
		if err != nil {
			return "", err
		}
		for imp := range opImps {
			imports[imp] = struct{}{}
		}
		opsOut = append(opsOut, opStr)
	}
	operationsStr := ""
	if len(opsOut) > 0 {
		operationsStr = strings.Join(opsOut, "\n") + "\n"
	}

	var depsOut []string
	for _, dep := range w.Migration.Dependencies {
		if dep.App == "__setting__" {
			depsOut = append(depsOut, fmt.Sprintf("        migrations.swappable_dependency(settings.%s),", dep.Name))
			imports["from django.conf import settings"] = struct{}{}
		} else {
			dStr, _, err := serializeValue(TupleValue{dep.App, dep.Name})
			if err != nil {
				return "", err
			}
			depsOut = append(depsOut, "        "+dStr+",")
		}
	}
	sort.Strings(depsOut)
	dependenciesStr := ""
	if len(depsOut) > 0 {
		dependenciesStr = strings.Join(depsOut, "\n") + "\n"
	}

	migrationImports := make(map[string]struct{})
	for imp := range imports {
		if migImportRE.MatchString(imp) {
			parts := strings.SplitN(imp, "import", 2)
			migrationImports[strings.TrimSpace(parts[1])] = struct{}{}
			delete(imports, imp)
			w.NeedsManualPorting = true
		}
	}

	if _, hasModels := imports["from django.db import models"]; hasModels {
		delete(imports, "from django.db import models")
		imports["from django.db import migrations, models"] = struct{}{}
	} else {
		imports["from django.db import migrations"] = struct{}{}
	}

	sortedImports := make([]string, 0, len(imports))
	for imp := range imports {
		sortedImports = append(sortedImports, imp)
	}
	sort.Slice(sortedImports, func(i, j int) bool {
		fi := strings.Fields(sortedImports[i])
		fj := strings.Fields(sortedImports[j])
		isFromI := len(fi) > 0 && fi[0] == "from"
		isFromJ := len(fj) > 0 && fj[0] == "from"
		if isFromI != isFromJ {
			return !isFromI
		}
		modI, modJ := "", ""
		if len(fi) > 1 {
			modI = fi[1]
		}
		if len(fj) > 1 {
			modJ = fj[1]
		}
		if modI != modJ {
			return modI < modJ
		}
		return sortedImports[i] < sortedImports[j]
	})
	importsStr := strings.Join(sortedImports, "\n") + "\n"
	if len(migrationImports) > 0 {
		mi := make([]string, 0, len(migrationImports))
		for k := range migrationImports {
			mi = append(mi, k)
		}
		sort.Strings(mi)
		importsStr += "\n\n# Functions from the following migrations need manual copying.\n" +
			"# Move them and any dependencies into this file, then update the\n" +
			"# RunPython operations to refer to the local versions:\n# " +
			strings.Join(mi, "\n# ")
	}

	replacesStr := ""
	if len(w.Migration.Replaces) > 0 {
		repTuples := make([]TupleValue, len(w.Migration.Replaces))
		for i, r := range w.Migration.Replaces {
			repTuples[i] = TupleValue{r.App, r.Name}
		}
		s, _, err := serializeValue(repTuples)
		if err != nil {
			return "", err
		}
		replacesStr = "\n    replaces = " + s + "\n"
	}

	headerStr := ""
	if w.IncludeHeader {
		nowFn := w.NowFn
		if nowFn == nil {
			nowFn = time.Now
		}
		ver := w.DjangoVersion
		if ver == "" {
			ver = "5.2"
		}
		headerStr = fmt.Sprintf("# Generated by Django %s on %s\n\n", ver, nowFn().Format("2006-01-02 15:04"))
	}

	initialStr := ""
	if w.Migration.Initial != nil && *w.Migration.Initial {
		initialStr = "\n    initial = True\n"
	}

	return fmt.Sprintf(
		"%s%s\n\nclass Migration(migrations.Migration):\n%s%s\n    dependencies = [\n%s    ]\n\n    operations = [\n%s    ]\n",
		headerStr, importsStr, replacesStr, initialStr, dependenciesStr, operationsStr,
	), nil
}

// Basedir resolves or creates the filesystem directory for writing the migration file.
func (w *MigrationWriter) Basedir() (string, error) {
	if w.Migration == nil {
		return "", errors.New("Migration is nil")
	}
	spec, hasSpec := w.MigrationModules[w.Migration.AppLabel]
	if hasSpec && spec.Disabled {
		return "", fmt.Errorf(
			"Django can't create migrations for app '%s' because migrations have been disabled via the MIGRATION_MODULES setting.",
			w.Migration.AppLabel,
		)
	}
	if hasSpec && spec.Dir != "" {
		if err := os.MkdirAll(spec.Dir, 0o755); err != nil {
			return "", err
		}
		return spec.Dir, nil
	}
	if hasSpec && spec.Module != "" {
		parts := strings.Split(spec.Module, ".")
		for i := len(parts) - 1; i >= 1; i-- {
			prefix := strings.Join(parts[:i], ".")
			if baseDir, ok := w.AppBaseDirs[prefix]; ok {
				finalDir := filepath.Join(append([]string{baseDir}, parts[i:]...)...)
				if err := os.MkdirAll(finalDir, 0o755); err != nil {
					return "", err
				}
				cur := baseDir
				for _, sub := range parts[i:] {
					cur = filepath.Join(cur, sub)
					initFile := filepath.Join(cur, "__init__.py")
					if _, err := os.Stat(initFile); os.IsNotExist(err) {
						_ = os.WriteFile(initFile, nil, 0o644)
					}
				}
				return finalDir, nil
			}
		}
		return "", fmt.Errorf(
			"Could not locate an appropriate location to create migrations package %s. Make sure the toplevel package exists and can be imported.",
			spec.Module,
		)
	}
	if appDir, ok := w.AppBaseDirs[w.Migration.AppLabel]; ok {
		return filepath.Join(appDir, "migrations"), nil
	}
	return "", fmt.Errorf(
		"Could not locate an appropriate location to create migrations package %s.migrations. Make sure the toplevel package exists and can be imported.",
		w.Migration.AppLabel,
	)
}

// Filename returns "<migration_name>.py".
func (w *MigrationWriter) Filename() string {
	return w.Migration.Name + ".py"
}

// Path returns filepath.Join(Basedir(), Filename()).
func (w *MigrationWriter) Path() (string, error) {
	bd, err := w.Basedir()
	if err != nil {
		return "", err
	}
	return filepath.Join(bd, w.Filename()), nil
}
