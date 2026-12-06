package orm

import (
	"fmt"
	"sort"
	"strings"

	"github.com/go-django-orm/go-django-orm/db/types"
)

// QItem is any item that can be passed into Q(...), And(...), Or(...), Xor(...), or Not(...).
type QItem interface {
	isQItem()
}

// KV is a map of Django lookup paths (e.g. "headline__startswith") to filter values.
type KV map[string]any

func (KV) isQItem() {}

// Predicate represents a single Django lookup path and value pair.
type Predicate struct {
	Path  string
	Value any
}

func (Predicate) isQItem() {}

// QNode represents a boolean tree of filter predicates/expressions (Django's Q object).
type QNode struct {
	Connector types.Connector
	Children  []QItem
	Negated   bool
}

func (*QNode) isQItem() {}

// Q constructs a QNode from one or more QItems joined with AND.
// Passing Q(KV{"a": 1}) or Q(FieldRef.Exact(1)) yields identical normalized predicates.
func Q(items ...QItem) *QNode {
	node := &QNode{
		Connector: types.AND,
	}
	for _, item := range items {
		appendQItem(node, item)
	}
	return node
}

func appendQItem(dst *QNode, item QItem) {
	if item == nil {
		return
	}
	switch v := item.(type) {
	case KV:
		if len(v) == 0 {
			return
		}
		keys := make([]string, 0, len(v))
		for k := range v {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			dst.Children = append(dst.Children, Predicate{Path: k, Value: v[k]})
		}
	case *QNode:
		if v == nil {
			return
		}
		if !v.Negated && v.Connector == dst.Connector && len(v.Children) > 0 {
			dst.Children = append(dst.Children, v.Children...)
			return
		}
		if !v.Negated && len(v.Children) == 0 {
			return
		}
		dst.Children = append(dst.Children, v.Clone())
	default:
		dst.Children = append(dst.Children, item)
	}
}

func combineQ(conn types.Connector, items ...QItem) *QNode {
	node := &QNode{Connector: conn}
	for _, item := range items {
		if item == nil {
			continue
		}
		if qn, ok := item.(*QNode); ok {
			if len(qn.Children) == 0 && !qn.Negated {
				continue
			}
			if !qn.Negated && qn.Connector == conn {
				node.Children = append(node.Children, qn.Children...)
				continue
			}
			node.Children = append(node.Children, qn.Clone())
			continue
		}
		if kv, ok := item.(KV); ok {
			if len(kv) == 1 {
				for k, val := range kv {
					node.Children = append(node.Children, Predicate{Path: k, Value: val})
				}
			} else if len(kv) > 1 {
				node.Children = append(node.Children, Q(kv))
			}
			continue
		}
		node.Children = append(node.Children, item)
	}
	return node
}

// And combines items with SQL AND.
func And(items ...QItem) *QNode {
	return combineQ(types.AND, items...)
}

// Or combines items with SQL OR.
func Or(items ...QItem) *QNode {
	return combineQ(types.OR, items...)
}

// Xor combines items with SQL XOR (emulated when unsupported by backend).
func Xor(items ...QItem) *QNode {
	return combineQ(types.XOR, items...)
}

// Not negates a QItem (wrapping multiple items in AND before negating).
func Not(items ...QItem) *QNode {
	if len(items) == 1 {
		if qn, ok := items[0].(*QNode); ok && qn != nil {
			cp := qn.Clone()
			cp.Negated = !cp.Negated
			return cp
		}
	}
	q := Q(items...)
	q.Negated = true
	return q
}

// And returns a new QNode combining q and other with AND.
func (q *QNode) And(other QItem) *QNode {
	return And(q, other)
}

// Or returns a new QNode combining q and other with OR.
func (q *QNode) Or(other QItem) *QNode {
	return Or(q, other)
}

// Xor returns a new QNode combining q and other with XOR.
func (q *QNode) Xor(other QItem) *QNode {
	return Xor(q, other)
}

// Not returns a negated clone of q.
func (q *QNode) Not() *QNode {
	if q == nil {
		return &QNode{Connector: types.AND, Negated: true}
	}
	cp := q.Clone()
	cp.Negated = !cp.Negated
	return cp
}

// String returns a Django-style repr string for the QNode, e.g. "<Q: (AND: ('a', 1))>".
func (q *QNode) String() string {
	if q == nil {
		return "<Q: (AND: )>"
	}
	return fmt.Sprintf("<Q: %s>", q.formatNode())
}

