package orm

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/db/dberr"
	"github.com/jlmorton/gjango/db/types"
)

// AsyncOutcome holds the value or error produced by an asynchronous ORM operation.
type AsyncOutcome[T any] struct {
	Value T
	Err   error
}

// AsyncResult represents the eventual outcome of an asynchronous ORM operation.
// Callers may wait via Await(ctx) or select directly on Chan().
type AsyncResult[T any] struct {
	ch <-chan AsyncOutcome[T]
}

// Chan returns the underlying single-shot outcome channel.
func (r AsyncResult[T]) Chan() <-chan AsyncOutcome[T] {
	return r.ch
}

// Await blocks until the async operation completes or ctx is cancelled.
func (r AsyncResult[T]) Await(ctx context.Context) (T, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if r.ch == nil {
		var zero T
		return zero, ctx.Err()
	}
	select {
	case <-ctx.Done():
		var zero T
		return zero, ctx.Err()
	case out, ok := <-r.ch:
		if !ok {
			var zero T
			return zero, ctx.Err()
		}
		return out.Value, out.Err
	}
}

// AsyncErr represents the eventual error (or nil) of a void asynchronous ORM operation.
type AsyncErr struct {
	ch <-chan error
}

// Chan returns the underlying single-shot error channel.
func (r AsyncErr) Chan() <-chan error {
	return r.ch
}

// Await blocks until the async operation completes or ctx is cancelled.
func (r AsyncErr) Await(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if r.ch == nil {
		return ctx.Err()
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case err, ok := <-r.ch:
		if !ok {
			return ctx.Err()
		}
		return err
	}
}

// GetOrCreateResult holds the result of AGetOrCreate or AUpdateOrCreate.
type GetOrCreateResult[T Model] struct {
	Object  T
	Created bool
}

// DeleteResult holds the total deleted row count and per-model breakdown from ADelete.
type DeleteResult struct {
	Count   int64
	Deleted map[string]int64
}

// GoAsync runs fn asynchronously in a goroutine and returns an AsyncResult[T]
// that propagates context cancellation and errors.
func GoAsync[T any](ctx context.Context, fn func(context.Context) (T, error)) AsyncResult[T] {
	return goAsync(ctx, fn)
}

// GoAsyncErr runs fn asynchronously in a goroutine and returns an AsyncErr
// that propagates context cancellation and errors.
func GoAsyncErr(ctx context.Context, fn func(context.Context) error) AsyncErr {
	return goAsyncErr(ctx, fn)
}

func goAsync[T any](ctx context.Context, fn func(context.Context) (T, error)) AsyncResult[T] {
	if ctx == nil {
		ctx = context.Background()
	}
	ch := make(chan AsyncOutcome[T], 1)
	go func() {
		defer close(ch)
		if err := ctx.Err(); err != nil {
			var zero T
			ch <- AsyncOutcome[T]{Value: zero, Err: err}
			return
		}
		val, err := fn(ctx)
		ch <- AsyncOutcome[T]{Value: val, Err: err}
	}()
	return AsyncResult[T]{ch: ch}
}

func goAsyncErr(ctx context.Context, fn func(context.Context) error) AsyncErr {
	if ctx == nil {
		ctx = context.Background()
	}
	ch := make(chan error, 1)
	go func() {
		defer close(ch)
		if err := ctx.Err(); err != nil {
			ch <- err
			return
		}
		ch <- fn(ctx)
	}()
	return AsyncErr{ch: ch}
}

// --- Model-level async operations ---

// ASave asynchronously persists model to db (mirroring Django's Model.asave).
func ASave(ctx context.Context, db *conn.DB, model Model, opts ...SaveOption) AsyncErr {
	return goAsyncErr(ctx, func(c context.Context) error {
		return Save(c, db, model, opts...)
	})
}

// ADelete asynchronously deletes model from db (mirroring Django's Model.adelete).
func ADelete(ctx context.Context, db *conn.DB, model Model, opts ...DeleteOption) AsyncResult[DeleteResult] {
	return goAsync(ctx, func(c context.Context) (DeleteResult, error) {
		if model == nil {
			return DeleteResult{}, dberr.NewInterfaceError("model must not be nil", nil)
		}
		cnt, deleted, err := DeleteWithOptions(c, db, []Model{model}, opts...)
		return DeleteResult{Count: cnt, Deleted: deleted}, err
	})
}

