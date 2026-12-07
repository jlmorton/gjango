package orm

import (
	"fmt"
	"strings"

	"github.com/jlmorton/gjango/db/dberr"
)

const pgIndexPathPrefix = "django.contrib.postgres.indexes."

func setPostgresIndexOption(idx *IndexDef, key string, val any) {
	if idx.CustomKwargs == nil {
		idx.CustomKwargs = make(map[string]any)
	}
	idx.CustomKwargs[key] = val
}

// WithBloomLength sets the BloomIndex bit signature length (1..4096).
func WithBloomLength(length int) IndexOption {
	return func(i *IndexDef) {
		setPostgresIndexOption(i, "length", length)
	}
}

// WithBloomColumns sets the per-column bit lengths for BloomIndex (1..4095 each).
func WithBloomColumns(cols ...int) IndexOption {
	cp := append([]int(nil), cols...)
	return func(i *IndexDef) {
		setPostgresIndexOption(i, "columns", cp)
	}
}

// WithBloomColumnsValue sets BloomIndex columns from an arbitrary value (allowing validation tests).
func WithBloomColumnsValue(val any) IndexOption {
	return func(i *IndexDef) {
		setPostgresIndexOption(i, "columns", val)
	}
}

// WithBrinAutosummarize sets the BrinIndex autosummarize storage parameter.
func WithBrinAutosummarize(autosummarize bool) IndexOption {
	return func(i *IndexDef) {
		setPostgresIndexOption(i, "autosummarize", autosummarize)
	}
}

// WithBrinPagesPerRange sets the BrinIndex pages_per_range storage parameter (> 0).
func WithBrinPagesPerRange(pages int) IndexOption {
	return func(i *IndexDef) {
		setPostgresIndexOption(i, "pages_per_range", pages)
	}
}

// WithFillfactor sets the fillfactor storage parameter on BTreeIndex, GistIndex, HashIndex, or SpGistIndex.
func WithFillfactor(fillfactor int) IndexOption {
	return func(i *IndexDef) {
		setPostgresIndexOption(i, "fillfactor", fillfactor)
	}
}

// WithDeduplicateItems sets the BTreeIndex deduplicate_items storage parameter.
func WithDeduplicateItems(deduplicate bool) IndexOption {
	return func(i *IndexDef) {
		setPostgresIndexOption(i, "deduplicate_items", deduplicate)
	}
}

// WithGinFastupdate sets the GinIndex fastupdate storage parameter.
func WithGinFastupdate(fastupdate bool) IndexOption {
	return func(i *IndexDef) {
		setPostgresIndexOption(i, "fastupdate", fastupdate)
	}
}

// WithGinPendingListLimit sets the GinIndex gin_pending_list_limit storage parameter (in kB).
func WithGinPendingListLimit(limit int) IndexOption {
	return func(i *IndexDef) {
		setPostgresIndexOption(i, "gin_pending_list_limit", limit)
	}
}

// WithGistBuffering sets the GistIndex buffering storage parameter.
func WithGistBuffering(buffering bool) IndexOption {
	return func(i *IndexDef) {
		setPostgresIndexOption(i, "buffering", buffering)
	}
}

func newPostgresIndex(className, suffix string, fields []string, exprs []Expression, opts ...IndexOption) IndexDef {
	idx := IndexDef{
		Type:       suffix,
		Suffix:     suffix,
		CustomPath: pgIndexPathPrefix + className,
	}
	if len(fields) > 0 {
		idx.Fields = append([]string(nil), fields...)
	}
	if len(exprs) > 0 {
		idx.Expressions = append([]Expression(nil), exprs...)
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&idx)
		}
	}
	applyPostgresIndexWithParams(&idx)
	return idx
}

