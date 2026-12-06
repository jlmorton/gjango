package orm

import (
	"context"
	"iter"
	"time"

	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/db/types"
)

// Manager is a typed model manager modeled on Django 5.2's models.Manager,
// providing QuerySet construction and delegating all QuerySet methods.
type Manager[T Model] struct {
	db         *conn.DB
	meta       *ModelMeta
	conns      *conn.Connections
	usingAlias string
	opts       []QuerySetOption[T]
	isBase     bool
}

// NewManager constructs a Manager[T] bound to db and meta.
func NewManager[T Model](db *conn.DB, meta *ModelMeta, opts ...QuerySetOption[T]) *Manager[T] {
	return &Manager[T]{
		db:   db,
		meta: meta,
		opts: append([]QuerySetOption[T](nil), opts...),
	}
}

// NewBaseManager constructs an unfiltered base Manager[T] bound to db and meta,
// bypassing ModelMeta.DefaultManagerFilter unless ModelMeta.BaseManagerUsesDefault is true.
func NewBaseManager[T Model](db *conn.DB, meta *ModelMeta, opts ...QuerySetOption[T]) *Manager[T] {
	return &Manager[T]{
		db:     db,
		meta:   meta,
		opts:   append([]QuerySetOption[T](nil), opts...),
		isBase: true,
	}
}

// Objects is a Django-style alias for NewManager[T](db, meta, opts...).
func Objects[T Model](db *conn.DB, meta *ModelMeta, opts ...QuerySetOption[T]) *Manager[T] {
	return NewManager[T](db, meta, opts...)
}

// WithConnections attaches a *conn.Connections registry to the Manager and returns a copy.
func (m *Manager[T]) WithConnections(conns *conn.Connections) *Manager[T] {
	cp := *m
	cp.conns = conns
	return &cp
}

// DB returns the Manager's underlying *conn.DB.
func (m *Manager[T]) DB() *conn.DB {
	return m.db
}

// DBAlias returns the Manager's configured database alias or the router's default read DB alias.
func (m *Manager[T]) DBAlias() string {
	if m.usingAlias != "" {
		return m.usingAlias
	}
	alias, err := DefaultRouter().DBForRead(m.meta, nil)
	if err == nil && alias != "" {
		return alias
	}
	if m.db != nil && m.db.Alias() != "" {
		return m.db.Alias()
	}
	return conn.DefaultAlias
}

// ModelMeta returns the Manager's *ModelMeta.
func (m *Manager[T]) ModelMeta() *ModelMeta {
	return m.meta
}

// GetQuerySet returns a fresh QuerySet[T] for this Manager.
func (m *Manager[T]) GetQuerySet() *QuerySet[T] {
	qs := NewQuerySet[T](m.db, m.meta)
	if m.meta != nil && m.meta.DefaultManagerFilter != nil && (!m.isBase || m.meta.BaseManagerUsesDefault) {
		filtered := m.meta.DefaultManagerFilter(NewQuerySet[Model](m.db, m.meta))
		if filtered != nil {
			if filtered.err != nil {
				qs.err = filtered.err
			} else {
				if filtered.query != nil {
					qs.query = filtered.query.Clone()
				}
				qs.prefetchLookups = clonePrefetchSpecs(filtered.prefetchLookups)
			}
		}
	}
	if m.conns != nil {
		WithQuerySetConnections[T](m.conns)(qs)
	}
	for _, opt := range m.opts {
		if opt != nil {
			opt(qs)
		}
	}
	if m.usingAlias != "" {
		qs = qs.Using(m.usingAlias)
	}
	return qs
}

// GetQuerySetForInstance returns a fresh QuerySet[T] carrying inst as router hint.
func (m *Manager[T]) GetQuerySetForInstance(inst Model) *QuerySet[T] {
	qs := m.GetQuerySet()
	qs.hintInstance = inst
	return qs
}

// DBManager returns a copy of this Manager bound to a connection alias (string) or *conn.DB.
func (m *Manager[T]) DBManager(dbOrAlias any) *Manager[T] {
	cp := *m
	switch v := dbOrAlias.(type) {
	case string:
		cp.usingAlias = v
		conns := cp.conns
		if conns == nil && cp.db != nil {
			conns = cp.db.Connections()
		}
		if conns != nil && v != "" {
			if db, err := conns.Get(v); err == nil {
				cp.db = db
			}
		}
	case *conn.DB:
		cp.db = v
		if v != nil {
			cp.usingAlias = v.Alias()
			if c := v.Connections(); c != nil {
				cp.conns = c
			}
		} else {
			cp.usingAlias = ""
		}
	}
	return &cp
}

// Using returns a QuerySet[T] bound to a connection alias (string) or *conn.DB.
func (m *Manager[T]) Using(dbOrAlias any) *QuerySet[T] {
	qs := m.GetQuerySet()
	switch v := dbOrAlias.(type) {
	case string:
		return qs.Using(v)
	case *conn.DB:
		return qs.UsingDB(v)
	default:
		return qs
	}
}