// ARefreshFromDB asynchronously reloads model's fields from db (mirroring Django's Model.arefresh_from_db).
func ARefreshFromDB(ctx context.Context, db *conn.DB, model Model, opts ...RefreshOption) AsyncErr {
	return goAsyncErr(ctx, func(c context.Context) error {
		return RefreshFromDB(c, db, model, opts...)
	})
}

// --- QuerySet[T] async operations ---

// AFetch asynchronously evaluates the QuerySet and returns matching model instances.
func (qs *QuerySet[T]) AFetch(ctx context.Context) AsyncResult[[]T] {
	return goAsync(ctx, func(c context.Context) ([]T, error) {
		return qs.Fetch(c)
	})
}

// AList asynchronously evaluates the QuerySet (alias for AFetch).
func (qs *QuerySet[T]) AList(ctx context.Context) AsyncResult[[]T] {
	return qs.AFetch(ctx)
}

// AIterator asynchronously streams model instances over a channel, mirroring Django's QuerySet.aiterator.
// When chunkSize is omitted, a default chunk size of 2000 is used (matching Django 5.2).
// Cancellation of ctx stops iteration and closes the returned channel.
func (qs *QuerySet[T]) AIterator(ctx context.Context, chunkSize ...int) <-chan AsyncOutcome[T] {
	if ctx == nil {
		ctx = context.Background()
	}
	ch := make(chan AsyncOutcome[T])
	effChunkSize := chunkSize
	if len(effChunkSize) == 0 {
		effChunkSize = []int{2000}
	}
	go func() {
		defer close(ch)
		if err := ctx.Err(); err != nil {
			var zero T
			select {
			case ch <- AsyncOutcome[T]{Value: zero, Err: err}:
			default:
			}
			return
		}
		for item, err := range qs.Iterator(ctx, effChunkSize...) {
			select {
			case <-ctx.Done():
				return
			case ch <- AsyncOutcome[T]{Value: item, Err: err}:
				if err != nil {
					return
				}
			}
		}
	}()
	return ch
}

// ACount asynchronously returns the count of matching rows (using resultCache if already evaluated).
func (qs *QuerySet[T]) ACount(ctx context.Context) AsyncResult[int64] {
	return goAsync(ctx, func(c context.Context) (int64, error) {
		return qs.Count(c)
	})
}

// AGet asynchronously fetches a single matching model instance.
func (qs *QuerySet[T]) AGet(ctx context.Context, args ...any) AsyncResult[T] {
	return goAsync(ctx, func(c context.Context) (T, error) {
		return qs.Get(c, args...)
	})
}

// ACreate asynchronously creates and saves a new model instance.
func (qs *QuerySet[T]) ACreate(ctx context.Context, attrs KV) AsyncResult[T] {
	return goAsync(ctx, func(c context.Context) (T, error) {
		return qs.Create(c, attrs)
	})
}

// AGetOrCreate asynchronously retrieves a matching object or creates one if missing.
func (qs *QuerySet[T]) AGetOrCreate(ctx context.Context, params KV, opts ...GetOrCreateOption) AsyncResult[GetOrCreateResult[T]] {
	return goAsync(ctx, func(c context.Context) (GetOrCreateResult[T], error) {
		obj, created, err := qs.GetOrCreate(c, params, opts...)
		return GetOrCreateResult[T]{Object: obj, Created: created}, err
	})
}

// AUpdateOrCreate asynchronously updates a matching object or creates one if missing.
func (qs *QuerySet[T]) AUpdateOrCreate(ctx context.Context, params KV, opts ...GetOrCreateOption) AsyncResult[GetOrCreateResult[T]] {
	return goAsync(ctx, func(c context.Context) (GetOrCreateResult[T], error) {
		obj, created, err := qs.UpdateOrCreate(c, params, opts...)
		return GetOrCreateResult[T]{Object: obj, Created: created}, err
	})
}

// ABulkCreate asynchronously inserts multiple model instances in bulk.
func (qs *QuerySet[T]) ABulkCreate(ctx context.Context, objs []T, opts ...BulkCreateOption) AsyncResult[[]T] {
	return goAsync(ctx, func(c context.Context) ([]T, error) {
		return qs.BulkCreate(c, objs, opts...)
	})
}

