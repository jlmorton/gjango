package orm

import (
	"context"
	"errors"
	"fmt"
	"iter"
	"reflect"
	"sort"
	"strings"
	"time"

	"github.com/jlmorton/gjango/db/backend"
	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/db/dberr"
	"github.com/jlmorton/gjango/db/types"
)

const maxGetResults = 21

// AnyQuerySet is the non-generic interface implemented by every QuerySet[T] so
// Prefetch, subqueries, and related managers can operate uniformly across model types.
type AnyQuerySet interface {
	ModelMeta() *ModelMeta
	RawQuery() *Query
	DB() *conn.DB
	PrefetchLookups() []*PrefetchSpec
	CloneAny() AnyQuerySet
	FetchModels(ctx context.Context) ([]Model, error)
	FilterAny(args ...any) AnyQuerySet
	OrderByAny(fields ...any) AnyQuerySet
	UsingAny(aliasOrDB any) AnyQuerySet
	toModelQS() *QuerySet[Model]
}

// PrefetchSpec describes a prefetch_related lookup (with optional custom QuerySet and ToAttr).
type PrefetchSpec struct {
	PrefetchThrough string
	PrefetchTo      string
	Queryset        AnyQuerySet
	Querysets       []AnyQuerySet
	ToAttr          string
	Err             error
}

// Equal reports whether p and other represent the same PrefetchSpec.
func (p *PrefetchSpec) Equal(other *PrefetchSpec) bool {
	if p == nil || other == nil {
		return p == other
	}
	return p.PrefetchThrough == other.PrefetchThrough &&
		p.PrefetchTo == other.PrefetchTo &&
		p.ToAttr == other.ToAttr
}

// WithToAttr stores prefetched results in ToAttr (via ModelState.SetPrefetched / SetCachedField)
// instead of the default relation cache name.
func (p *PrefetchSpec) WithToAttr(toAttr string) *PrefetchSpec {
	if p == nil {
		return nil
	}
	cp := *p
	cp.ToAttr = toAttr
	if toAttr != "" {
		parts := strings.Split(cp.PrefetchThrough, LookupSep)
		parts[len(parts)-1] = toAttr
		cp.PrefetchTo = strings.Join(parts, LookupSep)
	}
	return &cp
}

func (p *PrefetchSpec) clone() *PrefetchSpec {
	if p == nil {
		return nil
	}
	cp := *p
	if p.Queryset != nil {
		cp.Queryset = p.Queryset.CloneAny()
	}
	if len(p.Querysets) > 0 {
		cp.Querysets = make([]AnyQuerySet, len(p.Querysets))
		for i, qs := range p.Querysets {
			if qs != nil {
				cp.Querysets[i] = qs.CloneAny()
			}
		}
	}
	return &cp
}

// prefetchRunner is initialized by prefetch.go to avoid circular dependencies across commits.
var prefetchRunner = func(ctx context.Context, db *conn.DB, instances []Model, lookups ...any) error {
	return nil
}

// QuerySetOption configures a QuerySet at construction time.
type QuerySetOption[T Model] func(*QuerySet[T])

// WithQuerySetConnections attaches a *conn.Connections registry for Using(alias) lookups.
func WithQuerySetConnections[T Model](conns *conn.Connections) QuerySetOption[T] {
	return func(qs *QuerySet[T]) {
		qs.conns = conns
	}
}

// WithQuery initializes a QuerySet with an existing *Query.
func WithQuery[T Model](q *Query) QuerySetOption[T] {
	return func(qs *QuerySet[T]) {
		if q != nil {
			qs.query = q.Clone()
		}
	}
}

// GetOrCreateOption configures GetOrCreate and UpdateOrCreate.
type GetOrCreateOption func(*getOrCreateConfig)

type getOrCreateConfig struct {
	defaults          KV
	defaultsFn        func() KV
	createDefaults    KV
	hasCreateDefaults bool
	throughDefaults   KV
}

// WithDefaults specifies field values used when creating (in GetOrCreate) or updating (in UpdateOrCreate).
func WithDefaults(defaults KV) GetOrCreateOption {
	return func(c *getOrCreateConfig) {
		c.defaults = defaults
	}
}

// WithLazyDefaults specifies a lazy factory for defaults evaluated only when needed.
func WithLazyDefaults(fn func() KV) GetOrCreateOption {
	return func(c *getOrCreateConfig) {
		c.defaultsFn = fn
	}
}

// WithCreateDefaults specifies field values used only when creating a new row in UpdateOrCreate.
func WithCreateDefaults(defaults KV) GetOrCreateOption {
	return func(c *getOrCreateConfig) {
		c.createDefaults = defaults
		c.hasCreateDefaults = true
	}
}

// WithThroughDefaults specifies extra column values for the M2M through table during Add/Set/Create/GetOrCreate/UpdateOrCreate.
func WithThroughDefaults(defaults KV) GetOrCreateOption {
	return func(c *getOrCreateConfig) {
		c.throughDefaults = defaults
	}
}

// BulkCreateOption configures QuerySet.BulkCreate.
type BulkCreateOption func(*bulkCreateConfig)

type bulkCreateConfig struct {
	batchSize       int
	ignoreConflicts bool
	updateConflicts bool
	updateFields    []string
	uniqueFields    []string
}

// WithBatchSize sets the maximum number of rows inserted per SQL statement.
func WithBatchSize(n int) BulkCreateOption {
	return func(c *bulkCreateConfig) {
		c.batchSize = n
	}
}

// WithIgnoreConflicts enables ON CONFLICT DO NOTHING / INSERT IGNORE.
func WithIgnoreConflicts() BulkCreateOption {
	return func(c *bulkCreateConfig) {
		c.ignoreConflicts = true
	}
}

// WithUpdateConflicts enables ON CONFLICT (...) DO UPDATE SET ... upsert behavior.
func WithUpdateConflicts(updateFields []string, uniqueFields ...string) BulkCreateOption {
	return func(c *bulkCreateConfig) {
		c.updateConflicts = true
		c.updateFields = append([]string(nil), updateFields...)
		c.uniqueFields = append([]string(nil), uniqueFields...)
	}
}

// ForUpdateOption configures SelectForUpdate.
type ForUpdateOption func(*forUpdateConfig)

type forUpdateConfig struct {
	nowait     bool
	skipLocked bool
	of         []string
	noKey      bool
}

// WithNowait sets FOR UPDATE NOWAIT.
func WithNowait() ForUpdateOption {
	return func(c *forUpdateConfig) { c.nowait = true }
}

// WithSkipLocked sets FOR UPDATE SKIP LOCKED.
func WithSkipLocked() ForUpdateOption {
	return func(c *forUpdateConfig) { c.skipLocked = true }
}

// WithOf restricts FOR UPDATE to specific table/relation names.
func WithOf(tables ...string) ForUpdateOption {
	return func(c *forUpdateConfig) { c.of = append(c.of, tables...) }
}

// WithNoKey uses FOR NO KEY UPDATE when supported by the backend.
func WithNoKey() ForUpdateOption {
	return func(c *forUpdateConfig) { c.noKey = true }
}

// ExplainOption configures QuerySet.Explain.
type ExplainOption func(*explainConfig)

type explainConfig struct {
	format  string
	analyze bool
	verbose bool
	options map[string]any
}

// WithExplainFormat specifies the EXPLAIN output format (e.g. "JSON", "TEXT").
func WithExplainFormat(format string) ExplainOption {
	return func(c *explainConfig) { c.format = format }
}

// WithExplainAnalyze enables EXPLAIN ANALYZE where supported.
func WithExplainAnalyze() ExplainOption {
	return func(c *explainConfig) { c.analyze = true }
}

// WithExplainOptions passes backend-specific EXPLAIN options (e.g. COSTS, BUFFERS, TIMING).
func WithExplainOptions(opts map[string]any) ExplainOption {
	return func(c *explainConfig) {
		if len(opts) == 0 {
			return
		}
		if c.options == nil {
			c.options = make(map[string]any, len(opts))
		}
		for k, v := range opts {
			c.options[k] = v
		}
	}
}

// QuerySet is a lazy, immutable, typed database query builder modeled on Django 5.2's QuerySet.
type QuerySet[T Model] struct {
	meta                *ModelMeta
	db                  *conn.DB
	conns               *conn.Connections
	usingAlias          string
	query               *Query
	resultCache         []T
	hasResultCache      bool
	fromPrefetch        bool
	prefetchLookups     []*PrefetchSpec
	prefetchDone        bool
	knownRelatedObjects map[Field]map[any]Model
	stickyFilter        bool
	forWrite            bool
	hintInstance        Model
	err                 error
}

// NewQuerySet constructs a new QuerySet rooted at meta using db.
func NewQuerySet[T Model](db *conn.DB, meta *ModelMeta, opts ...QuerySetOption[T]) *QuerySet[T] {
	q := NewQuery(meta)
	q.DB = db
	qs := &QuerySet[T]{
		meta:  meta,
		db:    db,
		query: q,
	}
	if db != nil {
		qs.conns = db.Connections()
	}
	for _, opt := range opts {
		if opt != nil {
			opt(qs)
		}
	}
	return qs
}

func (qs *QuerySet[T]) nextIsSticky() *QuerySet[T] {
	qs.stickyFilter = true
	return qs
}

func (qs *QuerySet[T]) clone() *QuerySet[T] {
	if qs == nil {
		return &QuerySet[T]{}
	}
	q := qs.query.Chain()
	if qs.stickyFilter && q != nil {
		q.FilterIsSticky = true
	}
	cp := &QuerySet[T]{
		meta:         qs.meta,
		db:           qs.db,
		conns:        qs.conns,
		usingAlias:   qs.usingAlias,
		query:        q,
		forWrite:     qs.forWrite,
		hintInstance: qs.hintInstance,
		err:          qs.err,
	}
	if len(qs.prefetchLookups) > 0 {
		cp.prefetchLookups = make([]*PrefetchSpec, len(qs.prefetchLookups))
		for i, p := range qs.prefetchLookups {
			cp.prefetchLookups[i] = p.clone()
		}
	}
	if len(qs.knownRelatedObjects) > 0 {
		cp.knownRelatedObjects = make(map[Field]map[any]Model, len(qs.knownRelatedObjects))
		for k, v := range qs.knownRelatedObjects {
			sub := make(map[any]Model, len(v))
			for pk, m := range v {
				sub[pk] = m
			}
			cp.knownRelatedObjects[k] = sub
		}
	}
	return cp
}

func (qs *QuerySet[T]) resolveDB() (*conn.DB, error) {
	return qs.resolveDBFor(qs.forWrite)
}

func (qs *QuerySet[T]) resolveWriteDB() (*conn.DB, error) {
	return qs.resolveDBFor(true)
}

func (qs *QuerySet[T]) resolveDBFor(isWrite bool) (*conn.DB, error) {
	if qs.err != nil {
		return nil, qs.err
	}
	return resolveRoutedDB(qs.db, qs.conns, qs.usingAlias, qs.meta, isWrite, qs.hintInstance)
}

// DBAlias returns the effective database alias for this QuerySet (consulting routers when unset).
func (qs *QuerySet[T]) DBAlias() (string, error) {
	if qs.usingAlias != "" {
		return qs.usingAlias, nil
	}
	var hints map[string]any
	if qs.hintInstance != nil && !isNilModel(qs.hintInstance) {
		hints = map[string]any{HintInstance: qs.hintInstance}
	}
	if qs.forWrite {
		return DefaultRouter().DBForWrite(qs.meta, hints)
	}
	return DefaultRouter().DBForRead(qs.meta, hints)
}

func (qs *QuerySet[T]) ModelMeta() *ModelMeta        { return qs.meta }
func (qs *QuerySet[T]) RawQuery() *Query             { return qs.query }
func (qs *QuerySet[T]) DB() *conn.DB                 { db, _ := qs.resolveDB(); return db }
func (qs *QuerySet[T]) Err() error                   { return qs.err }
func (qs *QuerySet[T]) HasResultCache() bool         { return qs != nil && qs.hasResultCache }
func (qs *QuerySet[T]) Ordered() bool                { return qs != nil && qs.query != nil && qs.query.HasOrdering() }
func (qs *QuerySet[T]) PrefetchLookups() []*PrefetchSpec { return qs.prefetchLookups }
func (qs *QuerySet[T]) CloneAny() AnyQuerySet        { return qs.clone() }
func (qs *QuerySet[T]) FilterAny(args ...any) AnyQuerySet {
	return qs.Filter(args...)
}
func (qs *QuerySet[T]) OrderByAny(fields ...any) AnyQuerySet {
	return qs.OrderBy(fields...)
}
func (qs *QuerySet[T]) UsingAny(aliasOrDB any) AnyQuerySet {
	switch v := aliasOrDB.(type) {
	case string:
		if v == "" {
			return qs.clone()
		}
		return qs.Using(v)
	case *conn.DB:
		return qs.UsingDB(v)
	default:
		return qs.clone()
	}
}
func (qs *QuerySet[T]) FetchModels(ctx context.Context) ([]Model, error) {
	items, err := qs.Fetch(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Model, len(items))
	for i, item := range items {
		out[i] = item
	}
	return out, nil
}

// All returns a cloned QuerySet (matching Django's QuerySet.all()).
func (qs *QuerySet[T]) All() *QuerySet[T] {
	cp := qs.clone()
	if qs.fromPrefetch && qs.hasResultCache {
		cp.resultCache = append([]T(nil), qs.resultCache...)
		cp.hasResultCache = true
		cp.fromPrefetch = true
		cp.prefetchDone = qs.prefetchDone
	}
	return cp
}

// None returns an empty QuerySet guaranteed to match 0 rows.
func (qs *QuerySet[T]) None() *QuerySet[T] {
	cp := qs.clone()
	cp.query.SetEmpty()
	return cp
}

func (qs *QuerySet[T]) checkNotCombined(op string) error {
	if qs.query != nil && qs.query.Combinator != "" {
		return dberr.NewNotSupportedError(fmt.Sprintf("Calling QuerySet.%s() after %s() is not supported.", op, qs.query.Combinator), nil)
	}
	return nil
}

func parseFilterArgs(args ...any) (*QNode, error) {
	if len(args) == 0 {
		return nil, nil
	}
	if len(args) == 2 {
		if key, ok := args[0].(string); ok {
			return Q(Predicate{Path: key, Value: args[1]}), nil
		}
	}
	var items []QItem
	for _, arg := range args {
		if arg == nil {
			continue
		}
		qi, ok := arg.(QItem)
		if !ok {
			return nil, dberr.NewFieldError(fmt.Sprintf("filter argument must be QItem (KV, *QNode, Predicate, Expression), got %T", arg), nil)
		}
		items = append(items, qi)
	}
	if len(items) == 0 {
		return nil, nil
	}
	return Q(items...), nil
}

// Filter returns a new QuerySet with the given predicates ANDed onto WHERE.
func (qs *QuerySet[T]) Filter(args ...any) *QuerySet[T] {
	return qs.filterOrExclude(false, args...)
}

// Exclude returns a new QuerySet with NOT(predicates) ANDed onto WHERE.
func (qs *QuerySet[T]) Exclude(args ...any) *QuerySet[T] {
	return qs.filterOrExclude(true, args...)
}

func (qs *QuerySet[T]) filterOrExclude(negate bool, args ...any) *QuerySet[T] {
	cp := qs.clone()
	if cp.err != nil {
		return cp
	}
	op := "filter"
	if negate {
		op = "exclude"
	}
	if err := cp.checkNotCombined(op); err != nil {
		cp.err = err
		return cp
	}
	qNode, err := parseFilterArgs(args...)
	if err != nil {
		cp.err = err
		return cp
	}
	if qNode == nil {
		return cp
	}
	if cp.query.IsSliced() {
		cp.err = dberr.NewFieldError("Cannot filter a query once a slice has been taken.", nil)
		return cp
	}
	if negate {
		qNode = qNode.Not()
	}
	if err := cp.query.AddQ(qNode); err != nil {
		cp.err = err
	}
	return cp
}

// OrderBy returns a new QuerySet with explicit ordering. Passing no arguments clears ordering.
func (qs *QuerySet[T]) OrderBy(fields ...any) *QuerySet[T] {
	cp := qs.clone()
	if cp.err != nil {
		return cp
	}
	if cp.query.IsSliced() {
		cp.err = dberr.NewFieldError("Cannot reorder a query once a slice has been taken.", nil)
		return cp
	}
	cp.query.ClearOrdering(true, len(fields) == 0)
	cp.query.Reversed = false
	if len(fields) > 0 {
		if err := cp.query.AddOrdering(fields...); err != nil {
			cp.err = err
		}
	}
	return cp
}

// Reverse reverses the ordering of the QuerySet.
func (qs *QuerySet[T]) Reverse() *QuerySet[T] {
	cp := qs.clone()
	if cp.err != nil {
		return cp
	}
	if cp.query.IsSliced() {
		cp.err = dberr.NewFieldError("Cannot reverse a query once a slice has been taken.", nil)
		return cp
	}
	cp.query.Reversed = !cp.query.Reversed
	return cp
}

// Distinct returns a new QuerySet with SELECT DISTINCT (or DISTINCT ON (fields...)).
func (qs *QuerySet[T]) Distinct(fields ...string) *QuerySet[T] {
	cp := qs.clone()
	if cp.err != nil {
		return cp
	}
	if err := cp.checkNotCombined("distinct"); err != nil {
		cp.err = err
		return cp
	}
	if cp.query.IsSliced() {
		cp.err = dberr.NewFieldError("Cannot create distinct fields once a slice has been taken.", nil)
		return cp
	}
	cp.query.Distinct = true
	cp.query.DistinctFields = append([]string(nil), fields...)
	return cp
}

func validateDeferredFields(meta *ModelMeta, q *Query, fields []string) error {
	if meta == nil {
		return nil
	}
	for _, f := range fields {
		parts := strings.Split(f, LookupSep)
		cur := meta
		for i, p := range parts {
			if p == "pk" {
				if i < len(parts)-1 {
					return dberr.NewFieldDoesNotExistError(cur.ObjectName, f, "", nil)
				}
				break
			}
			if i == 0 && q != nil {
				if fr, ok := q.FilteredRelations[p]; ok {
					relPath, _, _, relRest, rErr := q.NamesToPath(strings.Split(fr.RelationName, LookupSep), cur, true, true)
					if rErr != nil || len(relRest) > 0 || len(relPath) == 0 || relPath[len(relPath)-1].ToOpts == nil {
						return dberr.NewFieldDoesNotExistError(cur.ObjectName, p, "", rErr)
					}
					cur = relPath[len(relPath)-1].ToOpts
					continue
				}
			}
			item, err := cur.GetAnyField(p)
			if err != nil {
				return dberr.NewFieldDoesNotExistError(cur.ObjectName, p, "", err)
			}
			if i < len(parts)-1 {
				if rf, ok := item.(RelatedField); ok && rf.TargetModelMeta() != nil {
					cur = rf.TargetModelMeta()
					continue
				}
				if rr, ok := item.(ReverseRelation); ok && rr.RelatedModel() != nil {
					cur = rr.RelatedModel()
					continue
				}
				return dberr.NewFieldDoesNotExistError(cur.ObjectName, p, "", nil)
			}
		}
	}
	return nil
}

// Only restricts loaded concrete fields to the specified names.
func (qs *QuerySet[T]) Only(fields ...string) *QuerySet[T] {
	cp := qs.clone()
	if cp.err != nil {
		return cp
	}
	if err := cp.checkNotCombined("only"); err != nil {
		cp.err = err
		return cp
	}
	if len(fields) == 0 {
		cp.err = dberr.NewFieldError("only() requires at least one field name", nil)
		return cp
	}
	for _, f := range fields {
		head := strings.SplitN(f, LookupSep, 2)[0]
		if _, ok := cp.query.FilteredRelations[head]; ok {
			cp.err = dberr.NewFieldError("only() is not supported with FilteredRelation.", nil)
			return cp
		}
	}
	if err := validateDeferredFields(cp.meta, cp.query, fields); err != nil {
		cp.err = err
		return cp
	}
	cp.query.AddDeferredLoading(fields, false)
	return cp
}

