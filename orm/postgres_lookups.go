package orm

import (
	"fmt"
	"reflect"
	"strconv"
	"strings"

	"github.com/jlmorton/gjango/db/backend"
	"github.com/jlmorton/gjango/db/dberr"
)

func init() {
	for _, cls := range []string{"DateField", "DateTimeField", "IntegerField", "FloatField", "DecimalField"} {
		RegisterFieldClassLookup(cls, "contained_by", func(lhs Expression, rhs any) Lookup {
			return newScalarRangeContainedByLookup(lhs, rhs)
		})
	}
	for _, cls := range []string{"CharField", "TextField"} {
		RegisterFieldClassLookup(cls, "trigram_similar", func(lhs Expression, rhs any) Lookup {
			return newPGOperatorLookup("trigram_similar", "%", lhs, rhs)
		})
		RegisterFieldClassLookup(cls, "trigram_word_similar", func(lhs Expression, rhs any) Lookup {
			return newPGOperatorLookup("trigram_word_similar", "%>", lhs, rhs)
		})
		RegisterFieldClassLookup(cls, "trigram_strict_word_similar", func(lhs Expression, rhs any) Lookup {
			return newPGOperatorLookup("trigram_strict_word_similar", "%>>", lhs, rhs)
		})
		RegisterFieldClassTransform(cls, "unaccent", func(lhs Expression) *Transform {
			return NewUnaccentTransform(lhs)
		})
		RegisterFieldClassLookup(cls, "search", func(lhs Expression, rhs any) Lookup {
			return newSearchLookup(lhs, rhs)
		})
	}
}

// NewUnaccentTransform constructs a bilateral UNACCENT(lhs) transform.
func NewUnaccentTransform(lhs Expression) *Transform {
	return &Transform{
		BaseExpression: BaseExpression{OutputField: NewTextField("")},
		LookupName:     "unaccent",
		Lhs:            lhs,
		Bilateral:      true,
		CustomSQL: func(t *Transform, compiler *SQLCompiler, b backend.Backend) (string, []any, error) {
			lhsSQL, params, err := compiler.Compile(t.Lhs)
			if err != nil {
				return "", nil, err
			}
			return fmt.Sprintf("UNACCENT(%s)", lhsSQL), params, nil
		},
	}
}

// NewPostgresOperatorLookup constructs a lookup comparing lhs and rhs with a PostgreSQL operator (e.g. "&&", "@>", "<@", "-|-").
func NewPostgresOperatorLookup(op string, lhs Expression, rhs any) *BuiltinLookup {
	return newPGOperatorLookup("postgres_op", op, lhs, rhs)
}

func newPGOperatorLookup(lookupName, op string, lhs Expression, rhs any) *BuiltinLookup {
	l := newBuiltinLookup(lookupName, lhs, rhs)
	l.CustomSQL = func(bl *BuiltinLookup, compiler *SQLCompiler, b backend.Backend) (string, []any, error) {
		if b != nil && b.Vendor() != "postgresql" {
			return "", nil, dberr.NewNotSupportedError(fmt.Sprintf("PostgreSQL operator %q is not supported on %s", op, b.Vendor()), nil)
		}
		lhsSQL, lhsParams, err := compiler.Compile(bl.Lhs)
		if err != nil {
			return "", nil, err
		}
		var lhsOut Field
		if bl.Lhs != nil {
			lhsOut, _ = bl.Lhs.GetOutputField()
		}
		if bl.RhsIsExpr {
			rhsExpr := bl.Rhs.(Expression)
			rhsSQL, rhsParams, err := compiler.Compile(rhsExpr)
			if err != nil {
				return "", nil, err
			}
			return fmt.Sprintf("%s %s %s", lhsSQL, op, rhsSQL), append(lhsParams, rhsParams...), nil
		}
		rhsVal := bl.Rhs
		var castSuffix string
		if lhsOut != nil {
			prep, err := lhsOut.GetDBPrepValue(rhsVal, b, false)
			if err != nil {
				return "", nil, err
			}
			rhsVal = prep
			if dt := lhsOut.DBType(b); dt != "" {
				switch lhsOut.InternalType() {
				case "HStoreField", "ArrayField",
					"IntegerRangeField", "BigIntegerRangeField", "DecimalRangeField", "DateTimeRangeField", "DateRangeField":
					castSuffix = "::" + dt
				}
			}
		}
		ph := compiler.NextPlaceholder() + castSuffix
		return fmt.Sprintf("%s %s %s", lhsSQL, op, ph), append(lhsParams, rhsVal), nil
	}
	return l
}

