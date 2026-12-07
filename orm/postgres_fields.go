package orm

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"reflect"
	"sort"
	"strings"
	"time"

	"github.com/jlmorton/gjango/db/backend"
	"github.com/jlmorton/gjango/db/dberr"
	"github.com/jlmorton/gjango/db/types"
	"github.com/shopspring/decimal"
)

// --- ArrayField enhancements & validators ---

// ArrayMaxLengthValidator validates that a slice has at most Limit elements.
type ArrayMaxLengthValidator struct {
	Limit int
}

func NewArrayMaxLengthValidator(limit int) *ArrayMaxLengthValidator {
	return &ArrayMaxLengthValidator{Limit: limit}
}

func (v *ArrayMaxLengthValidator) Validate(val any) error {
	if val == nil {
		return nil
	}
	rv := reflect.ValueOf(val)
	if rv.Kind() != reflect.Slice && rv.Kind() != reflect.Array {
		return nil
	}
	n := rv.Len()
	if n > v.Limit {
		noun := "items"
		if n == 1 {
			noun = "item"
		}
		return dberr.NewValidationError(
			fmt.Sprintf("List contains %d %s, it should contain no more than %d.", n, noun, v.Limit),
			"max_length",
			map[string]any{"limit_value": v.Limit, "show_value": n},
		)
	}
	return nil
}

// ArrayMinLengthValidator validates that a slice has at least Limit elements.
type ArrayMinLengthValidator struct {
	Limit int
}

func NewArrayMinLengthValidator(limit int) *ArrayMinLengthValidator {
	return &ArrayMinLengthValidator{Limit: limit}
}

func (v *ArrayMinLengthValidator) Validate(val any) error {
	if val == nil {
		return nil
	}
	rv := reflect.ValueOf(val)
	if rv.Kind() != reflect.Slice && rv.Kind() != reflect.Array {
		return nil
	}
	n := rv.Len()
	if n < v.Limit {
		noun := "items"
		if n == 1 {
			noun = "item"
		}
		return dberr.NewValidationError(
			fmt.Sprintf("List contains %d %s, it should contain no fewer than %d.", n, noun, v.Limit),
			"min_length",
			map[string]any{"limit_value": v.Limit, "show_value": n},
		)
	}
	return nil
}

// SetModelMeta binds meta to both the ArrayField and its base_field.
func (f *ArrayField) SetModelMeta(meta *ModelMeta) {
	f.BaseField.SetModelMeta(meta)
	if f.BaseFieldElem != nil {
		f.BaseFieldElem.SetModelMeta(meta)
	}
}

// GetPlaceholder returns the PostgreSQL typed parameter placeholder for ArrayField.
func (f *ArrayField) GetPlaceholder(val any, b backend.Backend) string {
	if b != nil && b.Vendor() == "postgresql" {
		if dt := f.DBType(b); dt != "" {
			return "%s::" + dt
		}
	}
	return ""
}

// SliceExpression returns a PostgreSQL SliceTransform for F("arr")[start:start+length].
func (f *ArrayField) SliceExpression(expr Expression, start int, length *int) Expression {
	var end *int
	if length != nil {
		e := start + *length - 1
		end = &e
	}
	return NewArraySliceTransform(start, end, expr, f)
}

// Deconstruct returns ("django.contrib.postgres.fields.ArrayField", nil, kwargs).
func (f *ArrayField) Deconstruct() (string, string, []any, map[string]any) {
	path := "django.contrib.postgres.fields.ArrayField"
	if customPath, ok := f.Extra["deconstruct_path"].(string); ok && customPath != "" {
		path = customPath
		return f.FieldName, path, nil, map[string]any{}
	}
	name, _, args, kwargs := deconstructBaseField(&f.BaseField, path, true, nil)
	if f.BaseFieldElem != nil {
		kwargs["base_field"] = f.BaseFieldElem.Clone()
	}
	if f.ArraySize > 0 {
		kwargs["size"] = f.ArraySize
	}
	return name, path, args, kwargs
}

// Check runs Django's ArrayField system checks (postgres.E001, postgres.E002, fields.E010).
func (f *ArrayField) Check() []CheckMessage {
	var msgs []CheckMessage
	if f.HasDefaultVal && f.DefaultFunc == nil && f.Default != nil {
		rv := reflect.ValueOf(f.Default)
		if rv.Kind() == reflect.Slice || rv.Kind() == reflect.Map {
			msgs = append(msgs, CheckMessage{
				ID:      "fields.E010",
				Message: "ArrayField default should be a callable instead of an instance so that it's not shared between all field instances.",
				Hint:    "Use a callable instead, e.g., use `list` instead of `[]`.",
				Obj:     f,
			})
		}
	}
	if f.BaseFieldElem == nil {
		return msgs
	}
	if f.BaseFieldElem.IsRelation() {
		msgs = append(msgs, CheckMessage{
			ID:      "postgres.E002",
			Message: "Base field for array cannot be a related field.",
			Obj:     f,
		})
		return msgs
	}
	if chk, ok := f.BaseFieldElem.(interface{ Check() []CheckMessage }); ok {
		for _, sub := range chk.Check() {
			if strings.HasPrefix(sub.ID, "fields.") || strings.HasPrefix(sub.ID, "postgres.") {
				msgs = append(msgs, CheckMessage{
					ID:      "postgres.E001",
					Message: fmt.Sprintf("Base field for array has errors:\n    %s (%s)", sub.Message, sub.ID),
					Hint:    sub.Hint,
					Obj:     f,
				})
			}
		}
	} else {
		if bf := fieldBase(f.BaseFieldElem); bf != nil && f.BaseFieldElem.InternalType() == "CharField" && bf.MaxLength <= 0 {
			msgs = append(msgs, CheckMessage{
				ID:      "postgres.E001",
				Message: "Base field for array has errors:\n    CharFields must define a 'max_length' attribute. (fields.E120)",
				Obj:     f,
			})
		}
	}
	return msgs
}

// Clean cleans, validates, and runs validators on an ArrayField value.
func (f *ArrayField) Clean(val any, model Model) (any, error) {
	u, isNil, err := unwrapValue(val)
	if err != nil {
		return nil, dberr.NewValidationError(err.Error(), "invalid", nil)
	}
	if isNil {
		if err := ValidateField(f, nil, model); err != nil {
			return nil, applyFieldErrorMessage(f, err)
		}
		return nil, nil
	}
	elems, err := f.extractElems(u)
	if err != nil {
		return nil, dberr.NewValidationError(err.Error(), "invalid", nil)
	}
	cleanedElems := make([]any, len(elems))
	for i, elem := range elems {
		if f.BaseFieldElem != nil {
			cElem, err := CleanField(f.BaseFieldElem, elem, model)
			if err != nil {
				return nil, prefixArrayValidationError(err, i+1, elem)
			}
			cleanedElems[i] = cElem
		} else {
			cleanedElems[i] = elem
		}
	}
	if !f.IsBlank() && len(cleanedElems) == 0 {
		return nil, applyFieldErrorMessage(f, dberr.NewValidationError("This field cannot be blank.", "blank", nil))
	}
	if err := ValidateField(f, cleanedElems, model); err != nil {
		return nil, applyFieldErrorMessage(f, err)
	}
	if _, isNested := f.BaseFieldElem.(*ArrayField); isNested && len(cleanedElems) > 1 {
		firstLen := -1
		for _, sub := range cleanedElems {
			rv := reflect.ValueOf(sub)
			if rv.Kind() != reflect.Slice && rv.Kind() != reflect.Array {
				continue
			}
			if firstLen < 0 {
				firstLen = rv.Len()
			} else if rv.Len() != firstLen {
				return nil, dberr.NewValidationError(
					"Nested arrays must have the same length.",
					"nested_array_mismatch",
					nil,
				)
			}
		}
	}
	if f.ArraySize > 0 {
		if err := NewArrayMaxLengthValidator(f.ArraySize).Validate(cleanedElems); err != nil {
			return nil, applyFieldErrorMessage(f, err)
		}
	}
	if err := RunFieldValidators(f, cleanedElems); err != nil {
		return nil, applyFieldErrorMessage(f, err)
	}
	return cleanedElems, nil
}