// Defer defers loading of the specified fields. Calling Defer() with no arguments clears deferrals.
func (qs *QuerySet[T]) Defer(fields ...string) *QuerySet[T] {
	cp := qs.clone()
	if cp.err != nil {
		return cp
	}
	if err := cp.checkNotCombined("defer"); err != nil {
		cp.err = err
		return cp
	}
	if len(fields) == 0 {
		cp.query.ClearDeferredLoading()
		return cp
	}
	if err := validateDeferredFields(cp.meta, cp.query, fields); err != nil {
		cp.err = err
		return cp
	}
	cp.query.AddDeferredLoading(fields, true)
	return cp
}

// SelectRelated eagerly joins the specified ForeignKey / OneToOneField relations (or all if no args).
func (qs *QuerySet[T]) SelectRelated(fields ...string) *QuerySet[T] {
	cp := qs.clone()
	if cp.err != nil {
		return cp
	}
	if err := cp.checkNotCombined("select_related"); err != nil {
		cp.err = err
		return cp
	}
	if cp.query != nil && cp.query.ValuesMode {
		cp.err = dberr.NewFieldError("Cannot call select_related() after .values() or .values_list()", nil)
		return cp
	}
	if len(fields) == 1 && fields[0] == "" {
		cp.query.ClearSelectRelated()
		return cp
	}
	cp.query.AddSelectRelated(fields...)
	return cp
}

// PrefetchRelated registers relation lookups or *PrefetchSpec objects to fetch in batches after evaluation.
func (qs *QuerySet[T]) PrefetchRelated(lookups ...any) *QuerySet[T] {
	cp := qs.clone()
	if cp.err != nil {
		return cp
	}
	if err := cp.checkNotCombined("prefetch_related"); err != nil {
		cp.err = err
		return cp
	}
	if len(lookups) == 1 && lookups[0] == nil {
		cp.prefetchLookups = nil
		return cp
	}
	for _, raw := range lookups {
		var spec *PrefetchSpec
		switch v := raw.(type) {
		case string:
			spec = &PrefetchSpec{PrefetchThrough: v, PrefetchTo: v}
		case *PrefetchSpec:
			if v == nil {
				continue
			}
			if v.Err != nil {
				cp.err = v.Err
				return cp
			}
			spec = v.clone()
		default:
			cp.err = dberr.NewFieldError(fmt.Sprintf("prefetch_related() expects string or *PrefetchSpec, got %T", raw), nil)
			return cp
		}
		head := strings.SplitN(spec.PrefetchTo, LookupSep, 2)[0]
		if _, ok := cp.query.FilteredRelations[head]; ok {
			cp.err = dberr.NewFieldError("prefetch_related() is not supported with FilteredRelation.", nil)
			return cp
		}
		cp.prefetchLookups = append(cp.prefetchLookups, spec)
	}
	return cp
}

// Annotate attaches named Expression annotations (or FilteredRelations) to each result.
func (qs *QuerySet[T]) Annotate(annotations map[string]Expression) *QuerySet[T] {
	return qs.annotate(annotations, true)
}

// AnnotateWithPositional attaches positional expressions (using their DefaultAlias()) and named annotations,
// rejecting collisions between default aliases and named aliases (matching Django QuerySet._annotate).
func (qs *QuerySet[T]) AnnotateWithPositional(positional []Expression, annotations map[string]Expression) *QuerySet[T] {
	merged := make(map[string]Expression, len(positional)+len(annotations))
	for k, v := range annotations {
		merged[k] = v
	}
	for _, expr := range positional {
		if expr == nil {
			continue
		}
		var alias string
		if da, ok := expr.(interface{ DefaultAlias() string }); ok {
			alias = da.DefaultAlias()
		}
		if alias == "" {
			cp := qs.clone()
			cp.err = dberr.NewFieldError("Positional annotation expression has no default alias.", nil)
			return cp
		}
		if _, exists := merged[alias]; exists {
			cp := qs.clone()
			cp.err = dberr.NewFieldError(fmt.Sprintf("The named annotation %q conflicts with the default name for another annotation.", alias), nil)
			return cp
		}
		merged[alias] = expr
	}
	return qs.annotate(merged, true)
}

// Alias attaches named Expression aliases usable in Filter/OrderBy without adding them to SELECT.
func (qs *QuerySet[T]) Alias(aliases map[string]Expression) *QuerySet[T] {
	if err := qs.checkNotCombined("alias"); err != nil {
		cp := qs.clone()
		cp.err = err
		return cp
	}
	return qs.annotate(aliases, false)
}