// ABulkUpdate asynchronously updates the specified fields on multiple model instances.
func (qs *QuerySet[T]) ABulkUpdate(ctx context.Context, objs []T, fields []string, batchSize ...int) AsyncResult[int64] {
	return goAsync(ctx, func(c context.Context) (int64, error) {
		return qs.BulkUpdate(c, objs, fields, batchSize...)
	})
}

// AInBulk asynchronously returns a map of field values to model instances.
func (qs *QuerySet[T]) AInBulk(ctx context.Context, idList []any, fieldName ...string) AsyncResult[map[any]T] {
	return goAsync(ctx, func(c context.Context) (map[any]T, error) {
		return qs.InBulk(c, idList, fieldName...)
	})
}

// ALatest asynchronously returns the latest object by the given ordering fields.
func (qs *QuerySet[T]) ALatest(ctx context.Context, fields ...string) AsyncResult[T] {
	return goAsync(ctx, func(c context.Context) (T, error) {
		return qs.Latest(c, fields...)
	})
}

// AEarliest asynchronously returns the earliest object by the given ordering fields.
func (qs *QuerySet[T]) AEarliest(ctx context.Context, fields ...string) AsyncResult[T] {
	return goAsync(ctx, func(c context.Context) (T, error) {
		return qs.Earliest(c, fields...)
	})
}

// AFirst asynchronously returns the first matching object or zero value if none exist.
func (qs *QuerySet[T]) AFirst(ctx context.Context) AsyncResult[T] {
	return goAsync(ctx, func(c context.Context) (T, error) {
		return qs.First(c)
	})
}

// ALast asynchronously returns the last matching object or zero value if none exist.
func (qs *QuerySet[T]) ALast(ctx context.Context) AsyncResult[T] {
	return goAsync(ctx, func(c context.Context) (T, error) {
		return qs.Last(c)
	})
}

// AAggregate asynchronously computes aggregate expressions over the QuerySet.
func (qs *QuerySet[T]) AAggregate(ctx context.Context, aggs map[string]Expression) AsyncResult[map[string]any] {
	return goAsync(ctx, func(c context.Context) (map[string]any, error) {
		return qs.Aggregate(c, aggs)
	})
}

// AExists asynchronously reports whether the QuerySet matches at least one row.
func (qs *QuerySet[T]) AExists(ctx context.Context) AsyncResult[bool] {
	return goAsync(ctx, func(c context.Context) (bool, error) {
		return qs.Exists(c)
	})
}

// AContains asynchronously reports whether obj is present in the QuerySet.
func (qs *QuerySet[T]) AContains(ctx context.Context, obj Model) AsyncResult[bool] {
	return goAsync(ctx, func(c context.Context) (bool, error) {
		return qs.Contains(c, obj)
	})
}

// AUpdate asynchronously performs an SQL UPDATE on matching rows and returns the affected count.
func (qs *QuerySet[T]) AUpdate(ctx context.Context, updates KV) AsyncResult[int64] {
	return goAsync(ctx, func(c context.Context) (int64, error) {
		return qs.Update(c, updates)
	})
}

// ADelete asynchronously deletes matching rows and returns the deletion summary.
func (qs *QuerySet[T]) ADelete(ctx context.Context) AsyncResult[DeleteResult] {
	return goAsync(ctx, func(c context.Context) (DeleteResult, error) {
		cnt, deleted, err := qs.Delete(c)
		return DeleteResult{Count: cnt, Deleted: deleted}, err
	})
}

// AExplain asynchronously runs EXPLAIN on the QuerySet query.
func (qs *QuerySet[T]) AExplain(ctx context.Context, opts ...ExplainOption) AsyncResult[string] {
	return goAsync(ctx, func(c context.Context) (string, error) {
		return qs.Explain(c, opts...)
	})
}

// AValues asynchronously returns matching rows as maps.
func (qs *QuerySet[T]) AValues(ctx context.Context, fields ...string) AsyncResult[[]map[string]any] {
	return goAsync(ctx, func(c context.Context) ([]map[string]any, error) {
		return qs.Values(c, fields...)
	})
}

// AValuesList asynchronously returns matching rows as value slices.
func (qs *QuerySet[T]) AValuesList(ctx context.Context, fields ...string) AsyncResult[[][]any] {
	return goAsync(ctx, func(c context.Context) ([][]any, error) {
		return qs.ValuesList(c, fields...)
	})
}

// AValuesListFlat asynchronously returns a flat slice of values for field.
func (qs *QuerySet[T]) AValuesListFlat(ctx context.Context, field string) AsyncResult[[]any] {
	return goAsync(ctx, func(c context.Context) ([]any, error) {
		return qs.ValuesListFlat(c, field)
	})
}

