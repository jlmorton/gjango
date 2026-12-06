package orm

import (
	"context"
	"fmt"

	"github.com/jlmorton/gjango/db/backend"
	"github.com/jlmorton/gjango/db/dberr"
)

// UpdateValue holds a single (field, model, value) update assignment.
type UpdateValue struct {
	Field Field
	Model *ModelMeta
	Val   any
}

// InsertQuery represents an INSERT SQL query.
type InsertQuery struct {
	*Query
	Fields       []Field
	Objs         []Model
	Raw          bool
	OnConflict   string
	UpdateFields []Field
	UniqueFields []Field
}

// NewInsertQuery constructs an InsertQuery for meta.
func NewInsertQuery(meta *ModelMeta) *InsertQuery {
	return &InsertQuery{
		Query: NewQuery(meta),
	}
}

// InsertValues populates the fields, model objects, and raw mode for insertion.
func (iq *InsertQuery) InsertValues(fields []Field, objs []Model, raw bool) {
	iq.Fields = fields
	iq.Objs = objs
	iq.Raw = raw
}

// UpdateQuery represents an UPDATE SQL query.
type UpdateQuery struct {
	*Query
	Values         []UpdateValue
	RelatedIDs     map[*ModelMeta][]any
	RelatedUpdates map[*ModelMeta][]UpdateValue
}

// NewUpdateQuery constructs an UpdateQuery for meta.
func NewUpdateQuery(meta *ModelMeta) *UpdateQuery {
	return &UpdateQuery{
		Query:          NewQuery(meta),
		RelatedUpdates: make(map[*ModelMeta][]UpdateValue),
	}
}

// AddUpdateValues converts field->value map into resolved update assignments.
func (uq *UpdateQuery) AddUpdateValues(values map[string]any) error {
	meta := uq.GetMeta()
	if meta == nil {
		return dberr.NewFieldError("UpdateQuery has nil ModelMeta", nil)
	}
	concreteRoot := meta.GetConcreteModel()
	var seq []UpdateValue
	for name, val := range values {
		field, err := meta.GetField(name)
		if err != nil {
			return err
		}
		if name == "pk" && concreteRoot.IsCompositePK() {
			return dberr.NewFieldError("Composite primary key fields must be updated individually.", nil)
		}
		if fo, isFO := field.(*ForeignObject); isFO {
			pairs := fo.RelatedFields()
			if len(pairs) == 0 {
				return dberr.NewFieldError(fmt.Sprintf("Cannot update model field %q (only non-relations and foreign keys permitted).", field.Name()), nil)
			}
			m, isM := val.(Model)
			if val != nil && !isM {
				return dberr.NewFieldError(fmt.Sprintf("Cannot update field %q with %T", field.Name(), val), nil)
			}
			if val == nil || isNilModel(m) {
				for _, p := range pairs {
					owner := p[0].ModelMeta()
					if owner != nil {
						owner = owner.GetConcreteModel()
					}
					if owner != nil && owner != concreteRoot {
						uq.AddRelatedUpdate(owner, p[0], nil)
					} else {
						seq = append(seq, UpdateValue{Field: p[0], Model: owner, Val: nil})
					}
				}
				continue
			}
			if !isModelPKSetForRelation(m, m.ModelMeta()) {
				return dberr.NewFieldError(fmt.Sprintf("Unsaved model instance %v cannot be used in an ORM query.", m), nil)
			}
			for _, p := range pairs {
				tv, gErr := m.GetFieldValue(p[1].Attname())
				if gErr != nil {
					return gErr
				}
				owner := p[0].ModelMeta()
				if owner != nil {
					owner = owner.GetConcreteModel()
				}
				if owner != nil && owner != concreteRoot {
					uq.AddRelatedUpdate(owner, p[0], tv)
				} else {
					seq = append(seq, UpdateValue{Field: p[0], Model: owner, Val: tv})
				}
			}
			continue
		}
		if !field.IsConcrete() || field.IsManyToMany() {
			return dberr.NewFieldError(fmt.Sprintf("Cannot update model field %q (only non-relations and foreign keys permitted).", field.Name()), nil)
		}
		if field.IsRelation() {
			if m, ok := val.(Model); ok && !isNilModel(m) && !isModelPKSet(m, m.ModelMeta()) {
				return dberr.NewFieldError(fmt.Sprintf("Unsaved model instance %v cannot be used in an ORM query.", m), nil)
			}
		}
		owner := field.ModelMeta()
		if owner != nil {
			owner = owner.GetConcreteModel()
		}
		if owner != nil && owner != concreteRoot {
			uq.AddRelatedUpdate(owner, field, val)
			continue
		}
		seq = append(seq, UpdateValue{Field: field, Model: owner, Val: val})
	}
	return uq.AddUpdateFields(seq)
}