func (qs *QuerySet[T]) annotate(annotations map[string]Expression, selectCol bool) *QuerySet[T] {
	cp := qs.clone()
	if cp.err != nil {
		return cp
	}
	if err := cp.checkNotCombined("annotate"); err != nil {
		cp.err = err
		return cp
	}
	if len(annotations) == 0 {
		return cp
	}

	fieldNames := make(map[string]struct{})
	if cp.meta != nil {
		if cp.query.ValuesMode && len(cp.query.ValuesSelect) > 0 {
			for _, vs := range cp.query.ValuesSelect {
				fieldNames[vs] = struct{}{}
			}
		} else {
			for _, f := range cp.meta.Fields {
				fieldNames[f.Name()] = struct{}{}
				if f.Attname() != "" {
					fieldNames[f.Attname()] = struct{}{}
				}
			}
			for _, rel := range cp.meta.RelatedObjects {
				if rel != nil && !rel.IsHidden() && rel.AccessorName() != "" {
					fieldNames[rel.AccessorName()] = struct{}{}
				}
			}
			for _, rel := range cp.meta.ReverseManyToMany {
				if rel != nil && !rel.IsHidden() && rel.AccessorName() != "" {
					fieldNames[rel.AccessorName()] = struct{}{}
				}
			}
			for _, rel := range cp.meta.ReverseGenericRelations {
				if rel != nil && rel.GenericRelation != nil && rel.GenericRelation.RelatedQueryName != "" {
					fieldNames[rel.GenericRelation.RelatedQueryName] = struct{}{}
				}
			}
		}
	}

	// Deterministic iteration order
	keys := make([]string, 0, len(annotations))
	for k := range annotations {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	if !selectCol && cp.query.AnnotationMask == nil {
		cp.query.AnnotationMask = make(map[string]bool)
		for _, existing := range cp.query.AnnotationOrder {
			cp.query.AnnotationMask[existing] = true
		}
	}

	// Register FilteredRelations first (in dependency order) so chained FilteredRelations
	// and subsequent annotations in the same call can reference them regardless of key sort order.
	var frKeys []string
	var exprKeys []string
	for _, alias := range keys {
		expr := annotations[alias]
		if expr == nil {
			cp.err = dberr.NewFieldError(fmt.Sprintf("annotation %q expression cannot be nil", alias), nil)
			return cp
		}
		if _, conflict := fieldNames[alias]; conflict {
			cp.err = dberr.NewFieldError(fmt.Sprintf("The annotation %q conflicts with a field on the model.", alias), nil)
			return cp
		}
		if _, ok := any(expr).(*FilteredRelation); ok {
			frKeys = append(frKeys, alias)
			continue
		}
		exprKeys = append(exprKeys, alias)
	}
	for len(frKeys) > 0 {
		var nextFR []string
		progressed := false
		var lastErr error
		for _, alias := range frKeys {
			fr := any(annotations[alias]).(*FilteredRelation)
			if err := cp.query.AddFilteredRelation(fr, alias); err != nil {
				lastErr = err
				nextFR = append(nextFR, alias)
			} else {
				progressed = true
			}
		}
		if !progressed {
			cp.err = lastErr
			return cp
		}
		frKeys = nextFR
	}

	addedAgg := false
	for len(exprKeys) > 0 {
		var nextExprs []string
		progressed := false
		var lastErr error
		for _, alias := range exprKeys {
			expr := annotations[alias]
			if err := cp.query.AddAnnotation(alias, expr); err != nil {
				if errors.Is(err, dberr.ErrFieldDoesNotExist) {
					lastErr = err
					nextExprs = append(nextExprs, alias)
					continue
				}
				cp.err = err
				return cp
			}
			if cp.query.AnnotationMask != nil {
				cp.query.AnnotationMask[alias] = selectCol
			}
			if cp.query.Annotations[alias].ContainsAggregate() {
				addedAgg = true
			}
			progressed = true
		}
		if !progressed {
			cp.err = lastErr
			return cp
		}
		exprKeys = nextExprs
	}
	if addedAgg {
		cp.query.GroupByAll = true
	}
	return cp
}

// Slice applies [start:stop] limits to the query. Pass stop < 0 for an open upper bound.
func (qs *QuerySet[T]) Slice(start, stop int64) *QuerySet[T] {
	cp := qs.clone()
	if cp.err != nil {
		return cp
	}
	if start < 0 || (stop >= 0 && stop < start) {
		if stop >= 0 && stop < start {
			cp.query.SetEmpty()
			return cp
		}
		cp.err = dberr.NewFieldError("Negative indexing is not supported.", nil)
		return cp
	}
	var lowPtr *int64
	if start > 0 {
		l := start
		lowPtr = &l
	}
	if stop >= 0 {
		h := stop
		cp.query.SetLimits(lowPtr, &h)
	} else {
		cp.query.SetLimits(lowPtr, nil)
	}
	return cp
}

// Limit sets a maximum number of rows to return.
func (qs *QuerySet[T]) Limit(n int64) *QuerySet[T] {
	if n < 0 {
		cp := qs.clone()
		cp.err = dberr.NewFieldError("Limit cannot be negative.", nil)
		return cp
	}
	return qs.Slice(0, n)
}

// Offset sets the number of leading rows to skip.
func (qs *QuerySet[T]) Offset(n int64) *QuerySet[T] {
	if n < 0 {
		cp := qs.clone()
		cp.err = dberr.NewFieldError("Offset cannot be negative.", nil)
		return cp
	}
	return qs.Slice(n, -1)
}

// ExtraArgs configures QuerySet.ExtraOpts (matching Django's QuerySet.extra(select=..., where=..., params=..., tables=..., order_by=..., select_params=...)).
type ExtraArgs struct {
	Select       map[string]string
	SelectParams []any
	Where        []string
	Params       []any
	Tables       []string
	OrderBy      []string
}

// ExtraOpts applies full Django extra() clauses to the QuerySet.
func (qs *QuerySet[T]) ExtraOpts(opts ExtraArgs) *QuerySet[T] {
	cp := qs.clone()
	if cp.err != nil {
		return cp
	}
	if err := cp.checkNotCombined("extra"); err != nil {
		cp.err = err
		return cp
	}
	if !cp.query.CanFilter() {
		cp.err = dberr.NewFieldError("Cannot change a query once a slice has been taken.", nil)
		return cp
	}
	if len(opts.Select) > 0 {
		keys := make([]string, 0, len(opts.Select))
		for k := range opts.Select {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		paramIdx := 0
		for _, k := range keys {
			if err := checkAlias(k); err != nil {
				cp.err = err
				return cp
			}
			sqlExpr := opts.Select[k]
			nPh := strings.Count(sqlExpr, "?")
			var itemParams []any
			if nPh > 0 && paramIdx+nPh <= len(opts.SelectParams) {
				itemParams = append([]any(nil), opts.SelectParams[paramIdx:paramIdx+nPh]...)
				paramIdx += nPh
			}
			if _, exists := cp.query.ExtraSelect[k]; !exists {
				cp.query.ExtraSelectOrder = append(cp.query.ExtraSelectOrder, k)
			}
			cp.query.ExtraSelect[k] = ExtraSelectItem{
				SQL:    sqlExpr,
				Params: itemParams,
			}
		}
	}
	if len(opts.Where) > 0 {
		cp.query.Where.Add(&ExtraWhere{
			SQLs:   append([]string(nil), opts.Where...),
			Params: append([]any(nil), opts.Params...),
		}, types.AND)
	}
	for _, tbl := range opts.Tables {
		if tbl != "" && !containsString(cp.query.ExtraTables, tbl) {
			cp.query.ExtraTables = append(cp.query.ExtraTables, tbl)
		}
	}
	if len(opts.OrderBy) > 0 {
		cp.query.ExtraOrderBy = append([]string(nil), opts.OrderBy...)
	}
	return cp
}

// ExtraWithOrderBy adds raw SQL select expressions and extra order_by items (matching Django's QuerySet.extra(select=..., order_by=...)).
func (qs *QuerySet[T]) ExtraWithOrderBy(selectMap map[string]string, orderBy []string, params ...any) *QuerySet[T] {
	return qs.ExtraOpts(ExtraArgs{
		Select:       selectMap,
		SelectParams: params,
		OrderBy:      orderBy,
	})
}

// Extra adds raw SQL select expressions to the QuerySet (matching Django's QuerySet.extra(select=...)).
// For model queries, keys that are valid identifiers are stored on ModelState.Extra; non-identifier keys
// (such as names with dashes) are ignored on model instances but remain selectable via ValuesQuery/ValuesListQuery.
func (qs *QuerySet[T]) Extra(selectMap map[string]string, params ...any) *QuerySet[T] {
	return qs.ExtraOpts(ExtraArgs{
		Select:       selectMap,
		SelectParams: params,
	})
}

// Using selects a database connection alias for execution (looking up via attached Connections if configured).
func (qs *QuerySet[T]) Using(alias string) *QuerySet[T] {
	cp := qs.clone()
	cp.usingAlias = alias
	if cp.query != nil {
		cp.query.UsingAlias = alias
	}
	conns := cp.conns
	if conns == nil && cp.db != nil {
		conns = cp.db.Connections()
		cp.conns = conns
	}
	if conns != nil && alias != "" {
		if db, err := conns.Get(alias); err == nil {
			cp.db = db
			if cp.query != nil {
				cp.query.DB = db
			}
		}
	}
	return cp
}

// UsingDB binds the QuerySet to an explicit *conn.DB connection.
func (qs *QuerySet[T]) UsingDB(db *conn.DB) *QuerySet[T] {
	cp := qs.clone()
	cp.db = db
	if db != nil {
		cp.usingAlias = db.Alias()
		if c := db.Connections(); c != nil {
			cp.conns = c
		}
		if cp.query != nil {
			cp.query.UsingAlias = db.Alias()
			cp.query.DB = db
		}
	} else {
		cp.usingAlias = ""
		if cp.query != nil {
			cp.query.UsingAlias = ""
			cp.query.DB = nil
		}
	}
	return cp
}

// SelectForUpdate enables SELECT ... FOR UPDATE locking.
func (qs *QuerySet[T]) SelectForUpdate(opts ...ForUpdateOption) *QuerySet[T] {
	var cfg forUpdateConfig
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	cp := qs.clone()
	if cfg.nowait && cfg.skipLocked {
		cp.err = dberr.NewFieldError("The nowait option cannot be used with skip_locked.", nil)
		return cp
	}
	cp.forWrite = true
	cp.query.SelectForUpdate = true
	cp.query.ForUpdateNowait = cfg.nowait
	cp.query.ForUpdateSkipLock = cfg.skipLocked
	cp.query.ForUpdateOf = append([]string(nil), cfg.of...)
	cp.query.ForUpdateNoKey = cfg.noKey
	return cp
}

// ComplexFilter adds filterObj (*QNode, KV, Predicate, or Expression) to the QuerySet filters.
func (qs *QuerySet[T]) ComplexFilter(filterObj any) *QuerySet[T] {
	if qs.err != nil {
		return qs.clone()
	}
	if qn, ok := filterObj.(*QNode); ok {
		cp := qs.clone()
		if err := cp.query.AddQ(qn); err != nil {
			cp.err = err
		}
		return cp
	}
	return qs.Filter(filterObj)
}

// And combines two QuerySets with SQL AND (matching Django's qs1 & qs2).
func (qs *QuerySet[T]) And(other *QuerySet[T]) *QuerySet[T] {
	return qs.combineBoolean(types.AND, other)
}

// Or combines two QuerySets with SQL OR (matching Django's qs1 | qs2).
func (qs *QuerySet[T]) Or(other *QuerySet[T]) *QuerySet[T] {
	return qs.combineBoolean(types.OR, other)
}

// Xor combines two QuerySets with SQL XOR (matching Django's qs1 ^ qs2).
func (qs *QuerySet[T]) Xor(other *QuerySet[T]) *QuerySet[T] {
	return qs.combineBoolean(types.XOR, other)
}

func (qs *QuerySet[T]) combineBoolean(connType types.Connector, other *QuerySet[T]) *QuerySet[T] {
	if qs.err != nil {
		return qs.clone()
	}
	if other == nil {
		cp := qs.clone()
		cp.err = dberr.NewFieldError("Cannot combine with nil QuerySet.", nil)
		return cp
	}
	if other.err != nil {
		cp := qs.clone()
		cp.err = other.err
		return cp
	}
	opSym := "|"
	if connType == types.AND {
		opSym = "&"
	} else if connType == types.XOR {
		opSym = "^"
	}
	if (qs.query != nil && qs.query.Combinator != "") || (other.query != nil && other.query.Combinator != "") {
		cp := qs.clone()
		cp.err = dberr.NewNotSupportedError(fmt.Sprintf("Cannot use %s operator with combined queryset.", opSym), nil)
		return cp
	}

	selfEmpty := qs.query != nil && qs.query.IsEmpty()
	otherEmpty := other.query != nil && other.query.IsEmpty()
	if connType == types.AND {
		if otherEmpty {
			return other.clone()
		}
		if selfEmpty {
			return qs.clone()
		}
	} else {
		if selfEmpty {
			return other.clone()
		}
		if otherEmpty {
			return qs.clone()
		}
	}

	left := qs
	right := other
	if connType != types.AND {
		if !left.query.CanFilter() {
			left = NewQuerySet[T](qs.db, qs.meta).Filter(KV{"pk__in": left})
		}
		if !right.query.CanFilter() {
			right = NewQuerySet[T](other.db, other.meta).Filter(KV{"pk__in": right})
		}
	}
	cp := left.clone()
	if err := cp.query.Combine(right.query, connType); err != nil {
		cp.err = err
	}
	if len(right.knownRelatedObjects) > 0 {
		if cp.knownRelatedObjects == nil {
			cp.knownRelatedObjects = make(map[Field]map[any]Model, len(right.knownRelatedObjects))
		}
		for relField, objMap := range right.knownRelatedObjects {
			dst, ok := cp.knownRelatedObjects[relField]
			if !ok {
				dst = make(map[any]Model, len(objMap))
				cp.knownRelatedObjects[relField] = dst
			}
			for k, v := range objMap {
				if _, exists := dst[k]; !exists {
					dst[k] = v
				}
			}
		}
	}
	return cp
}

// Union combines this QuerySet with others using SQL UNION (deduplicated).
func (qs *QuerySet[T]) Union(others ...*QuerySet[T]) *QuerySet[T] {
	return qs.combine("union", false, others...)
}

// UnionAll combines this QuerySet with others using SQL UNION ALL.
func (qs *QuerySet[T]) UnionAll(others ...*QuerySet[T]) *QuerySet[T] {
	return qs.combine("union", true, others...)
}

// Intersection combines this QuerySet with others using SQL INTERSECT.
func (qs *QuerySet[T]) Intersection(others ...*QuerySet[T]) *QuerySet[T] {
	return qs.combine("intersection", false, others...)
}

// Difference returns rows in this QuerySet not present in others using SQL EXCEPT.
func (qs *QuerySet[T]) Difference(others ...*QuerySet[T]) *QuerySet[T] {
	return qs.combine("difference", false, others...)
}

func (qs *QuerySet[T]) combine(combinator string, all bool, others ...*QuerySet[T]) *QuerySet[T] {
	if combinator == "union" {
		if qs.query != nil && qs.query.IsEmpty() {
			var nonEmpty []*QuerySet[T]
			for _, o := range others {
				if o != nil && (o.query == nil || !o.query.IsEmpty()) {
					nonEmpty = append(nonEmpty, o)
				}
			}
			if len(nonEmpty) == 0 {
				return qs.clone()
			}
			if len(nonEmpty) == 1 {
				return nonEmpty[0].clone()
			}
			return nonEmpty[0].combine(combinator, all, nonEmpty[1:]...)
		}
		if len(others) == 0 {
			return qs.clone()
		}
	} else if combinator == "intersection" {
		if qs.query != nil && qs.query.IsEmpty() {
			return qs.clone()
		}
		for _, o := range others {
			if o != nil && o.query != nil && o.query.IsEmpty() {
				return o.clone()
			}
		}
	} else if combinator == "difference" {
		if qs.query != nil && qs.query.IsEmpty() {
			return qs.clone()
		}
	}

	cp := qs.clone()
	if cp.err != nil {
		return cp
	}
	cp.query.ClearOrdering(true, false)
	cp.query.ClearLimits()
	cp.query.CombinedQueries = []*Query{qs.query.Clone()}
	for _, o := range others {
		if o == nil {
			continue
		}
		if o.err != nil {
			cp.err = o.err
			return cp
		}
		cp.query.CombinedQueries = append(cp.query.CombinedQueries, o.query.Clone())
	}
	cp.query.Combinator = combinator
	cp.query.CombinatorAll = all
	return cp
}

// Fetch executes the query (and any PrefetchRelated lookups) and returns all matching model instances.
func (qs *QuerySet[T]) Fetch(ctx context.Context) ([]T, error) {
	if qs.err != nil {
		return nil, qs.err
	}
	if qs.hasResultCache {
		if len(qs.prefetchLookups) > 0 && !qs.prefetchDone {
			db, err := qs.resolveDB()
			if err != nil {
				return nil, err
			}
			models := make([]Model, len(qs.resultCache))
			for i, item := range qs.resultCache {
				models[i] = item
			}
			lookups := make([]any, len(qs.prefetchLookups))
			for i, p := range qs.prefetchLookups {
				lookups[i] = p
			}
			if err := prefetchRunner(ctx, db, models, lookups...); err != nil {
				return nil, err
			}
		}
		return append([]T(nil), qs.resultCache...), nil
	}

	db, err := qs.resolveDB()
	if err != nil {
		return nil, err
	}
	if err := checkSelectForUpdateTx(ctx, db, qs.query); err != nil {
		return nil, err
	}
	models, extraRows, err := materializeQueryModels(ctx, db, qs.query)
	if err != nil {
		return nil, err
	}

	if len(extraRows) > 0 {
		for i, m := range models {
			if i >= len(extraRows) {
				break
			}
			for k, v := range extraRows[i] {
				if k != "_prefetch_related_val" && isValidExtraIdent(k) {
					m.State().SetExtra(k, v)
				}
			}
		}
	}

	if len(qs.knownRelatedObjects) > 0 && len(models) > 0 {
		for _, m := range models {
			for relField, objMap := range qs.knownRelatedObjects {
				if _, cached := m.State().GetCachedField(relField.Name()); cached {
					continue
				}
				if fo, isFO := relField.(*ForeignObject); isFO {
					pairs := fo.RelatedFields()
					localFields := make([]Field, len(pairs))
					for i, p := range pairs {
						localFields[i] = p[0]
					}
					if _, key, ok := extractTupleFields(m, localFields); ok {
						if relObj, exists := objMap[key]; exists {
							m.State().SetCachedField(fo.Name(), relObj)
						}
					}
					continue
				}
				if len(objMap) == 1 && m.State().IsDeferred(relField.Attname()) {
					for _, relObj := range objMap {
						if relObj != nil {
							toVal := relObj.PK()
							if fk, isFK := asFK(relField); isFK && fk.ToField != "" {
								if fv, fErr := relObj.GetFieldValue(fk.ToField); fErr == nil {
									toVal = fv
								}
							}
							if sErr := m.SetFieldValue(relField.Attname(), toVal); sErr == nil {
								m.State().ClearDeferred(relField.Attname(), relField.Name())
								m.State().SetCachedField(relField.Name(), relObj)
							}
						}
					}
					continue
				}
				val, err := m.GetFieldValue(relField.Attname())
				if err != nil || val == nil {
					continue
				}
				if relObj, ok := objMap[normalizePKForCompare(val)]; ok {
					m.State().SetCachedField(relField.Name(), relObj)
				}
			}
		}
	}

	if len(qs.prefetchLookups) > 0 && len(models) > 0 {
		lookups := make([]any, len(qs.prefetchLookups))
		for i, p := range qs.prefetchLookups {
			lookups[i] = p
		}
		if err := prefetchRunner(ctx, db, models, lookups...); err != nil {
			return nil, err
		}
	}

	out := make([]T, len(models))
	for i, m := range models {
		typed, err := castModel[T](m)
		if err != nil {
			return nil, err
		}
		out[i] = typed
	}
	qs.resultCache = append([]T(nil), out...)
	qs.hasResultCache = true
	if len(qs.prefetchLookups) > 0 {
		qs.prefetchDone = true
	}
	return out, nil
}

// List is an alias for Fetch.
func (qs *QuerySet[T]) List(ctx context.Context) ([]T, error) {
	return qs.Fetch(ctx)
}

// Get executes the query (with optional extra filters) and returns the single matching object,
// or DoesNotExistError / MultipleObjectsReturnedError.
func (qs *QuerySet[T]) Get(ctx context.Context, args ...any) (T, error) {
	var zero T
	if qs.err != nil {
		return zero, qs.err
	}
	if qs.query.Combinator != "" && len(args) > 0 {
		return zero, dberr.NewNotSupportedError(fmt.Sprintf("Calling QuerySet.get(...) with filters after %s() is not supported.", qs.query.Combinator), nil)
	}
	clone := qs.clone()
	if len(args) > 0 {
		clone = clone.Filter(args...)
		if clone.err != nil {
			return zero, clone.err
		}
	}
	if clone.query.CanFilter() && len(clone.query.DistinctFields) == 0 {
		clone.query.ClearOrdering(true, true)
	}
	db, err := clone.resolveDB()
	if err != nil {
		return zero, err
	}
	if clone.usingAlias == "" {
		clone.db = db
		clone.usingAlias = dbAliasOrDefault(db)
	}
	var limit int64
	if !clone.query.SelectForUpdate || (db.Features() != nil && db.Features().SupportsSelectForUpdateWithLimit()) {
		limit = maxGetResults
		clone.query.SetLimits(nil, &limit)
	}

	items, err := clone.Fetch(ctx)
	if err != nil {
		return zero, err
	}
	if len(items) == 1 {
		return items[0], nil
	}
	objName := "Model"
	if qs.meta != nil {
		objName = qs.meta.ObjectName
	}
	if len(items) == 0 {
		return zero, dberr.NewDoesNotExistError(objName, "", nil)
	}
	msg := ""
	if limit > 0 && int64(len(items)) >= limit {
		msg = fmt.Sprintf("get() returned more than one %s -- it returned more than %d!", objName, limit-1)
	}
	return zero, dberr.NewMultipleObjectsReturnedError(objName, len(items), msg, nil)
}

func containsSubqueryExpr(e Expression) bool {
	if e == nil {
		return false
	}
	if _, ok := e.(*Subquery); ok {
		return true
	}
	for _, src := range e.GetSourceExpressions() {
		if containsSubqueryExpr(src) {
			return true
		}
	}
	return false
}

func refNeedsSubquery(e Expression) bool {
	if e == nil {
		return false
	}
	if r, ok := e.(*Ref); ok && r.Source != nil {
		if r.Source.ContainsOverClause() || containsSubqueryExpr(r.Source) {
			return true
		}
	}
	for _, src := range e.GetSourceExpressions() {
		if refNeedsSubquery(src) {
			return true
		}
	}
	return false
}

func hasUnorderedAggregationGrouping(q *Query) bool {
	if q == nil || (!q.GroupByAll && len(q.GroupBy) == 0) {
		return false
	}
	if !q.ValuesMode && len(q.GroupBy) == 0 {
		return false
	}
	meta := q.GetMeta()
	if meta == nil {
		return true
	}
	pkFields := meta.PKFields()
	if len(pkFields) == 0 {
		return true
	}
	grouped := make(map[string]struct{})
	src := q.GroupBy
	if len(src) == 0 {
		src = q.Select
	}
	for _, expr := range src {
		if col, ok := expr.(*Col); ok && col.Target != nil {
			grouped[col.Target.Attname()] = struct{}{}
		}
	}
	for _, pkf := range pkFields {
		if _, ok := grouped[pkf.Attname()]; !ok {
			return true
		}
	}
	return false
}

// First returns the first object matching the QuerySet, or zero T and nil error if empty.
func (qs *QuerySet[T]) First(ctx context.Context) (T, error) {
	var zero T
	if qs.err != nil {
		return zero, qs.err
	}
	if qs.hasResultCache && qs.query.HasOrdering() {
		items, err := qs.Fetch(ctx)
		if err != nil {
			return zero, err
		}
		if len(items) == 0 {
			return zero, nil
		}
		return items[0], nil
	}
	ordered := qs
	if !qs.query.HasOrdering() {
		if hasUnorderedAggregationGrouping(qs.query) {
			return zero, dberr.NewFieldError("Cannot use QuerySet.First() on an unordered queryset performing aggregation. Add an ordering with OrderBy().", nil)
		}
		ordered = qs.OrderBy("pk")
	}
	items, err := ordered.Slice(0, 1).Fetch(ctx)
	if err != nil {
		return zero, err
	}
	if len(items) == 0 {
		return zero, nil
	}
	return items[0], nil
}

// Last returns the last object matching the QuerySet, or zero T and nil error if empty.
func (qs *QuerySet[T]) Last(ctx context.Context) (T, error) {
	var zero T
	if qs.err != nil {
		return zero, qs.err
	}
	var ordered *QuerySet[T]
	if qs.query.HasOrdering() {
		ordered = qs.Reverse()
	} else {
		if hasUnorderedAggregationGrouping(qs.query) {
			return zero, dberr.NewFieldError("Cannot use QuerySet.Last() on an unordered queryset performing aggregation. Add an ordering with OrderBy().", nil)
		}
		ordered = qs.OrderBy("-pk")
	}
	items, err := ordered.Slice(0, 1).Fetch(ctx)
	if err != nil {
		return zero, err
	}
	if len(items) == 0 {
		return zero, nil
	}
	return items[0], nil
}

func (qs *QuerySet[T]) earliest(ctx context.Context, reverse bool, fields ...string) (T, error) {
	var zero T
	if qs.err != nil {
		return zero, qs.err
	}
	if qs.query.IsSliced() {
		return zero, dberr.NewFieldError("Cannot change a query once a slice has been taken.", nil)
	}
	var orderFields []any
	if len(fields) > 0 {
		for _, f := range fields {
			orderFields = append(orderFields, f)
		}
	} else if qs.meta != nil && len(qs.meta.GetLatestBy) > 0 {
		for _, f := range qs.meta.GetLatestBy {
			orderFields = append(orderFields, f)
		}
	} else {
		return zero, dberr.NewFieldError("Earliest() and Latest() require either fields as arguments or GetLatestBy in ModelMeta.", nil)
	}

	cp := qs.clone()
	cp.query.ClearOrdering(true, true)
	if reverse {
		cp.query.Reversed = !cp.query.Reversed
	}
	if err := cp.query.AddOrdering(orderFields...); err != nil {
		return zero, err
	}
	one := int64(1)
	cp.query.SetLimits(nil, &one)
	return cp.Get(ctx)
}

// Earliest returns the earliest object ordered by fields (or Meta.GetLatestBy), returning DoesNotExistError if empty.
func (qs *QuerySet[T]) Earliest(ctx context.Context, fields ...string) (T, error) {
	return qs.earliest(ctx, false, fields...)
}

// Latest returns the latest object ordered by fields (or Meta.GetLatestBy), returning DoesNotExistError if empty.
func (qs *QuerySet[T]) Latest(ctx context.Context, fields ...string) (T, error) {
	return qs.earliest(ctx, true, fields...)
}

// Count returns the number of rows matching the QuerySet via SELECT COUNT(*).
func (qs *QuerySet[T]) Count(ctx context.Context) (int64, error) {
	if qs.err != nil {
		return 0, qs.err
	}
	if qs.hasResultCache {
		return int64(len(qs.resultCache)), nil
	}
	res, err := qs.Aggregate(ctx, map[string]Expression{"__count": Count("*")})
	if err != nil {
		return 0, err
	}
	v := res["__count"]
	if v == nil {
		return 0, nil
	}
	if n, ok := v.(int64); ok {
		return n, nil
	}
	return toInt64Any(v)
}

// Exists reports whether at least one row matches the QuerySet.
func (qs *QuerySet[T]) Exists(ctx context.Context) (bool, error) {
	if qs.err != nil {
		return false, qs.err
	}
	if qs.hasResultCache {
		return len(qs.resultCache) > 0, nil
	}
	db, err := qs.resolveDB()
	if err != nil {
		return false, err
	}
	if err := checkSelectForUpdateTx(ctx, db, qs.query); err != nil {
		return false, err
	}
	return queryExists(ctx, db, qs.query)
}

// Contains reports whether obj is present in the QuerySet.
func (qs *QuerySet[T]) Contains(ctx context.Context, obj Model) (bool, error) {
	if qs.err != nil {
		return false, qs.err
	}
	if err := qs.checkNotCombined("contains"); err != nil {
		return false, err
	}
	if obj == nil || obj.ModelMeta() == nil || qs.meta == nil {
		return false, nil
	}
	if obj.ModelMeta().GetConcreteModel() != qs.meta.GetConcreteModel() {
		return false, nil
	}
	if !isModelPKSet(obj, obj.ModelMeta()) {
		return false, dberr.NewFieldError("QuerySet.Contains() cannot be used on unsaved objects.", nil)
	}
	if qs.hasResultCache {
		for _, item := range qs.resultCache {
			if Equal(item, obj) {
				return true, nil
			}
		}
		return false, nil
	}
	return qs.Filter(KV{"pk": obj.PK()}).Exists(ctx)
}

// Aggregate computes summary aggregates over the QuerySet and returns a map of alias -> value.
func (qs *QuerySet[T]) Aggregate(ctx context.Context, aggs map[string]Expression) (map[string]any, error) {
	if qs.err != nil {
		return nil, qs.err
	}
	if len(aggs) == 0 {
		return map[string]any{}, nil
	}
	if len(qs.query.DistinctFields) > 0 {
		return nil, dberr.NewNotSupportedError("aggregate() + distinct(fields) not implemented.", nil)
	}
	db, err := qs.resolveDB()
	if err != nil {
		return nil, err
	}
	return executeAggregate(ctx, db, qs.query, aggs)
}

func aggEmptyResultSetValue(expr Expression) (any, bool) {
	if expr == nil {
		return nil, false
	}
	switch e := expr.(type) {
	case *Value:
		return e.Val, true
	case *Aggregate:
		if e.HasAggDefault && e.Default != nil {
			return aggEmptyResultSetValue(e.Default)
		}
		if e.Function == "COUNT" || e.Function == "REGR_COUNT" {
			return int64(0), true
		}
		return nil, true
	case *Func:
		if strings.EqualFold(e.Function, "COALESCE") {
			for _, arg := range e.Expressions {
				v, ok := aggEmptyResultSetValue(arg)
				if !ok {
					return nil, false
				}
				if v != nil {
					return v, true
				}
			}
			return nil, true
		}
		return nil, false
	}
	return nil, false
}

func collectReferencedAliases(e Expression, out map[string]struct{}) {
	if e == nil {
		return
	}
	switch v := e.(type) {
	case *Ref:
		if v == nil {
			return
		}
		out[v.Refs] = struct{}{}
		collectReferencedAliases(v.Source, out)
	case *FExpr:
		if v == nil {
			return
		}
		parts := strings.Split(v.Name, LookupSep)
		out[parts[0]] = struct{}{}
		out[v.Name] = struct{}{}
	case *WhereNode:
		if v == nil {
			return
		}
		for _, ch := range v.Children {
			collectReferencedAliases(ch, out)
		}
	case *BuiltinLookup:
		if v == nil {
			return
		}
		collectReferencedAliases(v.Lhs, out)
		if v.RhsIsExpr {
			if re, ok := v.Rhs.(Expression); ok {
				collectReferencedAliases(re, out)
			}
		}
	case *InLookup:
		if v == nil {
			return
		}
		collectReferencedAliases(v.Lhs, out)
		if v.RhsIsExpr {
			if re, ok := v.Rhs.(Expression); ok {
				collectReferencedAliases(re, out)
			}
		}
		if items, ok := sliceToAny(v.Rhs); ok {
			for _, it := range items {
				if ie, ok := it.(Expression); ok {
					collectReferencedAliases(ie, out)
				}
			}
		}
	default:
		rv := reflect.ValueOf(e)
		if rv.Kind() == reflect.Ptr && rv.IsNil() {
			return
		}
		for _, src := range e.GetSourceExpressions() {
			collectReferencedAliases(src, out)
		}
	}
}

func forwardSubqueryCols(expr Expression, inner *Query, colRefs map[string]*Ref) Expression {
	if expr == nil {
		return nil
	}
	switch v := expr.(type) {
	case *Ref, *Subquery, *Exists:
		return expr
	case *Col:
		if v == nil || v.Target == nil {
			return expr
		}
		key := v.Alias + "." + v.Target.Column()
		if ref, ok := colRefs[key]; ok {
			return ref
		}
		colAlias := fmt.Sprintf("__col%d", len(colRefs)+1)
		ref := NewRef(colAlias, v)
		colRefs[key] = ref
		if inner.Annotations == nil {
			inner.Annotations = make(map[string]Expression)
		}
		if _, exists := inner.Annotations[colAlias]; !exists {
			inner.AnnotationOrder = append(inner.AnnotationOrder, colAlias)
		}
		inner.Annotations[colAlias] = v.Clone()
		if inner.AnnotationMask != nil {
			inner.AnnotationMask[colAlias] = true
		}
		return ref
	default:
		cp := expr.Clone()
		srcs := cp.GetSourceExpressions()
		if len(srcs) == 0 {
			return cp
		}
		changed := false
		updated := make([]Expression, len(srcs))
		for i, src := range srcs {
			if src == nil {
				continue
			}
			rep := forwardSubqueryCols(src, inner, colRefs)
			updated[i] = rep
			if rep != src {
				changed = true
			}
		}
		if changed {
			cp.SetSourceExpressions(updated)
		}
		return cp
	}
}

func executeAggregate(ctx context.Context, db *conn.DB, base *Query, aggs map[string]Expression) (map[string]any, error) {
	q := base.Clone()

	keys := make([]string, 0, len(aggs))
	for k := range aggs {
		if err := checkAlias(k); err != nil {
			return nil, err
		}
		keys = append(keys, k)
	}
	sort.Strings(keys)

	resolvedAggs := make(map[string]Expression, len(aggs))
	var deferredKeys []string
	var deferredErrs = make(map[string]error)
	for _, k := range keys {
		expr := aggs[k]
		if expr == nil {
			return nil, dberr.NewFieldError(fmt.Sprintf("aggregate %q expression cannot be nil", k), nil)
		}
		res, err := expr.ResolveExpression(q, true, nil, true, false)
		if err != nil {
			if errors.Is(err, dberr.ErrFieldDoesNotExist) {
				deferredKeys = append(deferredKeys, k)
				deferredErrs[k] = err
				continue
			}
			return nil, err
		}
		if !res.ContainsAggregate() {
			return nil, dberr.NewFieldError(fmt.Sprintf("%s is not an aggregate expression", k), nil)
		}
		resolvedAggs[k] = res
	}

	if len(deferredKeys) > 0 {
		resolveQ := q.Clone()
		for k, r := range resolvedAggs {
			resolveQ.Annotations[k] = r
		}
		for _, k := range deferredKeys {
			expr := aggs[k]
			res, err := expr.ResolveExpression(resolveQ, true, nil, false, false)
			if err != nil {
				return nil, err
			}
			if !res.ContainsAggregate() {
				return nil, dberr.NewFieldError(fmt.Sprintf("%s is not an aggregate expression", k), nil)
			}
			resolvedAggs[k] = res
		}
	}

	if q.IsEmpty() {
		out := make(map[string]any, len(aggs))
		allStatic := true
		for _, k := range keys {
			val, ok := aggEmptyResultSetValue(resolvedAggs[k])
			if !ok {
				allStatic = false
				break
			}
			out[k] = val
		}
		if allStatic {
			return out, nil
		}
		for i, ch := range q.Where.Children {
			if _, ok := ch.(*NothingNode); ok {
				q.Where.Children[i] = NewRawSQL("0 = 1", nil)
			}
		}
	}

	hasExistingAgg := false
	for _, ann := range q.Annotations {
		if ann != nil && ann.ContainsAggregate() {
			hasExistingAgg = true
			break
		}
	}
	_, having, qualify, _ := q.Where.SplitHavingQualify(false, q.GroupByAll || len(q.GroupBy) > 0)
	if having != nil && len(having.Children) > 0 {
		hasExistingAgg = true
	}

	needsSubquery := q.GroupByAll ||
		len(q.GroupBy) > 0 ||
		q.IsSliced() ||
		hasExistingAgg ||
		(qualify != nil && len(qualify.Children) > 0) ||
		q.Distinct ||
		q.Combinator != ""
	if !needsSubquery {
		for _, r := range resolvedAggs {
			if refNeedsSubquery(r) {
				needsSubquery = true
				break
			}
		}
	}

	if needsSubquery {
		inner := q.Clone()
		inner.Subquery = true
		inner.SelectForUpdate = false
		inner.ClearSelectRelated()
		if !inner.IsSliced() && len(inner.DistinctFields) == 0 {
			inner.ClearOrdering(true, true)
		}

		referenced := make(map[string]struct{})
		for _, r := range resolvedAggs {
			collectReferencedAliases(r, referenced)
		}
		collectReferencedAliases(having, referenced)
		collectReferencedAliases(qualify, referenced)
		for _, g := range inner.GroupBy {
			collectReferencedAliases(g, referenced)
		}

		// Prune unreferenced aggregate annotations from the subquery SELECT, and unmask
		// any referenced annotations (including those masked by an earlier ValuesQuery).
		if len(inner.Annotations) > 0 {
			if inner.AnnotationMask == nil {
				inner.AnnotationMask = make(map[string]bool, len(inner.AnnotationOrder))
				for _, ak := range inner.AnnotationOrder {
					inner.AnnotationMask[ak] = true
				}
			}
			for _, ak := range inner.AnnotationOrder {
				if _, isRef := referenced[ak]; isRef {
					inner.AnnotationMask[ak] = true
				} else if inner.Annotations[ak] != nil && inner.Annotations[ak].ContainsAggregate() {
					inner.AnnotationMask[ak] = false
				}
			}
		}

		if !inner.Distinct && inner.Combinator == "" {
			if inner.DefaultCols && hasExistingAgg && inner.Model != nil && inner.Model.PK != nil && len(inner.GroupBy) == 0 {
				inner.GroupBy = []Expression{inner.Model.PK.GetCol(inner.GetInitialAlias())}
				for _, ak := range inner.AnnotationOrder {
					if inner.AnnotationMask == nil || inner.AnnotationMask[ak] {
						ann := inner.Annotations[ak]
						if ann != nil && !ann.ContainsAggregate() {
							inner.GroupBy = append(inner.GroupBy, ann)
						}
					}
				}
			}
			if !inner.ValuesMode && inner.DefaultCols {
				inner.DefaultCols = false
			}
			if !hasExistingAgg && !inner.GroupByAll && len(inner.GroupBy) == 0 && len(inner.Annotations) == 0 && !inner.ValuesMode {
				// Select minimal column (1 or PK) if only COUNT(*) is requested, else default cols.
				onlyCountStar := true
				for _, r := range resolvedAggs {
					agg, ok := r.(*Aggregate)
					if !ok || agg.Function != "COUNT" || len(agg.Expressions) == 0 {
						onlyCountStar = false
						break
					}
					if _, isStar := agg.Expressions[0].(*Star); !isStar {
						onlyCountStar = false
						break
					}
				}
				if onlyCountStar {
					inner.ClearSelectClause()
					inner.AddSelect(NewRawSQL("1", nil, NewIntegerField("")))
				}
			}
		}

		// Forward any un-referenced *Col nodes inside outer aggregates into inner SELECT
		// as __col1, __col2, ... and replace them with Ref("__colN", col) (matching Django get_aggregation).
		colRefs := make(map[string]*Ref)
		for _, k := range keys {
			resolvedAggs[k] = forwardSubqueryCols(resolvedAggs[k], inner, colRefs)
		}
		if len(inner.Select) == 0 && !inner.DefaultCols {
			hasActiveAnn := false
			for _, ak := range inner.AnnotationOrder {
				if inner.AnnotationMask == nil || inner.AnnotationMask[ak] {
					hasActiveAnn = true
					break
				}
			}
			if !hasActiveAnn && inner.Model != nil && inner.Model.PK != nil {
				inner.AddSelect(inner.Model.PK.GetCol(inner.GetInitialAlias()))
			}
		}

		aq := NewAggregateQuery(q.Model, inner)
		for _, k := range keys {
			aq.AnnotationOrder = append(aq.AnnotationOrder, k)
			aq.Annotations[k] = resolvedAggs[k]
		}
		return NewSQLAggregateCompiler(aq, db.Backend()).ExecuteSQL(ctx, db)
	}

	// Direct single-SELECT aggregation (no subquery needed)
	for _, k := range keys {
		res, err := aggs[k].ResolveExpression(q, true, nil, false, false)
		if err != nil {
			// Check deferred pass with sibling aggregates if ResolveExpression failed on q
			resolveQ := q.Clone()
			for okKey, r := range resolvedAggs {
				if okKey != k {
					resolveQ.Annotations[okKey] = r
				}
			}
			if res2, err2 := aggs[k].ResolveExpression(resolveQ, true, nil, false, false); err2 == nil {
				res = res2
			} else {
				return nil, err
			}
		}
		resolvedAggs[k] = res
	}
	q.ClearSelectClause()
	q.ClearOrdering(true, true)
	q.ClearSelectRelated()
	q.IsSummaryOnly = true
	q.GroupBy = nil
	q.GroupByAll = false
	q.Annotations = make(map[string]Expression, len(keys))
	q.AnnotationOrder = nil
	q.AnnotationMask = nil
	for _, k := range keys {
		q.AnnotationOrder = append(q.AnnotationOrder, k)
		q.Annotations[k] = resolvedAggs[k]
	}
	compiler := NewSQLCompiler(q, db.Backend())
	sqlStr, params, err := compiler.AsSQL(false, true)
	if err != nil {
		if err == dberr.ErrEmptyResultSet {
			out := make(map[string]any, len(keys))
			for _, k := range keys {
				if val, ok := aggEmptyResultSetValue(resolvedAggs[k]); ok {
					out[k] = val
				} else {
					out[k] = nil
				}
			}
			return out, nil
		}
		return nil, err
	}
	rows, err := db.QueryContext(ctx, sqlStr, params...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[string]any, len(keys))
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return nil, db.TranslateError(err)
		}
		return out, nil
	}
	vals := make([]any, len(keys))
	ptrs := make([]any, len(keys))
	for i := range vals {
		ptrs[i] = &vals[i]
	}
	if err := rows.Scan(ptrs...); err != nil {
		return nil, db.TranslateError(err)
	}
	for i, k := range keys {
		v := vals[i]
		ann := resolvedAggs[k]
		if v != nil && ann != nil {
			if outF, err := ann.GetOutputField(); err == nil && outF != nil {
				if conv, err := outF.FromDBValue(v, ann, db.Backend()); err == nil {
					v = conv
				}
			}
		}
		out[k] = v
	}
	return out, nil
}