func applyPostgresIndexWithParams(idx *IndexDef) {
	if idx == nil || len(idx.CustomKwargs) == 0 {
		return
	}
	var with []string
	switch idx.Type {
	case "bloom":
		if v, ok := idx.CustomKwargs["length"]; ok {
			if n, ok := asIntValue(v); ok {
				with = append(with, fmt.Sprintf("length = %d", n))
			}
		}
		if v, ok := idx.CustomKwargs["columns"]; ok {
			if cols, ok := asIntSlice(v); ok {
				for i, c := range cols {
					with = append(with, fmt.Sprintf("col%d = %d", i+1, c))
				}
			}
		}
	case "brin":
		if v, ok := idx.CustomKwargs["autosummarize"]; ok {
			if b, ok := v.(bool); ok {
				with = append(with, fmt.Sprintf("autosummarize = %s", pgOnOff(b)))
			}
		}
		if v, ok := idx.CustomKwargs["pages_per_range"]; ok {
			if n, ok := asIntValue(v); ok {
				with = append(with, fmt.Sprintf("pages_per_range = %d", n))
			}
		}
	case "btree":
		if v, ok := idx.CustomKwargs["fillfactor"]; ok {
			if n, ok := asIntValue(v); ok {
				with = append(with, fmt.Sprintf("fillfactor = %d", n))
			}
		}
		if v, ok := idx.CustomKwargs["deduplicate_items"]; ok {
			if b, ok := v.(bool); ok {
				with = append(with, fmt.Sprintf("deduplicate_items = %s", pgOnOff(b)))
			}
		}
	case "gin":
		if v, ok := idx.CustomKwargs["gin_pending_list_limit"]; ok {
			if n, ok := asIntValue(v); ok {
				with = append(with, fmt.Sprintf("gin_pending_list_limit = %d", n))
			}
		}
		if v, ok := idx.CustomKwargs["fastupdate"]; ok {
			if b, ok := v.(bool); ok {
				with = append(with, fmt.Sprintf("fastupdate = %s", pgOnOff(b)))
			}
		}
	case "gist":
		if v, ok := idx.CustomKwargs["buffering"]; ok {
			if b, ok := v.(bool); ok {
				with = append(with, fmt.Sprintf("buffering = %s", pgOnOff(b)))
			}
		}
		if v, ok := idx.CustomKwargs["fillfactor"]; ok {
			if n, ok := asIntValue(v); ok {
				with = append(with, fmt.Sprintf("fillfactor = %d", n))
			}
		}
	case "hash", "spgist":
		if v, ok := idx.CustomKwargs["fillfactor"]; ok {
			if n, ok := asIntValue(v); ok {
				with = append(with, fmt.Sprintf("fillfactor = %d", n))
			}
		}
	}
	if len(with) > 0 {
		idx.With = append(idx.With, with...)
	}
}

func pgOnOff(b bool) string {
	if b {
		return "on"
	}
	return "off"
}

func asIntValue(v any) (int, bool) {
	switch n := v.(type) {
	case int:
		return n, true
	case int32:
		return int(n), true
	case int64:
		return int(n), true
	default:
		return 0, false
	}
}

func asIntSlice(v any) ([]int, bool) {
	switch s := v.(type) {
	case []int:
		return s, true
	case []any:
		out := make([]int, 0, len(s))
		for _, item := range s {
			n, ok := asIntValue(item)
			if !ok {
				return nil, false
			}
			out = append(out, n)
		}
		return out, true
	default:
		return nil, false
	}
}

// BloomIndex creates a PostgreSQL BLOOM index definition.
func BloomIndex(fields []string, opts ...IndexOption) IndexDef {
	return newPostgresIndex("BloomIndex", "bloom", fields, nil, opts...)
}

// BloomIndexExpr creates an expression-based PostgreSQL BLOOM index definition.
func BloomIndexExpr(name string, exprs []Expression, opts ...IndexOption) IndexDef {
	opts = append([]IndexOption{WithIndexName(name)}, opts...)
	return newPostgresIndex("BloomIndex", "bloom", nil, exprs, opts...)
}

// BrinIndex creates a PostgreSQL BRIN index definition.
func BrinIndex(fields []string, opts ...IndexOption) IndexDef {
	return newPostgresIndex("BrinIndex", "brin", fields, nil, opts...)
}

// BrinIndexExpr creates an expression-based PostgreSQL BRIN index definition.
func BrinIndexExpr(name string, exprs []Expression, opts ...IndexOption) IndexDef {
	opts = append([]IndexOption{WithIndexName(name)}, opts...)
	return newPostgresIndex("BrinIndex", "brin", nil, exprs, opts...)
}

// BTreeIndex creates a PostgreSQL B-tree index definition.
func BTreeIndex(fields []string, opts ...IndexOption) IndexDef {
	return newPostgresIndex("BTreeIndex", "btree", fields, nil, opts...)
}

// BTreeIndexExpr creates an expression-based PostgreSQL B-tree index definition.
func BTreeIndexExpr(name string, exprs []Expression, opts ...IndexOption) IndexDef {
	opts = append([]IndexOption{WithIndexName(name)}, opts...)
	return newPostgresIndex("BTreeIndex", "btree", nil, exprs, opts...)
}

