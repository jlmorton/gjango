package orm

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"sort"
	"strings"

	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/db/dberr"
	"github.com/jlmorton/gjango/db/types"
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

func isEmptyQNode(item QItem) bool {
	qn, ok := item.(*QNode)
	return ok && qn != nil && !qn.Negated && len(qn.Children) == 0
}

func combineQ(conn types.Connector, items ...QItem) *QNode {
	var nonEmpty []QItem
	for _, item := range items {
		if item == nil || isEmptyQNode(item) {
			continue
		}
		nonEmpty = append(nonEmpty, item)
	}
	if len(nonEmpty) == 0 {
		return &QNode{Connector: types.AND}
	}
	if len(nonEmpty) == 1 {
		if qn, ok := nonEmpty[0].(*QNode); ok {
			return qn.Clone()
		}
	}
	node := &QNode{Connector: conn}
	for _, item := range nonEmpty {
		if qn, ok := item.(*QNode); ok {
			if !qn.Negated && (qn.Connector == conn || len(qn.Children) == 1) {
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

// QWithOptions constructs a QNode with explicit connector validation and negation flag.
func QWithOptions(conn types.Connector, negated bool, items ...QItem) (*QNode, error) {
	if conn == "" {
		conn = types.AND
	}
	if conn != types.AND && conn != types.OR && conn != types.XOR {
		return nil, &ValueError{Message: fmt.Sprintf("_connector must be one of 'AND', 'OR', 'XOR', or None.")}
	}
	node := &QNode{
		Connector: conn,
		Negated:   negated,
	}
	for _, item := range items {
		appendQItem(node, item)
	}
	return node, nil
}

// QCreate constructs a QNode directly from children, connector, and negated flag.
func QCreate(children []QItem, conn types.Connector, negated bool) *QNode {
	if conn == "" {
		conn = types.AND
	}
	return &QNode{
		Connector: conn,
		Negated:   negated,
		Children:  append([]QItem(nil), children...),
	}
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

// Deconstruct returns ("django.db.models.Q", args, kwargs) matching Django's Q.deconstruct().
func (q *QNode) Deconstruct() (string, []any, map[string]any) {
	if q == nil {
		return "django.db.models.Q", nil, map[string]any{}
	}
	args := make([]any, 0, len(q.Children))
	for _, ch := range q.Children {
		args = append(args, ch)
	}
	kwargs := map[string]any{}
	if q.Connector != "" && q.Connector != types.AND {
		kwargs["_connector"] = q.Connector
	}
	if q.Negated {
		kwargs["_negated"] = true
	}
	return "django.db.models.Q", args, kwargs
}

// Equal reports whether q and other are structurally equivalent QNodes.
func (q *QNode) Equal(other *QNode) bool {
	if q == nil || other == nil {
		return q == other
	}
	c1 := q.Connector
	if c1 == "" {
		c1 = types.AND
	}
	c2 := other.Connector
	if c2 == "" {
		c2 = types.AND
	}
	if c1 != c2 || q.Negated != other.Negated || len(q.Children) != len(other.Children) {
		return false
	}
	for i := range q.Children {
		if !qItemEqual(q.Children[i], other.Children[i]) {
			return false
		}
	}
	return true
}

func qItemEqual(a, b QItem) bool {
	if qa, ok := a.(*QNode); ok {
		qb, okb := b.(*QNode)
		return okb && qa.Equal(qb)
	}
	if pa, ok := a.(Predicate); ok {
		pb, okb := b.(Predicate)
		if !okb || pa.Path != pb.Path {
			return false
		}
		return qValEqual(pa.Value, pb.Value)
	}
	return qValEqual(a, b)
}

func qValEqual(a, b any) bool {
	if eq, ok := a.(interface{ Equal(any) bool }); ok {
		return eq.Equal(b)
	}
	if sa, ok := sliceToAny(a); ok {
		if sb, okb := sliceToAny(b); okb {
			if len(sa) != len(sb) {
				return false
			}
			for i := range sa {
				if !qValEqual(sa[i], sb[i]) {
					return false
				}
			}
			return true
		}
	}
	return reflect.DeepEqual(a, b)
}

// Flatten yields q followed by all descendant nodes/expressions in pre-order.
func (q *QNode) Flatten() []any {
	if q == nil {
		return nil
	}
	out := []any{q}
	for _, ch := range q.Children {
		switch v := ch.(type) {
		case *QNode:
			out = append(out, v.Flatten()...)
		case Predicate:
			if qn, ok := v.Value.(*QNode); ok {
				out = append(out, qn.Flatten()...)
			} else if ex, ok := v.Value.(Expression); ok {
				out = append(out, flattenExpr(ex)...)
			}
		case Expression:
			out = append(out, flattenExpr(v)...)
		default:
			out = append(out, v)
		}
	}
	return out
}

func flattenExpr(e Expression) []any {
	if e == nil {
		return nil
	}
	out := []any{e}
	if ew, ok := e.(*ExpressionWrapper); ok && ew.Item != nil {
		if qn, isQ := ew.Item.(*QNode); isQ {
			out = append(out, qn.Flatten()...)
			return out
		}
	}
	for _, src := range e.GetSourceExpressions() {
		out = append(out, flattenExpr(src)...)
	}
	return out
}

// ReferencedBaseFields returns the set of top-level field names referenced in filters and expressions.
func (q *QNode) ReferencedBaseFields() map[string]struct{} {
	out := make(map[string]struct{})
	if q == nil {
		return out
	}
	for _, ch := range q.Children {
		switch v := ch.(type) {
		case *QNode:
			for k := range v.ReferencedBaseFields() {
				out[k] = struct{}{}
			}
		case Predicate:
			parts := strings.Split(v.Path, LookupSep)
			if len(parts) > 0 && parts[0] != "" {
				out[parts[0]] = struct{}{}
			}
			collectExprBaseFields(v.Value, out)
		case Expression:
			collectExprBaseFields(v, out)
		}
	}
	return out
}

func collectExprBaseFields(v any, out map[string]struct{}) {
	switch x := v.(type) {
	case *FExpr:
		parts := strings.Split(x.Name, LookupSep)
		if len(parts) > 0 && parts[0] != "" {
			out[parts[0]] = struct{}{}
		}
	case *QNode:
		for k := range x.ReferencedBaseFields() {
			out[k] = struct{}{}
		}
	case *BuiltinLookup:
		collectExprBaseFields(x.Lhs, out)
		collectExprBaseFields(x.Rhs, out)
	case *IsNullLookup:
		collectExprBaseFields(x.Lhs, out)
		collectExprBaseFields(x.Rhs, out)
	case *InLookup:
		collectExprBaseFields(x.Lhs, out)
		collectExprBaseFields(x.Rhs, out)
	case *RangeLookup:
		collectExprBaseFields(x.Lhs, out)
		collectExprBaseFields(x.Rhs, out)
	case Expression:
		for _, src := range x.GetSourceExpressions() {
			collectExprBaseFields(src, out)
		}
	}
}

// ReplaceExpressions replaces field/F references using replacements (mirroring Django's Q.replace_expressions).
func (q *QNode) ReplaceExpressions(replacements map[string]Expression) *QNode {
	if q == nil {
		return nil
	}
	cp := &QNode{
		Connector: q.Connector,
		Negated:   q.Negated,
		Children:  make([]QItem, len(q.Children)),
	}
	for i, ch := range q.Children {
		switch v := ch.(type) {
		case *QNode:
			cp.Children[i] = v.ReplaceExpressions(replacements)
		case Predicate:
			cp.Children[i] = replacePredicateExpr(v, replacements)
		case Expression:
			cp.Children[i] = replaceExprTree(v, replacements)
		default:
			cp.Children[i] = v
		}
	}
	return cp
}

func replacePredicateExpr(p Predicate, replacements map[string]Expression) QItem {
	parts := strings.Split(p.Path, LookupSep)
	if len(parts) == 0 {
		return p
	}
	repl, ok := replacements[parts[0]]
	if !ok {
		return Predicate{Path: p.Path, Value: replaceAnyExpr(p.Value, replacements)}
	}
	if valExpr, isVal := repl.(*Value); isVal && valExpr.Val == nil {
		return p
	}
	rhs := replaceAnyExpr(p.Value, replacements)
	lhs := repl.Clone()
	rest := parts[1:]
	// Walk transform chains until the final lookup (or exact if none).
	lookupName := "exact"
	if len(rest) > 0 {
		for idx, seg := range rest {
			if idx == len(rest)-1 {
				if isKnownLookupNameForReplace(seg) {
					lookupName = seg
				} else if isKnownTransformNameForReplace(seg) {
					lhs = NewTransform(seg, lhs)
				} else {
					return p
				}
			} else {
				if isKnownTransformNameForReplace(seg) {
					lhs = NewTransform(seg, lhs)
				} else {
					return p
				}
			}
		}
	}
	if lookupName == "exact" && rhs == nil {
		return newIsNullLookup(lhs, true)
	}
	if lookupName == "isnull" {
		return newIsNullLookup(lhs, rhs)
	}
	if lookupName == "in" {
		return newInLookup(lhs, rhs)
	}
	if lookupName == "range" {
		return newRangeLookup(lhs, rhs)
	}
	return newBuiltinLookup(lookupName, lhs, rhs)
}

func isKnownTransformNameForReplace(name string) bool {
	switch name {
	case "year", "month", "day", "hour", "minute", "second",
		"week", "week_day", "iso_week_day", "quarter", "iso_year",
		"date", "time", "lower", "upper", "length", "trim":
		return true
	default:
		return false
	}
}

func isKnownLookupNameForReplace(name string) bool {
	switch name {
	case "exact", "iexact", "gt", "gte", "lt", "lte", "in", "range", "isnull",
		"contains", "icontains", "startswith", "istartswith", "endswith", "iendswith",
		"regex", "iregex":
		return true
	default:
		return false
	}
}

func replaceAnyExpr(v any, replacements map[string]Expression) any {
	if expr, ok := v.(Expression); ok {
		return replaceExprTree(expr, replacements)
	}
	if qn, ok := v.(*QNode); ok {
		return qn.ReplaceExpressions(replacements)
	}
	return v
}

func replaceExprTree(e Expression, replacements map[string]Expression) Expression {
	if e == nil {
		return nil
	}
	if fe, ok := e.(*FExpr); ok {
		if repl, found := replacements[fe.Name]; found {
			return repl.Clone()
		}
		return fe.Clone()
	}
	if ew, ok := e.(*ExpressionWrapper); ok {
		cp := *ew
		if qn, isQ := ew.Item.(*QNode); isQ {
			nq := qn.ReplaceExpressions(replacements)
			cp.Item = nq
			return &cp
		}
		if ew.Expr != nil {
			re := replaceExprTree(ew.Expr, replacements)
			cp.Expr = re
			cp.Item = re
		}
		return &cp
	}
	cp := e.Clone()
	srcs := cp.GetSourceExpressions()
	if len(srcs) > 0 {
		newSrcs := make([]Expression, len(srcs))
		for i, s := range srcs {
			newSrcs[i] = replaceExprTree(s, replacements)
		}
		cp.SetSourceExpressions(newSrcs)
	}
	return cp
}

// Check evaluates the QNode in-memory against the field values in against via a
// model-less SELECT query, matching Django 5.2's Q.check().
func (q *QNode) Check(ctx context.Context, db *conn.DB, against map[string]any) (bool, error) {
	if q == nil {
		return true, nil
	}
	if db == nil {
		return false, dberr.NewInterfaceError("database connection must not be nil", nil)
	}
	if ctx == nil {
		ctx = context.Background()
	}
	for fieldName := range q.ReferencedBaseFields() {
		if _, ok := against[fieldName]; !ok {
			return false, dberr.NewFieldError(fmt.Sprintf("Cannot resolve keyword '%s' into field.", fieldName), nil)
		}
	}
	replacements := make(map[string]Expression, len(against))
	for k, v := range against {
		if expr, ok := v.(Expression); ok {
			replacements[k] = expr
		} else {
			replacements[k] = NewValue(v)
		}
	}
	replaced := q.ReplaceExpressions(replacements)
	query := NewQuery(nil)
	query.AddAnnotation("_check", NewExpressionWrapper(replaced, NewBooleanField("")))

	var matched bool
	err := conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
		b := db.Backend()
		compiler := NewSQLCompiler(query, b)
		sqlStr, args, err := compiler.AsSQL(true, true)
		if err != nil {
			return err
		}
		var raw any
		if err := db.QueryRowContext(txCtx, sqlStr, args...).Scan(&raw); err != nil {
			return db.TranslateError(err)
		}
		if raw == nil {
			matched = false
			return nil
		}
		switch v := raw.(type) {
		case bool:
			matched = v
		case int64:
			matched = v != 0
		case int:
			matched = v != 0
		default:
			matched = fmt.Sprint(v) == "true" || fmt.Sprint(v) == "1"
		}
		return nil
	})
	if err != nil {
		var dbErr *dberr.DatabaseError
		var opErr *dberr.OperationalError
		if errors.As(err, &dbErr) || errors.As(err, &opErr) {
			// Matching Django's Q.check(): database errors (e.g. RawSQL referencing an
			// un-substituted column) log a warning and return true without poisoning db.
			return true, nil
		}
		return false, err
	}
	return matched, nil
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