// --- ArrayField Lookups & Transforms ---

func (f *ArrayField) pgArrayGetLookup(name string) (LookupConstructor, bool) {
	if f.BaseField.CustomLookups != nil {
		if c, ok := f.BaseField.CustomLookups[name]; ok {
			return c, true
		}
	}
	switch name {
	case "exact":
		return func(lhs Expression, rhs any) Lookup { return newArrayOperatorLookup("exact", "=", lhs, rhs) }, true
	case "contains":
		return func(lhs Expression, rhs any) Lookup { return newArrayOperatorLookup("contains", "@>", lhs, rhs) }, true
	case "contained_by":
		return func(lhs Expression, rhs any) Lookup { return newArrayOperatorLookup("contained_by", "<@", lhs, rhs) }, true
	case "overlap":
		return func(lhs Expression, rhs any) Lookup { return newArrayOverlapLookup(lhs, rhs) }, true
	case "in":
		return func(lhs Expression, rhs any) Lookup { return newArrayInLookup(lhs, rhs) }, true
	case "gt", "gte", "lt", "lte":
		opMap := map[string]string{"gt": ">", "gte": ">=", "lt": "<", "lte": "<="}
		return func(lhs Expression, rhs any) Lookup { return newArrayOperatorLookup(name, opMap[name], lhs, rhs) }, true
	}
	return f.defaultLookupFor("ArrayField", name)
}

func (f *ArrayField) pgArrayGetTransform(name string) (TransformConstructor, bool) {
	if f.BaseField.CustomTransforms != nil {
		if c, ok := f.BaseField.CustomTransforms[name]; ok {
			return c, true
		}
	}
	if name == "len" {
		return func(lhs Expression) *Transform { return NewArrayLenTransform(lhs) }, true
	}
	if !strings.Contains(name, "_") {
		if idx, err := strconv.Atoi(name); err == nil && idx >= 0 {
			baseF := f.BaseFieldElem
			return func(lhs Expression) *Transform {
				return NewArrayIndexTransform(idx+1, baseF, lhs)
			}, true
		}
		return nil, false
	}
	parts := strings.Split(name, "_")
	if len(parts) == 2 {
		start, err1 := strconv.Atoi(parts[0])
		end, err2 := strconv.Atoi(parts[1])
		if err1 == nil && err2 == nil && start >= 0 && end >= 0 {
			arrField := f
			return func(lhs Expression) *Transform {
				e := end
				return NewArraySliceTransform(start+1, &e, lhs, arrField)
			}, true
		}
		return nil, false
	}
	if tr, ok := f.defaultTransformFor("ArrayField", name); ok {
		return tr, true
	}
	return nil, false
}

func newArrayOverlapLookup(lhs Expression, rhs any) Lookup {
	if q, ok := rhs.(*Query); ok {
		rhs = NewArraySubquery(q)
	} else if qp, ok := rhs.(interface{ RawQuery() *Query }); ok {
		rhs = NewArraySubquery(qp.RawQuery())
	}
	return newArrayOperatorLookup("overlap", "&&", lhs, rhs)
}