// ADates asynchronously returns distinct truncated dates for field.
func (qs *QuerySet[T]) ADates(ctx context.Context, field, kind, order string) AsyncResult[[]types.Date] {
	return goAsync(ctx, func(c context.Context) ([]types.Date, error) {
		return qs.Dates(c, field, kind, order)
	})
}

// ADatetimes asynchronously returns distinct truncated datetimes for field.
func (qs *QuerySet[T]) ADatetimes(ctx context.Context, field, kind, order string, tz *time.Location) AsyncResult[[]time.Time] {
	return goAsync(ctx, func(c context.Context) ([]time.Time, error) {
		return qs.Datetimes(c, field, kind, order, tz)
	})
}

// --- RawQuerySet[T] async operations ---

// AFetch asynchronously executes the RawQuerySet and returns the mapped instances.
func (r *RawQuerySet[T]) AFetch(ctx context.Context) AsyncResult[[]T] {
	return goAsync(ctx, func(c context.Context) ([]T, error) {
		return r.Fetch(c)
	})
}

// AIterator asynchronously streams RawQuerySet results over a channel.
func (r *RawQuerySet[T]) AIterator(ctx context.Context) <-chan AsyncOutcome[T] {
	if ctx == nil {
		ctx = context.Background()
	}
	ch := make(chan AsyncOutcome[T])
	go func() {
		defer close(ch)
		if err := ctx.Err(); err != nil {
			var zero T
			select {
			case ch <- AsyncOutcome[T]{Value: zero, Err: err}:
			default:
			}
			return
		}
		items, err := r.Iterator(ctx)
		if err != nil {
			var zero T
			select {
			case <-ctx.Done():
			case ch <- AsyncOutcome[T]{Value: zero, Err: err}:
			}
			return
		}
		for _, item := range items {
			select {
			case <-ctx.Done():
				return
			case ch <- AsyncOutcome[T]{Value: item}:
			}
		}
	}()
	return ch
}

// --- ValuesQuerySet async operations ---

// AMaps asynchronously evaluates the ValuesQuerySet into maps.
func (v *ValuesQuerySet) AMaps(ctx context.Context) AsyncResult[[]map[string]any] {
	return goAsync(ctx, func(c context.Context) ([]map[string]any, error) {
		return v.Maps(c)
	})
}

// ARows asynchronously evaluates the ValuesQuerySet into value tuples.
func (v *ValuesQuerySet) ARows(ctx context.Context) AsyncResult[[][]any] {
	return goAsync(ctx, func(c context.Context) ([][]any, error) {
		return v.Rows(c)
	})
}

// AFlat asynchronously evaluates a single-column ValuesQuerySet into a flat slice.
func (v *ValuesQuerySet) AFlat(ctx context.Context) AsyncResult[[]any] {
	return goAsync(ctx, func(c context.Context) ([]any, error) {
		return v.Flat(c)
	})
}

// AGet asynchronously returns a single matching row map from the ValuesQuerySet.
func (v *ValuesQuerySet) AGet(ctx context.Context, args ...any) AsyncResult[map[string]any] {
	return goAsync(ctx, func(c context.Context) (map[string]any, error) {
		return v.Get(c, args...)
	})
}

// AFirst asynchronously returns the first row map from the ValuesQuerySet.
func (v *ValuesQuerySet) AFirst(ctx context.Context) AsyncResult[map[string]any] {
	return goAsync(ctx, func(c context.Context) (map[string]any, error) {
		return v.First(c)
	})
}

// ALast asynchronously returns the last row map from the ValuesQuerySet.
func (v *ValuesQuerySet) ALast(ctx context.Context) AsyncResult[map[string]any] {
	return goAsync(ctx, func(c context.Context) (map[string]any, error) {
		return v.Last(c)
	})
}

// AUpdate asynchronously updates rows matched by the ValuesQuerySet.
func (v *ValuesQuerySet) AUpdate(ctx context.Context, updates KV) AsyncResult[int64] {
	return goAsync(ctx, func(c context.Context) (int64, error) {
		return v.Update(c, updates)
	})
}

// ACount asynchronously returns the row count of the ValuesQuerySet.
func (v *ValuesQuerySet) ACount(ctx context.Context) AsyncResult[int64] {
	return goAsync(ctx, func(c context.Context) (int64, error) {
		return v.Count(c)
	})
}