func (q *QNode) formatNode() string {
	conn := q.Connector.String()
	if conn == "" {
		conn = "AND"
	}
	parts := make([]string, len(q.Children))
	for i, c := range q.Children {
		switch v := c.(type) {
		case *QNode:
			parts[i] = v.formatNode()
		case Predicate:
			parts[i] = fmt.Sprintf("('%s', %s)", v.Path, formatQReprValue(v.Value))
		default:
			parts[i] = fmt.Sprint(v)
		}
	}
	inner := fmt.Sprintf("(%s: %s)", conn, strings.Join(parts, ", "))
	if q.Negated {
		return fmt.Sprintf("(NOT %s)", inner)
	}
	return inner
}

func formatQReprValue(v any) string {
	if v == nil {
		return "None"
	}
	if m, ok := v.(Model); ok {
		name := "Model"
		if meta := m.ModelMeta(); meta != nil && meta.ObjectName != "" {
			name = meta.ObjectName
		}
		if s, ok := v.(fmt.Stringer); ok {
			return fmt.Sprintf("<%s: %s>", name, s.String())
		}
		return fmt.Sprintf("<%s: %s object (%v)>", name, name, m.PK())
	}
	if s, ok := v.(string); ok {
		return fmt.Sprintf("'%s'", s)
	}
	return fmt.Sprint(v)
}

// Clone deep-copies the QNode tree.
func (q *QNode) Clone() *QNode {
	if q == nil {
		return nil
	}
	cp := &QNode{
		Connector: q.Connector,
		Negated:   q.Negated,
		Children:  make([]QItem, len(q.Children)),
	}
	for i, c := range q.Children {
		if sub, ok := c.(*QNode); ok {
			cp.Children[i] = sub.Clone()
		} else if expr, ok := c.(Expression); ok {
			cp.Children[i] = expr.Clone()
		} else {
			cp.Children[i] = c
		}
	}
	return cp
}

// ResolveExpression allows QNode to be used directly as a conditional expression (e.g. Case/When).
func (q *QNode) ResolveExpression(query *Query, allowJoins bool, reuse map[string]struct{}, summarize bool, forSave bool) (Expression, error) {
	if query == nil {
		return nil, fmt.Errorf("cannot resolve QNode without a Query")
	}
	clause, joins, err := query.buildFilterQ(q, false, false, reuse, allowJoins, false, false, summarize, true)
	if err != nil {
		return nil, err
	}
	query.PromoteJoins(joins)
	if clause == nil {
		clause = NewWhereNode()
	}
	clause.Resolved = true
	return clause, nil
}

// --- Typed Codegen Field Handles ---

// FieldRef is a typed handle for a model field path (e.g. ArticleFields.Headline),
// producing Predicates identical to string-path KV lookups.
type FieldRef[T any] struct {
	Path string
}

// NewFieldRef constructs a FieldRef for the given lookup path.
func NewFieldRef[T any](path string) FieldRef[T] {
	return FieldRef[T]{Path: path}
}

func (r FieldRef[T]) join(suffix string) string {
	if r.Path == "" {
		return suffix
	}
	return r.Path + LookupSep + suffix
}

func (r FieldRef[T]) Exact(v T) Predicate          { return Predicate{Path: r.join("exact"), Value: v} }
func (r FieldRef[T]) IExact(v string) Predicate    { return Predicate{Path: r.join("iexact"), Value: v} }
func (r FieldRef[T]) IsNull(b bool) Predicate      { return Predicate{Path: r.join("isnull"), Value: b} }
func (r FieldRef[T]) Gt(v T) Predicate             { return Predicate{Path: r.join("gt"), Value: v} }
func (r FieldRef[T]) Gte(v T) Predicate            { return Predicate{Path: r.join("gte"), Value: v} }
func (r FieldRef[T]) Lt(v T) Predicate             { return Predicate{Path: r.join("lt"), Value: v} }
func (r FieldRef[T]) Lte(v T) Predicate            { return Predicate{Path: r.join("lte"), Value: v} }
func (r FieldRef[T]) Range(lo, hi T) Predicate     { return Predicate{Path: r.join("range"), Value: []any{lo, hi}} }
func (r FieldRef[T]) Contains(v string) Predicate  { return Predicate{Path: r.join("contains"), Value: v} }
func (r FieldRef[T]) IContains(v string) Predicate { return Predicate{Path: r.join("icontains"), Value: v} }
func (r FieldRef[T]) StartsWith(v string) Predicate {
	return Predicate{Path: r.join("startswith"), Value: v}
}
func (r FieldRef[T]) IStartsWith(v string) Predicate {
	return Predicate{Path: r.join("istartswith"), Value: v}
}
func (r FieldRef[T]) EndsWith(v string) Predicate { return Predicate{Path: r.join("endswith"), Value: v} }
func (r FieldRef[T]) IEndsWith(v string) Predicate {
	return Predicate{Path: r.join("iendswith"), Value: v}
}
func (r FieldRef[T]) Regex(pattern string) Predicate  { return Predicate{Path: r.join("regex"), Value: pattern} }
func (r FieldRef[T]) IRegex(pattern string) Predicate { return Predicate{Path: r.join("iregex"), Value: pattern} }