func newArrayOperatorLookup(lookupName, op string, lhs Expression, rhs any) Lookup {
	if q, ok := rhs.(*Query); ok {
		rhs = NewSubquery(q)
	} else if qp, ok := rhs.(interface{ RawQuery() *Query }); ok {
		rhs = NewSubquery(qp.RawQuery())
	}
	l := newBuiltinLookup(lookupName, lhs, rhs)
	l.CustomSQL = func(bl *BuiltinLookup, compiler *SQLCompiler, b backend.Backend) (string, []any, error) {
		lhsSQL, lhsParams, err := compiler.Compile(bl.Lhs)
		if err != nil {
			return "", nil, err
		}
		var lhsField *ArrayField
		if bl.Lhs != nil {
			if outF, err := bl.Lhs.GetOutputField(); err == nil {
				lhsField, _ = outF.(*ArrayField)
			}
		}
		if b != nil && b.Vendor() != "postgresql" {
			if bl.RhsIsExpr {
				rhsSQL, rhsParams, err := compiler.Compile(bl.Rhs.(Expression))
				if err != nil {
					return "", nil, err
				}
				return fmt.Sprintf("%s %s %s", lhsSQL, op, rhsSQL), append(lhsParams, rhsParams...), nil
			}
			rhsVal := bl.Rhs
			if lhsField != nil {
				rhsVal, err = lhsField.GetDBPrepValue(rhsVal, b, false)
				if err != nil {
					return "", nil, err
				}
			}
			return fmt.Sprintf("%s %s %s", lhsSQL, op, compiler.NextPlaceholder()), append(lhsParams, rhsVal), nil
		}

		castType := "text[]"
		if lhsField != nil {
			if dt := lhsField.DBType(b); dt != "" {
				castType = dt
			}
		}

		if bl.RhsIsExpr {
			rhsExpr := bl.Rhs.(Expression)
			rhsSQL, rhsParams, err := compiler.Compile(rhsExpr)
			if err != nil {
				return "", nil, err
			}
			if _, isAS := rhsExpr.(*ArraySubquery); isAS {
				return fmt.Sprintf("%s %s %s", lhsSQL, op, rhsSQL), append(lhsParams, rhsParams...), nil
			}
			return fmt.Sprintf("%s %s %s", lhsSQL, op, rhsSQL), append(lhsParams, rhsParams...), nil
		}

		// Slice / array RHS: build ARRAY[...]::castType if non-empty and has any non-nil value (matches Django ArrayRHSMixin).
		if elems, ok := sliceToElems(bl.Rhs); ok {
			if len(elems) == 0 {
				ph := compiler.NextPlaceholder() + "::" + castType
				return fmt.Sprintf("%s %s %s", lhsSQL, op, ph), append(lhsParams, "{}"), nil
			}
			if hasAnyNonNilElement(elems) {
				var elemSQLs []string
				var rhsParams []any
				for _, el := range elems {
					s, p, err := compileArrayRHSElem(el, lhsField, compiler, b)
					if err != nil {
						return "", nil, err
					}
					elemSQLs = append(elemSQLs, s)
					rhsParams = append(rhsParams, p...)
				}
				rhsSQL := fmt.Sprintf("ARRAY[%s]::%s", strings.Join(elemSQLs, ", "), castType)
				return fmt.Sprintf("%s %s %s", lhsSQL, op, rhsSQL), append(lhsParams, rhsParams...), nil
			}
		}

		rhsVal := bl.Rhs
		if lhsField != nil {
			rhsVal, err = lhsField.GetDBPrepValue(rhsVal, b, false)
			if err != nil {
				return "", nil, err
			}
		}
		ph := compiler.NextPlaceholder() + "::" + castType
		return fmt.Sprintf("%s %s %s", lhsSQL, op, ph), append(lhsParams, rhsVal), nil
	}
	return l
}