// AExists asynchronously reports whether the ValuesQuerySet matches any rows.
func (v *ValuesQuerySet) AExists(ctx context.Context) AsyncResult[bool] {
	return goAsync(ctx, func(c context.Context) (bool, error) {
		return v.Exists(c)
	})
}

// AAggregate asynchronously computes aggregates on the ValuesQuerySet.
func (v *ValuesQuerySet) AAggregate(ctx context.Context, aggs map[string]Expression) AsyncResult[map[string]any] {
	return goAsync(ctx, func(c context.Context) (map[string]any, error) {
		return v.Aggregate(c, aggs)
	})
}

// --- Manager[T] async forwarding methods ---

func (m *Manager[T]) AFetch(ctx context.Context) AsyncResult[[]T] {
	return m.GetQuerySet().AFetch(ctx)
}
func (m *Manager[T]) AList(ctx context.Context) AsyncResult[[]T] {
	return m.GetQuerySet().AList(ctx)
}
func (m *Manager[T]) AIterator(ctx context.Context, chunkSize ...int) <-chan AsyncOutcome[T] {
	return m.GetQuerySet().AIterator(ctx, chunkSize...)
}
func (m *Manager[T]) ACount(ctx context.Context) AsyncResult[int64] {
	return m.GetQuerySet().ACount(ctx)
}
func (m *Manager[T]) AGet(ctx context.Context, args ...any) AsyncResult[T] {
	return m.GetQuerySet().AGet(ctx, args...)
}
func (m *Manager[T]) ACreate(ctx context.Context, attrs KV) AsyncResult[T] {
	return m.GetQuerySet().ACreate(ctx, attrs)
}
func (m *Manager[T]) AGetOrCreate(ctx context.Context, params KV, opts ...GetOrCreateOption) AsyncResult[GetOrCreateResult[T]] {
	return m.GetQuerySet().AGetOrCreate(ctx, params, opts...)
}
func (m *Manager[T]) AUpdateOrCreate(ctx context.Context, params KV, opts ...GetOrCreateOption) AsyncResult[GetOrCreateResult[T]] {
	return m.GetQuerySet().AUpdateOrCreate(ctx, params, opts...)
}
func (m *Manager[T]) ABulkCreate(ctx context.Context, objs []T, opts ...BulkCreateOption) AsyncResult[[]T] {
	return m.GetQuerySet().ABulkCreate(ctx, objs, opts...)
}
func (m *Manager[T]) ABulkUpdate(ctx context.Context, objs []T, fields []string, batchSize ...int) AsyncResult[int64] {
	return m.GetQuerySet().ABulkUpdate(ctx, objs, fields, batchSize...)
}
func (m *Manager[T]) AInBulk(ctx context.Context, idList []any, fieldName ...string) AsyncResult[map[any]T] {
	return m.GetQuerySet().AInBulk(ctx, idList, fieldName...)
}
func (m *Manager[T]) ALatest(ctx context.Context, fields ...string) AsyncResult[T] {
	return m.GetQuerySet().ALatest(ctx, fields...)
}
func (m *Manager[T]) AEarliest(ctx context.Context, fields ...string) AsyncResult[T] {
	return m.GetQuerySet().AEarliest(ctx, fields...)
}
func (m *Manager[T]) AFirst(ctx context.Context) AsyncResult[T] {
	return m.GetQuerySet().AFirst(ctx)
}
func (m *Manager[T]) ALast(ctx context.Context) AsyncResult[T] {
	return m.GetQuerySet().ALast(ctx)
}
func (m *Manager[T]) AAggregate(ctx context.Context, aggs map[string]Expression) AsyncResult[map[string]any] {
	return m.GetQuerySet().AAggregate(ctx, aggs)
}
func (m *Manager[T]) AExists(ctx context.Context) AsyncResult[bool] {
	return m.GetQuerySet().AExists(ctx)
}
func (m *Manager[T]) AContains(ctx context.Context, obj Model) AsyncResult[bool] {
	return m.GetQuerySet().AContains(ctx, obj)
}
func (m *Manager[T]) AUpdate(ctx context.Context, updates KV) AsyncResult[int64] {
	return m.GetQuerySet().AUpdate(ctx, updates)
}
func (m *Manager[T]) ADelete(ctx context.Context) AsyncResult[DeleteResult] {
	return m.GetQuerySet().ADelete(ctx)
}
func (m *Manager[T]) AExplain(ctx context.Context, opts ...ExplainOption) AsyncResult[string] {
	return m.GetQuerySet().AExplain(ctx, opts...)
}
func (m *Manager[T]) AValues(ctx context.Context, fields ...string) AsyncResult[[]map[string]any] {
	return m.GetQuerySet().AValues(ctx, fields...)
}
func (m *Manager[T]) AValuesList(ctx context.Context, fields ...string) AsyncResult[[][]any] {
	return m.GetQuerySet().AValuesList(ctx, fields...)
}
func (m *Manager[T]) AValuesListFlat(ctx context.Context, field string) AsyncResult[[]any] {
	return m.GetQuerySet().AValuesListFlat(ctx, field)
}
func (m *Manager[T]) ADates(ctx context.Context, field, kind, order string) AsyncResult[[]types.Date] {
	return m.GetQuerySet().ADates(ctx, field, kind, order)
}
func (m *Manager[T]) ADatetimes(ctx context.Context, field, kind, order string, tz *time.Location) AsyncResult[[]time.Time] {
	return m.GetQuerySet().ADatetimes(ctx, field, kind, order, tz)
}