func (r FieldRef[T]) In(vals ...T) Predicate {
	raw := make([]any, len(vals))
	for i, v := range vals {
		raw[i] = v
	}
	return Predicate{Path: r.join("in"), Value: raw}
}

// Untyped lookup helpers for expressions (e.g. F() / Subquery / dynamic values).
func (r FieldRef[T]) ExactExpr(v any) Predicate { return Predicate{Path: r.join("exact"), Value: v} }
func (r FieldRef[T]) GtExpr(v any) Predicate    { return Predicate{Path: r.join("gt"), Value: v} }
func (r FieldRef[T]) GteExpr(v any) Predicate   { return Predicate{Path: r.join("gte"), Value: v} }
func (r FieldRef[T]) LtExpr(v any) Predicate    { return Predicate{Path: r.join("lt"), Value: v} }
func (r FieldRef[T]) LteExpr(v any) Predicate   { return Predicate{Path: r.join("lte"), Value: v} }

// Date/Time transform chainers
func (r FieldRef[T]) Year() FieldRef[int]         { return FieldRef[int]{Path: r.join("year")} }
func (r FieldRef[T]) ISOYear() FieldRef[int]      { return FieldRef[int]{Path: r.join("iso_year")} }
func (r FieldRef[T]) Month() FieldRef[int]        { return FieldRef[int]{Path: r.join("month")} }
func (r FieldRef[T]) Day() FieldRef[int]          { return FieldRef[int]{Path: r.join("day")} }
func (r FieldRef[T]) Week() FieldRef[int]         { return FieldRef[int]{Path: r.join("week")} }
func (r FieldRef[T]) WeekDay() FieldRef[int]      { return FieldRef[int]{Path: r.join("week_day")} }
func (r FieldRef[T]) ISOWeekDay() FieldRef[int]   { return FieldRef[int]{Path: r.join("iso_week_day")} }
func (r FieldRef[T]) Quarter() FieldRef[int]      { return FieldRef[int]{Path: r.join("quarter")} }
func (r FieldRef[T]) Hour() FieldRef[int]         { return FieldRef[int]{Path: r.join("hour")} }
func (r FieldRef[T]) Minute() FieldRef[int]       { return FieldRef[int]{Path: r.join("minute")} }
func (r FieldRef[T]) Second() FieldRef[int]       { return FieldRef[int]{Path: r.join("second")} }
func (r FieldRef[T]) Date() FieldRef[types.Date]  { return FieldRef[types.Date]{Path: r.join("date")} }
func (r FieldRef[T]) Time() FieldRef[types.Time]  { return FieldRef[types.Time]{Path: r.join("time")} }

// Rel traverses into a related model's field path.
func (r FieldRef[T]) Rel(field string) FieldRef[any] {
	return FieldRef[any]{Path: r.join(field)}
}

// F returns an F expression referencing this field path.
func (r FieldRef[T]) F() *FExpr { return F(r.Path) }

// Asc returns an ascending OrderBy expression for this field path.
func (r FieldRef[T]) Asc(opts ...OrderOption) *OrderBy { return F(r.Path).Asc(opts...) }

// Desc returns a descending OrderBy expression for this field path.
func (r FieldRef[T]) Desc(opts ...OrderOption) *OrderBy { return F(r.Path).Desc(opts...) }