// Values executes the query and returns each row as map[string]any.
func (qs *QuerySet[T]) Values(ctx context.Context, fields ...string) ([]map[string]any, error) {
	return qs.ValuesQuery(fields...).Maps(ctx)
}

// ValuesList executes the query and returns each row as []any.
func (qs *QuerySet[T]) ValuesList(ctx context.Context, fields ...string) ([][]any, error) {
	return qs.ValuesListQuery(fields...).Rows(ctx)
}

// ValuesListFlat executes the query for a single field and returns a flat []any slice.
func (qs *QuerySet[T]) ValuesListFlat(ctx context.Context, field string) ([]any, error) {
	return qs.ValuesListQuery(field).Flat(ctx)
}

// ValuesQueryExpr selects fields and named expressions (matching Django's QuerySet.values(*fields, **expressions)).
func (qs *QuerySet[T]) ValuesQueryExpr(fields []string, exprs map[string]Expression) *ValuesQuerySet {
	cp := qs.clone()
	if cp.err != nil {
		return newValuesQuerySet(cp.toModelQS(), fields...)
	}
	selFields := append([]string(nil), fields...)
	if len(exprs) > 0 {
		keys := make([]string, 0, len(exprs))
		for k := range exprs {
			if err := checkAlias(k); err != nil {
				cp.err = err
				return newValuesQuerySet(cp.toModelQS(), selFields...)
			}
			keys = append(keys, k)
		}
		sort.Strings(keys)
		cp = cp.Annotate(exprs)
		for _, k := range keys {
			if !containsString(selFields, k) {
				selFields = append(selFields, k)
			}
		}
	}
	return newValuesQuerySet(cp.toModelQS(), selFields...)
}

// ValuesListQueryExpr selects fields and/or positional expressions (matching Django's QuerySet.values_list(*fields)).
func (qs *QuerySet[T]) ValuesListQueryExpr(items ...any) *ValuesQuerySet {
	var fields []string
	exprs := make(map[string]Expression)
	for i, it := range items {
		switch v := it.(type) {
		case string:
			fields = append(fields, v)
		case Expression:
			alias := fmt.Sprintf("__expr_%d", i)
			exprs[alias] = v
			fields = append(fields, alias)
		default:
			cp := qs.clone()
			cp.err = dberr.NewFieldError(fmt.Sprintf("values_list() expects string or Expression, got %T", it), nil)
			return newValuesQuerySet(cp.toModelQS())
		}
	}
	cp := qs.clone()
	if len(exprs) > 0 && cp.err == nil {
		cp = cp.Annotate(exprs)
	}
	return newValuesQuerySet(cp.toModelQS(), fields...)
}

// ValuesQuery returns a chainable ValuesQuerySet selecting fields (or all concrete fields if empty).
func (qs *QuerySet[T]) ValuesQuery(fields ...string) *ValuesQuerySet {
	return newValuesQuerySet(qs.clone().toModelQS(), fields...)
}

// ValuesListQuery returns a chainable ValuesQuerySet selecting fields for tuple/flat extraction.
func (qs *QuerySet[T]) ValuesListQuery(fields ...string) *ValuesQuerySet {
	return newValuesQuerySet(qs.clone().toModelQS(), fields...)
}

func (qs *QuerySet[T]) toModelQS() *QuerySet[Model] {
	return &QuerySet[Model]{
		meta:                qs.meta,
		db:                  qs.db,
		conns:               qs.conns,
		usingAlias:          qs.usingAlias,
		hintInstance:        qs.hintInstance,
		query:               qs.query.Clone(),
		forWrite:            qs.forWrite,
		err:                 qs.err,
		prefetchLookups:     qs.prefetchLookups,
		knownRelatedObjects: qs.knownRelatedObjects,
	}
}

func (qs *QuerySet[T]) prepareDatesQuery(field, kind, order string) (*conn.DB, *Query, error) {
	if qs.err != nil {
		return nil, nil, qs.err
	}
	switch kind {
	case "year", "month", "week", "day":
	default:
		return nil, nil, dberr.NewFieldError("'kind' must be one of 'year', 'month', 'week', or 'day'.", nil)
	}
	if order == "" {
		order = "ASC"
	}
	if !strings.EqualFold(order, "ASC") && !strings.EqualFold(order, "DESC") {
		return nil, nil, dberr.NewFieldError("'order' must be either 'ASC' or 'DESC'.", nil)
	}
	db, err := qs.resolveDB()
	if err != nil {
		return nil, nil, err
	}
	dq, err := qs.query.Dates(field, kind, strings.ToUpper(order))
	if err != nil {
		return nil, nil, err
	}
	return db, dq, nil
}

func (qs *QuerySet[T]) prepareDatetimesQuery(field, kind, order string, tz *time.Location) (*conn.DB, *Query, error) {
	if qs.err != nil {
		return nil, nil, qs.err
	}
	switch kind {
	case "year", "month", "week", "day", "hour", "minute", "second":
	default:
		return nil, nil, dberr.NewFieldError("'kind' must be one of 'year', 'month', 'week', 'day', 'hour', 'minute', or 'second'.", nil)
	}
	if order == "" {
		order = "ASC"
	}
	if !strings.EqualFold(order, "ASC") && !strings.EqualFold(order, "DESC") {
		return nil, nil, dberr.NewFieldError("'order' must be either 'ASC' or 'DESC'.", nil)
	}
	db, err := qs.resolveDB()
	if err != nil {
		return nil, nil, err
	}
	dq, err := qs.query.Datetimes(field, kind, strings.ToUpper(order), tz)
	if err != nil {
		return nil, nil, err
	}
	return db, dq, nil
}

// DatesQuery returns a lazy ValuesQuerySet configured to select distinct truncated dates.
func (qs *QuerySet[T]) DatesQuery(field, kind, order string) *ValuesQuerySet {
	db, dq, err := qs.prepareDatesQuery(field, kind, order)
	if err != nil {
		base := qs.clone().toModelQS()
		base.err = err
		return &ValuesQuerySet{base: base, fields: []string{"datefield"}}
	}
	return NewValuesQuerySetFromQuery(db, dq)
}

// DatetimesQuery returns a lazy ValuesQuerySet configured to select distinct truncated datetimes.
func (qs *QuerySet[T]) DatetimesQuery(field, kind, order string, tz *time.Location) *ValuesQuerySet {
	db, dq, err := qs.prepareDatetimesQuery(field, kind, order, tz)
	if err != nil {
		base := qs.clone().toModelQS()
		base.err = err
		return &ValuesQuerySet{base: base, fields: []string{"datefield"}}
	}
	return NewValuesQuerySetFromQuery(db, dq)
}

// Dates returns distinct truncated types.Date values for field, ordered by order ("ASC" or "DESC").
func (qs *QuerySet[T]) Dates(ctx context.Context, field, kind, order string) ([]types.Date, error) {
	var out []types.Date
	for d, err := range qs.DatesIterator(ctx, field, kind, order) {
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	if out == nil {
		out = []types.Date{}
	}
	return out, nil
}

// DatesIterator returns a lazy iter.Seq2[types.Date, error] streaming distinct truncated types.Date values.
func (qs *QuerySet[T]) DatesIterator(ctx context.Context, field, kind, order string) iter.Seq2[types.Date, error] {
	return func(yield func(types.Date, error) bool) {
		var zero types.Date
		db, dq, err := qs.prepareDatesQuery(field, kind, order)
		if err != nil {
			yield(zero, err)
			return
		}
		df := NewDateField("")
		streamSingleColumn(ctx, db, dq, func(raw any) error {
			if raw == nil {
				return nil
			}
			conv, err := df.FromDBValue(raw, nil, db.Backend())
			if err != nil {
				return err
			}
			if d, ok := conv.(types.Date); ok {
				if !yield(d, nil) {
					return errStopIteration
				}
			}
			return nil
		}, func(err error) {
			yield(zero, err)
		})
	}
}

// Datetimes returns distinct truncated time.Time values for field in tz, ordered by order ("ASC" or "DESC").
func (qs *QuerySet[T]) Datetimes(ctx context.Context, field, kind, order string, tz *time.Location) ([]time.Time, error) {
	var out []time.Time
	for dt, err := range qs.DatetimesIterator(ctx, field, kind, order, tz) {
		if err != nil {
			return nil, err
		}
		out = append(out, dt)
	}
	if out == nil {
		out = []time.Time{}
	}
	return out, nil
}

// DatetimesIterator returns a lazy iter.Seq2[time.Time, error] streaming distinct truncated time.Time values.
func (qs *QuerySet[T]) DatetimesIterator(ctx context.Context, field, kind, order string, tz *time.Location) iter.Seq2[time.Time, error] {
	return func(yield func(time.Time, error) bool) {
		var zero time.Time
		db, dq, err := qs.prepareDatetimesQuery(field, kind, order, tz)
		if err != nil {
			yield(zero, err)
			return
		}
		dtf := NewDateTimeField("")
		cfg := ActiveConfig()
		if dq.Config != nil {
			cfg = dq.Config
		}
		loc := tz
		if loc == nil && cfg.UseTZ {
			loc = cfg.Location()
		}
		streamSingleColumn(ctx, db, dq, func(raw any) error {
			if raw == nil {
				return nil
			}
			var t time.Time
			switch v := raw.(type) {
			case time.Time:
				t = v
			case string:
				parsed, pErr := parseDateTimeString(v)
				if pErr != nil {
					return pErr
				}
				t = parsed
			case []byte:
				parsed, pErr := parseDateTimeString(string(v))
				if pErr != nil {
					return pErr
				}
				t = parsed
			default:
				conv, err := dtf.FromDBValue(raw, nil, db.Backend())
				if err != nil {
					return err
				}
				var ok bool
				t, ok = conv.(time.Time)
				if !ok {
					return nil
				}
			}
			if loc != nil {
				t = time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), loc)
			} else if !cfg.UseTZ && cfg.Location().String() != "UTC" {
				t = time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), types.NaiveLocation)
			} else {
				t = t.UTC()
			}
			if !yield(t, nil) {
				return errStopIteration
			}
			return nil
		}, func(err error) {
			yield(zero, err)
		})
	}
}

var errStopIteration = errors.New("stop iteration")

func streamSingleColumn(ctx context.Context, db *conn.DB, q *Query, onRow func(any) error, onErr func(error)) {
	if err := checkSelectForUpdateTx(ctx, db, q); err != nil {
		onErr(err)
		return
	}
	compiler := NewSQLCompiler(q, db.Backend())
	sqlStr, args, err := compiler.AsSQL(true, true)
	if err != nil {
		if err == dberr.ErrEmptyResultSet {
			return
		}
		onErr(err)
		return
	}
	rows, err := db.QueryContext(ctx, sqlStr, args...)
	if err != nil {
		onErr(err)
		return
	}
	defer rows.Close()
	cols := len(compiler.Select)
	if cols == 0 {
		sqlCols, _ := rows.Columns()
		cols = len(sqlCols)
	}
	if cols == 0 {
		return
	}
	for rows.Next() {
		vals := make([]any, cols)
		ptrs := make([]any, cols)
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			onErr(db.TranslateError(err))
			return
		}
		if err := onRow(vals[0]); err != nil {
			if err != errStopIteration {
				onErr(err)
			}
			return
		}
	}
	if err := rows.Err(); err != nil {
		onErr(db.TranslateError(err))
	}
}