func compileArrayRHSElem(el any, arrField *ArrayField, compiler *SQLCompiler, b backend.Backend) (string, []any, error) {
	if el == nil {
		return "NULL", nil, nil
	}
	if expr, ok := el.(Expression); ok {
		resolved, err := expr.ResolveExpression(compiler.Query, true, nil, false, false)
		if err != nil {
			return "", nil, err
		}
		return compiler.Compile(resolved)
	}
	if subElems, isSub := sliceToElems(el); isSub {
		var subArrField *ArrayField
		if arrField != nil {
			subArrField, _ = arrField.BaseFieldElem.(*ArrayField)
		}
		if len(subElems) == 0 {
			return "ARRAY[]", nil, nil
		}
		var subSQLs []string
		var subParams []any
		for _, sub := range subElems {
			s, p, err := compileArrayRHSElem(sub, subArrField, compiler, b)
			if err != nil {
				return "", nil, err
			}
			subSQLs = append(subSQLs, s)
			subParams = append(subParams, p...)
		}
		return fmt.Sprintf("ARRAY[%s]", strings.Join(subSQLs, ", ")), subParams, nil
	}
	val := el
	var elemField Field
	if arrField != nil && arrField.BaseFieldElem != nil {
		elemField = arrField.BaseFieldElem
		prep, err := elemField.GetDBPrepValue(el, b, false)
		if err != nil {
			return "", nil, err
		}
		val = prep
	}
	ph := compiler.NextPlaceholder()
	if elemField != nil && b != nil && b.Vendor() == "postgresql" {
		if pf, ok := elemField.(interface {
			GetPlaceholder(any, backend.Backend) string
		}); ok {
			if tmpl := pf.GetPlaceholder(val, b); tmpl != "" {
				ph = strings.ReplaceAll(tmpl, "%s", ph)
			}
		} else if dt := elemField.DBType(b); dt != "" {
			switch elemField.InternalType() {
			case "DateField", "DateTimeField", "TimeField", "UUIDField", "GenericIPAddressField", "JSONField", "DecimalField":
				ph += "::" + dt
			}
		}
	}
	return ph, []any{val}, nil
}

func sliceToElems(v any) ([]any, bool) {
	if v == nil {
		return nil, false
	}
	if _, ok := v.([]byte); ok {
		return nil, false
	}
	if s, ok := v.([]any); ok {
		return s, true
	}
	rv := reflect.ValueOf(v)
	if rv.Kind() == reflect.Array && rv.Type().Elem().Kind() == reflect.Uint8 {
		return nil, false
	}
	if rv.Kind() == reflect.Slice || rv.Kind() == reflect.Array {
		out := make([]any, rv.Len())
		for i := 0; i < rv.Len(); i++ {
			out[i] = rv.Index(i).Interface()
		}
		return out, true
	}
	return nil, false
}

func hasAnyNonNilElement(elems []any) bool {
	for _, el := range elems {
		if sub, isSub := sliceToElems(el); isSub {
			if hasAnyNonNilElement(sub) {
				return true
			}
			continue
		}
		if el != nil {
			return true
		}
	}
	return false
}

func newArrayInLookup(lhs Expression, rhs any) Lookup {
	l := newInLookup(lhs, rhs)
	origCustom := l.CustomSQL
	l.CustomSQL = func(bl *BuiltinLookup, compiler *SQLCompiler, b backend.Backend) (string, []any, error) {
		if b != nil && b.Vendor() == "postgresql" && !bl.RhsIsExpr {
			if elems, ok := sliceToElems(bl.Rhs); ok {
				var lhsField *ArrayField
				if bl.Lhs != nil {
					if outF, err := bl.Lhs.GetOutputField(); err == nil {
						lhsField, _ = outF.(*ArrayField)
					}
				}
				castType := "text[]"
				if lhsField != nil {
					if dt := lhsField.DBType(b); dt != "" {
						castType = dt
					}
				}
				lhsSQL, lhsParams, err := compiler.Compile(bl.Lhs)
				if err != nil {
					return "", nil, err
				}
				if len(elems) == 0 {
					return "1 = 0", nil, nil
				}
				var phs []string
				var rhsParams []any
				for _, item := range elems {
					if expr, isExpr := item.(Expression); isExpr {
						s, p, err := compiler.Compile(expr)
						if err != nil {
							return "", nil, err
						}
						phs = append(phs, s)
						rhsParams = append(rhsParams, p...)
						continue
					}
					prep := item
					if lhsField != nil {
						pVal, err := lhsField.GetDBPrepValue(item, b, false)
						if err != nil {
							return "", nil, err
						}
						prep = pVal
					}
					phs = append(phs, compiler.NextPlaceholder()+"::"+castType)
					rhsParams = append(rhsParams, prep)
				}
				return fmt.Sprintf("%s IN (%s)", lhsSQL, strings.Join(phs, ", ")), append(lhsParams, rhsParams...), nil
			}
		}
		if origCustom != nil {
			return origCustom(bl, compiler, b)
		}
		return bl.AsSQL(compiler, b)
	}
	return l
}