func prefixArrayValidationError(err error, nth int, rawElem any) error {
	ve, ok := err.(*dberr.ValidationError)
	if !ok {
		return dberr.NewValidationError(
			fmt.Sprintf("Item %d in the array did not validate: %s", nth, err.Error()),
			"item_invalid",
			map[string]any{"nth": nth, "value": rawElem},
		)
	}
	params := make(map[string]any, len(ve.Params)+2)
	for k, v := range ve.Params {
		params[k] = v
	}
	params["nth"] = nth
	if _, exists := params["value"]; !exists {
		params["value"] = rawElem
	}
	if _, exists := params["show_value"]; !exists && rawElem != nil {
		switch v := rawElem.(type) {
		case string:
			params["show_value"] = len([]rune(v))
		default:
			params["show_value"] = rawElem
		}
	}
	return dberr.NewValidationError(
		fmt.Sprintf("Item %d in the array did not validate: %s", nth, ve.Message),
		"item_invalid",
		params,
	)
}

// SerializeValue serializes an ArrayField value into a JSON string matching Django's value_to_string().
func (f *ArrayField) SerializeValue(val any) (any, error) {
	if val == nil {
		return nil, nil
	}
	elems, err := f.extractElems(val)
	if err != nil {
		return nil, err
	}
	out := make([]any, len(elems))
	for i, elem := range elems {
		if elem == nil {
			out[i] = nil
			continue
		}
		if f.BaseFieldElem != nil {
			if ser, ok := f.BaseFieldElem.(interface{ SerializeValue(any) (any, error) }); ok {
				sv, err := ser.SerializeValue(elem)
				if err != nil {
					return nil, err
				}
				out[i] = sv
				continue
			}
			switch f.BaseFieldElem.(type) {
			case *CharField, *TextField, *SlugField, *EmailField, *URLField:
				out[i] = fmt.Sprint(elem)
			default:
				out[i] = fmt.Sprint(elem)
			}
		} else {
			out[i] = fmt.Sprint(elem)
		}
	}
	b, err := marshalJSONStringNoEscape(out)
	if err != nil {
		return nil, err
	}
	return b, nil
}

// DeserializeValue deserializes a JSON string or slice into a slice of base_field Go values.
func (f *ArrayField) DeserializeValue(val any) (any, error) {
	if val == nil {
		return nil, nil
	}
	var elems []any
	switch v := val.(type) {
	case string:
		if err := json.Unmarshal([]byte(v), &elems); err != nil {
			return nil, err
		}
	case []byte:
		if err := json.Unmarshal(v, &elems); err != nil {
			return nil, err
		}
	default:
		var err error
		elems, err = f.extractElems(v)
		if err != nil {
			return nil, err
		}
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
		if deser, ok := f.BaseFieldElem.(interface{ DeserializeValue(any) (any, error) }); ok {
			dv, err := deser.DeserializeValue(elem)
			if err != nil {
				return nil, err
			}
			out[i] = dv
			continue
		}
		v, err := f.BaseFieldElem.FromDBValue(elem, nil, nil)
		if err != nil {
			return nil, err
		}
		out[i] = v
	}
	return out, nil
}