// UsingDB returns a copy of this Manager bound to db.
func (m *Manager[T]) UsingDB(db *conn.DB) *Manager[T] {
	cp := *m
	cp.db = db
	if db != nil {
		cp.usingAlias = db.Alias()
		if c := db.Connections(); c != nil {
			cp.conns = c
		}
	} else {
		cp.usingAlias = ""
	}
	return &cp
}

// --- Delegated QuerySet Methods ---

func (m *Manager[T]) All() *QuerySet[T]                  { return m.GetQuerySet() }
func (m *Manager[T]) None() *QuerySet[T]                 { return m.GetQuerySet().None() }
func (m *Manager[T]) Filter(args ...any) *QuerySet[T]        { return m.GetQuerySet().Filter(args...) }
func (m *Manager[T]) ComplexFilter(filterObj any) *QuerySet[T] {
	return m.GetQuerySet().ComplexFilter(filterObj)
}
func (m *Manager[T]) Exclude(args ...any) *QuerySet[T]   { return m.GetQuerySet().Exclude(args...) }
func (m *Manager[T]) OrderBy(fields ...any) *QuerySet[T] { return m.GetQuerySet().OrderBy(fields...) }
func (m *Manager[T]) Reverse() *QuerySet[T]              { return m.GetQuerySet().Reverse() }
func (m *Manager[T]) Distinct(fields ...string) *QuerySet[T] {
	return m.GetQuerySet().Distinct(fields...)
}
func (m *Manager[T]) Only(fields ...string) *QuerySet[T]  { return m.GetQuerySet().Only(fields...) }
func (m *Manager[T]) Defer(fields ...string) *QuerySet[T] { return m.GetQuerySet().Defer(fields...) }
func (m *Manager[T]) SelectRelated(fields ...string) *QuerySet[T] {
	return m.GetQuerySet().SelectRelated(fields...)
}
func (m *Manager[T]) PrefetchRelated(lookups ...any) *QuerySet[T] {
	return m.GetQuerySet().PrefetchRelated(lookups...)
}
func (m *Manager[T]) Annotate(annotations map[string]Expression) *QuerySet[T] {
	return m.GetQuerySet().Annotate(annotations)
}
func (m *Manager[T]) Alias(aliases map[string]Expression) *QuerySet[T] {
	return m.GetQuerySet().Alias(aliases)
}
func (m *Manager[T]) ExtraOpts(opts ExtraArgs) *QuerySet[T] {
	return m.GetQuerySet().ExtraOpts(opts)
}
func (m *Manager[T]) Extra(selectMap map[string]string, params ...any) *QuerySet[T] {
	return m.GetQuerySet().Extra(selectMap, params...)
}
func (m *Manager[T]) ExtraWithOrderBy(selectMap map[string]string, orderBy []string, params ...any) *QuerySet[T] {
	return m.GetQuerySet().ExtraWithOrderBy(selectMap, orderBy, params...)
}
func (m *Manager[T]) Slice(start, stop int64) *QuerySet[T] { return m.GetQuerySet().Slice(start, stop) }
func (m *Manager[T]) Limit(n int64) *QuerySet[T]           { return m.GetQuerySet().Limit(n) }
func (m *Manager[T]) Offset(n int64) *QuerySet[T]          { return m.GetQuerySet().Offset(n) }
func (m *Manager[T]) SelectForUpdate(opts ...ForUpdateOption) *QuerySet[T] {
	return m.GetQuerySet().SelectForUpdate(opts...)
}
func (m *Manager[T]) ValuesQuery(fields ...string) *ValuesQuerySet {
	return m.GetQuerySet().ValuesQuery(fields...)
}
func (m *Manager[T]) ValuesQueryExpr(fields []string, exprs map[string]Expression) *ValuesQuerySet {
	return m.GetQuerySet().ValuesQueryExpr(fields, exprs)
}
func (m *Manager[T]) ValuesListQuery(fields ...string) *ValuesQuerySet {
	return m.GetQuerySet().ValuesListQuery(fields...)
}
func (m *Manager[T]) ValuesListQueryExpr(items ...any) *ValuesQuerySet {
	return m.GetQuerySet().ValuesListQueryExpr(items...)
}
func (m *Manager[T]) Raw(rawSQL string, params ...any) *RawQuerySet[T] {
	return m.GetQuerySet().Raw(rawSQL, params...)
}
func (m *Manager[T]) Union(others ...*QuerySet[T]) *QuerySet[T] {
	return m.GetQuerySet().Union(others...)
}
func (m *Manager[T]) UnionAll(others ...*QuerySet[T]) *QuerySet[T] {
	return m.GetQuerySet().UnionAll(others...)
}
func (m *Manager[T]) Intersection(others ...*QuerySet[T]) *QuerySet[T] {
	return m.GetQuerySet().Intersection(others...)
}
func (m *Manager[T]) Difference(others ...*QuerySet[T]) *QuerySet[T] {
	return m.GetQuerySet().Difference(others...)
}