// --- RelatedManager async methods ---

func (m *RelatedManager) AFetch(ctx context.Context) AsyncResult[[]Model] {
	return goAsync(ctx, func(c context.Context) ([]Model, error) {
		return m.Fetch(c)
	})
}

func (m *RelatedManager) AGet(ctx context.Context, args ...any) AsyncResult[Model] {
	return goAsync(ctx, func(c context.Context) (Model, error) {
		return m.Get(c, args...)
	})
}

func (m *RelatedManager) AFirst(ctx context.Context) AsyncResult[Model] {
	return goAsync(ctx, func(c context.Context) (Model, error) {
		return m.First(c)
	})
}

func (m *RelatedManager) ACount(ctx context.Context) AsyncResult[int64] {
	return goAsync(ctx, func(c context.Context) (int64, error) {
		return m.Count(c)
	})
}

func (m *RelatedManager) AExists(ctx context.Context) AsyncResult[bool] {
	return goAsync(ctx, func(c context.Context) (bool, error) {
		return m.Exists(c)
	})
}

func (m *RelatedManager) AAdd(ctx context.Context, objs ...Model) AsyncErr {
	return goAsyncErr(ctx, func(c context.Context) error {
		return m.Add(c, objs...)
	})
}

func (m *RelatedManager) AAddWithOptions(ctx context.Context, objs []Model, bulk bool) AsyncErr {
	return goAsyncErr(ctx, func(c context.Context) error {
		return m.AddWithOptions(c, objs, bulk)
	})
}

func (m *RelatedManager) ARemove(ctx context.Context, objs ...Model) AsyncErr {
	return goAsyncErr(ctx, func(c context.Context) error {
		return m.Remove(c, objs...)
	})
}

func (m *RelatedManager) ARemoveWithOptions(ctx context.Context, objs []Model, bulk bool) AsyncErr {
	return goAsyncErr(ctx, func(c context.Context) error {
		return m.RemoveWithOptions(c, objs, bulk)
	})
}

func (m *RelatedManager) AClear(ctx context.Context) AsyncErr {
	return goAsyncErr(ctx, func(c context.Context) error {
		return m.Clear(c)
	})
}

func (m *RelatedManager) AClearWithOptions(ctx context.Context, bulk bool) AsyncErr {
	return goAsyncErr(ctx, func(c context.Context) error {
		return m.ClearWithOptions(c, bulk)
	})
}

func (m *RelatedManager) ASet(ctx context.Context, objs []Model, opts ...RelatedSetOption) AsyncErr {
	return goAsyncErr(ctx, func(c context.Context) error {
		return m.Set(c, objs, opts...)
	})
}

func (m *RelatedManager) ACreate(ctx context.Context, attrs KV) AsyncResult[Model] {
	return goAsync(ctx, func(c context.Context) (Model, error) {
		return m.Create(c, attrs)
	})
}

func (m *RelatedManager) AGetOrCreate(ctx context.Context, params KV, opts ...GetOrCreateOption) AsyncResult[GetOrCreateResult[Model]] {
	return goAsync(ctx, func(c context.Context) (GetOrCreateResult[Model], error) {
		obj, created, err := m.GetOrCreate(c, params, opts...)
		return GetOrCreateResult[Model]{Object: obj, Created: created}, err
	})
}