// Create instantiates, populates, and force-inserts a new model row into the database.
func (qs *QuerySet[T]) Create(ctx context.Context, attrs KV) (T, error) {
	var zero T
	if qs.err != nil {
		return zero, qs.err
	}
	if qs.meta == nil {
		return zero, dberr.NewFieldError("QuerySet has nil ModelMeta", nil)
	}
	db, err := qs.resolveWriteDB()
	if err != nil {
		return zero, err
	}

	inst := newModelForMeta(qs.meta)
	if err := applyModelAttrsWithDB(ctx, db, inst, qs.meta, attrs); err != nil {
		return zero, err
	}
	for _, pkf := range qs.meta.PKFields() {
		if pkf.IsAutoField() || pkf.IsGenerated() || pkf.HasDefault() || pkf.HasDBDefault() || pkf.IsRelation() {
			continue
		}
		if pkf.GetPKValueOnSave(inst) != nil {
			continue
		}
		if _, hasPK := attrs["pk"]; hasPK {
			continue
		}
		if _, hasName := attrs[pkf.Name()]; hasName {
			continue
		}
		if _, hasAtt := attrs[pkf.Attname()]; hasAtt {
			continue
		}
		inst.State().MarkFieldUnset(pkf.Attname())
	}
	for _, f := range qs.meta.ConcreteFields {
		if !f.HasDBDefault() || f.HasDefault() {
			continue
		}
		if f.IsPrimaryKey() {
			if _, hasPK := attrs["pk"]; hasPK {
				continue
			}
		}
		if _, hasName := attrs[f.Name()]; hasName {
			continue
		}
		if _, hasAtt := attrs[f.Attname()]; hasAtt {
			continue
		}
		inst.State().MarkFieldUnset(f.Attname())
	}
	saveOpts := []SaveOption{WithForceInsert()}
	if qs.usingAlias != "" {
		saveOpts = append(saveOpts, WithUsing(qs.usingAlias))
	}
	if err := Save(ctx, db, inst, saveOpts...); err != nil {
		return zero, err
	}
	inst.State().ClearUnsetFields()
	return castModel[T](inst)
}

func applyModelAttrs(inst Model, meta *ModelMeta, attrs KV) error {
	return applyModelAttrsWithDB(context.Background(), nil, inst, meta, attrs)
}

func applyModelAttrsWithDB(ctx context.Context, db *conn.DB, inst Model, meta *ModelMeta, attrs KV) error {
	for _, rel := range meta.RelatedObjects {
		acc := rel.AccessorName()
		if acc == "" {
			continue
		}
		if _, exists := attrs[acc]; !exists {
			continue
		}
		if rel.IsOneToOne() {
			return dberr.NewFieldError(fmt.Sprintf("The following fields do not exist in this model: %s", acc), nil)
		}
		if rel.IsManyToMany() {
			return dberr.NewFieldError(fmt.Sprintf("Direct assignment to the reverse side of a many-to-many set is prohibited. Use %s.Set() instead.", acc), nil)
		}
		return dberr.NewFieldError(fmt.Sprintf("Direct assignment to the reverse side of a related set is prohibited. Use %s.Set() instead.", acc), nil)
	}
	keys := make([]string, 0, len(attrs))
	hasPK := false
	for k := range attrs {
		if k == "pk" {
			hasPK = true
			continue
		}
		keys = append(keys, k)
	}
	sort.Strings(keys)
	if hasPK {
		keys = append(keys, "pk")
	}

	for _, k := range keys {
		val := attrs[k]
		if fn, ok := val.(func() any); ok {
			val = fn()
		}
		if k == "pk" {
			for _, pf := range meta.PKFields() {
				inst.State().ClearFieldUnset(pf.Attname())
			}
			if expr, ok := val.(Expression); ok {
				if meta.PK != nil && !meta.IsCompositePK() {
					inst.State().SetPendingExpr(meta.PK.Attname(), expr)
				}
				continue
			}
			if err := inst.SetPK(val); err != nil {
				return err
			}
			continue
		}
		f, err := meta.GetField(k)
		if err != nil {
			if gfk := meta.GetGenericForeignKey(k); gfk != nil {
				var target Model
				if val != nil {
					m, ok := val.(Model)
					if !ok {
						return dberr.NewFieldError(fmt.Sprintf("Cannot assign %T to GenericForeignKey %q", val, k), nil)
					}
					target = m
				}
				if gfkErr := SetGenericForeignKeyObject(ctx, db, inst, gfk, target); gfkErr != nil {
					return gfkErr
				}
				continue
			}
			if handled, propErr := meta.SetProperty(inst, k, val); handled {
				if propErr != nil {
					return propErr
				}
				continue
			}
			return err
		}
		inst.State().ClearFieldUnset(f.Attname())
		if f.IsManyToMany() {
			return dberr.NewFieldError(fmt.Sprintf("Direct assignment to the forward side of a many-to-many set is prohibited. Use %s.Set() instead.", f.Name()), nil)
		}
		if expr, ok := val.(Expression); ok {
			inst.State().SetPendingExpr(f.Name(), expr)
			continue
		}
		if err := assignFieldOrRelatedModel(inst, f, val); err != nil {
			return err
		}
	}
	return nil
}

func assignFieldOrRelatedModel(inst Model, f Field, val any) error {
	if fo, ok := f.(*ForeignObject); ok {
		if val == nil {
			return setForeignObjectField(inst, fo, nil)
		}
		relModel, isModel := val.(Model)
		if !isModel {
			return dberr.NewFieldError(fmt.Sprintf("Cannot assign %T to ForeignObject %q", val, fo.Name()), nil)
		}
		return setForeignObjectField(inst, fo, relModel)
	}
	if fk, ok := asFK(f); ok {
		if relModel, isModel := val.(Model); isModel {
			if isNilModel(relModel) {
				inst.State().SetCachedField(fk.Name(), nil)
				inst.State().DeleteCachedFKVal(fk.Name())
				return inst.SetFieldValue(fk.Attname(), nil)
			}
			if fk.TargetMeta != nil {
				rmMeta := relModel.ModelMeta()
				if rmMeta == nil || !rmMeta.IsSubclass(fk.TargetMeta) {
					return dberr.NewFieldError(fmt.Sprintf("Cannot assign %v: \"%s.%s\" must be a %q instance.", relModel, inst.ModelMeta().ObjectName, fk.Name(), fk.TargetMeta.ObjectName), nil)
				}
			}
			inst.State().SetCachedField(fk.Name(), relModel)
			tf := fk.resolveTargetField()
			var fkID any
			if tf != nil {
				v, err := relModel.GetFieldValue(tf.Attname())
				if err == nil {
					if u, isNil, uerr := unwrapValue(v); uerr == nil {
						if isNil {
							fkID = nil
						} else {
							fkID = u
						}
					} else {
						fkID = v
					}
				} else {
					fkID = relModel.PK()
				}
			} else {
				fkID = relModel.PK()
			}
			if err := inst.SetFieldValue(fk.Attname(), fkID); err != nil {
				return err
			}
			if actualID, gErr := inst.GetFieldValue(fk.Attname()); gErr == nil {
				inst.State().SetCachedFKVal(fk.Name(), actualID)
			} else {
				inst.State().SetCachedFKVal(fk.Name(), fkID)
			}
			if fk.RemoteRel != nil && !fk.RemoteRel.IsMultiple() && !fk.RemoteRel.IsHidden() {
				if acc := fk.RemoteRel.AccessorName(); acc != "" {
					relModel.State().SetCachedField(acc, inst)
				}
			}
			return nil
		}
		inst.State().DeleteCachedField(fk.Name())
		inst.State().DeleteCachedFKVal(fk.Name())
		return inst.SetFieldValue(fk.Attname(), val)
	}
	return inst.SetFieldValue(f.Attname(), val)
}

func (qs *QuerySet[T]) extractModelParams(params KV, defaults KV) (KV, error) {
	out := make(KV)
	for k, v := range params {
		if !strings.Contains(k, LookupSep) {
			out[k] = v
		}
	}
	for k, v := range defaults {
		out[k] = v
	}
	if qs.meta != nil {
		for _, rel := range qs.meta.RelatedObjects {
			acc := rel.AccessorName()
			if rel.IsOneToOne() && acc != "" {
				if _, exists := out[acc]; exists {
					return nil, dberr.NewFieldError(fmt.Sprintf("The following fields do not exist in this model: %s", acc), nil)
				}
			}
		}
	}
	var invalid []string
	for k := range out {
		if k == "pk" && qs.meta != nil && qs.meta.PK != nil {
			continue
		}
		if _, err := qs.meta.GetField(k); err != nil && qs.meta.GetGenericForeignKey(k) == nil && !qs.meta.HasPropertySetter(k) {
			invalid = append(invalid, k)
		}
	}
	if len(invalid) > 0 {
		sort.Strings(invalid)
		objName := "Model"
		if qs.meta != nil {
			objName = qs.meta.ObjectName
		}
		return nil, dberr.NewFieldError(fmt.Sprintf("Invalid field name(s) for model %s: '%s'.", objName, strings.Join(invalid, "', '")), nil)
	}
	return out, nil
}

func resolveCallablesKV(kv KV) KV {
	if len(kv) == 0 {
		return KV{}
	}
	out := make(KV, len(kv))
	for k, v := range kv {
		if fn, ok := v.(func() any); ok {
			out[k] = fn()
		} else {
			out[k] = v
		}
	}
	return out
}

// GetOrCreate looks up an object matching params, creating one with defaults if not found.
// Handles IntegrityError races inside an Atomic savepoint and retries Get(ctx, params).
func (qs *QuerySet[T]) GetOrCreate(ctx context.Context, params KV, opts ...GetOrCreateOption) (T, bool, error) {
	var zero T
	if qs.err != nil {
		return zero, false, qs.err
	}
	var cfg getOrCreateConfig
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	writeQS := qs.clone()
	writeQS.forWrite = true

	obj, err := writeQS.Get(ctx, params)
	if err == nil {
		return obj, false, nil
	}
	if !errors.Is(err, dberr.ErrObjectDoesNotExist) {
		return zero, false, err
	}

	defaults := cfg.defaults
	if !cfg.hasCreateDefaults && defaults == nil && cfg.defaultsFn != nil {
		defaults = cfg.defaultsFn()
	}
	if cfg.hasCreateDefaults {
		defaults = cfg.createDefaults
	}

	createParams, err := writeQS.extractModelParams(params, defaults)
	if err != nil {
		return zero, false, err
	}
	db, err := writeQS.resolveDB()
	if err != nil {
		return zero, false, err
	}

	var createdObj T
	txErr := conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
		resolved := resolveCallablesKV(createParams)
		var cErr error
		createdObj, cErr = writeQS.Create(txCtx, resolved)
		return cErr
	})
	if txErr == nil {
		return createdObj, true, nil
	}
	if errors.Is(txErr, dberr.ErrIntegrity) {
		existing, gErr := writeQS.Get(ctx, params)
		if gErr == nil {
			return existing, false, nil
		}
		if !errors.Is(gErr, dberr.ErrObjectDoesNotExist) {
			return zero, false, gErr
		}
	}
	return zero, false, txErr
}

// UpdateOrCreate atomically looks up (via SelectForUpdate) and updates an existing object
// with WithDefaults, or creates a new one using WithCreateDefaults (falling back to WithDefaults).
func (qs *QuerySet[T]) UpdateOrCreate(ctx context.Context, params KV, opts ...GetOrCreateOption) (T, bool, error) {
	var zero T
	if qs.err != nil {
		return zero, false, qs.err
	}
	var cfg getOrCreateConfig
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	updateDefaults := cfg.defaults
	createDefaults := updateDefaults
	if cfg.hasCreateDefaults {
		createDefaults = cfg.createDefaults
	}

	writeQS := qs.clone()
	writeQS.forWrite = true
	db, err := writeQS.resolveDB()
	if err != nil {
		return zero, false, err
	}

	var resultObj T
	var created bool
	txErr := conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
		gocOpts := []GetOrCreateOption{WithDefaults(createDefaults)}
		if !cfg.hasCreateDefaults && cfg.defaultsFn != nil {
			gocOpts = append(gocOpts, WithLazyDefaults(cfg.defaultsFn))
		}
		obj, wasCreated, err := writeQS.SelectForUpdate().GetOrCreate(txCtx, params, gocOpts...)
		if err != nil {
			return err
		}
		if wasCreated {
			resultObj = obj
			created = true
			return nil
		}

		if updateDefaults == nil && cfg.defaultsFn != nil {
			updateDefaults = cfg.defaultsFn()
		}
		resolvedUpdates := resolveCallablesKV(updateDefaults)
		if err := applyModelAttrsWithDB(txCtx, db, obj, writeQS.meta, resolvedUpdates); err != nil {
			return err
		}

		allowedConcrete := writeQS.meta.NonPKConcreteFieldNames()
		allConcrete := true
		updateFields := make([]string, 0, len(resolvedUpdates))
		for k := range resolvedUpdates {
			if _, ok := allowedConcrete[k]; !ok {
				allConcrete = false
				break
			}
			updateFields = append(updateFields, k)
		}

		var saveOpts []SaveOption
		saveOpts = append(saveOpts, WithUsing(db.Alias()))
		if allConcrete {
			// Include fields with AutoNow so they update on Save(WithUpdateFields(...)), matching Django.
			pkSet := make(map[string]struct{})
			for _, pkf := range writeQS.meta.PKFields() {
				pkSet[pkf.Attname()] = struct{}{}
			}
			for _, f := range writeQS.meta.LocalConcreteFields {
				if _, isPK := pkSet[f.Attname()]; isPK {
					continue
				}
				if hasPreSaveHook(f) {
					updateFields = append(updateFields, f.Attname())
				}
			}
			saveOpts = append(saveOpts, WithUpdateFields(updateFields...))
		}
		if err := Save(txCtx, db, obj, saveOpts...); err != nil {
			return err
		}
		resultObj = obj
		created = false
		return nil
	})
	if txErr != nil {
		return zero, false, txErr
	}
	return resultObj, created, nil
}

func hasPreSaveHook(f Field) bool {
	switch v := f.(type) {
	case *DateField:
		return v.AutoNow
	case *DateTimeField:
		return v.AutoNow
	}
	return false
}

// Update performs a bulk SQL UPDATE on all rows matching the QuerySet.
func (qs *QuerySet[T]) Update(ctx context.Context, updates KV) (int64, error) {
	if qs.err != nil {
		return 0, qs.err
	}
	if err := qs.checkNotCombined("update"); err != nil {
		return 0, err
	}
	if qs.query.IsSliced() {
		return 0, dberr.NewFieldError("Cannot update a query once a slice has been taken.", nil)
	}
	if len(updates) == 0 {
		return 0, nil
	}
	db, err := qs.resolveWriteDB()
	if err != nil {
		return 0, err
	}

	uq := NewUpdateQuery(qs.meta)
	uq.Query = qs.query.Clone()
	if err := uq.AddUpdateValues(updates); err != nil {
		return 0, err
	}

	// Inline annotation references in OrderBy if any.
	if len(uq.OrderBy) > 0 {
		newOrderBy := make([]any, 0, len(uq.OrderBy))
		for _, item := range uq.OrderBy {
			if s, ok := item.(string); ok {
				desc := false
				alias := s
				if strings.HasPrefix(alias, "-") {
					desc = true
					alias = alias[1:]
				}
				if ann, exists := uq.Annotations[alias]; exists {
					if ann.ContainsAggregate() {
						return 0, dberr.NewFieldError(fmt.Sprintf("Cannot update when ordering by an aggregate: %s", alias), nil)
					}
					newOrderBy = append(newOrderBy, NewOrderBy(ann.Clone(), desc))
					continue
				}
			}
			newOrderBy = append(newOrderBy, item)
		}
		uq.OrderBy = newOrderBy
	}
	uq.ClearSelectClause()

	var rowsAffected int64
	err = conn.MarkForRollbackOnError(ctx, db, func() error {
		var uErr error
		rowsAffected, uErr = NewSQLUpdateCompiler(uq, db.Backend()).ExecuteSQL(ctx, db)
		return uErr
	})
	if err != nil {
		return 0, err
	}
	qs.resultCache = nil
	qs.hasResultCache = false
	qs.fromPrefetch = false
	qs.prefetchDone = false
	return rowsAffected, nil
}

// Delete collects and deletes all rows matching the QuerySet via Collector.
func (qs *QuerySet[T]) Delete(ctx context.Context) (int64, map[string]int64, error) {
	if qs.err != nil {
		return 0, nil, qs.err
	}
	if err := qs.checkNotCombined("delete"); err != nil {
		return 0, nil, err
	}
	if qs.query.IsSliced() {
		return 0, nil, dberr.NewFieldError("Cannot use 'limit' or 'offset' with delete().", nil)
	}
	if len(qs.query.DistinctFields) > 0 {
		return 0, nil, dberr.NewFieldError("Cannot call delete() after .distinct(*fields).", nil)
	}
	if qs.query.ValuesMode {
		return 0, nil, dberr.NewFieldError("Cannot call delete() after .values() or .values_list().", nil)
	}
	db, err := qs.resolveWriteDB()
	if err != nil {
		return 0, nil, err
	}
	c := NewCollector(db, WithDeleteOrigin(qs))
	if err := c.CollectQuery(ctx, qs.query); err != nil {
		return 0, nil, err
	}
	deleted, perModel, err := c.Delete(ctx)
	if err != nil {
		return deleted, perModel, err
	}
	qs.resultCache = nil
	qs.hasResultCache = false
	qs.fromPrefetch = false
	qs.prefetchDone = false
	return deleted, perModel, nil
}