// NewArrayLenTransform constructs Django's ArrayLenTransform (array_length(lhs, 1)).
func NewArrayLenTransform(lhs Expression) *Transform {
	return &Transform{
		BaseExpression: BaseExpression{OutputField: NewIntegerField("")},
		LookupName:     "len",
		Lhs:            lhs,
		CustomSQL: func(t *Transform, compiler *SQLCompiler, b backend.Backend) (string, []any, error) {
			lhsSQL1, params1, err := compiler.Compile(t.Lhs)
			if err != nil {
				return "", nil, err
			}
			lhsSQL2, params2, err := compiler.Compile(t.Lhs)
			if err != nil {
				return "", nil, err
			}
			params := make([]any, 0, len(params1)+len(params2))
			params = append(params, params1...)
			params = append(params, params2...)
			return fmt.Sprintf("CASE WHEN %s IS NULL THEN NULL ELSE coalesce(array_length(%s, 1), 0) END", lhsSQL1, lhsSQL2), params, nil
		},
	}
}

// NewArrayIndexTransform constructs Django's IndexTransform (1-based indexing in PostgreSQL).
func NewArrayIndexTransform(index int, baseField Field, lhs Expression) *Transform {
	return &Transform{
		BaseExpression: BaseExpression{OutputField: baseField},
		LookupName:     strconv.Itoa(index - 1),
		Lhs:            lhs,
		CustomSQL: func(t *Transform, compiler *SQLCompiler, b backend.Backend) (string, []any, error) {
			lhsSQL, params, err := compiler.Compile(t.Lhs)
			if err != nil {
				return "", nil, err
			}
			if !strings.HasSuffix(lhsSQL, "]") || strings.Contains(lhsSQL, ":") {
				lhsSQL = "(" + lhsSQL + ")"
			}
			ph := compiler.NextPlaceholder()
			return fmt.Sprintf("%s[%s]", lhsSQL, ph), append(params, index), nil
		},
	}
}

// NewArraySliceTransform constructs Django's SliceTransform (1-based inclusive slice in PostgreSQL).
func NewArraySliceTransform(start int, end *int, lhs Expression, outputField Field) *Transform {
	name := fmt.Sprintf("%d_", start-1)
	if end != nil {
		name = fmt.Sprintf("%d_%d", start-1, *end)
	}
	return &Transform{
		BaseExpression: BaseExpression{OutputField: outputField},
		LookupName:     name,
		Lhs:            lhs,
		CustomSQL: func(t *Transform, compiler *SQLCompiler, b backend.Backend) (string, []any, error) {
			lhsSQL, params, err := compiler.Compile(t.Lhs)
			if err != nil {
				return "", nil, err
			}
			if !strings.HasSuffix(lhsSQL, "]") || strings.Contains(lhsSQL, ":") {
				lhsSQL = "(" + lhsSQL + ")"
			}
			startPH := compiler.NextPlaceholder()
			params = append(params, start)
			if end != nil {
				endPH := compiler.NextPlaceholder()
				params = append(params, *end)
				return fmt.Sprintf("%s[%s:%s]", lhsSQL, startPH, endPH), params, nil
			}
			return fmt.Sprintf("%s[%s:]", lhsSQL, startPH), params, nil
		},
	}
}