// GinIndex creates a PostgreSQL GIN index definition.
func GinIndex(fields []string, opts ...IndexOption) IndexDef {
	return newPostgresIndex("GinIndex", "gin", fields, nil, opts...)
}

// GinIndexExpr creates an expression-based PostgreSQL GIN index definition.
func GinIndexExpr(name string, exprs []Expression, opts ...IndexOption) IndexDef {
	opts = append([]IndexOption{WithIndexName(name)}, opts...)
	return newPostgresIndex("GinIndex", "gin", nil, exprs, opts...)
}

// GistIndex creates a PostgreSQL GiST index definition.
func GistIndex(fields []string, opts ...IndexOption) IndexDef {
	return newPostgresIndex("GistIndex", "gist", fields, nil, opts...)
}

// GistIndexExpr creates an expression-based PostgreSQL GiST index definition.
func GistIndexExpr(name string, exprs []Expression, opts ...IndexOption) IndexDef {
	opts = append([]IndexOption{WithIndexName(name)}, opts...)
	return newPostgresIndex("GistIndex", "gist", nil, exprs, opts...)
}

// HashIndex creates a PostgreSQL HASH index definition.
func HashIndex(fields []string, opts ...IndexOption) IndexDef {
	return newPostgresIndex("HashIndex", "hash", fields, nil, opts...)
}

// HashIndexExpr creates an expression-based PostgreSQL HASH index definition.
func HashIndexExpr(name string, exprs []Expression, opts ...IndexOption) IndexDef {
	opts = append([]IndexOption{WithIndexName(name)}, opts...)
	return newPostgresIndex("HashIndex", "hash", nil, exprs, opts...)
}

// SpGistIndex creates a PostgreSQL SP-GiST index definition.
func SpGistIndex(fields []string, opts ...IndexOption) IndexDef {
	return newPostgresIndex("SpGistIndex", "spgist", fields, nil, opts...)
}

// SpGistIndexExpr creates an expression-based PostgreSQL SP-GiST index definition.
func SpGistIndexExpr(name string, exprs []Expression, opts ...IndexOption) IndexDef {
	opts = append([]IndexOption{WithIndexName(name)}, opts...)
	return newPostgresIndex("SpGistIndex", "spgist", nil, exprs, opts...)
}

// ValidatePostgresIndex validates PostgreSQL-specific index invariants matching Django's PostgresIndex subclasses.
func ValidatePostgresIndex(idx IndexDef) error {
	if !strings.HasPrefix(idx.CustomPath, pgIndexPathPrefix) && idx.Type == "" {
		return nil
	}
	className := strings.TrimPrefix(idx.CustomPath, pgIndexPathPrefix)
	if className == "" {
		className = idx.Type
	}
	switch strings.ToLower(className) {
	case "bloomindex", "bloom":
		if len(idx.Fields) > 32 {
			return dberr.NewFieldError("Bloom indexes support a maximum of 32 fields.", nil)
		}
		if v, ok := idx.CustomKwargs["columns"]; ok && v != nil {
			cols, ok := asIntSlice(v)
			if !ok {
				return dberr.NewFieldError("BloomIndex.columns must be a list or tuple.", nil)
			}
			if len(cols) > len(idx.Fields) {
				return dberr.NewFieldError("BloomIndex.columns cannot have more values than fields.", nil)
			}
			for _, col := range cols {
				if col <= 0 || col > 4095 {
					return dberr.NewFieldError("BloomIndex.columns must contain integers from 1 to 4095.", nil)
				}
			}
		}
		if v, ok := idx.CustomKwargs["length"]; ok && v != nil {
			n, ok := asIntValue(v)
			if !ok || n <= 0 || n > 4096 {
				return dberr.NewFieldError("BloomIndex.length must be None or an integer from 1 to 4096.", nil)
			}
		}
	case "brinindex", "brin":
		if v, ok := idx.CustomKwargs["pages_per_range"]; ok && v != nil {
			n, ok := asIntValue(v)
			if !ok || n <= 0 {
				return dberr.NewFieldError("pages_per_range must be None or a positive integer", nil)
			}
		}
	}
	return nil
}

// WithConstraintIndexType sets the index access method (e.g. "GIST" or "SPGIST") on an ExclusionConstraint.
func WithConstraintIndexType(indexType string) ConstraintOption {
	return func(c *ConstraintDef) {
		c.IndexType = indexType
	}
}
