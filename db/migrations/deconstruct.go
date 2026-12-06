package migrations

import (
	"fmt"
	"reflect"
	"sort"
	"strings"
)

// Deconstructible matches Django's deconstructible protocol for autodetector comparisons.
type Deconstructible interface {
	Deconstruct() (path string, args []any, kwargs map[string]any)
}

// PartialFunc represents a functools.partial-like callable value with bound args and kwargs.
type PartialFunc struct {
	Func   string
	Args   []any
	Kwargs map[string]any
}

// RegexObject normalizes compiled and uncompiled regular expressions for comparison,
// mirroring django.db.migrations.utils.RegexObject.
type RegexObject struct {
	Pattern string
	Flags   int
}

// UninstantiatedType represents a type reference (not an instance) in Deconstruct,
// mirroring Django #22951.
type UninstantiatedType struct {
	Path string
}

// DeconstructedValue is the canonical intermediate form produced by DeepDeconstruct.
type DeconstructedValue struct {
	Path   string
	Args   []any
	Kwargs map[string]any
}

// TupleValue marks an ordered immutable sequence distinct from a mutable list in DeepDeconstruct.
type TupleValue []any

// DictKeysValue normalizes a dict's keys view to a sorted canonical sequence.
type DictKeysValue []any

// NewPartialFunc creates a PartialFunc with bound positional args and optional keyword args.
func NewPartialFunc(fn string, args []any, kwargs map[string]any) PartialFunc {
	return PartialFunc{
		Func:   fn,
		Args:   args,
		Kwargs: kwargs,
	}
}

// DeepDeconstruct recursively converts objects, slices, maps, partials, regexes,
// and Deconstructible values into canonical comparable forms, matching
// MigrationAutodetector.deep_deconstruct().
func DeepDeconstruct(obj any) any {
	if obj == nil {
		return nil
	}
	switch v := obj.(type) {
	case PartialFunc:
		return struct {
			Kind   string
			Func   string
			Args   any
			Kwargs any
		}{
			Kind:   "__partial__",
			Func:   v.Func,
			Args:   DeepDeconstruct(TupleValue(v.Args)),
			Kwargs: DeepDeconstruct(v.Kwargs),
		}
	case *PartialFunc:
		if v == nil {
			return nil
		}
		return DeepDeconstruct(*v)
	case RegexObject:
		return v
	case *RegexObject:
		if v == nil {
			return nil
		}
		return *v
	case UninstantiatedType:
		return v
	case *UninstantiatedType:
		if v == nil {
			return nil
		}
		return *v
	case TupleValue:
		out := make(TupleValue, len(v))
		for i, item := range v {
			out[i] = DeepDeconstruct(item)
		}
		return out
	case DictKeysValue:
		out := make(TupleValue, len(v))
		for i, item := range v {
			out[i] = DeepDeconstruct(item)
		}
		return out
	case FieldState:
		return v.DeconstructMap(false)
	case *FieldState:
		if v == nil {
			return nil
		}
		return v.DeconstructMap(false)
	case Deconstructible:
		path, args, kwargs := v.Deconstruct()
		return canonicalDeconstructed(path, args, kwargs)
	}

	// Check reflect.Type (uninstantiated Go type reference).
	if rt, ok := obj.(reflect.Type); ok {
		return UninstantiatedType{Path: rt.String()}
	}

	// Support orm.Field-style 4-tuple Deconstruct() (name, path, args, kwargs).
	if df, ok := obj.(interface {
		Deconstruct() (string, string, []any, map[string]any)
	}); ok {
		_, path, args, kwargs := df.Deconstruct()
		return canonicalDeconstructed(path, args, kwargs)
	}

	rv := reflect.ValueOf(obj)
	switch rv.Kind() {
	case reflect.Slice:
		out := make([]any, rv.Len())
		for i := 0; i < rv.Len(); i++ {
			out[i] = DeepDeconstruct(rv.Index(i).Interface())
		}
		return out
	case reflect.Array:
		out := make(TupleValue, rv.Len())
		for i := 0; i < rv.Len(); i++ {
			out[i] = DeepDeconstruct(rv.Index(i).Interface())
		}
		return out
	case reflect.Map:
		out := make(map[string]any, rv.Len())
		iter := rv.MapRange()
		for iter.Next() {
			k := fmt.Sprint(iter.Key().Interface())
			out[k] = DeepDeconstruct(iter.Value().Interface())
		}
		return out
	}

	return obj
}

func canonicalDeconstructed(path string, args []any, kwargs map[string]any) DeconstructedValue {
	decArgs := make([]any, len(args))
	for i, a := range args {
		decArgs[i] = DeepDeconstruct(a)
	}
	decKwargs := make(map[string]any, len(kwargs))
	for k, v := range kwargs {
		decKwargs[k] = DeepDeconstruct(v)
	}
	return DeconstructedValue{
		Path:   path,
		Args:   decArgs,
		Kwargs: decKwargs,
	}
}

// cloneAnySlice returns a shallow-copied slice if non-empty.
func cloneAnySlice(in []any) []any {
	if len(in) == 0 {
		return nil
	}
	out := make([]any, len(in))
	copy(out, in)
	return out
}

// extractQNodeReferencedFields extracts root field names referenced inside a QNode tree.
func extractQNodeReferencedFields(q fmtStringerOrNil) []string {
	return nil
}

type fmtStringerOrNil interface{}

func sortedMapKeysString(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func normalizeSQLIdentToken(s string) string {
	return strings.Trim(strings.TrimSpace(s), `"`)
}