func formatPGArrayLiteralWithBase(elems []any, base Field) string {
	_, isNested := base.(*ArrayField)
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
		if isNested {
			if s, ok := elem.(string); ok {
				b.WriteString(s)
				continue
			}
		}
		var str string
		switch v := elem.(type) {
		case string:
			str = v
		case []byte:
			str = string(v)
		case time.Time:
			utc := v.UTC()
			us := utc.Nanosecond() / 1000
			if us == 0 {
				str = utc.Format("2006-01-02 15:04:05+00:00")
			} else {
				str = fmt.Sprintf("%s.%06d+00:00", utc.Format("2006-01-02 15:04:05"), us)
			}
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

func marshalJSONStringNoEscape(v any) (string, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return "", err
	}
	return strings.TrimSuffix(buf.String(), "\n"), nil
}

// --- HStoreField & KeysValidator ---

// HStoreField represents Django's PostgreSQL HStoreField (map of string -> string/nil).
type HStoreField struct {
	BaseField
}

// NewHStoreField constructs an HStoreField.
func NewHStoreField(name string, opts ...FieldOption) *HStoreField {
	return &HStoreField{BaseField: newBaseField(name, opts...)}
}

func (f *HStoreField) InternalType() string { return "HStoreField" }

func (f *HStoreField) GetPlaceholder(val any, b backend.Backend) string {
	if b != nil && b.Vendor() == "postgresql" {
		return "%s::hstore"
	}
	return ""
}

func (f *HStoreField) GetPrepValue(val any) (any, error) {
	u, isNil, err := unwrapValue(val)
	if err != nil || isNil {
		return nil, err
	}
	if rv := reflect.ValueOf(u); rv.IsValid() && rv.Kind() == reflect.Map && rv.IsNil() {
		return nil, nil
	}
	switch m := u.(type) {
	case map[string]any:
		out := make(map[string]any, len(m))
		for k, v := range m {
			if v == nil {
				out[k] = nil
			} else {
				out[k] = fmt.Sprint(v)
			}
		}
		return out, nil
	case map[string]string:
		out := make(map[string]any, len(m))
		for k, v := range m {
			out[k] = v
		}
		return out, nil
	case map[string]*string:
		out := make(map[string]any, len(m))
		for k, v := range m {
			if v == nil {
				out[k] = nil
			} else {
				out[k] = *v
			}
		}
		return out, nil
	case map[any]any:
		out := make(map[string]any, len(m))
		for k, v := range m {
			ks := fmt.Sprint(k)
			if v == nil {
				out[ks] = nil
			} else {
				out[ks] = fmt.Sprint(v)
			}
		}
		return out, nil
	case string:
		if strings.TrimSpace(m) == "" {
			return map[string]any{}, nil
		}
		if strings.HasPrefix(strings.TrimSpace(m), "{") {
			var parsed map[string]any
			if err := json.Unmarshal([]byte(m), &parsed); err != nil {
				return nil, dberr.NewValidationError(err.Error(), "invalid", nil)
			}
			return f.GetPrepValue(parsed)
		}
		return parsePGHStoreLiteral(m)
	case []byte:
		return f.GetPrepValue(string(m))
	default:
		rv := reflect.ValueOf(u)
		if rv.Kind() == reflect.Map {
			out := make(map[string]any, rv.Len())
			iter := rv.MapRange()
			for iter.Next() {
				ks := fmt.Sprint(iter.Key().Interface())
				vi := iter.Value().Interface()
				if vi == nil || (reflect.ValueOf(vi).Kind() == reflect.Pointer && reflect.ValueOf(vi).IsNil()) {
					out[ks] = nil
				} else {
					out[ks] = fmt.Sprint(vi)
				}
			}
			return out, nil
		}
		return nil, dberr.NewValidationError(fmt.Sprintf("cannot convert %T to HStore", val), "invalid", nil)
	}
}

func (f *HStoreField) GetDBPrepValue(val any, b backend.Backend, prepared bool) (any, error) {
	u, isNil, err := unwrapValue(val)
	if err != nil || isNil {
		return nil, err
	}
	if rv := reflect.ValueOf(u); rv.IsValid() && rv.Kind() == reflect.Map && rv.IsNil() {
		return nil, nil
	}
	if _, ok := u.(Expression); ok {
		return u, nil
	}
	prepped, err := f.GetPrepValue(u)
	if err != nil || prepped == nil {
		return nil, err
	}
	m := prepped.(map[string]any)
	if b != nil && b.Vendor() == "postgresql" {
		return formatPGHStoreLiteral(m), nil
	}
	return marshalJSONStringNoEscape(m)
}

func (f *HStoreField) GetDBPrepSave(val any, b backend.Backend) (any, error) {
	if _, ok := val.(Expression); ok {
		return val, nil
	}
	return f.GetDBPrepValue(val, b, false)
}

func (f *HStoreField) FromDBValue(val any, _ Expression, _ backend.Backend) (any, error) {
	if val == nil {
		return nil, nil
	}
	switch v := val.(type) {
	case string:
		trimmed := strings.TrimSpace(v)
		if trimmed == "" {
			return map[string]any{}, nil
		}
		if strings.HasPrefix(trimmed, "{") {
			var out map[string]any
			if err := json.Unmarshal([]byte(trimmed), &out); err == nil {
				return f.GetPrepValue(out)
			}
		}
		return parsePGHStoreLiteral(v)
	case []byte:
		return f.FromDBValue(string(v), nil, nil)
	case map[string]any:
		return v, nil
	case map[string]string:
		out := make(map[string]any, len(v))
		for k, s := range v {
			out[k] = s
		}
		return out, nil
	default:
		return f.GetPrepValue(v)
	}
}

func (f *HStoreField) PreSave(model Model, add bool) (any, error) { return f.PreSaveValue(model, add) }

func (f *HStoreField) DBType(b backend.Backend) string {
	if b != nil && b.Vendor() == "postgresql" {
		return "hstore"
	}
	return "text"
}

func (f *HStoreField) ColumnSpec(_ *Registry, b backend.Backend) (backend.ColumnSpec, error) {
	spec := f.buildColumnSpec(f, b)
	if b != nil && b.Vendor() == "postgresql" {
		spec.Type = "hstore"
	} else {
		spec.Type = "TextField"
	}
	return spec, nil
}

func (f *HStoreField) GetCol(alias string) *Col { return NewCol(alias, f, f) }

func (f *HStoreField) GetLookup(name string) (LookupConstructor, bool) {
	if f.BaseField.CustomLookups != nil {
		if c, ok := f.BaseField.CustomLookups[name]; ok {
			return c, true
		}
	}
	switch name {
	case "contains":
		return func(lhs Expression, rhs any) Lookup { return newPGOperatorLookup("contains", "@>", lhs, rhs) }, true
	case "contained_by":
		return func(lhs Expression, rhs any) Lookup { return newPGOperatorLookup("contained_by", "<@", lhs, rhs) }, true
	case "has_key":
		return func(lhs Expression, rhs any) Lookup { return newHStoreHasKeyLookup(lhs, rhs) }, true
	case "has_keys":
		return func(lhs Expression, rhs any) Lookup { return newHStoreHasKeysLookup("has_keys", "?&", lhs, rhs) }, true
	case "has_any_keys":
		return func(lhs Expression, rhs any) Lookup { return newHStoreHasKeysLookup("has_any_keys", "?|", lhs, rhs) }, true
	}
	return f.defaultLookupFor("HStoreField", name)
}

func (f *HStoreField) GetTransform(name string) (TransformConstructor, bool) {
	if f.BaseField.CustomTransforms != nil {
		if c, ok := f.BaseField.CustomTransforms[name]; ok {
			return c, true
		}
	}
	switch name {
	case "keys":
		return func(lhs Expression) *Transform { return NewHStoreKeysTransform(lhs) }, true
	case "values":
		return func(lhs Expression) *Transform { return NewHStoreValuesTransform(lhs) }, true
	}
	if tr, ok := f.defaultTransformFor("HStoreField", name); ok {
		return tr, true
	}
	return func(lhs Expression) *Transform {
		return NewHStoreKeyTransform(name, lhs)
	}, true
}

func (f *HStoreField) Clone() Field { cp := *f; return &cp }

func (f *HStoreField) Deconstruct() (string, string, []any, map[string]any) {
	return deconstructBaseField(&f.BaseField, "django.contrib.postgres.fields.HStoreField", true, nil)
}

// Check runs Django's HStoreField system checks (fields.E010).
func (f *HStoreField) Check() []CheckMessage {
	if f.HasDefaultVal && f.DefaultFunc == nil && f.Default != nil {
		rv := reflect.ValueOf(f.Default)
		if rv.Kind() == reflect.Map {
			return []CheckMessage{{
				ID:      "fields.E010",
				Message: "HStoreField default should be a callable instead of an instance so that it's not shared between all field instances.",
				Hint:    "Use a callable instead, e.g., use `dict` instead of `{}`.",
				Obj:     f,
			}}
		}
	}
	return nil
}

// Clean validates HStoreField values (rejecting non-string/non-nil values with code "not_a_string").
func (f *HStoreField) Clean(val any, model Model) (any, error) {
	u, isNil, err := unwrapValue(val)
	if err != nil {
		return nil, dberr.NewValidationError(err.Error(), "invalid", nil)
	}
	if isNil {
		if err := ValidateField(f, nil, model); err != nil {
			return nil, applyFieldErrorMessage(f, err)
		}
		return nil, nil
	}
	var rawMap map[string]any
	switch m := u.(type) {
	case string:
		if err := json.Unmarshal([]byte(m), &rawMap); err != nil {
			return nil, dberr.NewValidationError(err.Error(), "invalid", nil)
		}
	case map[string]any:
		rawMap = m
	case map[string]string:
		rawMap = make(map[string]any, len(m))
		for k, v := range m {
			rawMap[k] = v
		}
	default:
		rv := reflect.ValueOf(u)
		if rv.Kind() != reflect.Map {
			return nil, dberr.NewValidationError("Value must be a map.", "invalid", nil)
		}
		rawMap = make(map[string]any, rv.Len())
		iter := rv.MapRange()
		for iter.Next() {
			rawMap[fmt.Sprint(iter.Key().Interface())] = iter.Value().Interface()
		}
	}
	for k, v := range rawMap {
		if v != nil {
			if _, isStr := v.(string); !isStr {
				return nil, dberr.NewValidationError(
					fmt.Sprintf("The value of \u201c%s\u201d is not a string or null.", k),
					"not_a_string",
					map[string]any{"key": k},
				)
			}
		}
	}
	if err := ValidateField(f, rawMap, model); err != nil {
		return nil, applyFieldErrorMessage(f, err)
	}
	if err := RunFieldValidators(f, rawMap); err != nil {
		return nil, applyFieldErrorMessage(f, err)
	}
	return rawMap, nil
}

// SerializeValue serializes an HStoreField map as a JSON string.
func (f *HStoreField) SerializeValue(val any) (any, error) {
	if val == nil {
		return nil, nil
	}
	prepped, err := f.GetPrepValue(val)
	if err != nil {
		return nil, err
	}
	return marshalJSONStringNoEscape(prepped)
}

// DeserializeValue deserializes a JSON string or map into map[string]any.
func (f *HStoreField) DeserializeValue(val any) (any, error) {
	if val == nil {
		return nil, nil
	}
	return f.FromDBValue(val, nil, nil)
}

func formatPGHStoreLiteral(m map[string]any) string {
	if len(m) == 0 {
		return ""
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	for i, k := range keys {
		if i > 0 {
			b.WriteString(", ")
		}
		writePGHStoreQuoted(&b, k)
		b.WriteString("=>")
		if m[k] == nil {
			b.WriteString("NULL")
		} else {
			writePGHStoreQuoted(&b, fmt.Sprint(m[k]))
		}
	}
	return b.String()
}

func writePGHStoreQuoted(b *strings.Builder, s string) {
	b.WriteByte('"')
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if ch == '\\' || ch == '"' {
			b.WriteByte('\\')
		}
		b.WriteByte(ch)
	}
	b.WriteByte('"')
}

func parsePGHStoreLiteral(s string) (map[string]any, error) {
	res := make(map[string]any)
	i := 0
	n := len(s)
	skipWS := func() {
		for i < n && (s[i] == ' ' || s[i] == '\t' || s[i] == '\n' || s[i] == '\r') {
			i++
		}
	}
	readToken := func() (string, bool, error) {
		skipWS()
		if i >= n {
			return "", false, fmt.Errorf("unexpected end of hstore literal %q", s)
		}
		if s[i] == '"' {
			i++
			var buf strings.Builder
			for i < n {
				ch := s[i]
				if ch == '\\' && i+1 < n {
					buf.WriteByte(s[i+1])
					i += 2
					continue
				}
				if ch == '"' {
					i++
					return buf.String(), true, nil
				}
				buf.WriteByte(ch)
				i++
			}
			return "", false, fmt.Errorf("unterminated quote in hstore literal %q", s)
		}
		start := i
		for i < n && s[i] != ',' && s[i] != '=' && s[i] != ' ' && s[i] != '\t' {
			i++
		}
		return s[start:i], false, nil
	}

	skipWS()
	for i < n {
		k, _, err := readToken()
		if err != nil {
			return nil, dberr.NewValidationError(err.Error(), "invalid", nil)
		}
		skipWS()
		if i+1 >= n || s[i] != '=' || s[i+1] != '>' {
			return nil, dberr.NewValidationError(fmt.Sprintf("expected '=>' in hstore literal %q", s), "invalid", nil)
		}
		i += 2
		v, wasQuoted, err := readToken()
		if err != nil {
			return nil, dberr.NewValidationError(err.Error(), "invalid", nil)
		}
		if !wasQuoted && strings.EqualFold(v, "NULL") {
			res[k] = nil
		} else {
			res[k] = v
		}
		skipWS()
		if i < n {
			if s[i] != ',' {
				return nil, dberr.NewValidationError(fmt.Sprintf("expected ',' in hstore literal %q", s), "invalid", nil)
			}
			i++
			skipWS()
		}
	}
	return res, nil
}

// KeysValidator validates that an HStore map contains required keys (and optionally no extra keys).
type KeysValidator struct {
	Keys     []string
	Strict   bool
	Messages map[string]string
}

// NewKeysValidator constructs a KeysValidator.
func NewKeysValidator(keys []string, strict bool, messages map[string]string) *KeysValidator {
	msgs := map[string]string{
		"missing_keys": "Some keys were missing: %(keys)s",
		"extra_keys":   "Some unknown keys were provided: %(keys)s",
	}
	for k, v := range messages {
		msgs[k] = v
	}
	return &KeysValidator{
		Keys:     append([]string(nil), keys...),
		Strict:   strict,
		Messages: msgs,
	}
}

func (v *KeysValidator) Validate(val any) error {
	if val == nil {
		return nil
	}
	keySet := make(map[string]struct{})
	switch m := val.(type) {
	case map[string]any:
		for k := range m {
			keySet[k] = struct{}{}
		}
	case map[string]string:
		for k := range m {
			keySet[k] = struct{}{}
		}
	default:
		rv := reflect.ValueOf(val)
		if rv.Kind() != reflect.Map {
			return nil
		}
		iter := rv.MapRange()
		for iter.Next() {
			keySet[fmt.Sprint(iter.Key().Interface())] = struct{}{}
		}
	}
	reqSet := make(map[string]struct{}, len(v.Keys))
	var missing []string
	for _, k := range v.Keys {
		reqSet[k] = struct{}{}
		if _, ok := keySet[k]; !ok {
			missing = append(missing, k)
		}
	}
	sort.Strings(missing)
	if len(missing) > 0 {
		msg := strings.ReplaceAll(v.Messages["missing_keys"], "%(keys)s", strings.Join(missing, ", "))
		return dberr.NewValidationError(msg, "missing_keys", map[string]any{"keys": strings.Join(missing, ", ")})
	}
	if v.Strict {
		var extra []string
		for k := range keySet {
			if _, ok := reqSet[k]; !ok {
				extra = append(extra, k)
			}
		}
		sort.Strings(extra)
		if len(extra) > 0 {
			msg := strings.ReplaceAll(v.Messages["extra_keys"], "%(keys)s", strings.Join(extra, ", "))
			return dberr.NewValidationError(msg, "extra_keys", map[string]any{"keys": strings.Join(extra, ", ")})
		}
	}
	return nil
}

func (v *KeysValidator) Deconstruct() (string, []any, map[string]any) {
	kwargs := map[string]any{
		"keys": append([]string(nil), v.Keys...),
	}
	if v.Strict {
		kwargs["strict"] = true
	}
	if len(v.Messages) > 0 {
		custom := make(map[string]string)
		if v.Messages["missing_keys"] != "Some keys were missing: %(keys)s" {
			custom["missing_keys"] = v.Messages["missing_keys"]
		}
		if v.Messages["extra_keys"] != "Some unknown keys were provided: %(keys)s" {
			custom["extra_keys"] = v.Messages["extra_keys"]
		}
		if len(custom) > 0 {
			kwargs["messages"] = custom
		}
	}
	return "django.contrib.postgres.validators.KeysValidator", nil, kwargs
}

// --- RangeField, RangeValue, RangeBoundary, RangeOperators ---

// RangeOperators defines PostgreSQL range and exclusion operators matching Django's RangeOperators.
var RangeOperators = struct {
	EQUAL        string
	NOT_EQUAL    string
	CONTAINS     string
	CONTAINED_BY string
	OVERLAPS     string
	FULLY_LT     string
	FULLY_GT     string
	NOT_LT       string
	NOT_GT       string
	ADJACENT_TO  string
}{
	EQUAL:        "=",
	NOT_EQUAL:    "<>",
	CONTAINS:     "@>",
	CONTAINED_BY: "<@",
	OVERLAPS:     "&&",
	FULLY_LT:     "<<",
	FULLY_GT:     ">>",
	NOT_LT:       "&>",
	NOT_GT:       "&<",
	ADJACENT_TO:  "-|-",
}

// RangeBoundary represents PostgreSQL range boundaries ('[)', '[]', '(]', '()') as a SQL Expression.
type RangeBoundary struct {
	BaseExpression
	Lower string
	Upper string
}

// NewRangeBoundary constructs a RangeBoundary expression (default inclusiveLower=true, inclusiveUpper=false -> '[)').
func NewRangeBoundary(inclusiveLower, inclusiveUpper bool) *RangeBoundary {
	l := "("
	if inclusiveLower {
		l = "["
	}
	u := ")"
	if inclusiveUpper {
		u = "]"
	}
	return &RangeBoundary{Lower: l, Upper: u}
}

func (r *RangeBoundary) ResolveExpression(*Query, bool, map[string]struct{}, bool, bool) (Expression, error) {
	return r.Clone(), nil
}
func (r *RangeBoundary) AsSQL(_ *SQLCompiler, _ backend.Backend) (string, []any, error) {
	return fmt.Sprintf("'%s%s'", r.Lower, r.Upper), nil, nil
}
func (r *RangeBoundary) RelabeledClone(map[string]string) Expression { return r.Clone() }
func (r *RangeBoundary) Clone() Expression {
	cp := *r
	return &cp
}

// RangeValue represents a PostgreSQL range value (analogous to psycopg's NumericRange/DateRange/DateTimeTZRange).
type RangeValue struct {
	Lower  any
	Upper  any
	Bounds string
	Empty  bool
}

const CanonicalRangeBounds = "[)"

func isValidRangeBounds(bounds string) bool {
	switch bounds {
	case "[)", "(]", "()", "[]":
		return true
	}
	return false
}

// NewRangeValue constructs a RangeValue.
func NewRangeValue(lower, upper any, bounds ...string) RangeValue {
	b := CanonicalRangeBounds
	if len(bounds) > 0 && bounds[0] != "" {
		b = bounds[0]
	}
	return RangeValue{Lower: lower, Upper: upper, Bounds: b}
}

// NewEmptyRange constructs an empty RangeValue.
func NewEmptyRange() RangeValue {
	return RangeValue{Empty: true, Bounds: CanonicalRangeBounds}
}

func (r RangeValue) LowerInc() bool {
	return !r.Empty && len(r.Bounds) == 2 && r.Bounds[0] == '[' && r.Lower != nil
}
func (r RangeValue) UpperInc() bool {
	return !r.Empty && len(r.Bounds) == 2 && r.Bounds[1] == ']' && r.Upper != nil
}
func (r RangeValue) LowerInf() bool { return !r.Empty && r.Lower == nil }
func (r RangeValue) UpperInf() bool { return !r.Empty && r.Upper == nil }

func (r RangeValue) EffectiveBounds() string {
	if r.Bounds == "" {
		return CanonicalRangeBounds
	}
	return r.Bounds
}

// PGQuoteLiteral formats r as a PostgreSQL quoted string literal for DDL/QuoteValue.
func (r RangeValue) PGQuoteLiteral() string {
	s := formatPGRangeLiteral(r)
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}

// Contains reports whether val lies within the range r (for numbers, dates, times, strings).
func (r RangeValue) Contains(val any) bool {
	if r.Empty {
		return false
	}
	bounds := r.EffectiveBounds()
	if r.Lower != nil {
		cmp, ok := compareRangeScalars(val, r.Lower)
		if !ok {
			return false
		}
		if bounds[0] == '[' {
			if cmp < 0 {
				return false
			}
		} else {
			if cmp <= 0 {
				return false
			}
		}
	}
	if r.Upper != nil {
		cmp, ok := compareRangeScalars(val, r.Upper)
		if !ok {
			return false
		}
		if bounds[1] == ']' {
			if cmp > 0 {
				return false
			}
		} else {
			if cmp >= 0 {
				return false
			}
		}
	}
	return true
}

// Equal reports whether r and other represent the same range value.
func (r RangeValue) Equal(other RangeValue) bool {
	if r.Empty && other.Empty {
		return true
	}
	if r.Empty != other.Empty {
		return false
	}
	if r.EffectiveBounds() != other.EffectiveBounds() {
		return false
	}
	if (r.Lower == nil) != (other.Lower == nil) || (r.Upper == nil) != (other.Upper == nil) {
		return false
	}
	if r.Lower != nil {
		cmp, ok := compareRangeScalars(r.Lower, other.Lower)
		if !ok || cmp != 0 {
			return false
		}
	}
	if r.Upper != nil {
		cmp, ok := compareRangeScalars(r.Upper, other.Upper)
		if !ok || cmp != 0 {
			return false
		}
	}
	return true
}

func compareRangeScalars(a, b any) (int, bool) {
	if da, ok := toDecimalScalar(a); ok {
		if db, ok := toDecimalScalar(b); ok {
			return da.Cmp(db), true
		}
	}
	if ta, ok := toTimeScalar(a); ok {
		if tb, ok := toTimeScalar(b); ok {
			if ta.Before(tb) {
				return -1, true
			}
			if ta.After(tb) {
				return 1, true
			}
			return 0, true
		}
	}
	if d1, ok := toDateScalar(a); ok {
		if d2, ok := toDateScalar(b); ok {
			if d1.Year != d2.Year {
				if d1.Year < d2.Year {
					return -1, true
				}
				return 1, true
			}
			if d1.Month != d2.Month {
				if d1.Month < d2.Month {
					return -1, true
				}
				return 1, true
			}
			if d1.Day != d2.Day {
				if d1.Day < d2.Day {
					return -1, true
				}
				return 1, true
			}
			return 0, true
		}
	}
	sa, sb := fmt.Sprint(a), fmt.Sprint(b)
	return strings.Compare(sa, sb), true
}

func toDecimalScalar(v any) (decimal.Decimal, bool) {
	switch x := v.(type) {
	case decimal.Decimal:
		return x, true
	case int:
		return decimal.NewFromInt(int64(x)), true
	case int8:
		return decimal.NewFromInt(int64(x)), true
	case int16:
		return decimal.NewFromInt(int64(x)), true
	case int32:
		return decimal.NewFromInt(int64(x)), true
	case int64:
		return decimal.NewFromInt(x), true
	case uint:
		return decimal.NewFromInt(int64(x)), true
	case uint64:
		return decimal.NewFromInt(int64(x)), true
	case float32:
		return decimal.NewFromFloat(float64(x)), true
	case float64:
		if math.IsNaN(x) || math.IsInf(x, 0) {
			return decimal.Decimal{}, false
		}
		return decimal.NewFromFloat(x), true
	case string:
		if d, err := decimal.NewFromString(strings.TrimSpace(x)); err == nil {
			return d, true
		}
	}
	return decimal.Decimal{}, false
}

func toTimeScalar(v any) (time.Time, bool) {
	switch x := v.(type) {
	case time.Time:
		return x.UTC(), true
	case string:
		if t, err := parseDateTimeString(x); err == nil {
			return t.UTC(), true
		}
	}
	return time.Time{}, false
}

func toDateScalar(v any) (types.Date, bool) {
	switch x := v.(type) {
	case types.Date:
		return x, true
	case time.Time:
		return types.DateFromTime(x), true
	case string:
		if d, err := types.ParseDate(x); err == nil {
			return d, true
		}
	}
	return types.Date{}, false
}

// WithDefaultBounds configures DefaultBounds on continuous range fields (DecimalRangeField, DateTimeRangeField).
func WithDefaultBounds(bounds string) FieldOption {
	return func(f *BaseField) {
		if f.Extra == nil {
			f.Extra = make(map[string]any)
		}
		f.Extra["default_bounds"] = bounds
		f.Extra["has_default_bounds"] = true
	}
}

// RangeField is the shared implementation for PostgreSQL range fields.
type RangeField struct {
	BaseField
	RangeInternalType string
	PGType            string
	BaseFieldElem     Field
	Continuous        bool
	DefaultBounds     string
	InitErr           error
}

func newRangeField(name, internalType, pgType string, baseElem Field, continuous bool, opts ...FieldOption) *RangeField {
	bf := newBaseField(name, opts...)
	rf := &RangeField{
		BaseField:         bf,
		RangeInternalType: internalType,
		PGType:            pgType,
		BaseFieldElem:     baseElem,
		Continuous:        continuous,
		DefaultBounds:     CanonicalRangeBounds,
	}
	if hasDB, _ := bf.Extra["has_default_bounds"].(bool); hasDB {
		db, _ := bf.Extra["default_bounds"].(string)
		if !continuous {
			rf.InitErr = dberr.NewFieldError(fmt.Sprintf("Cannot use 'default_bounds' with %s.", internalType), nil)
		} else if !isValidRangeBounds(db) {
			rf.InitErr = dberr.NewFieldError("default_bounds must be one of '[)', '(]', '()', or '[]'.", nil)
		} else {
			rf.DefaultBounds = db
		}
	}
	return rf
}

func NewIntegerRangeField(name string, opts ...FieldOption) *RangeField {
	return newRangeField(name, "IntegerRangeField", "int4range", NewIntegerField(""), false, opts...)
}

func NewBigIntegerRangeField(name string, opts ...FieldOption) *RangeField {
	return newRangeField(name, "BigIntegerRangeField", "int8range", NewBigIntegerField(""), false, opts...)
}

func NewDecimalRangeField(name string, opts ...FieldOption) *RangeField {
	return newRangeField(name, "DecimalRangeField", "numrange", NewDecimalField("", 0, 0), true, opts...)
}

func NewDateTimeRangeField(name string, opts ...FieldOption) *RangeField {
	return newRangeField(name, "DateTimeRangeField", "tstzrange", NewDateTimeField(""), true, opts...)
}

func NewDateRangeField(name string, opts ...FieldOption) *RangeField {
	return newRangeField(name, "DateRangeField", "daterange", NewDateField(""), false, opts...)
}

func (f *RangeField) InternalType() string { return f.RangeInternalType }

func (f *RangeField) SetModelMeta(meta *ModelMeta) {
	f.BaseField.SetModelMeta(meta)
	if f.BaseFieldElem != nil {
		f.BaseFieldElem.SetModelMeta(meta)
	}
}

func (f *RangeField) GetPlaceholder(val any, b backend.Backend) string {
	if b != nil && b.Vendor() == "postgresql" {
		return "%s::" + f.PGType
	}
	return ""
}

func (f *RangeField) Deconstruct() (string, string, []any, map[string]any) {
	path := "django.contrib.postgres.fields." + f.RangeInternalType
	name, _, args, kwargs := deconstructBaseField(&f.BaseField, path, true, nil)
	if f.Continuous && f.DefaultBounds != "" && f.DefaultBounds != CanonicalRangeBounds {
		kwargs["default_bounds"] = f.DefaultBounds
	}
	return name, path, args, kwargs
}

func (f *RangeField) Check() []CheckMessage {
	var msgs []CheckMessage
	if f.InitErr != nil {
		msgs = append(msgs, CheckMessage{
			ID:      "postgres.E003",
			Message: f.InitErr.Error(),
			Obj:     f,
		})
	}
	return msgs
}

func (f *RangeField) GetPrepValue(val any) (any, error) {
	u, isNil, err := unwrapValue(val)
	if err != nil || isNil {
		return nil, err
	}
	switch v := u.(type) {
	case RangeValue:
		if v.Empty {
			return v, nil
		}
		if v.Bounds == "" {
			v.Bounds = f.DefaultBounds
		}
		return f.prepRangeBounds(v)
	case *RangeValue:
		if v == nil {
			return nil, nil
		}
		return f.GetPrepValue(*v)
	case [2]any:
		return f.prepRangeBounds(RangeValue{Lower: v[0], Upper: v[1], Bounds: f.DefaultBounds})
	case []any:
		if len(v) != 2 {
			return nil, dberr.NewValidationError("Range slice must have 2 elements", "invalid", nil)
		}
		return f.prepRangeBounds(RangeValue{Lower: v[0], Upper: v[1], Bounds: f.DefaultBounds})
	case []int:
		if len(v) != 2 {
			return nil, dberr.NewValidationError("Range slice must have 2 elements", "invalid", nil)
		}
		return f.prepRangeBounds(RangeValue{Lower: v[0], Upper: v[1], Bounds: f.DefaultBounds})
	case []int64:
		if len(v) != 2 {
			return nil, dberr.NewValidationError("Range slice must have 2 elements", "invalid", nil)
		}
		return f.prepRangeBounds(RangeValue{Lower: v[0], Upper: v[1], Bounds: f.DefaultBounds})
	case string:
		trimmed := strings.TrimSpace(v)
		if trimmed == "" {
			return nil, nil
		}
		if strings.HasPrefix(trimmed, "{") {
			return f.DeserializeValue(trimmed)
		}
		return f.parsePGRange(trimmed)
	case []byte:
		return f.GetPrepValue(string(v))
	default:
		rv := reflect.ValueOf(u)
		if (rv.Kind() == reflect.Slice || rv.Kind() == reflect.Array) && rv.Len() == 2 {
			return f.prepRangeBounds(RangeValue{
				Lower:  rv.Index(0).Interface(),
				Upper:  rv.Index(1).Interface(),
				Bounds: f.DefaultBounds,
			})
		}
		return nil, dberr.NewValidationError(fmt.Sprintf("cannot convert %T to %s", val, f.RangeInternalType), "invalid", nil)
	}
}

func (f *RangeField) prepRangeBounds(r RangeValue) (RangeValue, error) {
	if r.Empty {
		return RangeValue{Empty: true, Bounds: CanonicalRangeBounds}, nil
	}
	if r.Bounds == "" {
		r.Bounds = f.DefaultBounds
	}
	if f.BaseFieldElem != nil {
		if r.Lower != nil {
			l, err := f.BaseFieldElem.GetPrepValue(r.Lower)
			if err != nil {
				return r, err
			}
			r.Lower = l
		}
		if r.Upper != nil {
			u, err := f.BaseFieldElem.GetPrepValue(r.Upper)
			if err != nil {
				return r, err
			}
			r.Upper = u
		}
	}
	return r, nil
}

func (f *RangeField) GetDBPrepValue(val any, b backend.Backend, prepared bool) (any, error) {
	u, isNil, err := unwrapValue(val)
	if err != nil || isNil {
		return nil, err
	}
	if _, ok := u.(Expression); ok {
		return u, nil
	}
	prepped, err := f.GetPrepValue(u)
	if err != nil || prepped == nil {
		return nil, err
	}
	rv := prepped.(RangeValue)
	if !rv.Empty && f.BaseFieldElem != nil {
		if rv.Lower != nil {
			l, err := f.BaseFieldElem.GetDBPrepValue(rv.Lower, b, prepared)
			if err != nil {
				return nil, err
			}
			rv.Lower = l
		}
		if rv.Upper != nil {
			up, err := f.BaseFieldElem.GetDBPrepValue(rv.Upper, b, prepared)
			if err != nil {
				return nil, err
			}
			rv.Upper = up
		}
	}
	if b != nil && b.Vendor() == "postgresql" {
		return formatPGRangeLiteral(rv), nil
	}
	return f.SerializeValue(rv)
}

func (f *RangeField) GetDBPrepSave(val any, b backend.Backend) (any, error) {
	if _, ok := val.(Expression); ok {
		return val, nil
	}
	return f.GetDBPrepValue(val, b, false)
}

func (f *RangeField) FromDBValue(val any, _ Expression, b backend.Backend) (any, error) {
	if val == nil {
		return nil, nil
	}
	switch v := val.(type) {
	case RangeValue:
		return v, nil
	case string:
		trimmed := strings.TrimSpace(v)
		if trimmed == "" {
			return nil, nil
		}
		if strings.HasPrefix(trimmed, "{") {
			return f.DeserializeValue(trimmed)
		}
		return f.parsePGRange(trimmed)
	case []byte:
		return f.FromDBValue(string(v), nil, b)
	default:
		return f.GetPrepValue(v)
	}
}

func (f *RangeField) PreSave(model Model, add bool) (any, error) { return f.PreSaveValue(model, add) }

func (f *RangeField) DBType(b backend.Backend) string {
	if b != nil && b.Vendor() == "postgresql" {
		return f.PGType
	}
	return "text"
}

func (f *RangeField) ColumnSpec(_ *Registry, b backend.Backend) (backend.ColumnSpec, error) {
	spec := f.buildColumnSpec(f, b)
	if b != nil && b.Vendor() == "postgresql" {
		spec.Type = f.PGType
	} else {
		spec.Type = "TextField"
	}
	return spec, nil
}

func (f *RangeField) GetCol(alias string) *Col { return NewCol(alias, f, f) }

func (f *RangeField) GetLookup(name string) (LookupConstructor, bool) {
	if f.BaseField.CustomLookups != nil {
		if c, ok := f.BaseField.CustomLookups[name]; ok {
			return c, true
		}
	}
	switch name {
	case "contains":
		return func(lhs Expression, rhs any) Lookup { return newRangeContainsLookup(lhs, rhs) }, true
	case "contained_by":
		return func(lhs Expression, rhs any) Lookup { return newPGOperatorLookup("contained_by", "<@", lhs, rhs) }, true
	case "overlap":
		return func(lhs Expression, rhs any) Lookup { return newPGOperatorLookup("overlap", "&&", lhs, rhs) }, true
	case "fully_lt":
		return func(lhs Expression, rhs any) Lookup { return newPGOperatorLookup("fully_lt", "<<", lhs, rhs) }, true
	case "fully_gt":
		return func(lhs Expression, rhs any) Lookup { return newPGOperatorLookup("fully_gt", ">>", lhs, rhs) }, true
	case "not_lt":
		return func(lhs Expression, rhs any) Lookup { return newPGOperatorLookup("not_lt", "&>", lhs, rhs) }, true
	case "not_gt":
		return func(lhs Expression, rhs any) Lookup { return newPGOperatorLookup("not_gt", "&<", lhs, rhs) }, true
	case "adjacent_to":
		return func(lhs Expression, rhs any) Lookup { return newPGOperatorLookup("adjacent_to", "-|-", lhs, rhs) }, true
	case "isempty":
		return func(lhs Expression, rhs any) Lookup { return newRangeFuncBoolLookup("isempty", "isempty", lhs, rhs) }, true
	case "lower_inc":
		return func(lhs Expression, rhs any) Lookup { return newRangeFuncBoolLookup("lower_inc", "lower_inc", lhs, rhs) }, true
	case "upper_inc":
		return func(lhs Expression, rhs any) Lookup { return newRangeFuncBoolLookup("upper_inc", "upper_inc", lhs, rhs) }, true
	case "lower_inf":
		return func(lhs Expression, rhs any) Lookup { return newRangeFuncBoolLookup("lower_inf", "lower_inf", lhs, rhs) }, true
	case "upper_inf":
		return func(lhs Expression, rhs any) Lookup { return newRangeFuncBoolLookup("upper_inf", "upper_inf", lhs, rhs) }, true
	case "startswith", "endswith":
		return nil, false
	}
	return f.defaultLookupFor(f.RangeInternalType, name)
}

func (f *RangeField) GetTransform(name string) (TransformConstructor, bool) {
	if f.BaseField.CustomTransforms != nil {
		if c, ok := f.BaseField.CustomTransforms[name]; ok {
			return c, true
		}
	}
	switch name {
	case "startswith", "lower":
		return func(lhs Expression) *Transform { return newRangeBoundTransform("startswith", "lower", lhs, f.BaseFieldElem) }, true
	case "endswith", "upper":
		return func(lhs Expression) *Transform { return newRangeBoundTransform("endswith", "upper", lhs, f.BaseFieldElem) }, true
	}
	return f.defaultTransformFor(f.RangeInternalType, name)
}

func (f *RangeField) Clone() Field { cp := *f; return &cp }

// Clean cleans and validates a RangeField value.
func (f *RangeField) Clean(val any, model Model) (any, error) {
	u, isNil, err := unwrapValue(val)
	if err != nil {
		return nil, dberr.NewValidationError(err.Error(), "invalid", nil)
	}
	if isNil {
		if err := ValidateField(f, nil, model); err != nil {
			return nil, applyFieldErrorMessage(f, err)
		}
		return nil, nil
	}
	prepped, err := f.GetPrepValue(u)
	if err != nil {
		return nil, err
	}
	if rv, ok := prepped.(RangeValue); ok && !rv.Empty && rv.Lower != nil && rv.Upper != nil {
		if cmp, ok := compareRangeScalars(rv.Lower, rv.Upper); ok && cmp > 0 {
			return nil, dberr.NewValidationError("The start of the range must not exceed the end of the range.", "bound_ordering", nil)
		}
	}
	if err := ValidateField(f, prepped, model); err != nil {
		return nil, applyFieldErrorMessage(f, err)
	}
	if err := RunFieldValidators(f, prepped); err != nil {
		return nil, applyFieldErrorMessage(f, err)
	}
	return prepped, nil
}

// SerializeValue serializes a RangeValue as Django's JSON string ({"lower":..., "upper":..., "bounds":"[)"} or {"empty":true}).
func (f *RangeField) SerializeValue(val any) (any, error) {
	if val == nil {
		return nil, nil
	}
	prepped, err := f.GetPrepValue(val)
	if err != nil || prepped == nil {
		return nil, err
	}
	rv := prepped.(RangeValue)
	if rv.Empty {
		return marshalJSONStringNoEscape(map[string]any{"empty": true})
	}
	res := map[string]any{
		"bounds": rv.EffectiveBounds(),
	}
	formatBound := func(b any) any {
		if b == nil {
			return nil
		}
		switch x := b.(type) {
		case time.Time:
			return formatDateTimeJSON(x)
		case types.Date:
			return x.String()
		case decimal.Decimal:
			return x.String()
		default:
			return fmt.Sprint(x)
		}
	}
	res["lower"] = formatBound(rv.Lower)
	res["upper"] = formatBound(rv.Upper)
	return marshalJSONStringNoEscape(res)
}

// DeserializeValue deserializes Django's JSON range string back into RangeValue.
func (f *RangeField) DeserializeValue(val any) (any, error) {
	if val == nil {
		return nil, nil
	}
	var m map[string]any
	switch v := val.(type) {
	case string:
		if err := json.Unmarshal([]byte(v), &m); err != nil {
			return nil, err
		}
	case []byte:
		if err := json.Unmarshal(v, &m); err != nil {
			return nil, err
		}
	case RangeValue:
		return v, nil
	default:
		return f.GetPrepValue(val)
	}
	if emp, _ := m["empty"].(bool); emp {
		return NewEmptyRange(), nil
	}
	bounds := CanonicalRangeBounds
	if b, ok := m["bounds"].(string); ok && b != "" {
		bounds = b
	}
	parseBound := func(raw any) (any, error) {
		if raw == nil {
			return nil, nil
		}
		if f.BaseFieldElem != nil {
			return f.BaseFieldElem.FromDBValue(raw, nil, nil)
		}
		return raw, nil
	}
	lower, err := parseBound(m["lower"])
	if err != nil {
		return nil, err
	}
	upper, err := parseBound(m["upper"])
	if err != nil {
		return nil, err
	}
	return RangeValue{Lower: lower, Upper: upper, Bounds: bounds}, nil
}

func formatPGRangeLiteral(r RangeValue) string {
	if r.Empty {
		return "empty"
	}
	bounds := r.EffectiveBounds()
	formatBound := func(v any) string {
		if v == nil {
			return ""
		}
		switch x := v.(type) {
		case time.Time:
			utc := x.UTC()
			us := utc.Nanosecond() / 1000
			if us == 0 {
				return `"` + utc.Format("2006-01-02 15:04:05+00:00") + `"`
			}
			return fmt.Sprintf(`"%s.%06d+00:00"`, utc.Format("2006-01-02 15:04:05"), us)
		case types.Date:
			return x.String()
		case decimal.Decimal:
			return x.String()
		case string:
			if strings.ContainsAny(x, " ,\"()[]\\") {
				return `"` + strings.ReplaceAll(strings.ReplaceAll(x, `\`, `\\`), `"`, `\"`) + `"`
			}
			return x
		default:
			return fmt.Sprint(x)
		}
	}
	return fmt.Sprintf("%c%s,%s%c", bounds[0], formatBound(r.Lower), formatBound(r.Upper), bounds[1])
}

func (f *RangeField) parsePGRange(s string) (RangeValue, error) {
	trimmed := strings.TrimSpace(s)
	if strings.EqualFold(trimmed, "empty") {
		return NewEmptyRange(), nil
	}
	if len(trimmed) < 3 {
		return RangeValue{}, dberr.NewValidationError(fmt.Sprintf("invalid range literal %q", s), "invalid", nil)
	}
	openB := trimmed[0]
	closeB := trimmed[len(trimmed)-1]
	bounds := string([]byte{openB, closeB})
	if !isValidRangeBounds(bounds) {
		return RangeValue{}, dberr.NewValidationError(fmt.Sprintf("invalid range bounds in %q", s), "invalid", nil)
	}
	inner := trimmed[1 : len(trimmed)-1]
	lowerRaw, upperRaw, err := splitPGRangePair(inner)
	if err != nil {
		return RangeValue{}, err
	}
	convertBound := func(raw *string) (any, error) {
		if raw == nil {
			return nil, nil
		}
		if f.BaseFieldElem == nil {
			return *raw, nil
		}
		v, err := f.BaseFieldElem.FromDBValue(*raw, nil, nil)
		if err != nil {
			return nil, err
		}
		return v, nil
	}
	lower, err := convertBound(lowerRaw)
	if err != nil {
		return RangeValue{}, err
	}
	upper, err := convertBound(upperRaw)
	if err != nil {
		return RangeValue{}, err
	}
	return RangeValue{Lower: lower, Upper: upper, Bounds: bounds}, nil
}

func splitPGRangePair(inner string) (*string, *string, error) {
	parsePart := func(i int) (*string, int, error) {
		if i >= len(inner) {
			return nil, i, nil
		}
		if inner[i] == ',' {
			return nil, i, nil
		}
		if inner[i] == '"' {
			i++
			var buf strings.Builder
			for i < len(inner) {
				ch := inner[i]
				if ch == '\\' && i+1 < len(inner) {
					buf.WriteByte(inner[i+1])
					i += 2
					continue
				}
				if ch == '"' {
					if i+1 < len(inner) && inner[i+1] == '"' {
						buf.WriteByte('"')
						i += 2
						continue
					}
					i++
					res := buf.String()
					return &res, i, nil
				}
				buf.WriteByte(ch)
				i++
			}
			return nil, i, dberr.NewValidationError("unterminated quote in range literal", "invalid", nil)
		}
		start := i
		for i < len(inner) && inner[i] != ',' {
			i++
		}
		if start == i {
			return nil, i, nil
		}
		res := strings.TrimSpace(inner[start:i])
		return &res, i, nil
	}
	lower, idx, err := parsePart(0)
	if err != nil {
		return nil, nil, err
	}
	if idx >= len(inner) || inner[idx] != ',' {
		return nil, nil, dberr.NewValidationError("missing ',' in range literal", "invalid", nil)
	}
	upper, _, err := parsePart(idx + 1)
	if err != nil {
		return nil, nil, err
	}
	return lower, upper, nil
}

// RangeMinValueValidator validates that range.Lower >= Limit (and is not unbounded/nil).
type RangeMinValueValidator struct {
	Limit any
}

func NewRangeMinValueValidator(limit any) *RangeMinValueValidator {
	return &RangeMinValueValidator{Limit: limit}
}

func (v *RangeMinValueValidator) Validate(val any) error {
	if val == nil {
		return nil
	}
	r, ok := val.(RangeValue)
	if !ok {
		return nil
	}
	if r.Empty {
		return nil
	}
	if r.Lower == nil {
		return dberr.NewValidationError(
			fmt.Sprintf("Ensure that the lower bound of the range is not less than %v.", v.Limit),
			"min_value",
			map[string]any{"limit_value": v.Limit},
		)
	}
	cmp, ok := compareRangeScalars(r.Lower, v.Limit)
	if ok && cmp < 0 {
		return dberr.NewValidationError(
			fmt.Sprintf("Ensure that the lower bound of the range is not less than %v.", v.Limit),
			"min_value",
			map[string]any{"limit_value": v.Limit},
		)
	}
	return nil
}

// RangeMaxValueValidator validates that range.Upper <= Limit (and is not unbounded/nil).
type RangeMaxValueValidator struct {
	Limit any
}

func NewRangeMaxValueValidator(limit any) *RangeMaxValueValidator {
	return &RangeMaxValueValidator{Limit: limit}
}

func (v *RangeMaxValueValidator) Validate(val any) error {
	if val == nil {
		return nil
	}
	r, ok := val.(RangeValue)
	if !ok {
		return nil
	}
	if r.Empty {
		return nil
	}
	if r.Upper == nil {
		return dberr.NewValidationError(
			fmt.Sprintf("Ensure that the upper bound of the range is not greater than %v.", v.Limit),
			"max_value",
			map[string]any{"limit_value": v.Limit},
		)
	}
	cmp, ok := compareRangeScalars(r.Upper, v.Limit)
	if ok && cmp > 0 {
		return dberr.NewValidationError(
			fmt.Sprintf("Ensure that the upper bound of the range is not greater than %v.", v.Limit),
			"max_value",
			map[string]any{"limit_value": v.Limit},
		)
	}
	return nil
}

// --- CIText fields ---

// CIText marks PostgreSQL case-insensitive text fields.
type CIText interface {
	IsCIText() bool
}

// CICharField is a PostgreSQL citext variant of CharField.
type CICharField struct {
	*CharField
}

func NewCICharField(name string, opts ...FieldOption) *CICharField {
	return &CICharField{CharField: NewCharField(name, opts...)}
}

func (f *CICharField) IsCIText() bool { return true }
func (f *CICharField) DBType(b backend.Backend) string {
	if b != nil && b.Vendor() == "postgresql" {
		return "citext"
	}
	return f.CharField.DBType(b)
}
func (f *CICharField) ColumnSpec(reg *Registry, b backend.Backend) (backend.ColumnSpec, error) {
	spec, err := f.CharField.ColumnSpec(reg, b)
	if err == nil && b != nil && b.Vendor() == "postgresql" {
		spec.Type = "citext"
	}
	return spec, err
}
func (f *CICharField) Clone() Field { return &CICharField{CharField: f.CharField.Clone().(*CharField)} }

// CIEmailField is a PostgreSQL citext variant of EmailField.
type CIEmailField struct {
	*EmailField
}

func NewCIEmailField(name string, opts ...FieldOption) *CIEmailField {
	return &CIEmailField{EmailField: NewEmailField(name, opts...)}
}

func (f *CIEmailField) IsCIText() bool { return true }
func (f *CIEmailField) DBType(b backend.Backend) string {
	if b != nil && b.Vendor() == "postgresql" {
		return "citext"
	}
	return f.EmailField.DBType(b)
}
func (f *CIEmailField) ColumnSpec(reg *Registry, b backend.Backend) (backend.ColumnSpec, error) {
	spec, err := f.EmailField.ColumnSpec(reg, b)
	if err == nil && b != nil && b.Vendor() == "postgresql" {
		spec.Type = "citext"
	}
	return spec, err
}
func (f *CIEmailField) Clone() Field {
	return &CIEmailField{EmailField: f.EmailField.Clone().(*EmailField)}
}

// CITextField is a PostgreSQL citext variant of TextField.
type CITextField struct {
	*TextField
}

func NewCITextField(name string, opts ...FieldOption) *CITextField {
	return &CITextField{TextField: NewTextField(name, opts...)}
}

func (f *CITextField) IsCIText() bool { return true }
func (f *CITextField) DBType(b backend.Backend) string {
	if b != nil && b.Vendor() == "postgresql" {
		return "citext"
	}
	return f.TextField.DBType(b)
}
func (f *CITextField) ColumnSpec(reg *Registry, b backend.Backend) (backend.ColumnSpec, error) {
	spec, err := f.TextField.ColumnSpec(reg, b)
	if err == nil && b != nil && b.Vendor() == "postgresql" {
		spec.Type = "citext"
	}
	return spec, err
}
func (f *CITextField) Clone() Field { return &CITextField{TextField: f.TextField.Clone().(*TextField)} }