func (m *RelatedManager) AUpdateOrCreate(ctx context.Context, params KV, opts ...GetOrCreateOption) AsyncResult[GetOrCreateResult[Model]] {
	return goAsync(ctx, func(c context.Context) (GetOrCreateResult[Model], error) {
		obj, created, err := m.UpdateOrCreate(c, params, opts...)
		return GetOrCreateResult[Model]{Object: obj, Created: created}, err
	})
}

// --- ManyRelatedManager async methods ---

func (m *ManyRelatedManager) AFetch(ctx context.Context) AsyncResult[[]Model] {
	return goAsync(ctx, func(c context.Context) ([]Model, error) {
		return m.Fetch(c)
	})
}

func (m *ManyRelatedManager) AGet(ctx context.Context, args ...any) AsyncResult[Model] {
	return goAsync(ctx, func(c context.Context) (Model, error) {
		return m.Get(c, args...)
	})
}

func (m *ManyRelatedManager) AFirst(ctx context.Context) AsyncResult[Model] {
	return goAsync(ctx, func(c context.Context) (Model, error) {
		return m.First(c)
	})
}

func (m *ManyRelatedManager) ACount(ctx context.Context) AsyncResult[int64] {
	return goAsync(ctx, func(c context.Context) (int64, error) {
		return m.Count(c)
	})
}

func (m *ManyRelatedManager) AExists(ctx context.Context) AsyncResult[bool] {
	return goAsync(ctx, func(c context.Context) (bool, error) {
		return m.Exists(c)
	})
}

func (m *ManyRelatedManager) AAdd(ctx context.Context, args ...any) AsyncErr {
	return goAsyncErr(ctx, func(c context.Context) error {
		return m.Add(c, args...)
	})
}

func (m *ManyRelatedManager) AAddWithDefaults(ctx context.Context, throughDefaults KV, objs ...any) AsyncErr {
	return goAsyncErr(ctx, func(c context.Context) error {
		return m.AddWithDefaults(c, throughDefaults, objs...)
	})
}

func (m *ManyRelatedManager) ARemove(ctx context.Context, args ...any) AsyncErr {
	return goAsyncErr(ctx, func(c context.Context) error {
		return m.Remove(c, args...)
	})
}

func (m *ManyRelatedManager) AClear(ctx context.Context) AsyncErr {
	return goAsyncErr(ctx, func(c context.Context) error {
		return m.Clear(c)
	})
}

func (m *ManyRelatedManager) ASet(ctx context.Context, objs []any, opts ...RelatedSetOption) AsyncErr {
	return goAsyncErr(ctx, func(c context.Context) error {
		return m.Set(c, objs, opts...)
	})
}

func (m *ManyRelatedManager) ACreate(ctx context.Context, attrs KV, opts ...GetOrCreateOption) AsyncResult[Model] {
	return goAsync(ctx, func(c context.Context) (Model, error) {
		return m.Create(c, attrs, opts...)
	})
}

func (m *ManyRelatedManager) AGetOrCreate(ctx context.Context, params KV, opts ...GetOrCreateOption) AsyncResult[GetOrCreateResult[Model]] {
	return goAsync(ctx, func(c context.Context) (GetOrCreateResult[Model], error) {
		obj, created, err := m.GetOrCreate(c, params, opts...)
		return GetOrCreateResult[Model]{Object: obj, Created: created}, err
	})
}

func (m *ManyRelatedManager) AUpdateOrCreate(ctx context.Context, params KV, opts ...GetOrCreateOption) AsyncResult[GetOrCreateResult[Model]] {
	return goAsync(ctx, func(c context.Context) (GetOrCreateResult[Model], error) {
		obj, created, err := m.UpdateOrCreate(c, params, opts...)
		return GetOrCreateResult[Model]{Object: obj, Created: created}, err
	})
}

// --- Async shortcuts (django.shortcuts.aget_object_or_404 / aget_list_or_404) ---

// ErrHttp404 is the sentinel error returned when aget_object_or_404 / aget_list_or_404 finds no rows.
var ErrHttp404 = errors.New("http 404 not found")

// Http404Error represents an HTTP 404 not-found error from shortcut helpers.
type Http404Error struct {
	Message string
}

func (e *Http404Error) Error() string {
	if e == nil || e.Message == "" {
		return ErrHttp404.Error()
	}
	return e.Message
}