// --- HStoreField Lookups & Transforms ---

func newHStoreHasKeyLookup(lhs Expression, rhs any) Lookup {
	l := newBuiltinLookup("has_key", lhs, rhs)
	l.CustomSQL = func(bl *BuiltinLookup, compiler *SQLCompiler, b backend.Backend) (string, []any, error) {
		lhsSQL, lhsParams, err := compiler.Compile(bl.Lhs)
		if err != nil {
			return "", nil, err
		}
		if bl.RhsIsExpr {
			rhsSQL, rhsParams, err := compiler.Compile(bl.Rhs.(Expression))
			if err != nil {
				return "", nil, err
			}
			return fmt.Sprintf("%s ? %s", lhsSQL, rhsSQL), append(lhsParams, rhsParams...), nil
		}
		ph := compiler.NextPlaceholder()
		return fmt.Sprintf("%s ? %s", lhsSQL, ph), append(lhsParams, fmt.Sprint(bl.Rhs)), nil
	}
	return l
}

func newHStoreHasKeysLookup(lookupName, op string, lhs Expression, rhs any) Lookup {
	l := newBuiltinLookup(lookupName, lhs, rhs)
	l.CustomSQL = func(bl *BuiltinLookup, compiler *SQLCompiler, b backend.Backend) (string, []any, error) {
		lhsSQL, lhsParams, err := compiler.Compile(bl.Lhs)
		if err != nil {
			return "", nil, err
		}
		if bl.RhsIsExpr {
			rhsSQL, rhsParams, err := compiler.Compile(bl.Rhs.(Expression))
			if err != nil {
				return "", nil, err
			}
			return fmt.Sprintf("%s %s %s", lhsSQL, op, rhsSQL), append(lhsParams, rhsParams...), nil
		}
		elems, ok := sliceToElems(bl.Rhs)
		if !ok {
			return "", nil, dberr.NewValidationError(fmt.Sprintf("%s requires a slice of keys", lookupName), "invalid", nil)
		}
		strElems := make([]any, len(elems))
		for i, el := range elems {
			strElems[i] = fmt.Sprint(el)
		}
		ph := compiler.NextPlaceholder() + "::text[]"
		return fmt.Sprintf("%s %s %s", lhsSQL, op, ph), append(lhsParams, formatPGArrayLiteralWithBase(strElems, nil)), nil
	}
	return l
}

// NewHStoreKeyTransform constructs an HStore key extraction transform ((lhs -> $1)).
func NewHStoreKeyTransform(key string, lhs Expression) *Transform {
	return &Transform{
		BaseExpression: BaseExpression{OutputField: NewTextField("")},
		LookupName:     key,
		Lhs:            lhs,
		CustomSQL: func(t *Transform, compiler *SQLCompiler, b backend.Backend) (string, []any, error) {
			lhsSQL, params, err := compiler.Compile(t.Lhs)
			if err != nil {
				return "", nil, err
			}
			ph := compiler.NextPlaceholder()
			return fmt.Sprintf("(%s -> %s)", lhsSQL, ph), append(params, key), nil
		},
	}
}

// NewHStoreKeysTransform constructs an HStore akeys(lhs) transform.
func NewHStoreKeysTransform(lhs Expression) *Transform {
	return &Transform{
		BaseExpression: BaseExpression{OutputField: NewArrayField("", NewTextField(""))},
		LookupName:     "keys",
		Lhs:            lhs,
		CustomSQL: func(t *Transform, compiler *SQLCompiler, b backend.Backend) (string, []any, error) {
			lhsSQL, params, err := compiler.Compile(t.Lhs)
			if err != nil {
				return "", nil, err
			}
			return fmt.Sprintf("akeys(%s)", lhsSQL), params, nil
		},
	}
}