func (m *Manager[T]) Fetch(ctx context.Context) ([]T, error) { return m.GetQuerySet().Fetch(ctx) }
func (m *Manager[T]) List(ctx context.Context) ([]T, error)  { return m.GetQuerySet().List(ctx) }
func (m *Manager[T]) Get(ctx context.Context, args ...any) (T, error) {
	return m.GetQuerySet().Get(ctx, args...)
}
func (m *Manager[T]) First(ctx context.Context) (T, error) { return m.GetQuerySet().First(ctx) }
func (m *Manager[T]) Last(ctx context.Context) (T, error)  { return m.GetQuerySet().Last(ctx) }
func (m *Manager[T]) Earliest(ctx context.Context, fields ...string) (T, error) {
	return m.GetQuerySet().Earliest(ctx, fields...)
}
func (m *Manager[T]) Latest(ctx context.Context, fields ...string) (T, error) {
	return m.GetQuerySet().Latest(ctx, fields...)
}
func (m *Manager[T]) Count(ctx context.Context) (int64, error) { return m.GetQuerySet().Count(ctx) }
func (m *Manager[T]) Exists(ctx context.Context) (bool, error) { return m.GetQuerySet().Exists(ctx) }
func (m *Manager[T]) Contains(ctx context.Context, obj Model) (bool, error) {
	return m.GetQuerySet().Contains(ctx, obj)
}
func (m *Manager[T]) Aggregate(ctx context.Context, aggs map[string]Expression) (map[string]any, error) {
	return m.GetQuerySet().Aggregate(ctx, aggs)
}
func (m *Manager[T]) Values(ctx context.Context, fields ...string) ([]map[string]any, error) {
	return m.GetQuerySet().Values(ctx, fields...)
}
func (m *Manager[T]) ValuesList(ctx context.Context, fields ...string) ([][]any, error) {
	return m.GetQuerySet().ValuesList(ctx, fields...)
}
func (m *Manager[T]) ValuesListFlat(ctx context.Context, field string) ([]any, error) {
	return m.GetQuerySet().ValuesListFlat(ctx, field)
}
func (m *Manager[T]) Dates(ctx context.Context, field, kind, order string) ([]types.Date, error) {
	return m.GetQuerySet().Dates(ctx, field, kind, order)
}
func (m *Manager[T]) DatesQuery(field, kind, order string) *ValuesQuerySet {
	return m.GetQuerySet().DatesQuery(field, kind, order)
}
func (m *Manager[T]) DatesIterator(ctx context.Context, field, kind, order string) iter.Seq2[types.Date, error] {
	return m.GetQuerySet().DatesIterator(ctx, field, kind, order)
}
func (m *Manager[T]) Datetimes(ctx context.Context, field, kind, order string, tz *time.Location) ([]time.Time, error) {
	return m.GetQuerySet().Datetimes(ctx, field, kind, order, tz)
}
func (m *Manager[T]) DatetimesQuery(field, kind, order string, tz *time.Location) *ValuesQuerySet {
	return m.GetQuerySet().DatetimesQuery(field, kind, order, tz)
}
func (m *Manager[T]) DatetimesIterator(ctx context.Context, field, kind, order string, tz *time.Location) iter.Seq2[time.Time, error] {
	return m.GetQuerySet().DatetimesIterator(ctx, field, kind, order, tz)
}
func (m *Manager[T]) Create(ctx context.Context, attrs KV) (T, error) {
	return m.GetQuerySet().Create(ctx, attrs)
}
func (m *Manager[T]) GetOrCreate(ctx context.Context, params KV, opts ...GetOrCreateOption) (T, bool, error) {
	return m.GetQuerySet().GetOrCreate(ctx, params, opts...)
}
func (m *Manager[T]) UpdateOrCreate(ctx context.Context, params KV, opts ...GetOrCreateOption) (T, bool, error) {
	return m.GetQuerySet().UpdateOrCreate(ctx, params, opts...)
}
func (m *Manager[T]) Update(ctx context.Context, updates KV) (int64, error) {
	return m.GetQuerySet().Update(ctx, updates)
}
func (m *Manager[T]) Delete(ctx context.Context) (int64, map[string]int64, error) {
	return m.GetQuerySet().Delete(ctx)
}
func (m *Manager[T]) BulkCreate(ctx context.Context, objs []T, opts ...BulkCreateOption) ([]T, error) {
	return m.GetQuerySet().BulkCreate(ctx, objs, opts...)
}
func (m *Manager[T]) BulkUpdate(ctx context.Context, objs []T, fields []string, batchSize ...int) (int64, error) {
	return m.GetQuerySet().BulkUpdate(ctx, objs, fields, batchSize...)
}
func (m *Manager[T]) InBulk(ctx context.Context, idList []any, fieldName ...string) (map[any]T, error) {
	return m.GetQuerySet().InBulk(ctx, idList, fieldName...)
}
func (m *Manager[T]) Iterator(ctx context.Context, chunkSize ...int) iter.Seq2[T, error] {
	return m.GetQuerySet().Iterator(ctx, chunkSize...)
}
func (m *Manager[T]) Explain(ctx context.Context, opts ...ExplainOption) (string, error) {
	return m.GetQuerySet().Explain(ctx, opts...)
}