// BulkCreate inserts objs in batches without invoking model Save hooks.
func (qs *QuerySet[T]) BulkCreate(ctx context.Context, objs []T, opts ...BulkCreateOption) ([]T, error) {
	if qs.err != nil {
		return nil, qs.err
	}
	var cfg bulkCreateConfig
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	if cfg.batchSize < 0 || (len(opts) > 0 && cfg.batchSize == 0 && hasBatchSizeOpt(opts)) {
		return nil, dberr.NewFieldError("Batch size must be a positive integer.", nil)
	}
	if qs.meta == nil {
		return nil, dberr.NewFieldError("QuerySet has nil ModelMeta", nil)
	}
	for _, p := range qs.meta.GetParentList() {
		if p.GetConcreteModel() != qs.meta.GetConcreteModel() {
			return nil, dberr.NewFieldError("Can't bulk create a multi-table inherited model", nil)
		}
	}
	if len(objs) == 0 {
		return objs, nil
	}

	db, err := qs.resolveWriteDB()
	if err != nil {
		return nil, err
	}
	feat := db.Features()

	if cfg.ignoreConflicts && cfg.updateConflicts {
		return nil, dberr.NewFieldError("ignore_conflicts and update_conflicts are mutually exclusive.", nil)
	}
	onConflict := ""
	var uniqueFields []Field
	var updateFields []Field
	if cfg.ignoreConflicts {
		if feat != nil && !feat.SupportsIgnoreConflicts() {
			return nil, dberr.NewNotSupportedError("This database backend does not support ignoring conflicts.", nil)
		}
		onConflict = "ignore"
	} else if cfg.updateConflicts {
		if feat != nil && !feat.SupportsUpdateConflicts() {
			return nil, dberr.NewNotSupportedError("This database backend does not support updating conflicts.", nil)
		}
		if len(cfg.updateFields) == 0 {
			return nil, dberr.NewFieldError("Fields that will be updated when a row insertion fails on conflicts must be provided.", nil)
		}
		if len(cfg.uniqueFields) > 0 && feat != nil && !feat.SupportsUpdateConflictsWithTarget() {
			return nil, dberr.NewNotSupportedError("This database backend does not support updating conflicts with specifying unique fields that can trigger the upsert.", nil)
		}
		if len(cfg.uniqueFields) == 0 && (feat == nil || feat.SupportsUpdateConflictsWithTarget()) {
			return nil, dberr.NewFieldError("Unique fields that can trigger the upsert must be provided.", nil)
		}
		pkNames := make(map[string]struct{})
		for _, pkf := range qs.meta.PKFields() {
			pkNames[pkf.Name()] = struct{}{}
			pkNames[pkf.Attname()] = struct{}{}
		}
		for _, name := range cfg.updateFields {
			f, err := qs.meta.GetField(name)
			if err != nil {
				if _, anyErr := qs.meta.GetAnyField(name); anyErr == nil {
					return nil, dberr.NewFieldError("bulk_create() can only be used with concrete fields in update_fields.", nil)
				}
				return nil, err
			}
			if !f.IsConcrete() || f.IsManyToMany() {
				return nil, dberr.NewFieldError("bulk_create() can only be used with concrete fields in update_fields.", nil)
			}
			if _, isPK := pkNames[f.Name()]; isPK {
				return nil, dberr.NewFieldError("bulk_create() cannot be used with primary keys in update_fields.", nil)
			}
			updateFields = append(updateFields, f)
		}
		for _, name := range cfg.uniqueFields {
			if name == "pk" && qs.meta.PK != nil {
				uniqueFields = append(uniqueFields, qs.meta.PK)
				continue
			}
			f, err := qs.meta.GetField(name)
			if err != nil {
				if _, anyErr := qs.meta.GetAnyField(name); anyErr == nil {
					return nil, dberr.NewFieldError("bulk_create() can only be used with concrete fields in unique_fields.", nil)
				}
				return nil, err
			}
			if !f.IsConcrete() || f.IsManyToMany() {
				return nil, dberr.NewFieldError("bulk_create() can only be used with concrete fields in unique_fields.", nil)
			}
			uniqueFields = append(uniqueFields, f)
		}
		onConflict = "update"
	}

	concrete := qs.meta.GetConcreteModel()
	var fields []Field
	for _, f := range concrete.ConcreteFields {
		if !f.IsGenerated() {
			fields = append(fields, f)
		}
	}

	var withPK, withoutPK []Model
	for _, obj := range objs {
		for _, f := range concrete.ConcreteFields {
			var fk *ForeignKey
			switch rf := f.(type) {
			case *ForeignKey:
				fk = rf
			case *OneToOneField:
				fk = &rf.ForeignKey
			}
			if fk == nil {
				continue
			}
			if cached, ok := obj.State().GetCachedField(fk.Name()); ok && cached != nil {
				if relModel, ok := cached.(Model); ok && relModel != nil {
					relMeta := relModel.ModelMeta()
					if relMeta == nil || !isModelPKSet(relModel, relMeta) {
						return nil, dberr.NewFieldError(
							fmt.Sprintf("bulk_create() prohibited to prevent data loss due to unsaved related object '%s'.", fk.Name()),
							nil,
						)
					}
					targetField := fk.resolveTargetField()
					if targetField == nil {
						targetField = relMeta.PK
					}
					if targetField != nil {
						relVal, err := relModel.GetFieldValue(targetField.Attname())
						if err != nil {
							return nil, err
						}
						if err := obj.SetFieldValue(fk.Attname(), relVal); err != nil {
							return nil, err
						}
					}
				}
			}
		}
		for _, gfk := range concrete.GenericForeignKeys {
			if gfk == nil {
				continue
			}
			if cached, ok := obj.State().GetCachedField(gfk.Name); ok && cached != nil {
				if relModel, ok := cached.(Model); ok && !isNilModel(relModel) {
					relMeta := relModel.ModelMeta()
					if relMeta == nil || !isModelPKSetForRelation(relModel, relMeta) {
						return nil, dberr.NewFieldError(
							fmt.Sprintf("bulk_create() prohibited to prevent data loss due to unsaved related object '%s'.", gfk.Name),
							nil,
						)
					}
					ctMeta := relMeta
					if gfk.ForConcreteModel {
						ctMeta = relMeta.GetConcreteModel()
					}
					ct, ctErr := GetOrCreateContentTypeForModel(ctx, db, ctMeta)
					if ctErr != nil {
						return nil, ctErr
					}
					if err := obj.SetFieldValue(gfk.ContentTypeFieldName, ct.ID); err != nil {
						return nil, err
					}
					if err := obj.SetFieldValue(gfk.ObjectIDFieldName, relModel.PK()); err != nil {
						return nil, err
					}
				}
			}
		}
		if !isModelPKSet(obj, qs.meta) && qs.meta.PK != nil {
			if genPK := qs.meta.PK.GetPKValueOnSave(obj); genPK != nil {
				if err := obj.SetFieldValue(qs.meta.PK.Attname(), genPK); err != nil {
					return nil, err
				}
			}
		}
		if feat != nil && !feat.SupportsDefaultKeywordInBulkInsert() {
			for _, f := range concrete.ConcreteFields {
				if f.IsGenerated() {
					continue
				}
				v, _ := obj.GetFieldValue(f.Attname())
				if _, isDBDef := v.(*DatabaseDefault); isDBDef {
					_ = obj.SetFieldValue(f.Attname(), f.DBDefaultSQL())
				}
			}
		}
		if isModelPKSet(obj, qs.meta) {
			withPK = append(withPK, obj)
		} else {
			withoutPK = append(withoutPK, obj)
		}
	}

	returningFields := concrete.DBReturningFields()
	bulkReturn := feat != nil && feat.CanReturnColumnsFromBulkInsert() && (onConflict == "" || onConflict == "update")

	insertBatches := func(txCtx context.Context, batchObjs []Model, insFields []Field, retFields []Field) error {
		if len(batchObjs) == 0 {
			return nil
		}
		bs := len(batchObjs)
		maxP := 0
		if feat != nil && feat.MaxQueryParams() > 0 {
			maxP = feat.MaxQueryParams()
		}
		if maxP > 0 && len(insFields) > 0 {
			maxBatch := maxP / len(insFields)
			if maxBatch < 1 {
				maxBatch = 1
			}
			if maxBatch < bs {
				bs = maxBatch
			}
		}
		if cfg.batchSize > 0 && cfg.batchSize < bs {
			bs = cfg.batchSize
		}

		for offset := 0; offset < len(batchObjs); offset += bs {
			end := offset + bs
			if end > len(batchObjs) {
				end = len(batchObjs)
			}
			chunk := batchObjs[offset:end]
			iq := NewInsertQuery(concrete)
			iq.OnConflict = onConflict
			iq.UpdateFields = updateFields
			iq.UniqueFields = uniqueFields
			iq.InsertValues(insFields, chunk, false)

			var effectiveReturning []Field
			if bulkReturn {
				effectiveReturning = retFields
			}
			returnedRows, err := NewSQLInsertCompiler(iq, db.Backend()).ExecuteSQL(txCtx, db, effectiveReturning)
			if err != nil {
				return err
			}
			if len(effectiveReturning) > 0 && len(returnedRows) > 0 {
				for i, row := range returnedRows {
					if i >= len(chunk) {
						break
					}
					for j, rf := range effectiveReturning {
						if j < len(row) {
							if err := chunk[i].SetFieldValue(rf.Attname(), row[j]); err != nil {
								return err
							}
						}
					}
				}
			}
			for _, m := range chunk {
				m.State().Adding = false
				m.State().DB = db.Alias()
			}
		}
		return nil
	}

	spFalse := false
	err = conn.Atomic(ctx, db, conn.AtomicOptions{Savepoint: &spFalse}, func(txCtx context.Context) error {
		if len(withPK) > 0 {
			if err := insertBatches(txCtx, withPK, fields, returningFields); err != nil {
				return err
			}
		}
		if len(withoutPK) > 0 {
			var noAutoFields []Field
			for _, f := range fields {
				if !f.IsAutoField() {
					noAutoFields = append(noAutoFields, f)
				}
			}
			if err := insertBatches(txCtx, withoutPK, noAutoFields, returningFields); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return objs, nil
}

func hasBatchSizeOpt(opts []BulkCreateOption) bool {
	var c bulkCreateConfig
	c.batchSize = -1
	for _, o := range opts {
		if o != nil {
			o(&c)
		}
	}
	return c.batchSize == 0
}

// BulkUpdate updates the specified fields on all objs in batches using SQL CASE/WHEN.
func (qs *QuerySet[T]) BulkUpdate(ctx context.Context, objs []T, fields []string, batchSize ...int) (int64, error) {
	if qs.err != nil {
		return 0, qs.err
	}
	if len(batchSize) > 0 && batchSize[0] <= 0 {
		return 0, dberr.NewFieldError("Batch size must be a positive integer.", nil)
	}
	if len(fields) == 0 {
		return 0, dberr.NewFieldError("Field names must be given to bulk_update().", nil)
	}
	if qs.meta == nil {
		return 0, dberr.NewFieldError("QuerySet has nil ModelMeta", nil)
	}

	pkSet := make(map[string]struct{})
	for _, pkf := range qs.meta.PKFields() {
		pkSet[pkf.Name()] = struct{}{}
		pkSet[pkf.Attname()] = struct{}{}
	}
	for _, p := range qs.meta.GetParentList() {
		for _, pkf := range p.PKFields() {
			pkSet[pkf.Name()] = struct{}{}
			pkSet[pkf.Attname()] = struct{}{}
		}
	}

	resolvedFields := make([]Field, 0, len(fields))
	for _, name := range fields {
		item, err := qs.meta.GetAnyField(name)
		if err != nil {
			return 0, err
		}
		f, ok := item.(Field)
		if !ok || !f.IsConcrete() || f.IsManyToMany() {
			return 0, dberr.NewFieldError("bulk_update() can only be used with concrete fields.", nil)
		}
		if _, isPK := pkSet[f.Name()]; isPK {
			return 0, dberr.NewFieldError("bulk_update() cannot be used with primary key fields.", nil)
		}
		resolvedFields = append(resolvedFields, f)
	}

	if len(objs) == 0 {
		return 0, nil
	}

	for _, obj := range objs {
		if !isModelPKSet(obj, qs.meta) {
			return 0, dberr.NewFieldError("All bulk_update() objects must have a primary key set.", nil)
		}
	}

	db, err := qs.resolveWriteDB()
	if err != nil {
		return 0, err
	}
	feat := db.Features()
	bs := len(objs)
	if feat != nil && feat.MaxQueryParams() > 0 {
		// Each row uses 1 param in pk__in + 2 params per field (WHEN pk = ? THEN ?)
		perObj := 1 + 2*len(resolvedFields)
		maxBatch := feat.MaxQueryParams() / perObj
		if maxBatch < 1 {
			maxBatch = 1
		}
		if maxBatch < bs {
			bs = maxBatch
		}
	}
	if len(batchSize) > 0 && batchSize[0] < bs {
		bs = batchSize[0]
	}

	var totalUpdated int64
	spFalse := false
	err = conn.Atomic(ctx, db, conn.AtomicOptions{Savepoint: &spFalse}, func(txCtx context.Context) error {
		for offset := 0; offset < len(objs); offset += bs {
			end := offset + bs
			if end > len(objs) {
				end = len(objs)
			}
			chunk := objs[offset:end]
			pks := make([]any, len(chunk))
			for i, obj := range chunk {
				pks[i] = obj.PK()
			}
			updateKV := make(KV, len(resolvedFields))
			for _, f := range resolvedFields {
				whens := make([]*When, len(chunk))
				for i, obj := range chunk {
					var val any
					if pending, ok := obj.State().GetPendingExpr(f.Name(), f.Attname()); ok {
						val = pending
					} else {
						if fk, isFK := asFK(f); isFK {
							if cached, ok := obj.State().GetCachedField(fk.Name()); ok {
								if cached == nil {
									val = nil
								} else if relModel, ok := cached.(Model); ok {
									if isNilModel(relModel) {
										val = nil
									} else if !isModelPKSet(relModel, relModel.ModelMeta()) {
										return dberr.NewFieldError(fmt.Sprintf("bulk_update() prohibited to prevent data loss due to unsaved related object '%s'.", fk.Name()), nil)
									} else {
										tf := fk.resolveTargetField()
										if tf != nil {
											val, _ = relModel.GetFieldValue(tf.Attname())
										} else {
											val = relModel.PK()
										}
										_ = obj.SetFieldValue(f.Attname(), val)
									}
								}
							} else {
								val, err = obj.GetFieldValue(f.Attname())
								if err != nil {
									return err
								}
							}
						} else {
							val, err = obj.GetFieldValue(f.Attname())
							if err != nil {
								return err
							}
						}
					}
					var thenExpr Expression
					if expr, ok := val.(Expression); ok {
						thenExpr = expr
					} else if f.InternalType() == "JSONField" {
						isEmpty, isWrap := isNullWrapperEmpty(val)
						if val == nil || (isWrap && isEmpty) {
							thenExpr = &Value{BaseExpression: BaseExpression{OutputField: f}, Val: nil, ForSave: true, SQLNull: true}
						} else {
							thenExpr = &Value{BaseExpression: BaseExpression{OutputField: f}, Val: val, ForSave: true}
						}
					} else {
						thenExpr = &Value{BaseExpression: BaseExpression{OutputField: f}, Val: val, ForSave: true}
					}
					whens[i] = NewWhen(KV{"pk": obj.PK()}, thenExpr)
				}
				updateKV[f.Attname()] = NewCase(whens, nil, f)
			}
			n, err := qs.Filter(KV{"pk__in": pks}).Update(txCtx, updateKV)
			if err != nil {
				return err
			}
			totalUpdated += n
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return totalUpdated, nil
}

// InBulk returns a map keyed by fieldName (default "pk") mapping IDs in idList to objects.
// An empty non-nil idList executes 0 queries and returns an empty map; nil idList returns all rows.
func (qs *QuerySet[T]) InBulk(ctx context.Context, idList []any, fieldName ...string) (map[any]T, error) {
	if qs.err != nil {
		return nil, qs.err
	}
	if qs.query.IsSliced() {
		return nil, dberr.NewFieldError("Cannot use 'limit' or 'offset' with in_bulk().", nil)
	}
	if qs.query.ValuesMode {
		return nil, dberr.NewFieldError("in_bulk() cannot be used with values() or values_list().", nil)
	}
	fname := "pk"
	if len(fieldName) > 0 && fieldName[0] != "" {
		fname = fieldName[0]
	}

	var keyField Field
	if fname == "pk" {
		if qs.meta != nil {
			keyField = qs.meta.PK
		}
	} else if qs.meta != nil {
		f, err := qs.meta.GetField(fname)
		if err != nil {
			return nil, err
		}
		keyField = f
		isUnique := f.IsUnique()
		if !isUnique {
			for _, c := range qs.meta.Constraints {
				if c.Kind == "UNIQUE" && c.Condition == nil && len(c.Fields) == 1 && (c.Fields[0] == f.Name() || c.Fields[0] == f.Attname()) {
					isUnique = true
					break
				}
			}
		}
		if !isUnique && !(len(qs.query.DistinctFields) == 1 && qs.query.DistinctFields[0] == fname) {
			return nil, dberr.NewFieldError(fmt.Sprintf("in_bulk()'s field_name must be a unique field but %q isn't.", fname), nil)
		}
	}

	out := make(map[any]T)
	if idList != nil && len(idList) == 0 {
		return out, nil
	}

	var items []T
	if idList == nil {
		var err error
		items, err = qs.Fetch(ctx)
		if err != nil {
			return nil, err
		}
	} else {
		db, err := qs.resolveDB()
		if err != nil {
			return nil, err
		}
		bs := len(idList)
		if db.Features() != nil && db.Features().MaxQueryParams() > 0 {
			numFields := 1
			if fname == "pk" && qs.meta != nil && len(qs.meta.PKFields()) > 1 {
				numFields = len(qs.meta.PKFields())
			}
			maxBatch := db.Features().MaxQueryParams() / numFields
			if maxBatch < 1 {
				maxBatch = 1
			}
			if maxBatch < bs {
				bs = maxBatch
			}
		}
		for offset := 0; offset < len(idList); offset += bs {
			end := offset + bs
			if end > len(idList) {
				end = len(idList)
			}
			chunkItems, err := qs.Filter(KV{fname + LookupSep + "in": idList[offset:end]}).Fetch(ctx)
			if err != nil {
				return nil, err
			}
			items = append(items, chunkItems...)
		}
	}

	for _, item := range items {
		var key any
		if fname == "pk" || keyField == nil {
			key = item.PK()
		} else {
			key, _ = item.GetFieldValue(keyField.Attname())
		}
		if u, isNil, err := unwrapValue(key); err == nil && !isNil {
			key = u
		}
		key = PKKey(key)
		out[key] = item
	}
	return out, nil
}

// Iterator returns a Go 1.23+ iter.Seq2[T, error] streaming results from the database.
func (qs *QuerySet[T]) Iterator(ctx context.Context, chunkSize ...int) iter.Seq2[T, error] {
	return func(yield func(T, error) bool) {
		var zero T
		if qs.err != nil {
			yield(zero, qs.err)
			return
		}
		cs := 0
		if len(chunkSize) > 0 {
			cs = chunkSize[0]
			if cs <= 0 {
				yield(zero, dberr.NewFieldError("Chunk size must be strictly positive.", nil))
				return
			}
		} else if len(qs.prefetchLookups) > 0 {
			yield(zero, dberr.NewFieldError("chunk_size must be provided when using QuerySet.Iterator() after PrefetchRelated().", nil))
			return
		}

		db, err := qs.resolveDB()
		if err != nil {
			yield(zero, err)
			return
		}
		if err := checkSelectForUpdateTx(ctx, db, qs.query); err != nil {
			yield(zero, err)
			return
		}

		b := db.Backend()
		compiler := NewSQLCompiler(qs.query, b)
		sqlStr, args, err := compiler.AsSQL(true, true)
		if err != nil {
			if err == dberr.ErrEmptyResultSet {
				return
			}
			yield(zero, err)
			return
		}
		rows, err := db.QueryContext(ctx, sqlStr, args...)
		if err != nil {
			yield(zero, err)
			return
		}

		colCount := len(compiler.Select)
		if colCount == 0 {
			_ = rows.Close()
			return
		}
		dbAlias := db.Alias()

		flushChunk := func(chunk []Model) bool {
			if len(chunk) == 0 {
				return true
			}
			if len(qs.prefetchLookups) > 0 {
				lookups := make([]any, len(qs.prefetchLookups))
				for i, p := range qs.prefetchLookups {
					lookups[i] = p
				}
				if err := prefetchRunner(ctx, db, chunk, lookups...); err != nil {
					yield(zero, err)
					return false
				}
			}
			for _, m := range chunk {
				typed, err := castModel[T](m)
				if err != nil {
					yield(zero, err)
					return false
				}
				if !yield(typed, nil) {
					return false
				}
			}
			return true
		}

		scanRow := func() (Model, error) {
			rawVals := make([]any, colCount)
			ptrs := make([]any, colCount)
			for i := range rawVals {
				ptrs[i] = &rawVals[i]
			}
			if err := rows.Scan(ptrs...); err != nil {
				return nil, db.TranslateError(err)
			}
			inst, err := instantiateFromKlassInfo(compiler.KlassInfo, compiler.Select, rawVals, b, dbAlias, true)
			if err != nil {
				return nil, err
			}
			if inst == nil {
				return nil, nil
			}
			state := inst.State()
			for alias, idx := range compiler.Annotations {
				if idx >= 0 && idx < len(rawVals) {
					v := rawVals[idx]
					if v != nil && compiler.Select[idx].Expr != nil {
						if outF, err := compiler.Select[idx].Expr.GetOutputField(); err == nil && outF != nil {
							if conv, err := outF.FromDBValue(v, compiler.Select[idx].Expr, b); err == nil {
								v = conv
							}
						}
					}
					state.SetAnnotation(alias, v)
				}
			}
			return inst, nil
		}

		// When prefetching, buffer rows and close the cursor before running chunked
		// prefetch queries so pinned single-connection transactions (e.g. PG TestCase) do not deadlock.
		if len(qs.prefetchLookups) > 0 {
			var allModels []Model
			for rows.Next() {
				inst, err := scanRow()
				if err != nil {
					_ = rows.Close()
					yield(zero, err)
					return
				}
				if inst != nil {
					allModels = append(allModels, inst)
				}
			}
			if err := rows.Err(); err != nil {
				_ = rows.Close()
				yield(zero, db.TranslateError(err))
				return
			}
			_ = rows.Close()
			for start := 0; start < len(allModels); start += cs {
				end := start + cs
				if end > len(allModels) {
					end = len(allModels)
				}
				if !flushChunk(allModels[start:end]) {
					return
				}
			}
			return
		}

		defer rows.Close()
		for rows.Next() {
			inst, err := scanRow()
			if err != nil {
				yield(zero, err)
				return
			}
			if inst == nil {
				continue
			}
			typed, err := castModel[T](inst)
			if err != nil {
				yield(zero, err)
				return
			}
			if !yield(typed, nil) {
				return
			}
		}
		if err := rows.Err(); err != nil {
			yield(zero, db.TranslateError(err))
			return
		}
	}
}

func isValidExplainOptionName(name string) bool {
	if name == "" || strings.Contains(name, "--") {
		return false
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		if c > 127 {
			return false
		}
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_' {
			continue
		}
		return false
	}
	return true
}

func formatExplainQuery(b backend.Backend, cfg explainConfig) (string, error) {
	vendor := ""
	display := ""
	if b != nil {
		vendor = b.Vendor()
		display = b.DisplayName()
	}

	var allowedFormats map[string]bool
	var allowedOptions map[string]bool
	switch vendor {
	case "postgresql":
		allowedFormats = map[string]bool{"TEXT": true, "JSON": true, "XML": true, "YAML": true}
		allowedOptions = map[string]bool{
			"ANALYZE": true, "VERBOSE": true, "COSTS": true, "SETTINGS": true,
			"BUFFERS": true, "WAL": true, "TIMING": true, "SUMMARY": true,
			"GENERIC_PLAN": true, "MEMORY": true, "SERIALIZE": true,
		}
	default:
		allowedFormats = map[string]bool{}
		allowedOptions = map[string]bool{}
	}

	if cfg.format != "" {
		upperFmt := strings.ToUpper(cfg.format)
		if !allowedFormats[upperFmt] {
			if len(allowedFormats) == 0 {
				return "", &ValueError{Message: fmt.Sprintf("%s is not a recognized format. %s does not support any formats.", upperFmt, display)}
			}
			allowedList := make([]string, 0, len(allowedFormats))
			for f := range allowedFormats {
				allowedList = append(allowedList, f)
			}
			sort.Strings(allowedList)
			return "", &ValueError{Message: fmt.Sprintf("%s is not a recognized format. Allowed formats: %s", upperFmt, strings.Join(allowedList, ", "))}
		}
	}

	var unknown []string
	var optParts []string
	if len(cfg.options) > 0 {
		keys := make([]string, 0, len(cfg.options))
		for k := range cfg.options {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			if !isValidExplainOptionName(k) {
				return "", &ValueError{Message: fmt.Sprintf("Invalid option name: '%s'", k)}
			}
			upper := strings.ToUpper(k)
			if !allowedOptions[upper] {
				unknown = append(unknown, upper)
				continue
			}
			val := cfg.options[k]
			switch v := val.(type) {
			case bool:
				if v {
					optParts = append(optParts, upper+" true")
				} else {
					optParts = append(optParts, upper+" false")
				}
			case string:
				optParts = append(optParts, upper+" "+strings.ToUpper(v))
			default:
				optParts = append(optParts, fmt.Sprintf("%s %v", upper, v))
			}
		}
	}
	if len(unknown) > 0 {
		return "", &ValueError{Message: fmt.Sprintf("Unknown options: %s", strings.Join(unknown, ", "))}
	}

	if vendor == "sqlite" {
		return "EXPLAIN QUERY PLAN", nil
	}
	var parts []string
	if cfg.analyze {
		parts = append(parts, "ANALYZE")
	}
	if cfg.format != "" {
		parts = append(parts, "FORMAT "+strings.ToUpper(cfg.format))
	}
	parts = append(parts, optParts...)
	if len(parts) > 0 {
		return fmt.Sprintf("EXPLAIN (%s)", strings.Join(parts, ", ")), nil
	}
	return "EXPLAIN", nil
}

// Explain executes an EXPLAIN statement for the QuerySet's SQL query and returns the plan text.
func (qs *QuerySet[T]) Explain(ctx context.Context, opts ...ExplainOption) (string, error) {
	if qs.err != nil {
		return "", qs.err
	}
	var cfg explainConfig
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	db, err := qs.resolveDB()
	if err != nil {
		return "", err
	}
	if err := checkSelectForUpdateTx(ctx, db, qs.query); err != nil {
		return "", err
	}
	b := db.Backend()
	prefix, err := formatExplainQuery(b, cfg)
	if err != nil {
		return "", err
	}
	sqlStr, args, err := NewSQLCompiler(qs.query, b).AsSQL(true, true)
	if err != nil {
		return "", err
	}
	rows, err := db.QueryContext(ctx, prefix+" "+sqlStr, args...)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	cols, _ := rows.Columns()
	var lines []string
	for rows.Next() {
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return "", db.TranslateError(err)
		}
		parts := make([]string, len(vals))
		for i, v := range vals {
			if b, ok := v.([]byte); ok {
				parts[i] = string(b)
			} else {
				parts[i] = fmt.Sprint(v)
			}
		}
		lines = append(lines, strings.Join(parts, " | "))
	}
	return strings.Join(lines, "\n"), rows.Err()
}

// Raw returns a RawQuerySet[T] executing rawSQL with params.
func (qs *QuerySet[T]) Raw(rawSQL string, params ...any) *RawQuerySet[T] {
	return &RawQuerySet[T]{
		meta:            qs.meta,
		db:              qs.db,
		conns:           qs.conns,
		usingAlias:      qs.usingAlias,
		rawSQL:          rawSQL,
		params:          params,
		prefetchLookups: clonePrefetchSpecs(qs.prefetchLookups),
	}
}

// --- ValuesQuerySet ---

// ValuesQuerySet is a chainable QuerySet variant returning maps, value tuples, or flat slices.
type ValuesQuerySet struct {
	base           *QuerySet[Model]
	fields         []string
	explicitFields bool
}

func newValuesQuerySet(base *QuerySet[Model], fields ...string) *ValuesQuerySet {
	v := &ValuesQuerySet{
		base:           base,
		fields:         append([]string(nil), fields...),
		explicitFields: len(fields) > 0,
	}
	if v.base.err != nil {
		return v
	}
	if q := v.base.query; q != nil && q.GroupByAll && len(q.GroupBy) == 0 && q.DefaultCols && q.Model != nil {
		for _, pkf := range q.Model.PKFields() {
			q.GroupBy = append(q.GroupBy, pkf.GetCol(q.GetInitialAlias()))
		}
	}
	if err := v.maskAnnotationsForValues(fields); err != nil {
		v.base.err = err
		return v
	}
	if err := v.applyFields(); err != nil {
		v.base.err = err
	}
	return v
}

func (v *ValuesQuerySet) maskAnnotationsForValues(fields []string) error {
	if len(fields) == 0 || v.base == nil || v.base.query == nil {
		return nil
	}
	q := v.base.query
	mask := make(map[string]bool)
	for _, f := range fields {
		parts := strings.Split(f, LookupSep)
		matched := false
		for i := len(parts); i >= 1; i-- {
			cand := strings.Join(parts[:i], LookupSep)
			if _, ok := q.Annotations[cand]; ok {
				if q.AnnotationMask != nil {
					if selected, exists := q.AnnotationMask[cand]; exists && !selected {
						return dberr.NewFieldError(fmt.Sprintf("Cannot select the '%s' alias. Use annotate() to promote it.", cand), nil)
					}
				}
				mask[cand] = true
				matched = true
				break
			}
		}
		if !matched {
			if _, ok := q.Annotations[f]; ok {
				mask[f] = true
			}
		}
	}
	q.AnnotationMask = mask
	return nil
}

func (v *ValuesQuerySet) applyFields() error {
	q := v.base.query
	fieldNames := v.fields
	if len(fieldNames) == 0 && v.base.meta != nil {
		for _, f := range v.base.meta.ConcreteFields {
			if f.Attname() != "" {
				fieldNames = append(fieldNames, f.Attname())
			} else {
				fieldNames = append(fieldNames, f.Name())
			}
		}
		for _, k := range q.AnnotationOrder {
			if q.AnnotationMask == nil || q.AnnotationMask[k] {
				fieldNames = append(fieldNames, k)
			}
		}
		for _, k := range q.ExtraSelectOrder {
			if k != "_prefetch_related_val" {
				fieldNames = append(fieldNames, k)
			}
		}
	}
	q.clearSelectFields()
	if err := q.AddFields(fieldNames, true); err != nil {
		return err
	}
	v.fields = fieldNames
	return nil
}

func isValidExtraIdent(s string) bool {
	if s == "" {
		return false
	}
	for i, r := range s {
		isLetter := (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || r == '_'
		isDigit := r >= '0' && r <= '9'
		if i == 0 {
			if !isLetter {
				return false
			}
		} else if !isLetter && !isDigit {
			return false
		}
	}
	return true
}

func (v *ValuesQuerySet) clone() *ValuesQuerySet {
	return &ValuesQuerySet{
		base:           v.base.clone(),
		fields:         append([]string(nil), v.fields...),
		explicitFields: v.explicitFields,
	}
}

func (v *ValuesQuerySet) All() *ValuesQuerySet { return v.clone() }
func (v *ValuesQuerySet) RawQuery() *Query   { return v.base.query }
func (v *ValuesQuerySet) Err() error         { return v.base.err }
func (v *ValuesQuerySet) Ordered() bool        { return v != nil && v.base.Ordered() }
func (v *ValuesQuerySet) HasResultCache() bool { return v != nil && v.base.HasResultCache() }
func (v *ValuesQuerySet) InBulk(_ context.Context, _ []any, _ ...string) (map[any]Model, error) {
	return nil, dberr.NewFieldError("in_bulk() cannot be used with values() or values_list().", nil)
}
func (v *ValuesQuerySet) None() *ValuesQuerySet {
	cp := v.clone()
	cp.base.query.SetEmpty()
	return cp
}
func (v *ValuesQuerySet) Filter(args ...any) *ValuesQuerySet {
	cp := v.clone()
	cp.base = cp.base.Filter(args...)
	return cp
}
func (v *ValuesQuerySet) Exclude(args ...any) *ValuesQuerySet {
	cp := v.clone()
	cp.base = cp.base.Exclude(args...)
	return cp
}
func (v *ValuesQuerySet) OrderBy(fields ...any) *ValuesQuerySet {
	cp := v.clone()
	cp.base = cp.base.OrderBy(fields...)
	return cp
}
func (v *ValuesQuerySet) Reverse() *ValuesQuerySet {
	cp := v.clone()
	cp.base = cp.base.Reverse()
	return cp
}
func (v *ValuesQuerySet) Distinct(fields ...string) *ValuesQuerySet {
	cp := v.clone()
	cp.base = cp.base.Distinct(fields...)
	return cp
}
func (v *ValuesQuerySet) SelectRelated(_ ...string) *ValuesQuerySet {
	cp := v.clone()
	if cp.base.err == nil {
		cp.base.err = dberr.NewFieldError("Cannot call select_related() after .values() or .values_list()", nil)
	}
	return cp
}
func (v *ValuesQuerySet) Only(_ ...string) *ValuesQuerySet {
	cp := v.clone()
	if cp.base.err == nil {
		cp.base.err = dberr.NewFieldError("Cannot call only() after .values() or .values_list()", nil)
	}
	return cp
}
func (v *ValuesQuerySet) Defer(_ ...string) *ValuesQuerySet {
	cp := v.clone()
	if cp.base.err == nil {
		cp.base.err = dberr.NewFieldError("Cannot call defer() after .values() or .values_list()", nil)
	}
	return cp
}
func (v *ValuesQuerySet) Slice(start, stop int64) *ValuesQuerySet {
	cp := v.clone()
	cp.base = cp.base.Slice(start, stop)
	return cp
}
func (v *ValuesQuerySet) Limit(n int64) *ValuesQuerySet {
	cp := v.clone()
	cp.base = cp.base.Limit(n)
	return cp
}
func (v *ValuesQuerySet) Offset(n int64) *ValuesQuerySet {
	cp := v.clone()
	cp.base = cp.base.Offset(n)
	return cp
}
func (v *ValuesQuerySet) Using(alias string) *ValuesQuerySet {
	cp := v.clone()
	cp.base = cp.base.Using(alias)
	return cp
}
func (v *ValuesQuerySet) UsingDB(db *conn.DB) *ValuesQuerySet {
	cp := v.clone()
	cp.base = cp.base.UsingDB(db)
	return cp
}
func (v *ValuesQuerySet) Annotate(annotations map[string]Expression) *ValuesQuerySet {
	cp := v.clone()
	cp.base = cp.base.Annotate(annotations)
	if cp.base.err == nil {
		_ = cp.applyFields()
		if q := cp.base.query; q != nil && q.GroupByAll {
			if len(q.GroupBy) == 0 {
				for i, sel := range q.Select {
					if sel == nil || sel.ContainsAggregate() {
						continue
					}
					if _, isCol := sel.(*Col); !isCol && i < len(q.ValuesSelect) && q.ValuesSelect[i] != "" {
						q.GroupBy = append(q.GroupBy, NewRef(q.ValuesSelect[i], sel.Clone()))
					} else {
						q.GroupBy = append(q.GroupBy, sel.Clone())
					}
				}
			}
			inGroupBy := make(map[string]struct{})
			for _, g := range q.GroupBy {
				if r, ok := g.(*Ref); ok && r != nil {
					inGroupBy[r.Refs] = struct{}{}
				}
			}
			for _, k := range q.AnnotationOrder {
				if q.AnnotationMask != nil && !q.AnnotationMask[k] {
					continue
				}
				if containsString(q.ValuesSelect, k) {
					continue
				}
				if _, exists := inGroupBy[k]; exists {
					continue
				}
				ann := q.Annotations[k]
				if ann != nil && !ann.ContainsAggregate() && len(collectGroupByExprs(ann, q, false)) > 0 {
					q.GroupBy = append(q.GroupBy, NewRef(k, ann))
					inGroupBy[k] = struct{}{}
				}
			}
		}
	}
	return cp
}
func (v *ValuesQuerySet) ValuesQuery(fields ...string) *ValuesQuerySet {
	cp := v.clone()
	if cp.base.query != nil && len(cp.base.query.GroupBy) == 0 {
		for i, sel := range cp.base.query.Select {
			if sel == nil || sel.ContainsAggregate() {
				continue
			}
			if _, isCol := sel.(*Col); !isCol && i < len(cp.base.query.ValuesSelect) && cp.base.query.ValuesSelect[i] != "" {
				cp.base.query.GroupBy = append(cp.base.query.GroupBy, NewRef(cp.base.query.ValuesSelect[i], sel.Clone()))
			} else {
				cp.base.query.GroupBy = append(cp.base.query.GroupBy, sel.Clone())
			}
		}
	}
	cp.fields = append([]string(nil), fields...)
	cp.explicitFields = len(fields) > 0
	if cp.base.err == nil {
		if err := cp.maskAnnotationsForValues(fields); err != nil {
			cp.base.err = err
			return cp
		}
		if err := cp.applyFields(); err != nil {
			cp.base.err = err
		}
	}
	return cp
}
// ValuesListQuery narrows or replaces the selected fields on a ValuesQuerySet.
func (v *ValuesQuerySet) ValuesListQuery(fields ...string) *ValuesQuerySet {
	return v.ValuesQuery(fields...)
}

// ValuesQueryExpr narrows or replaces the selected fields and named expressions on a ValuesQuerySet.
func (v *ValuesQuerySet) ValuesQueryExpr(fields []string, exprs map[string]Expression) *ValuesQuerySet {
	cp := v.clone()
	selFields := append([]string(nil), fields...)
	if len(exprs) > 0 {
		keys := make([]string, 0, len(exprs))
		for k := range exprs {
			if err := checkAlias(k); err != nil {
				cp.base.err = err
				return cp
			}
			keys = append(keys, k)
		}
		sort.Strings(keys)
		cp = cp.Annotate(exprs)
		for _, k := range keys {
			if !containsString(selFields, k) {
				selFields = append(selFields, k)
			}
		}
	}
	return cp.ValuesQuery(selFields...)
}

func (v *ValuesQuerySet) ExtraOpts(opts ExtraArgs) *ValuesQuerySet {
	cp := v.clone()
	cp.base = cp.base.ExtraOpts(opts)
	if !cp.explicitFields && cp.base.err == nil {
		cp.fields = nil
		if err := cp.applyFields(); err != nil {
			cp.base.err = err
		}
	}
	return cp
}

// Extra adds raw SQL select expressions to a ValuesQuerySet.
func (v *ValuesQuerySet) Extra(selectMap map[string]string, params ...any) *ValuesQuerySet {
	return v.ExtraOpts(ExtraArgs{
		Select:       selectMap,
		SelectParams: params,
	})
}
func (v *ValuesQuerySet) Alias(aliases map[string]Expression) *ValuesQuerySet {
	cp := v.clone()
	cp.base = cp.base.Alias(aliases)
	return cp
}
func (v *ValuesQuerySet) Union(others ...*ValuesQuerySet) *ValuesQuerySet {
	cp := v.clone()
	qsOthers := make([]*QuerySet[Model], 0, len(others))
	for _, o := range others {
		if o != nil {
			qsOthers = append(qsOthers, o.base)
		}
	}
	cp.base = cp.base.Union(qsOthers...)
	return cp
}
func (v *ValuesQuerySet) UnionAll(others ...*ValuesQuerySet) *ValuesQuerySet {
	cp := v.clone()
	qsOthers := make([]*QuerySet[Model], 0, len(others))
	for _, o := range others {
		if o != nil {
			qsOthers = append(qsOthers, o.base)
		}
	}
	cp.base = cp.base.UnionAll(qsOthers...)
	return cp
}
func (v *ValuesQuerySet) Intersection(others ...*ValuesQuerySet) *ValuesQuerySet {
	cp := v.clone()
	qsOthers := make([]*QuerySet[Model], 0, len(others))
	for _, o := range others {
		if o != nil {
			qsOthers = append(qsOthers, o.base)
		}
	}
	cp.base = cp.base.Intersection(qsOthers...)
	return cp
}
func (v *ValuesQuerySet) Difference(others ...*ValuesQuerySet) *ValuesQuerySet {
	cp := v.clone()
	qsOthers := make([]*QuerySet[Model], 0, len(others))
	for _, o := range others {
		if o != nil {
			qsOthers = append(qsOthers, o.base)
		}
	}
	cp.base = cp.base.Difference(qsOthers...)
	return cp
}
func (v *ValuesQuerySet) Count(ctx context.Context) (int64, error)  { return v.base.Count(ctx) }
func (v *ValuesQuerySet) Exists(ctx context.Context) (bool, error)  { return v.base.Exists(ctx) }
func (v *ValuesQuerySet) Contains(_ context.Context, _ Model) (bool, error) {
	if v.base != nil && v.base.err != nil {
		return false, v.base.err
	}
	return false, dberr.NewFieldError("Cannot call QuerySet.contains() after .values() or .values_list().", nil)
}
func (v *ValuesQuerySet) Explain(ctx context.Context, opts ...ExplainOption) (string, error) {
	return v.base.Explain(ctx, opts...)
}
func (v *ValuesQuerySet) Delete(ctx context.Context) (int64, map[string]int64, error) {
	if v.base != nil && v.base.err != nil {
		return 0, nil, v.base.err
	}
	return 0, nil, dberr.NewFieldError("Cannot call delete() after .values() or .values_list().", nil)
}
func (v *ValuesQuerySet) Aggregate(ctx context.Context, aggs map[string]Expression) (map[string]any, error) {
	return v.base.Aggregate(ctx, aggs)
}

func (v *ValuesQuerySet) executeSelect(ctx context.Context) ([]string, [][]any, error) {
	if v.base.err != nil {
		return nil, nil, v.base.err
	}
	db, err := v.base.resolveDB()
	if err != nil {
		return nil, nil, err
	}
	if err := checkSelectForUpdateTx(ctx, db, v.base.query); err != nil {
		return nil, nil, err
	}
	b := db.Backend()
	compiler := NewSQLCompiler(v.base.query, b)
	sqlStr, args, err := compiler.AsSQL(true, true)
	if err != nil {
		if err == dberr.ErrEmptyResultSet {
			return nil, nil, nil
		}
		return nil, nil, err
	}
	var visibleIndices []int
	var names []string
	for i, si := range compiler.Select {
		if si.Hidden {
			continue
		}
		visibleIndices = append(visibleIndices, i)
		if i < len(v.base.query.ValuesSelect) {
			names = append(names, v.base.query.ValuesSelect[i])
		} else if si.ColAlias != "" {
			names = append(names, si.ColAlias)
		} else {
			names = append(names, fmt.Sprintf("col%d", i+1))
		}
	}
	rows, err := db.QueryContext(ctx, sqlStr, args...)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()

	sqlCols, _ := rows.Columns()
	scanCols := len(compiler.Select)
	if len(sqlCols) > scanCols {
		scanCols = len(sqlCols)
	}

	var result [][]any
	for rows.Next() {
		vals := make([]any, scanCols)
		ptrs := make([]any, scanCols)
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, nil, db.TranslateError(err)
		}
		visibleRow := make([]any, 0, len(visibleIndices))
		for _, i := range visibleIndices {
			si := compiler.Select[i]
			if vals[i] != nil {
				var field Field
				if si.Target != nil {
					field = si.Target
				} else if si.Expr != nil {
					field, _ = si.Expr.GetOutputField()
				}
				if field != nil {
					if conv, err := field.FromDBValue(vals[i], si.Expr, b); err == nil {
						vals[i] = conv
					}
				}
			}
			visibleRow = append(visibleRow, vals[i])
		}
		if groups := v.base.query.ValuesFieldGroups; len(groups) > 0 {
			groupedRow := make([]any, 0, len(groups))
			pos := 0
			for _, g := range groups {
				w := g.Width
				if w <= 1 {
					if pos < len(visibleRow) {
						groupedRow = append(groupedRow, visibleRow[pos])
					}
					pos++
				} else {
					end := pos + w
					if end > len(visibleRow) {
						end = len(visibleRow)
					}
					tup := make([]any, end-pos)
					copy(tup, visibleRow[pos:end])
					groupedRow = append(groupedRow, tup)
					pos = end
				}
			}
			for pos < len(visibleRow) {
				groupedRow = append(groupedRow, visibleRow[pos])
				pos++
			}
			result = append(result, groupedRow)
		} else {
			result = append(result, visibleRow)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, nil, db.TranslateError(err)
	}
	if groups := v.base.query.ValuesFieldGroups; len(groups) > 0 {
		groupedNames := make([]string, 0, len(groups))
		pos := 0
		for _, g := range groups {
			groupedNames = append(groupedNames, g.Name)
			if g.Width <= 1 {
				pos++
			} else {
				pos += g.Width
			}
		}
		for pos < len(names) {
			groupedNames = append(groupedNames, names[pos])
			pos++
		}
		names = groupedNames
	}
	return names, result, nil
}

// Maps executes the ValuesQuerySet and returns []map[string]any.
func (v *ValuesQuerySet) Maps(ctx context.Context) ([]map[string]any, error) {
	names, rows, err := v.executeSelect(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]map[string]any, len(rows))
	for i, row := range rows {
		m := make(map[string]any, len(names))
		for j, name := range names {
			if j < len(row) {
				m[name] = row[j]
			}
		}
		out[i] = m
	}
	return out, nil
}

// Rows executes the ValuesQuerySet and returns [][]any.
func (v *ValuesQuerySet) Rows(ctx context.Context) ([][]any, error) {
	_, rows, err := v.executeSelect(ctx)
	return rows, err
}

// Flat executes a single-field ValuesQuerySet and returns []any.
func (v *ValuesQuerySet) Flat(ctx context.Context) ([]any, error) {
	if len(v.fields) > 1 {
		return nil, dberr.NewFieldError("Flat() is not valid when ValuesList is called with more than one field.", nil)
	}
	_, rows, err := v.executeSelect(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]any, len(rows))
	for i, r := range rows {
		if len(r) > 0 {
			out[i] = r[0]
		}
	}
	return out, nil
}

// Get executes the ValuesQuerySet expecting a single row map.
func (v *ValuesQuerySet) Get(ctx context.Context, args ...any) (map[string]any, error) {
	cp := v.clone()
	if len(args) > 0 {
		cp = cp.Filter(args...)
	}
	if cp.base.err != nil {
		return nil, cp.base.err
	}
	cp = cp.Limit(maxGetResults)
	items, err := cp.Maps(ctx)
	if err != nil {
		return nil, err
	}
	objName := "Model"
	if v.base.meta != nil {
		objName = v.base.meta.ObjectName
	}
	if len(items) == 0 {
		return nil, dberr.NewDoesNotExistError(objName, "", nil)
	}
	if len(items) > 1 {
		return nil, dberr.NewMultipleObjectsReturnedError(objName, len(items), "", nil)
	}
	return items[0], nil
}

// Update performs a bulk SQL UPDATE on all rows matching the underlying QuerySet.
func (v *ValuesQuerySet) Update(ctx context.Context, updates KV) (int64, error) {
	return v.base.Update(ctx, updates)
}

// First returns the first row map or nil if empty.
func (v *ValuesQuerySet) First(ctx context.Context) (map[string]any, error) {
	if v.base.err != nil {
		return nil, v.base.err
	}
	ordered := v
	if !v.base.query.HasOrdering() {
		if hasUnorderedAggregationGrouping(v.base.query) {
			return nil, dberr.NewFieldError("Cannot use QuerySet.First() on an unordered queryset performing aggregation. Add an ordering with OrderBy().", nil)
		}
		ordered = v.OrderBy("pk")
	}
	items, err := ordered.Limit(1).Maps(ctx)
	if err != nil || len(items) == 0 {
		return nil, err
	}
	return items[0], nil
}

// Last returns the last row map or nil if empty.
func (v *ValuesQuerySet) Last(ctx context.Context) (map[string]any, error) {
	if v.base.err != nil {
		return nil, v.base.err
	}
	var ordered *ValuesQuerySet
	if v.base.query.HasOrdering() {
		ordered = v.Reverse()
	} else {
		if hasUnorderedAggregationGrouping(v.base.query) {
			return nil, dberr.NewFieldError("Cannot use QuerySet.Last() on an unordered queryset performing aggregation. Add an ordering with OrderBy().", nil)
		}
		ordered = v.OrderBy("-pk")
	}
	items, err := ordered.Limit(1).Maps(ctx)
	if err != nil || len(items) == 0 {
		return nil, err
	}
	return items[0], nil
}

// --- RawQuerySet ---

// RawQuerySet executes a raw SQL query and maps columns onto T model instances.
type RawQuerySet[T Model] struct {
	meta            *ModelMeta
	db              *conn.DB
	conns           *conn.Connections
	usingAlias      string
	rawSQL          string
	params          []any
	translations    map[string]string
	prefetchLookups []*PrefetchSpec
	executed        bool
	resultCache     []T
}

func (r *RawQuerySet[T]) clone() *RawQuerySet[T] {
	cp := *r
	cp.executed = false
	cp.resultCache = nil
	cp.params = append([]any(nil), r.params...)
	if len(r.translations) > 0 {
		cp.translations = make(map[string]string, len(r.translations))
		for k, v := range r.translations {
			cp.translations[k] = v
		}
	}
	if len(r.prefetchLookups) > 0 {
		cp.prefetchLookups = make([]*PrefetchSpec, len(r.prefetchLookups))
		for i, p := range r.prefetchLookups {
			cp.prefetchLookups[i] = p.clone()
		}
	}
	return &cp
}

// Translations returns a cloned RawQuerySet with result column-to-field translations.
func (r *RawQuerySet[T]) Translations(tr map[string]string) *RawQuerySet[T] {
	cp := r.clone()
	if len(tr) == 0 {
		cp.translations = nil
		return cp
	}
	cp.translations = make(map[string]string, len(tr))
	for k, v := range tr {
		cp.translations[k] = v
	}
	return cp
}

// IsExecuted reports whether Fetch or Iterator has executed the underlying query.
func (r *RawQuerySet[T]) IsExecuted() bool {
	return r.executed
}

// String returns Django's RawQuerySet repr format.
func (r *RawQuerySet[T]) String() string {
	sqlStr := r.rawSQL
	if len(r.params) == 1 {
		if m, ok := r.params[0].(map[string]any); ok {
			for k, v := range m {
				sqlStr = strings.ReplaceAll(sqlStr, "%("+k+")s", fmt.Sprint(v))
			}
			return fmt.Sprintf("<RawQuerySet: %s>", sqlStr)
		}
	}
	for _, p := range r.params {
		sqlStr = strings.Replace(sqlStr, "%s", fmt.Sprint(p), 1)
	}
	return fmt.Sprintf("<RawQuerySet: %s>", sqlStr)
}

func (r *RawQuerySet[T]) Using(alias string) *RawQuerySet[T] {
	cp := r.clone()
	cp.usingAlias = alias
	conns := cp.conns
	if conns == nil && cp.db != nil {
		conns = cp.db.Connections()
		cp.conns = conns
	}
	if conns != nil && alias != "" {
		if db, err := conns.Get(alias); err == nil {
			cp.db = db
		}
	}
	return cp
}

func (r *RawQuerySet[T]) UsingDB(db *conn.DB) *RawQuerySet[T] {
	cp := r.clone()
	cp.db = db
	if db != nil {
		cp.usingAlias = db.Alias()
		if c := db.Connections(); c != nil {
			cp.conns = c
		}
	} else {
		cp.usingAlias = ""
	}
	return cp
}

type rawQuerySetMarker interface {
	isRawQuerySet()
}

func (r *RawQuerySet[T]) isRawQuerySet() {}

func (r *RawQuerySet[T]) PrefetchRelated(lookups ...any) *RawQuerySet[T] {
	cp := r.clone()
	if len(lookups) == 1 && lookups[0] == nil {
		cp.prefetchLookups = nil
		return cp
	}
	for _, raw := range lookups {
		switch v := raw.(type) {
		case string:
			cp.prefetchLookups = append(cp.prefetchLookups, &PrefetchSpec{PrefetchThrough: v, PrefetchTo: v})
		case *PrefetchSpec:
			if v != nil {
				cp.prefetchLookups = append(cp.prefetchLookups, v.clone())
			}
		}
	}
	return cp
}

// Fetch executes the raw query (or returns cached results if already executed) and maps rows to T.
func (r *RawQuerySet[T]) Fetch(ctx context.Context) ([]T, error) {
	if r.executed {
		out := make([]T, len(r.resultCache))
		copy(out, r.resultCache)
		return out, nil
	}
	res, err := r.Iterator(ctx)
	if err != nil {
		return nil, err
	}
	r.resultCache = res
	out := make([]T, len(res))
	copy(out, res)
	return out, nil
}

// Len executes Fetch and returns the number of returned instances.
func (r *RawQuerySet[T]) Len(ctx context.Context) (int, error) {
	res, err := r.Fetch(ctx)
	if err != nil {
		return 0, err
	}
	return len(res), nil
}

// Bool executes Fetch and returns true if at least one instance is returned.
func (r *RawQuerySet[T]) Bool(ctx context.Context) (bool, error) {
	res, err := r.Fetch(ctx)
	if err != nil {
		return false, err
	}
	return len(res) > 0, nil
}

// GetItem executes Fetch and returns the element at index.
func (r *RawQuerySet[T]) GetItem(ctx context.Context, index int) (T, error) {
	var zero T
	res, err := r.Fetch(ctx)
	if err != nil {
		return zero, err
	}
	if index < 0 || index >= len(res) {
		return zero, dberr.NewFieldError(fmt.Sprintf("RawQuerySet index %d out of range [0:%d]", index, len(res)), nil)
	}
	return res[index], nil
}

// Slice executes Fetch and returns elements in [start:stop].
func (r *RawQuerySet[T]) Slice(ctx context.Context, start, stop int) ([]T, error) {
	res, err := r.Fetch(ctx)
	if err != nil {
		return nil, err
	}
	if start < 0 {
		start = 0
	}
	if stop > len(res) {
		stop = len(res)
	}
	if start >= stop {
		return []T{}, nil
	}
	out := make([]T, stop-start)
	copy(out, res[start:stop])
	return out, nil
}

// Iterator executes the raw query fresh without reading or populating the result cache.
func (r *RawQuerySet[T]) Iterator(ctx context.Context) ([]T, error) {
	db, err := resolveRoutedDB(r.db, r.conns, r.usingAlias, r.meta, false, nil)
	if err != nil {
		return nil, err
	}
	b := db.Backend()
	sqlStr := r.rawSQL
	params := append([]any(nil), r.params...)
	if len(r.params) == 1 {
		if m, ok := r.params[0].(map[string]any); ok {
			sqlStr, params = expandNamedRawParams(sqlStr, m, b)
		}
	}
	if b != nil && len(params) > 0 {
		adapted := make([]any, len(params))
		ops := b.Operations()
		dtfParam := NewDateTimeField("")
		for i, p := range params {
			switch v := p.(type) {
			case time.Time:
				if prepped, pErr := dtfParam.GetDBPrepValue(v, b, false); pErr == nil {
					adapted[i] = prepped
				} else if av, err := ops.AdaptDatetimeValue(v); err == nil {
					adapted[i] = av
				} else {
					adapted[i] = v
				}
			case types.Date:
				if av, err := ops.AdaptDateValue(v); err == nil {
					adapted[i] = av
				} else {
					adapted[i] = v
				}
			case types.Time:
				if av, err := ops.AdaptTimeValue(v); err == nil {
					adapted[i] = av
				} else {
					adapted[i] = v
				}
			case Model:
				if v != nil {
					adapted[i] = v.PK()
				} else {
					adapted[i] = nil
				}
			default:
				adapted[i] = p
			}
		}
		params = adapted
	}
	rows, err := db.QueryContext(ctx, sqlStr, params...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	r.executed = true

	cols, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	colToField := make(map[string]Field)
	if r.meta != nil {
		byName := make(map[string]Field)
		for _, f := range r.meta.ConcreteFields {
			colToField[f.Column()] = f
			byName[f.Column()] = f
			byName[f.Attname()] = f
			byName[f.Name()] = f
		}
		for origCol, targetName := range r.translations {
			if f, ok := byName[targetName]; ok {
				colToField[origCol] = f
			}
		}
		if r.meta.PK != nil {
			hasPK := false
			for _, col := range cols {
				if f, ok := colToField[col]; ok && f.Attname() == r.meta.PK.Attname() {
					hasPK = true
					break
				}
			}
			if !hasPK {
				return nil, dberr.NewFieldDoesNotExistError(r.meta.ObjectName, r.meta.PK.Name(), "Raw query must include the primary key", nil)
			}
		}
	}

	var models []Model
	for rows.Next() {
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, db.TranslateError(err)
		}
		inst := newModelForMeta(r.meta)
		loaded := make(map[string]struct{})
		for i, col := range cols {
			if f, ok := colToField[col]; ok {
				conv, err := f.FromDBValue(vals[i], nil, b)
				if err != nil {
					return nil, err
				}
				if err := inst.SetFieldValue(f.Attname(), conv); err != nil {
					return nil, err
				}
				loaded[f.Attname()] = struct{}{}
			} else {
				inst.State().SetAnnotation(col, vals[i])
			}
		}
		inst.State().Adding = false
		inst.State().DB = db.Alias()
		if r.meta != nil {
			for _, f := range r.meta.ConcreteFields {
				if _, ok := loaded[f.Attname()]; !ok {
					inst.State().MarkDeferred(f.Attname())
				}
			}
		}
		models = append(models, inst)
	}
	if err := rows.Err(); err != nil {
		return nil, db.TranslateError(err)
	}
	if len(r.prefetchLookups) > 0 && len(models) > 0 {
		lookups := make([]any, len(r.prefetchLookups))
		for i, p := range r.prefetchLookups {
			lookups[i] = p
		}
		if err := prefetchRunner(ctx, db, models, lookups...); err != nil {
			return nil, err
		}
	}
	out := make([]T, len(models))
	for i, m := range models {
		typed, err := castModel[T](m)
		if err != nil {
			return nil, err
		}
		out[i] = typed
	}
	return out, nil
}

func expandNamedRawParams(rawSQL string, m map[string]any, b backend.Backend) (string, []any) {
	var sb strings.Builder
	var args []any
	idx := 0
	for i := 0; i < len(rawSQL); {
		if i+1 < len(rawSQL) && rawSQL[i] == '%' && rawSQL[i+1] == '(' {
			end := strings.Index(rawSQL[i+2:], ")s")
			if end >= 0 {
				key := rawSQL[i+2 : i+2+end]
				if val, ok := m[key]; ok {
					idx++
					ph := "?"
					if b != nil {
						ph = b.Operations().Placeholder(idx)
					}
					sb.WriteString(ph)
					args = append(args, val)
					i += 2 + end + 2
					continue
				}
			}
		}
		sb.WriteByte(rawSQL[i])
		i++
	}
	return sb.String(), args
}

// --- Internal Helpers ---

func checkSelectForUpdateTx(ctx context.Context, db *conn.DB, q *Query) error {
	if q == nil || !q.SelectForUpdate || db == nil {
		return nil
	}
	f := db.Features()
	if f == nil || !f.SupportsSelectForUpdate() {
		return nil
	}
	if f.SupportsTransactions() && conn.GetAutocommit(ctx, db) {
		return dberr.NewTransactionManagementError("select_for_update cannot be used outside of a transaction.", nil)
	}
	return nil
}

func executeRawSelect(ctx context.Context, db *conn.DB, q *Query) ([][]any, error) {
	if err := checkSelectForUpdateTx(ctx, db, q); err != nil {
		return nil, err
	}
	compiler := NewSQLCompiler(q, db.Backend())
	sqlStr, args, err := compiler.AsSQL(true, true)
	if err != nil {
		if err == dberr.ErrEmptyResultSet {
			return nil, nil
		}
		return nil, err
	}
	rows, err := db.QueryContext(ctx, sqlStr, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	cols := len(compiler.Select)
	if cols == 0 {
		sqlCols, _ := rows.Columns()
		cols = len(sqlCols)
	}
	var out [][]any
	for rows.Next() {
		vals := make([]any, cols)
		ptrs := make([]any, cols)
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, db.TranslateError(err)
		}
		out = append(out, vals)
	}
	return out, rows.Err()
}

func castModel[T Model](m Model) (T, error) {
	var zero T
	if m == nil {
		return zero, nil
	}
	if typed, ok := m.(T); ok {
		return typed, nil
	}
	return zero, dberr.NewFieldError(fmt.Sprintf("cannot convert %T to target model type %T", m, zero), nil)
}

func toInt64Any(v any) (int64, error) {
	rv := reflect.ValueOf(v)
	switch rv.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return rv.Int(), nil
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return int64(rv.Uint()), nil
	case reflect.Float32, reflect.Float64:
		return int64(rv.Float()), nil
	default:
		return 0, fmt.Errorf("cannot convert %T to int64", v)
	}
}