// NewHStoreValuesTransform constructs an HStore avals(lhs) transform.
func NewHStoreValuesTransform(lhs Expression) *Transform {
	return &Transform{
		BaseExpression: BaseExpression{OutputField: NewArrayField("", NewTextField(""))},
		LookupName:     "values",
		Lhs:            lhs,
		CustomSQL: func(t *Transform, compiler *SQLCompiler, b backend.Backend) (string, []any, error) {
			lhsSQL, params, err := compiler.Compile(t.Lhs)
			if err != nil {
				return "", nil, err
			}
			return fmt.Sprintf("avals(%s)", lhsSQL), params, nil
		},
	}
}

// --- RangeField Lookups & Transforms ---

func isRangeRHSValue(v any) bool {
	switch v.(type) {
	case RangeValue, *RangeValue, [2]any:
		return true
	}
	rv := reflect.ValueOf(v)
	if v != nil && (rv.Kind() == reflect.Slice || rv.Kind() == reflect.Array) && rv.Type().Elem().Kind() != reflect.Uint8 {
		return true
	}
	return false
}

func newRangeContainsLookup(lhs Expression, rhs any) Lookup {
	l := newBuiltinLookup("contains", lhs, rhs)
	l.CustomSQL = func(bl *BuiltinLookup, compiler *SQLCompiler, b backend.Backend) (string, []any, error) {
		lhsSQL, lhsParams, err := compiler.Compile(bl.Lhs)
		if err != nil {
			return "", nil, err
		}
		var lhsRange *RangeField
		if bl.Lhs != nil {
			if outF, err := bl.Lhs.GetOutputField(); err == nil {
				lhsRange, _ = outF.(*RangeField)
			}
		}
		if bl.RhsIsExpr {
			rhsExpr := bl.Rhs.(Expression)
			rhsSQL, rhsParams, err := compiler.Compile(rhsExpr)
			if err != nil {
				return "", nil, err
			}
			if lhsRange != nil && lhsRange.BaseFieldElem != nil && b != nil && b.Vendor() == "postgresql" {
				rhsOut, _ := rhsExpr.GetOutputField()
				if rhsOut == nil || rhsOut.InternalType() != lhsRange.InternalType() {
					if dt := lhsRange.BaseFieldElem.DBType(b); dt != "" {
						rhsSQL = rhsSQL + "::" + dt
					}
				}
			}
			return fmt.Sprintf("%s @> %s", lhsSQL, rhsSQL), append(lhsParams, rhsParams...), nil
		}
		if isRangeRHSValue(bl.Rhs) {
			rhsVal := bl.Rhs
			castType := "int4range"
			if lhsRange != nil {
				castType = lhsRange.PGType
				prep, err := lhsRange.GetDBPrepValue(rhsVal, b, false)
				if err != nil {
					return "", nil, err
				}
				rhsVal = prep
			}
			ph := compiler.NextPlaceholder() + "::" + castType
			return fmt.Sprintf("%s @> %s", lhsSQL, ph), append(lhsParams, rhsVal), nil
		}
		// Scalar RHS (e.g. ints__contains=8, dates__contains=dt)
		rhsVal := bl.Rhs
		castSuffix := ""
		if lhsRange != nil && lhsRange.BaseFieldElem != nil {
			prep, err := lhsRange.BaseFieldElem.GetDBPrepValue(rhsVal, b, false)
			if err != nil {
				return "", nil, err
			}
			rhsVal = prep
			if b != nil && b.Vendor() == "postgresql" {
				if dt := lhsRange.BaseFieldElem.DBType(b); dt != "" {
					castSuffix = "::" + dt
				}
			}
		}
		ph := compiler.NextPlaceholder() + castSuffix
		return fmt.Sprintf("%s @> %s", lhsSQL, ph), append(lhsParams, rhsVal), nil
	}
	return l
}