func (e *Http404Error) Unwrap() error {
	return ErrHttp404
}

// ErrValueError is the sentinel error for invalid argument types passed to async shortcut helpers.
var ErrValueError = errors.New("value error")

// ValueError indicates an invalid argument value or type.
type ValueError struct {
	Message string
}

func (e *ValueError) Error() string {
	if e == nil || e.Message == "" {
		return ErrValueError.Error()
	}
	return e.Message
}

func (e *ValueError) Unwrap() error {
	return ErrValueError
}

func resolveShortcutQuerySet[T Model](klass any, funcName string) (*QuerySet[T], error) {
	switch v := klass.(type) {
	case *QuerySet[T]:
		if v == nil {
			return nil, &ValueError{Message: fmt.Sprintf("First argument to %s() must be a Model, Manager, or QuerySet, not 'nil'.", funcName)}
		}
		return v, nil
	case *Manager[T]:
		if v == nil {
			return nil, &ValueError{Message: fmt.Sprintf("First argument to %s() must be a Model, Manager, or QuerySet, not 'nil'.", funcName)}
		}
		return v.GetQuerySet(), nil
	case AnyQuerySet:
		if v == nil {
			return nil, &ValueError{Message: fmt.Sprintf("First argument to %s() must be a Model, Manager, or QuerySet, not 'nil'.", funcName)}
		}
		var qsErr error
		if ep, ok := v.(interface{ Err() error }); ok {
			qsErr = ep.Err()
		}
		return &QuerySet[T]{
			meta:            v.ModelMeta(),
			db:              v.DB(),
			query:           v.RawQuery().Chain(),
			prefetchLookups: clonePrefetchSpecs(v.PrefetchLookups()),
			err:             qsErr,
		}, nil
	case *RelatedManager:
		if v == nil {
			return nil, &ValueError{Message: fmt.Sprintf("First argument to %s() must be a Model, Manager, or QuerySet, not 'nil'.", funcName)}
		}
		return resolveShortcutQuerySet[T](v.GetQuerySet(), funcName)
	case *ManyRelatedManager:
		if v == nil {
			return nil, &ValueError{Message: fmt.Sprintf("First argument to %s() must be a Model, Manager, or QuerySet, not 'nil'.", funcName)}
		}
		return resolveShortcutQuerySet[T](v.GetQuerySet(), funcName)
	default:
		return nil, &ValueError{Message: fmt.Sprintf("First argument to %s() must be a Model, Manager, or QuerySet, not '%T'.", funcName, klass)}
	}
}

// AGetObjectOr404 asynchronously calls Get on klass (a *QuerySet[T], *Manager[T], *RelatedManager, or *ManyRelatedManager)
// and returns *Http404Error if no object matches.
func AGetObjectOr404[T Model](ctx context.Context, klass any, args ...any) AsyncResult[T] {
	return goAsync(ctx, func(c context.Context) (T, error) {
		var zero T
		qs, err := resolveShortcutQuerySet[T](klass, "aget_object_or_404")
		if err != nil {
			return zero, err
		}
		obj, err := qs.Get(c, args...)
		if err != nil {
			if errors.Is(err, dberr.ErrObjectDoesNotExist) {
				name := "Model"
				if qs.meta != nil && qs.meta.ObjectName != "" {
					name = qs.meta.ObjectName
				}
				return zero, &Http404Error{Message: fmt.Sprintf("No %s matches the given query.", name)}
			}
			return zero, err
		}
		return obj, nil
	})
}

// AGetListOr404 asynchronously filters klass and returns *Http404Error if the result list is empty.
func AGetListOr404[T Model](ctx context.Context, klass any, args ...any) AsyncResult[[]T] {
	return goAsync(ctx, func(c context.Context) ([]T, error) {
		qs, err := resolveShortcutQuerySet[T](klass, "aget_list_or_404")
		if err != nil {
			return nil, err
		}
		if len(args) > 0 {
			qs = qs.Filter(args...)
		}
		list, err := qs.Fetch(c)
		if err != nil {
			return nil, err
		}
		if len(list) == 0 {
			name := "Model"
			if qs.meta != nil && qs.meta.ObjectName != "" {
				name = qs.meta.ObjectName
			}
			return nil, &Http404Error{Message: fmt.Sprintf("No %s matches the given query.", name)}
		}
		return list, nil
	})
}