// AddUpdateFields appends update assignments, skipping generated fields and resolving expressions.
func (uq *UpdateQuery) AddUpdateFields(seq []UpdateValue) error {
	for _, item := range seq {
		if item.Field == nil || item.Field.IsGenerated() {
			continue
		}
		val := item.Val
		if expr, ok := val.(Expression); ok {
			res, err := expr.ResolveExpression(uq.Query, false, nil, false, true)
			if err != nil {
				return err
			}
			val = res
		}
		uq.Values = append(uq.Values, UpdateValue{Field: item.Field, Model: item.Model, Val: val})
	}
	return nil
}

// AddRelatedUpdate queues an update for an ancestor model in multi-table inheritance.
func (uq *UpdateQuery) AddRelatedUpdate(model *ModelMeta, field Field, value any) {
	if uq.RelatedUpdates == nil {
		uq.RelatedUpdates = make(map[*ModelMeta][]UpdateValue)
	}
	uq.RelatedUpdates[model] = append(uq.RelatedUpdates[model], UpdateValue{
		Field: field,
		Model: nil,
		Val:   value,
	})
}

// GetRelatedUpdates returns one UpdateQuery per ancestor model with queued updates.
func (uq *UpdateQuery) GetRelatedUpdates() []*UpdateQuery {
	if len(uq.RelatedUpdates) == 0 {
		return nil
	}
	out := make([]*UpdateQuery, 0, len(uq.RelatedUpdates))
	for model, vals := range uq.RelatedUpdates {
		rq := NewUpdateQuery(model)
		_ = rq.AddUpdateFields(vals)
		if uq.RelatedIDs != nil {
			ids := uq.RelatedIDs[model]
			if len(ids) == 0 {
				rq.SetEmpty()
			} else {
				_ = rq.AddFilter("pk__in", ids)
			}
		}
		out = append(out, rq)
	}
	return out
}

// DeleteQuery represents a DELETE SQL query.
type DeleteQuery struct {
	*Query
}

// NewDeleteQuery constructs a DeleteQuery for meta.
func NewDeleteQuery(meta *ModelMeta) *DeleteQuery {
	return &DeleteQuery{
		Query: NewQuery(meta),
	}
}

// DoQuery executes a DELETE against table with where and returns rows deleted.
func (dq *DeleteQuery) DoQuery(ctx context.Context, exec backend.Executor, b backend.Backend, table string, where *WhereNode) (int64, error) {
	if entry, ok := dq.AliasMap[table]; ok {
		dq.AliasMap = map[string]TableOrJoin{table: entry}
		dq.AliasOrder = []string{table}
	}
	dq.Where = where
	return NewSQLDeleteCompiler(dq, b).ExecuteSQL(ctx, exec)
}

// DeleteBatch deletes rows matching pkList in chunks.
// GetIteratorChunkSize matches Django's GET_ITERATOR_CHUNK_SIZE.
const GetIteratorChunkSize = 100

// DeleteBatch deletes rows in pkList in chunks of GetIteratorChunkSize.
func (dq *DeleteQuery) DeleteBatch(ctx context.Context, exec backend.Executor, b backend.Backend, pkList []any) (int64, error) {
	chunkSize := GetIteratorChunkSize
	meta := dq.GetMeta()
	if nPK := len(meta.PKFields()); nPK > 1 {
		chunkSize = chunkSize / nPK
		if chunkSize < 1 {
			chunkSize = 1
		}
	}
	var numDeleted int64
	filterPath := "pk__in"
	if !meta.IsCompositePK() && meta.PK != nil {
		filterPath = meta.PK.Attname() + "__in"
	}
	for offset := 0; offset < len(pkList); offset += chunkSize {
		end := offset + chunkSize
		if end > len(pkList) {
			end = len(pkList)
		}
		dq.Where = NewWhereNode()
		if err := dq.AddFilter(filterPath, pkList[offset:end]); err != nil {
			return numDeleted, err
		}
		n, err := dq.DoQuery(ctx, exec, b, meta.DBTable, dq.Where)
		if err != nil {
			return numDeleted, err
		}
		numDeleted += n
	}
	return numDeleted, nil
}

// AggregateQuery wraps an InnerQuery in a FROM subquery to compute summary aggregates.
type AggregateQuery struct {
	*Query
	InnerQuery *Query
}

// NewAggregateQuery constructs an AggregateQuery wrapping innerQuery.
func NewAggregateQuery(meta *ModelMeta, innerQuery *Query) *AggregateQuery {
	return &AggregateQuery{
		Query:      NewQuery(meta),
		InnerQuery: innerQuery,
	}
}