func newRangeFuncBoolLookup(lookupName, pgFunc string, lhs Expression, rhs any) Lookup {
	l := newBuiltinLookup(lookupName, lhs, rhs)
	l.CustomSQL = func(bl *BuiltinLookup, compiler *SQLCompiler, b backend.Backend) (string, []any, error) {
		lhsSQL, lhsParams, err := compiler.Compile(bl.Lhs)
		if err != nil {
			return "", nil, err
		}
		if bl.RhsIsExpr {
			rhsSQL, rhsParams, err := compiler.Compile(bl.Rhs.(Expression))
			if err != nil {
				return "", nil, err
			}
			return fmt.Sprintf("%s(%s) = %s", pgFunc, lhsSQL, rhsSQL), append(lhsParams, rhsParams...), nil
		}
		ph := compiler.NextPlaceholder()
		return fmt.Sprintf("%s(%s) = %s", pgFunc, lhsSQL, ph), append(lhsParams, bl.Rhs), nil
	}
	return l
}

func newRangeBoundTransform(lookupName, pgFunc string, lhs Expression, outField Field) *Transform {
	return &Transform{
		BaseExpression: BaseExpression{OutputField: outField},
		LookupName:     lookupName,
		Lhs:            lhs,
		CustomSQL: func(t *Transform, compiler *SQLCompiler, b backend.Backend) (string, []any, error) {
			lhsSQL, params, err := compiler.Compile(t.Lhs)
			if err != nil {
				return "", nil, err
			}
			return fmt.Sprintf("%s(%s)", pgFunc, lhsSQL), params, nil
		},
	}
}

func newScalarRangeContainedByLookup(lhs Expression, rhs any) Lookup {
	l := newBuiltinLookup("contained_by", lhs, rhs)
	l.CustomSQL = func(bl *BuiltinLookup, compiler *SQLCompiler, b backend.Backend) (string, []any, error) {
		lhsSQL, lhsParams, err := compiler.Compile(bl.Lhs)
		if err != nil {
			return "", nil, err
		}
		var lhsOut Field
		if bl.Lhs != nil {
			lhsOut, _ = bl.Lhs.GetOutputField()
		}
		rangeType := "int4range"
		if lhsOut != nil && b != nil && b.Vendor() == "postgresql" {
			switch lhsOut.InternalType() {
			case "SmallIntegerField", "SmallAutoField", "PositiveSmallIntegerField":
				lhsSQL = lhsSQL + "::integer"
				rangeType = "int4range"
			case "IntegerField", "AutoField", "PositiveIntegerField":
				rangeType = "int4range"
			case "BigIntegerField", "BigAutoField", "PositiveBigIntegerField":
				rangeType = "int8range"
			case "FloatField":
				lhsSQL = lhsSQL + "::numeric"
				rangeType = "numrange"
			case "DecimalField":
				rangeType = "numrange"
			case "DateField":
				rangeType = "daterange"
			case "DateTimeField":
				rangeType = "tstzrange"
			}
		}
		if bl.RhsIsExpr {
			rhsSQL, rhsParams, err := compiler.Compile(bl.Rhs.(Expression))
			if err != nil {
				return "", nil, err
			}
			return fmt.Sprintf("%s <@ %s", lhsSQL, rhsSQL), append(lhsParams, rhsParams...), nil
		}
		var rf *RangeField
		switch rangeType {
		case "int4range":
			rf = NewIntegerRangeField("")
		case "int8range":
			rf = NewBigIntegerRangeField("")
		case "numrange":
			rf = NewDecimalRangeField("")
		case "daterange":
			rf = NewDateRangeField("")
		case "tstzrange":
			rf = NewDateTimeRangeField("")
		}
		rhsVal := bl.Rhs
		if rf != nil {
			prep, err := rf.GetDBPrepValue(rhsVal, b, false)
			if err != nil {
				return "", nil, err
			}
			rhsVal = prep
		}
		ph := compiler.NextPlaceholder() + "::" + rangeType
		return fmt.Sprintf("%s <@ %s", lhsSQL, ph), append(lhsParams, rhsVal), nil
	}
	return l
}
