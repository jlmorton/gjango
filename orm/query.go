package orm

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/jlmorton/gjango/db/backend"
	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/db/dberr"
	"github.com/jlmorton/gjango/db/types"
)

// ExtraSelectItem represents a raw SQL column added via Query.ExtraSelect.
type ExtraSelectItem struct {
	SQL    string
	Params []any
}

// DeferredLoadingState tracks only()/defer() field sets on a Query.
type DeferredLoadingState struct {
	Fields          map[string]struct{}
	ExistingIsDefer bool
}

// Query is a faithful Go port of Django 5.2's django.db.models.sql.Query.
type Query struct {
	Model              *ModelMeta
	Registry           *Registry
	Config             *Config
	DB                 *conn.DB
	AliasMap           map[string]TableOrJoin
	AliasOrder         []string
	AliasRefcount      map[string]int
	AliasPrefix        string
	AliasSeq           int
	TableMap           map[string][]string
	UsedAliases        map[string]struct{}
	ExternalAliases    map[string]bool
	Where              *WhereNode
	Annotations        map[string]Expression
	AnnotationOrder    []string
	AnnotationMask     map[string]bool
	ExtraSelect        map[string]ExtraSelectItem
	ExtraSelectOrder   []string
	ExtraTables        []string
	ExtraOrderBy       []string
	Select             []Expression
	DefaultCols        bool
	AliasCols          bool
	Distinct                          bool
	DistinctFields                    []string
	AllowsGroupBySelectedPKsUnmanaged bool
	OrderBy            []any // string or Expression (*OrderBy, *RawSQL, etc.)
	DefaultOrdering    bool
	Reversed           bool
	LowMark            int64
	HighMark           *int64
	GroupBy            []Expression
	GroupByAll         bool
	SelectRelated      map[string]any // nested map[string]any or nil; SelectRelatedAll=true when SelectRelated() called with no args
	SelectRelatedAll   bool
	MaxDepth           int
	DeferredLoading    DeferredLoadingState
	ValuesSelect       []string
	ValuesFieldGroups  []ValuesFieldGroup
	ValuesMode         bool
	FilteredRelations  map[string]*FilteredRelation
	SelectForUpdate    bool
	ForUpdateNowait    bool
	ForUpdateSkipLock  bool
	ForUpdateOf        []string
	ForUpdateNoKey     bool
	CombinedQueries    []*Query
	Combinator         string // "union", "intersection", "difference"
	CombinatorAll      bool
	Subquery           bool
	IsSummaryOnly      bool
	OuterQuery         *Query
	BaseTable          string
	UsingAlias         string
	FilterIsSticky     bool
}

// ValuesFieldGroup records the logical field name and SQL column width for Values()/ValuesList().
type ValuesFieldGroup struct {
	Name  string
	Width int
}

// NewQuery creates a new Query rooted at model meta.
func NewQuery(meta *ModelMeta) *Query {
	var reg *Registry
	var cfg *Config
	if meta != nil {
		reg = meta.registry
	}
	if reg != nil && reg.Config != nil {
		cfg = reg.Config
	} else {
		cfg = ActiveConfig()
	}
	return &Query{
		Model:             meta,
		Registry:          reg,
		Config:            cfg,
		AliasMap:          make(map[string]TableOrJoin),
		AliasRefcount:     make(map[string]int),
		AliasPrefix:       "T",
		TableMap:          make(map[string][]string),
		UsedAliases:       make(map[string]struct{}),
		ExternalAliases:   make(map[string]bool),
		Where:             NewWhereNode(),
		Annotations:       make(map[string]Expression),
		ExtraSelect:       make(map[string]ExtraSelectItem),
		FilteredRelations: make(map[string]*FilteredRelation),
		DefaultCols:       true,
		AliasCols:         true,
		DefaultOrdering:   true,
	}
}

// GetMeta returns the root ModelMeta for the query.
func (q *Query) GetMeta() *ModelMeta {
	return q.Model
}

// Clone deep-copies the Query so mutations don't affect the original.
func (q *Query) Clone() *Query {
	if q == nil {
		return nil
	}
	cp := *q
	cp.AliasMap = make(map[string]TableOrJoin, len(q.AliasMap))
	for k, v := range q.AliasMap {
		cp.AliasMap[k] = v.RelabeledClone(nil)
	}
	cp.AliasOrder = append([]string(nil), q.AliasOrder...)
	cp.AliasRefcount = make(map[string]int, len(q.AliasRefcount))
	for k, v := range q.AliasRefcount {
		cp.AliasRefcount[k] = v
	}
	cp.TableMap = make(map[string][]string, len(q.TableMap))
	for k, v := range q.TableMap {
		cp.TableMap[k] = append([]string(nil), v...)
	}
	cp.UsedAliases = make(map[string]struct{}, len(q.UsedAliases))
	for k := range q.UsedAliases {
		cp.UsedAliases[k] = struct{}{}
	}
	cp.ExternalAliases = make(map[string]bool, len(q.ExternalAliases))
	for k, v := range q.ExternalAliases {
		cp.ExternalAliases[k] = v
	}
	if q.Where != nil {
		cp.Where = q.Where.Clone().(*WhereNode)
	}
	cp.Annotations = make(map[string]Expression, len(q.Annotations))
	for k, v := range q.Annotations {
		cp.Annotations[k] = v.Clone()
	}
	cp.AnnotationOrder = append([]string(nil), q.AnnotationOrder...)
	if q.AnnotationMask != nil {
		cp.AnnotationMask = make(map[string]bool, len(q.AnnotationMask))
		for k, v := range q.AnnotationMask {
			cp.AnnotationMask[k] = v
		}
	}
	cp.ExtraSelect = make(map[string]ExtraSelectItem, len(q.ExtraSelect))
	for k, v := range q.ExtraSelect {
		cp.ExtraSelect[k] = ExtraSelectItem{SQL: v.SQL, Params: append([]any(nil), v.Params...)}
	}
	cp.ExtraSelectOrder = append([]string(nil), q.ExtraSelectOrder...)
	cp.ExtraTables = append([]string(nil), q.ExtraTables...)
	cp.ExtraOrderBy = append([]string(nil), q.ExtraOrderBy...)
	cp.Select = make([]Expression, len(q.Select))
	for i, s := range q.Select {
		cp.Select[i] = s.Clone()
	}
	cp.DistinctFields = append([]string(nil), q.DistinctFields...)
	cp.OrderBy = make([]any, len(q.OrderBy))
	for i, o := range q.OrderBy {
		if expr, ok := o.(Expression); ok {
			cp.OrderBy[i] = expr.Clone()
		} else {
			cp.OrderBy[i] = o
		}
	}
	if q.HighMark != nil {
		h := *q.HighMark
		cp.HighMark = &h
	}
	cp.GroupBy = make([]Expression, len(q.GroupBy))
	for i, g := range q.GroupBy {
		cp.GroupBy[i] = g.Clone()
	}
	if q.SelectRelated != nil {
		cp.SelectRelated = cloneSelectRelatedMap(q.SelectRelated)
	}
	if q.DeferredLoading.Fields != nil {
		cp.DeferredLoading.Fields = make(map[string]struct{}, len(q.DeferredLoading.Fields))
		for k := range q.DeferredLoading.Fields {
			cp.DeferredLoading.Fields[k] = struct{}{}
		}
	}
	cp.ValuesSelect = append([]string(nil), q.ValuesSelect...)
	cp.ValuesFieldGroups = append([]ValuesFieldGroup(nil), q.ValuesFieldGroups...)
	cp.FilteredRelations = make(map[string]*FilteredRelation, len(q.FilteredRelations))
	for k, v := range q.FilteredRelations {
		cp.FilteredRelations[k] = v.CloneFilteredRelation()
	}
	cp.ForUpdateOf = append([]string(nil), q.ForUpdateOf...)
	cp.CombinedQueries = make([]*Query, len(q.CombinedQueries))
	for i, cq := range q.CombinedQueries {
		cp.CombinedQueries[i] = cq.Clone()
	}
	return &cp
}

// Chain returns a cloned Query ready for a chained QuerySet operation, clearing
// UsedAliases unless FilterIsSticky is set.
func (q *Query) Chain() *Query {
	if q == nil {
		return nil
	}
	obj := q.Clone()
	if !obj.FilterIsSticky {
		obj.UsedAliases = make(map[string]struct{})
	}
	obj.FilterIsSticky = false
	return obj
}

func cloneSelectRelatedMap(m map[string]any) map[string]any {
	out := make(map[string]any, len(m))
	for k, v := range m {
		if sub, ok := v.(map[string]any); ok {
			out[k] = cloneSelectRelatedMap(sub)
		} else {
			out[k] = v
		}
	}
	return out
}

// GetInitialAlias returns the base table alias, creating the BaseTable entry if needed.
func (q *Query) GetInitialAlias() string {
	if len(q.AliasOrder) > 0 {
		first := q.AliasOrder[0]
		if _, ok := q.AliasMap[first]; ok {
			return first
		}
	}
	if q.Model == nil {
		return ""
	}
	tableName := q.Model.GetConcreteModel().DBTable
	alias, _ := q.TableAlias(tableName, true, nil)
	bt := &BaseTable{TableName: tableName, TableAlias: alias}
	q.AliasMap[alias] = bt
	q.AliasOrder = append(q.AliasOrder, alias)
	q.AliasRefcount[alias] = 1
	q.BaseTable = alias
	return alias
}

// TableAlias returns an existing or newly minted alias for tableName.
func (q *Query) TableAlias(tableName string, create bool, filteredRelation *FilteredRelation) (string, bool) {
	aliases := q.TableMap[tableName]
	if len(aliases) > 0 && !create {
		alias := aliases[0]
		q.AliasRefcount[alias]++
		return alias, false
	}

	var alias string
	if filteredRelation != nil && filteredRelation.Alias != "" {
		alias = filteredRelation.Alias
	} else if len(aliases) > 0 {
		q.AliasSeq++
		prefix := q.AliasPrefix
		if prefix == "" {
			prefix = "T"
		}
		alias = fmt.Sprintf("%s%d", prefix, len(q.AliasMap)+q.AliasSeq)
	} else if q.AliasPrefix != "" && q.AliasPrefix != "T" {
		q.AliasSeq++
		alias = fmt.Sprintf("%s%d", q.AliasPrefix, len(q.AliasMap)+q.AliasSeq)
	} else {
		alias = tableName
	}

	for {
		if _, exists := q.AliasMap[alias]; !exists && !q.ExternalAliases[alias] {
			break
		}
		q.AliasSeq++
		prefix := q.AliasPrefix
		if prefix == "" {
			prefix = "T"
		}
		alias = fmt.Sprintf("%s%d", prefix, len(q.AliasMap)+q.AliasSeq)
	}

	q.TableMap[tableName] = append(q.TableMap[tableName], alias)
	q.AliasRefcount[alias] = 1
	return alias, true
}

// Join adds join to the query (or reuses an existing matching join) and returns its alias.
func (q *Query) Join(join *Join, reuse map[string]struct{}) string {
	aliases := q.TableMap[join.TableName]
	for i := len(aliases) - 1; i >= 0; i-- {
		existingAlias := aliases[i]
		existing, ok := q.AliasMap[existingAlias].(*Join)
		if !ok {
			continue
		}
		if reuse != nil {
			if _, ok := reuse[existingAlias]; !ok {
				continue
			}
		}
		if existing.Equals(join) {
			q.AliasRefcount[existingAlias]++
			return existingAlias
		}
	}

	alias, _ := q.TableAlias(join.TableName, true, join.FilteredRelation)
	j := *join
	j.TableAlias = alias
	if j.JoinField != nil {
		if provider, ok := j.JoinField.(ExtraJoinConditionProvider); ok {
			extraCond, extraErr := provider.ExtraJoinCondition(q, j.TableAlias, j.ParentAlias)
			if extraErr != nil {
				j.ExtraCondErr = extraErr
			} else if extraCond != nil {
				j.ExtraCond = extraCond
			}
		}
	}
	if j.JoinType != "" {
		parentLouter := false
		if j.ParentAlias != "" {
			if pEntry, ok := q.AliasMap[j.ParentAlias]; ok && pEntry.GetJoinType() == types.LOUTER {
				parentLouter = true
			}
		}
		if parentLouter || j.Nullable {
			j.JoinType = types.LOUTER
		}
	}
	q.AliasMap[alias] = &j
	q.AliasOrder = append(q.AliasOrder, alias)
	q.AliasRefcount[alias] = 1
	if j.FilteredRelation != nil && j.FilteredRelation.Condition != nil {
		resolveReuse := make(map[string]struct{}, len(reuse)+4)
		for k := range reuse {
			resolveReuse[k] = struct{}{}
		}
		resolveReuse[alias] = struct{}{}
		for cur := j.ParentAlias; cur != ""; {
			resolveReuse[cur] = struct{}{}
			entry, ok := q.AliasMap[cur]
			if !ok {
				break
			}
			cur = entry.GetParentAlias()
		}
		origRefcount := q.AliasRefcount[alias]
		joinsLen := len(q.AliasMap)
		cond, _, err := q.buildFilterQ(j.FilteredRelation.Condition, false, false, resolveReuse, true, false, true, false, false)
		q.AliasRefcount[alias] = origRefcount
		if err != nil {
			j.ExtraCondErr = err
		} else if cond != nil {
			j.ExtraCond = cond
		}
		if joinsLen < len(q.AliasMap) {
			newOrder := make([]string, 0, len(q.AliasOrder))
			for _, a := range q.AliasOrder {
				if a != alias {
					newOrder = append(newOrder, a)
				}
			}
			newOrder = append(newOrder, alias)
			q.AliasOrder = newOrder
		}
		q.AliasMap[alias] = &j
	}
	return alias
}

// UnrefAlias decrements the refcount for alias.
func (q *Query) UnrefAlias(alias string, amount int) {
	if amount <= 0 {
		amount = 1
	}
	q.AliasRefcount[alias] -= amount
}

// CountActiveTables returns the number of tables/joins with refcount > 0.
func (q *Query) CountActiveTables() int {
	count := 0
	for _, alias := range q.AliasOrder {
		if q.AliasRefcount[alias] > 0 {
			count++
		}
	}
	return count
}

// PromoteJoins recursively promotes joins (and their child joins) from INNER to LOUTER
// when nullable or when parent is already LOUTER.
func (q *Query) PromoteJoins(aliases []string) {
	queue := append([]string(nil), aliases...)
	for len(queue) > 0 {
		alias := queue[0]
		queue = queue[1:]

		entry, ok := q.AliasMap[alias]
		if !ok || entry.GetJoinType() == "" {
			continue
		}
		j, ok := entry.(*Join)
		if !ok || j.JoinType == types.LOUTER {
			continue
		}
		parentLouter := false
		if j.ParentAlias != "" {
			if parentEntry, ok := q.AliasMap[j.ParentAlias]; ok && parentEntry.GetJoinType() == types.LOUTER {
				parentLouter = true
			}
		}
		if j.Nullable || parentLouter {
			q.AliasMap[alias] = j.Promote()
			for _, candidateAlias := range q.AliasOrder {
				if cand, ok := q.AliasMap[candidateAlias]; ok && cand.GetParentAlias() == alias {
					queue = append(queue, candidateAlias)
				}
			}
		}
	}
}

// DemoteJoins recursively demotes joins (and parent joins) from LOUTER to INNER.
func (q *Query) DemoteJoins(aliases []string) {
	queue := append([]string(nil), aliases...)
	for len(queue) > 0 {
		alias := queue[0]
		queue = queue[1:]
		entry, ok := q.AliasMap[alias]
		if !ok {
			continue
		}
		j, ok := entry.(*Join)
		if !ok || j.JoinType != types.LOUTER {
			continue
		}
		q.AliasMap[alias] = j.Demote()
		if j.ParentAlias != "" {
			if parentEntry, ok := q.AliasMap[j.ParentAlias]; ok && parentEntry.GetJoinType() == types.LOUTER {
				queue = append(queue, j.ParentAlias)
			}
		}
	}
}

// ResetRefcounts resets alias refcounts to match toCounts.
func (q *Query) ResetRefcounts(toCounts map[string]int) {
	for alias, cur := range q.AliasRefcount {
		target := toCounts[alias]
		if cur > target {
			q.UnrefAlias(alias, cur-target)
		}
	}
}

// ChangeAliases renames aliases across AliasMap, Where, Select, Annotations, OrderBy, GroupBy.
// ChangeAliases renames aliases throughout q and any combined queries according to changeMap.
func (q *Query) ChangeAliases(changeMap map[string]string) {
	if len(changeMap) == 0 {
		return
	}
	q.changeAliasesSelf(changeMap)
	for _, cq := range q.CombinedQueries {
		if cq != nil {
			cq.ChangeAliases(changeMap)
		}
	}
}

func (q *Query) changeAliasesSelf(changeMap map[string]string) {
	if len(changeMap) == 0 {
		return
	}
	newAliasMap := make(map[string]TableOrJoin, len(q.AliasMap))
	for oldAlias, entry := range q.AliasMap {
		newAlias := oldAlias
		if mapped, ok := changeMap[oldAlias]; ok {
			newAlias = mapped
		}
		newAliasMap[newAlias] = entry.RelabeledClone(changeMap)
	}
	q.AliasMap = newAliasMap

	for i, a := range q.AliasOrder {
		if mapped, ok := changeMap[a]; ok {
			q.AliasOrder[i] = mapped
		}
	}
	if mapped, ok := changeMap[q.BaseTable]; ok {
		q.BaseTable = mapped
	}

	newRefcount := make(map[string]int, len(q.AliasRefcount))
	for a, c := range q.AliasRefcount {
		if mapped, ok := changeMap[a]; ok {
			newRefcount[mapped] = c
		} else {
			newRefcount[a] = c
		}
	}
	q.AliasRefcount = newRefcount

	newTableMap := make(map[string][]string, len(q.TableMap))
	for tbl, list := range q.TableMap {
		cp := make([]string, len(list))
		for i, a := range list {
			if mapped, ok := changeMap[a]; ok {
				cp[i] = mapped
			} else {
				cp[i] = a
			}
		}
		newTableMap[tbl] = cp
	}
	q.TableMap = newTableMap

	if q.Where != nil {
		q.Where = q.Where.RelabeledClone(changeMap).(*WhereNode)
	}
	for k, e := range q.Annotations {
		q.Annotations[k] = e.RelabeledClone(changeMap)
	}
	for i, e := range q.Select {
		q.Select[i] = e.RelabeledClone(changeMap)
	}
	for i, o := range q.OrderBy {
		if expr, ok := o.(Expression); ok {
			q.OrderBy[i] = expr.RelabeledClone(changeMap)
		}
	}
	for i, g := range q.GroupBy {
		q.GroupBy[i] = g.RelabeledClone(changeMap)
	}
	if len(q.ExternalAliases) > 0 {
		newExt := make(map[string]bool, len(q.ExternalAliases))
		for a, v := range q.ExternalAliases {
			if mapped, ok := changeMap[a]; ok {
				newExt[mapped] = v
			} else {
				newExt[a] = v
			}
		}
		q.ExternalAliases = newExt
	}
}

// BumpPrefix re-prefixes aliases in q to avoid colliding with outerQuery (e.g. "U0", "U1").
func (q *Query) BumpPrefix(outerQuery *Query, exclude ...map[string]struct{}) {
	if outerQuery == nil {
		return
	}
	var excl map[string]struct{}
	if len(exclude) > 0 {
		excl = exclude[0]
	}
	prefix := "U"
	if outerQuery.AliasPrefix == "U" {
		prefix = "V"
	} else if outerQuery.AliasPrefix != "" && outerQuery.AliasPrefix != "T" {
		prefix = outerQuery.AliasPrefix + "U"
	}
	q.bumpPrefixWithName(prefix, excl)
	q.addExternalAliasesFrom(outerQuery)
}

func (q *Query) addExternalAliasesFrom(outerQuery *Query) {
	if q == nil || outerQuery == nil {
		return
	}
	for outerAlias := range outerQuery.AliasMap {
		q.ExternalAliases[outerAlias] = true
	}
	for _, cq := range q.CombinedQueries {
		cq.addExternalAliasesFrom(outerQuery)
	}
}

func (q *Query) bumpPrefixWithName(prefix string, excl map[string]struct{}) {
	q.AliasPrefix = prefix
	changeMap := make(map[string]string, len(q.AliasOrder))
	for i, oldAlias := range q.AliasOrder {
		if excl != nil {
			if _, skip := excl[oldAlias]; skip {
				continue
			}
		}
		changeMap[oldAlias] = fmt.Sprintf("%s%d", prefix, i)
	}
	q.changeAliasesSelf(changeMap)
	for _, cq := range q.CombinedQueries {
		if cq != nil {
			cq.bumpPrefixWithName(prefix, excl)
		}
	}
}

// Combine merges rhs's WHERE clause, joins, annotations, and ordering into q using conn
// (matching Django 5.2's sql.Query.combine for QuerySet &, |, and ^).
func (q *Query) Combine(rhs *Query, conn types.Connector) error {
	if rhs == nil {
		return nil
	}
	if q.Model != rhs.Model {
		return dberr.NewFieldError("Cannot combine queries on two different base models.", nil)
	}
	if q.IsSliced() || rhs.IsSliced() {
		return dberr.NewFieldError("Cannot combine queries once a slice has been taken.", nil)
	}
	if q.Distinct != rhs.Distinct {
		return dberr.NewFieldError("Cannot combine a unique query with a non-unique query.", nil)
	}
	if len(q.DistinctFields) != len(rhs.DistinctFields) {
		return dberr.NewFieldError("Cannot combine queries with different distinct fields.", nil)
	}
	for i := range q.DistinctFields {
		if q.DistinctFields[i] != rhs.DistinctFields[i] {
			return dberr.NewFieldError("Cannot combine queries with different distinct fields.", nil)
		}
	}

	initialAlias := q.GetInitialAlias()
	rhsClone := rhs.Clone()
	rhsInitial := rhsClone.GetInitialAlias()
	rhsClone.BumpPrefix(q, map[string]struct{}{rhsInitial: {}})

	changeMap := make(map[string]string)
	if rhsInitial != initialAlias {
		changeMap[rhsInitial] = initialAlias
	}
	conjunction := conn == types.AND

	reuse := make(map[string]struct{})
	if !conjunction {
		for alias := range q.AliasMap {
			reuse[alias] = struct{}{}
		}
	}

	jp := NewJoinPromoter(conn, 2, false)
	var existingInner []string
	for alias, entry := range q.AliasMap {
		if entry.GetJoinType() == types.INNER {
			existingInner = append(existingInner, alias)
		}
	}
	jp.AddVotes(existingInner)

	var rhsVotes []string
	for _, alias := range rhsClone.AliasOrder {
		if alias == rhsInitial {
			continue
		}
		entry, ok := rhsClone.AliasMap[alias]
		if !ok {
			continue
		}
		join, ok := entry.(*Join)
		if !ok {
			continue
		}
		relabeled := join.RelabeledClone(changeMap).(*Join)
		newAlias := q.Join(relabeled, reuse)
		if join.JoinType == types.INNER {
			rhsVotes = append(rhsVotes, newAlias)
		}
		delete(reuse, newAlias)
		if alias != newAlias {
			changeMap[alias] = newAlias
		}
		if rhsClone.AliasRefcount[alias] == 0 {
			q.UnrefAlias(newAlias, 1)
		}
	}
	jp.AddVotes(rhsVotes)
	jp.UpdateJoinTypes(q)

	if rhsClone.Where != nil {
		w := rhsClone.Where.Clone().(*WhereNode)
		if len(changeMap) > 0 {
			w = w.RelabeledClone(changeMap).(*WhereNode)
		}
		if conn == types.OR && (len(q.Where.Children) == 0 || len(w.Children) == 0) {
			q.Where = NewWhereNode()
		} else {
			q.Where.Add(w, conn)
		}
	}

	for _, k := range rhsClone.AnnotationOrder {
		if _, exists := q.Annotations[k]; !exists {
			q.AnnotationOrder = append(q.AnnotationOrder, k)
		}
		ann := rhsClone.Annotations[k].Clone()
		if len(changeMap) > 0 {
			ann = ann.RelabeledClone(changeMap)
		}
		q.Annotations[k] = ann
	}

	if conn == types.OR && len(q.ExtraSelect) > 0 && len(rhsClone.ExtraSelect) > 0 {
		return dberr.NewFieldError("When merging querysets using 'or', you cannot have extra(select=...) on both sides.", nil)
	}
	for _, k := range rhsClone.ExtraSelectOrder {
		if _, exists := q.ExtraSelect[k]; !exists {
			q.ExtraSelectOrder = append(q.ExtraSelectOrder, k)
		}
		q.ExtraSelect[k] = rhsClone.ExtraSelect[k]
	}
	for _, tbl := range rhsClone.ExtraTables {
		if !containsString(q.ExtraTables, tbl) {
			q.ExtraTables = append(q.ExtraTables, tbl)
		}
	}

	if len(rhsClone.OrderBy) > 0 {
		q.OrderBy = make([]any, len(rhsClone.OrderBy))
		for i, o := range rhsClone.OrderBy {
			if expr, ok := o.(Expression); ok && len(changeMap) > 0 {
				q.OrderBy[i] = expr.RelabeledClone(changeMap)
			} else {
				q.OrderBy[i] = o
			}
		}
	}
	return nil
}

// ResolveDeferredOuterRefs resolves any OuterRef / ResolvedOuterRef nodes inside q against q.OuterQuery.
func (q *Query) ResolveDeferredOuterRefs() error {
	if q.OuterQuery == nil {
		return nil
	}
	if q.Where != nil {
		res, err := q.Where.ResolveExpression(q, true, nil, false, false)
		if err != nil {
			return err
		}
		q.Where = res.(*WhereNode)
	}
	for i, s := range q.Select {
		res, err := s.ResolveExpression(q, true, nil, false, false)
		if err != nil {
			return err
		}
		q.Select[i] = res
	}
	for _, k := range q.AnnotationOrder {
		res, err := q.Annotations[k].ResolveExpression(q, true, nil, false, false)
		if err != nil {
			return err
		}
		q.Annotations[k] = res
	}
	for i, g := range q.GroupBy {
		res, err := g.ResolveExpression(q, true, nil, false, false)
		if err != nil {
			return err
		}
		q.GroupBy[i] = res
	}
	for i, o := range q.OrderBy {
		if expr, ok := o.(Expression); ok {
			res, err := expr.ResolveExpression(q, true, nil, false, false)
			if err != nil {
				return err
			}
			q.OrderBy[i] = res
		}
	}
	for _, cq := range q.CombinedQueries {
		if cq == nil {
			continue
		}
		cq.OuterQuery = q.OuterQuery
		for a, v := range q.ExternalAliases {
			cq.ExternalAliases[a] = v
		}
		if err := cq.ResolveDeferredOuterRefs(); err != nil {
			return err
		}
	}
	return nil
}

// SolveLookupType splits arg (e.g. "author__name__icontains") into trailing lookups,
// field/relation parts, and optional referenced annotation expression.
func (q *Query) SolveLookupType(arg string, summarize bool) (lookups []string, parts []string, reffedExpr Expression, err error) {
	split := strings.Split(arg, LookupSep)
	if len(split) == 0 || split[0] == "" {
		return nil, nil, nil, dberr.NewFieldError(fmt.Sprintf("invalid lookup path %q", arg), nil)
	}

	for i := len(split); i >= 1; i-- {
		cand := strings.Join(split[:i], LookupSep)
		if ann, ok := q.Annotations[cand]; ok {
			if summarize {
				reffedExpr = NewRef(cand, ann)
			} else {
				reffedExpr = ann
			}
			if i == len(split) {
				return []string{"exact"}, nil, reffedExpr, nil
			}
			rem := split[i:]
			for _, trName := range rem[:len(rem)-1] {
				tr, ok := resolveFieldTransform(reffedExpr, nil, trName)
				if !ok {
					return nil, nil, nil, dberr.NewFieldError(fmt.Sprintf("unsupported transform %q on annotation %q", trName, cand), nil)
				}
				reffedExpr = tr(reffedExpr)
			}
			last := rem[len(rem)-1]
			if _, ok := resolveFieldLookup(reffedExpr, nil, last); ok {
				return []string{last}, nil, reffedExpr, nil
			}
			if tr, ok := resolveFieldTransform(reffedExpr, nil, last); ok {
				reffedExpr = tr(reffedExpr)
				return []string{"exact"}, nil, reffedExpr, nil
			}
			return nil, nil, nil, dberr.NewFieldError(fmt.Sprintf("unsupported lookup %q for annotation %q", last, cand), nil)
		}
	}

	return []string{}, split, nil, nil
}

// GetFieldNamesFromOpts returns the set of field/relation query names on opts (or empty set if opts is nil).
func GetFieldNamesFromOpts(opts *ModelMeta) map[string]struct{} {
	out := make(map[string]struct{})
	if opts == nil {
		return out
	}
	for _, f := range opts.Fields {
		if f != nil {
			out[f.Name()] = struct{}{}
		}
	}
	for _, rel := range opts.RelatedObjects {
		if rel != nil && !rel.IsHidden() {
			out[rel.QueryName()] = struct{}{}
		}
	}
	return out
}

// NamesToPath walks names (e.g. ["author", "name"]) across ModelMeta relations.
func (q *Query) NamesToPath(names []string, opts *ModelMeta, allowMany bool, failOnMissing bool) (path []PathInfo, finalField Field, targets []Field, rest []string, err error) {
	if len(names) > 0 && q != nil {
		if ann, ok := q.Annotations[names[0]]; ok && ann != nil {
			outF, _ := ann.GetOutputField()
			return nil, outF, []Field{outF}, names[1:], nil
		}
	}
	if opts == nil {
		if len(names) > 0 && failOnMissing {
			return nil, nil, nil, nil, dberr.NewFieldError(fmt.Sprintf("Cannot resolve keyword '%s' into field.", names[0]), nil)
		}
		return nil, nil, nil, names, nil
	}
	curOpts := opts
	var namesWithPath []NamePath

	for pos, name := range names {
		curNames := names[pos:]
		if name == "pk" {
			if curOpts.CompositePKField != nil {
				finalField = curOpts.CompositePKField
			} else {
				finalField = curOpts.PK
			}
			targets = curOpts.PKFields()
			rest = curNames[1:]
			return path, finalField, targets, rest, nil
		}

		// Check filtered relations first (at root position).
		if fr, ok := q.FilteredRelations[name]; ok && pos == 0 {
			frPath, frFinal, frTargets, _, err := q.NamesToPath(strings.Split(fr.RelationName, LookupSep), curOpts, allowMany, failOnMissing)
			if err != nil {
				if mj, okMJ := err.(*MultiJoinError); okMJ {
					// Preserve the FilteredRelation alias in NamesWithPath for SplitExclude.
					if len(mj.NamesWithPath) > 0 {
						mj.NamesWithPath[0].Name = name
					}
					return nil, nil, nil, nil, mj
				}
				return nil, nil, nil, nil, err
			}
			if len(frPath) > 0 {
				frPath[len(frPath)-1].FilteredRelation = fr
			}
			namesWithPath = append(namesWithPath, NamePath{Name: name, Path: frPath})
			path = append(path, frPath...)
			finalField = frFinal
			targets = frTargets
			if len(frPath) > 0 && frPath[len(frPath)-1].ToOpts != nil {
				curOpts = frPath[len(frPath)-1].ToOpts
			}
			continue
		}

		item, lookupErr := curOpts.GetAnyField(name)
		if lookupErr != nil {
			if failOnMissing {
				choices := q.availableFieldChoices(curOpts)
				return nil, nil, nil, nil, dberr.NewFieldError(
					fmt.Sprintf("Cannot resolve keyword '%s' into field. Choices are: %s", name, strings.Join(choices, ", ")),
					lookupErr,
				)
			}
			return path, finalField, targets, curNames, nil
		}

		var stepPath []PathInfo
		switch v := item.(type) {
		case Field:
			if rf, ok := v.(RelatedField); ok {
				if v.ModelMeta() != nil && v.ModelMeta() != curOpts.GetConcreteModel() {
					stepPath = append(stepPath, curOpts.GetConcreteModel().GetPathToParent(v.ModelMeta())...)
				}
				stepPath = append(stepPath, rf.GetPathInfo(nil)...)
				finalField = v
				if len(stepPath) > 0 && len(stepPath[len(stepPath)-1].TargetFields) > 0 {
					targets = stepPath[len(stepPath)-1].TargetFields
				} else {
					targets = rf.ForeignRelatedFields()
				}
			} else {
				// Scalar concrete field
				if v.ModelMeta() != nil && v.ModelMeta() != curOpts.GetConcreteModel() {
					// Inherited field on ancestor model: traverse ancestor path.
					parentPath := curOpts.GetConcreteModel().GetPathToParent(v.ModelMeta())
					path = append(path, parentPath...)
				}
				finalField = v
				targets = []Field{v}
				rest = curNames[1:]
				if failOnMissing && len(rest) > 0 {
					return nil, nil, nil, nil, dberr.NewFieldError(
						fmt.Sprintf("Unsupported lookup %q for %s or join on the field not permitted", rest[0], v.InternalType()),
						nil,
					)
				}
				return path, finalField, targets, rest, nil
			}
		case ReverseRelation:
			if v.Model() != nil && v.Model().GetConcreteModel() != nil && v.Model().GetConcreteModel() != curOpts.GetConcreteModel() {
				stepPath = append(stepPath, curOpts.GetConcreteModel().GetPathToParent(v.Model().GetConcreteModel())...)
			}
			stepPath = append(stepPath, v.GetPathInfo(nil)...)
			finalField = v.Field()
			if len(stepPath) > 0 {
				targets = stepPath[len(stepPath)-1].TargetFields
			}
		case *GenericRelation:
			jf, jErr := newGenericRelationJoinField(v, curOpts)
			if jErr != nil {
				return nil, nil, nil, nil, jErr
			}
			stepPath = append(stepPath, jf.GetReversePathInfo(nil)...)
			finalField = jf
			if len(stepPath) > 0 {
				targets = stepPath[len(stepPath)-1].TargetFields
			}
		case *GenericRel:
			jf, jErr := newGenericRelJoinField(v, curOpts)
			if jErr != nil {
				return nil, nil, nil, nil, jErr
			}
			if jf.linkMeta != nil && jf.linkMeta != curOpts.GetConcreteModel() {
				stepPath = append(stepPath, curOpts.GetConcreteModel().GetPathToParent(jf.linkMeta)...)
			}
			stepPath = append(stepPath, jf.GetReversePathInfo(nil)...)
			finalField = jf
			if len(stepPath) > 0 {
				targets = stepPath[len(stepPath)-1].TargetFields
			}
		case *GenericForeignKey:
			return nil, nil, nil, nil, dberr.NewFieldError(fmt.Sprintf("Field '%s' does not generate an automatic reverse relation and therefore cannot be used for reverse querying. If it is a GenericForeignKey, consider adding a GenericRelation.", v.Name), nil)
		}

		namesWithPath = append(namesWithPath, NamePath{Name: name, Path: stepPath})
		for _, p := range stepPath {
			if !allowMany && (p.M2M || (!p.Direct && !p.SingleValued)) {
				return nil, nil, nil, nil, &MultiJoinError{
					Index:         pos + 1,
					NamesWithPath: namesWithPath,
				}
			}
		}
		path = append(path, stepPath...)
		if len(stepPath) > 0 && stepPath[len(stepPath)-1].ToOpts != nil {
			curOpts = stepPath[len(stepPath)-1].ToOpts
		}
	}
	return path, finalField, targets, nil, nil
}

func (q *Query) availableFieldChoices(opts *ModelMeta) []string {
	seen := make(map[string]struct{})
	add := func(name string) {
		if name == "" {
			return
		}
		seen[name] = struct{}{}
	}
	if opts != nil {
		for _, f := range opts.Fields {
			add(f.Name())
			if f.IsConcrete() && f.Attname() != "" && f.Attname() != f.Name() {
				add(f.Attname())
			}
		}
		for _, rel := range opts.RelatedObjects {
			if !rel.IsHidden() {
				add(rel.QueryName())
			}
		}
		for _, gr := range opts.GenericRelations {
			if gr != nil {
				add(gr.Name)
			}
		}
		for _, gfk := range opts.GenericForeignKeys {
			if gfk != nil {
				add(gfk.Name)
			}
		}
		for _, rgr := range opts.ReverseGenericRelations {
			if rgr != nil && rgr.GenericRelation != nil && rgr.GenericRelation.RelatedQueryName != "" {
				add(rgr.GenericRelation.RelatedQueryName)
			}
		}
		for _, p := range opts.GetParentList() {
			if p == nil {
				continue
			}
			for _, rgr := range p.ReverseGenericRelations {
				if rgr != nil && rgr.GenericRelation != nil && rgr.GenericRelation.RelatedQueryName != "" {
					add(rgr.GenericRelation.RelatedQueryName)
				}
			}
		}
	}
	if q != nil && (opts == nil || opts == q.Model) {
		for k := range q.Annotations {
			add(k)
		}
		for k := range q.FilteredRelations {
			add(k)
		}
		for k := range q.ExtraSelect {
			add(k)
		}
	}
	choices := make([]string, 0, len(seen))
	for k := range seen {
		choices = append(choices, k)
	}
	sort.Strings(choices)
	return choices
}

// SetupJoins resolves field/relation names and trailing transforms into Joins and JoinInfo.
func (q *Query) SetupJoins(names []string, opts *ModelMeta, alias string, canReuse map[string]struct{}, allowMany bool) (*JoinInfo, error) {
	if len(names) == 0 {
		return nil, dberr.NewFieldError("empty field path", nil)
	}
	joins := []string{alias}
	var path []PathInfo
	var finalField Field
	var targets []Field
	var transforms []string
	var lastErr error

	for pivot := len(names); pivot >= 1; pivot-- {
		p, ff, tgs, _, err := q.NamesToPath(names[:pivot], opts, allowMany, true)
		if err != nil {
			if mj, ok := err.(*MultiJoinError); ok {
				return nil, mj
			}
			if pivot == 1 {
				return nil, err
			}
			lastErr = err
			continue
		}
		path = p
		finalField = ff
		targets = tgs
		transforms = names[pivot:]
		break
	}

	// Verify trailing names are valid transforms (except caller may pop final lookup first).
	transformFn := func(field Field, targetAlias string) (Expression, error) {
		var expr Expression
		if !q.AliasCols {
			expr = field.GetCol("")
		} else {
			expr = field.GetCol(targetAlias)
		}
		for _, trName := range transforms {
			var trCtor TransformConstructor
			var ok bool
			if tp, isTP := expr.(interface{ GetTransform(string) (TransformConstructor, bool) }); isTP {
				trCtor, ok = tp.GetTransform(trName)
			} else if outF, err := expr.GetOutputField(); err == nil && outF != nil {
				trCtor, ok = outF.GetTransform(trName)
			}
			if !ok && finalField != nil {
				trCtor, ok = finalField.GetTransform(trName)
			}
			if !ok {
				if lastErr != nil {
					return nil, lastErr
				}
				return nil, dberr.NewFieldError(fmt.Sprintf("Unsupported lookup or transform %q", trName), nil)
			}
			expr = trCtor(expr)
		}
		return expr, nil
	}

	curOpts := opts
	curAlias := alias
	for _, step := range path {
		if step.ToOpts != nil {
			curOpts = step.ToOpts
		}
		nullable := true
		if step.Direct && step.JoinField != nil {
			nullable = step.JoinField.IsNull()
		}
		joinFields := step.JoinFields
		if len(joinFields) == 0 && step.JoinField != nil {
			joinFields = step.JoinField.GetJoiningFields(!step.Direct)
		}
		conn := &Join{
			TableName:         curOpts.GetConcreteModel().DBTable,
			ParentAlias:       curAlias,
			JoinType:          types.INNER,
			JoinField:         step.JoinField,
			JoinFields:        joinFields,
			Direct:            step.Direct,
			Nullable:          nullable,
			FilteredRelation:  step.FilteredRelation,
			GenericRel:        step.GenericRel,
			GenericSourceMeta: step.GenericSourceMeta,
		}
		var reuseSet map[string]struct{}
		if (step.M2M || (!step.Direct && !step.SingleValued)) && step.FilteredRelation == nil {
			reuseSet = canReuse
		}
		curAlias = q.Join(conn, reuseSet)
		joins = append(joins, curAlias)
		if canReuse != nil && (step.FilteredRelation != nil || step.M2M || !step.Direct) {
			canReuse[curAlias] = struct{}{}
		}
	}

	return &JoinInfo{
		FinalField:    finalField,
		Targets:       targets,
		Opts:          curOpts,
		Joins:         joins,
		Path:          path,
		TransformFunc: transformFn,
		HasTransforms: len(transforms) > 0,
	}, nil
}

// TrimJoins removes unnecessary direct FK joins when the target column is already on the prior table.
func (q *Query) TrimJoins(targets []Field, joins []string, path []PathInfo) ([]Field, string, []string) {
	outJoins := append([]string(nil), joins...)
	outTargets := append([]Field(nil), targets...)
	for i := len(path) - 1; i >= 0; i-- {
		info := path[i]
		if len(outJoins) <= 1 || !info.Direct || info.FilteredRelation != nil || info.JoinField == nil {
			break
		}
		popped := outJoins[len(outJoins)-1]
		if j, ok := q.AliasMap[popped].(*Join); ok && (j.ExtraCond != nil || j.ExtraCondErr != nil) {
			break
		}
		if hasExtra, ok := info.JoinField.(interface{ HasExtraRestriction() bool }); ok && hasExtra.HasExtraRestriction() {
			break
		}
		joinPairs := info.JoinField.GetJoiningFields(false)
		if len(joinPairs) == 0 {
			break
		}
		foreignFields := info.JoinField.ForeignRelatedFields()
		foreignCols := make(map[string]struct{}, len(foreignFields))
		for _, ff := range foreignFields {
			foreignCols[ff.Column()] = struct{}{}
		}
		allInForeign := len(outTargets) > 0
		for _, t := range outTargets {
			if _, ok := foreignCols[t.Column()]; !ok {
				allInForeign = false
				break
			}
		}
		if !allInForeign {
			break
		}
		relMap := make(map[string]Field)
		for _, pair := range info.JoinField.RelatedFields() {
			relMap[pair[1].Column()] = pair[0]
		}
		replaced := make([]Field, len(outTargets))
		okAll := true
		for idx, t := range outTargets {
			localF, ok := relMap[t.Column()]
			if !ok {
				okAll = false
				break
			}
			replaced[idx] = localF
		}
		if !okAll {
			break
		}
		outTargets = replaced
		outJoins = outJoins[:len(outJoins)-1]
		q.UnrefAlias(popped, 1)
	}
	return outTargets, outJoins[len(outJoins)-1], outJoins
}

// hasJoinedColumn reports whether expr or any sub-expression references a joined table alias.
func hasJoinedColumn(expr Expression, aliasMap map[string]TableOrJoin) bool {
	if expr == nil {
		return false
	}
	if col, ok := expr.(*Col); ok {
		if entry, exists := aliasMap[col.Alias]; exists && entry.GetJoinType() != "" {
			return true
		}
	}
	for _, sub := range expr.GetSourceExpressions() {
		if hasJoinedColumn(sub, aliasMap) {
			return true
		}
	}
	return false
}

// ResolveRef resolves an F("field") or F("rel__field") or annotation reference.
func (q *Query) ResolveRef(name string, allowJoins bool, reuse map[string]struct{}, summarize bool) (Expression, error) {
	parts := strings.Split(name, LookupSep)
	for i := len(parts); i >= 1; i-- {
		cand := strings.Join(parts[:i], LookupSep)
		ann, ok := q.Annotations[cand]
		if !ok {
			continue
		}
		if summarize && q.AnnotationMask != nil {
			if selected, masked := q.AnnotationMask[cand]; masked && !selected {
				return nil, dberr.NewFieldError(fmt.Sprintf("Cannot aggregate over the '%s' alias. Use annotate() to promote it.", cand), nil)
			}
		}
		if i == len(parts) {
			if !allowJoins && hasJoinedColumn(ann, q.AliasMap) {
				return nil, dberr.NewFieldError("Joined field references are not permitted in this query", nil)
			}
			if summarize {
				return NewRef(cand, ann), nil
			}
			return ann.Clone(), nil
		}
		expr := ann.Clone()
		for _, trName := range parts[i:] {
			trCtor, ok := resolveFieldTransform(expr, nil, trName)
			if !ok {
				return nil, dberr.NewFieldError(fmt.Sprintf("unsupported transform %q", trName), nil)
			}
			expr = trCtor(expr)
		}
		if summarize {
			return NewRef(cand, expr), nil
		}
		return expr, nil
	}

	joinInfo, err := q.SetupJoins(parts, q.GetMeta(), q.GetInitialAlias(), reuse, true)
	if err != nil {
		return nil, err
	}
	targets, finalAlias, joinList := q.TrimJoins(joinInfo.Targets, joinInfo.Joins, joinInfo.Path)
	if !allowJoins && len(joinList) > 1 {
		return nil, dberr.NewFieldError("Joined field references are not permitted in this query", nil)
	}
	if len(targets) != 1 {
		if len(targets) > 1 {
			cp := NewColPairs(finalAlias, targets, targets, joinInfo.FinalField)
			if reuse != nil {
				for _, jl := range joinList {
					reuse[jl] = struct{}{}
				}
			}
			return cp, nil
		}
		return nil, dberr.NewFieldError("Referencing composite/multi-column fields with F() is not supported", nil)
	}
	expr, err := joinInfo.TransformFunc(targets[0], finalAlias)
	if err != nil {
		return nil, err
	}
	if reuse != nil {
		for _, jl := range joinList {
			reuse[jl] = struct{}{}
		}
	}
	return expr, nil
}

// BuildLookup resolves trailing transforms and lookupName on lhs against rhs.
func (q *Query) BuildLookup(lookups []string, lhs Expression, rhs any) (Lookup, error) {
	return q.buildLookup(lookups, lhs, rhs)
}

func resolveFieldLookup(lhs Expression, field Field, name string) (LookupConstructor, bool) {
	if lhs != nil {
		if lp, ok := lhs.(interface {
			GetLookup(string) (LookupConstructor, bool)
		}); ok {
			return lp.GetLookup(name)
		}
	}
	if field != nil {
		return field.GetLookup(name)
	}
	if lhs != nil {
		if outF, err := lhs.GetOutputField(); err == nil && outF != nil {
			return outF.GetLookup(name)
		}
	}
	return lookupRegistryLookup(name)
}

func resolveFieldTransform(lhs Expression, field Field, name string) (TransformConstructor, bool) {
	if lhs != nil {
		if tp, ok := lhs.(interface {
			GetTransform(string) (TransformConstructor, bool)
		}); ok {
			return tp.GetTransform(name)
		}
	}
	if field != nil {
		return field.GetTransform(name)
	}
	if lhs != nil {
		if outF, err := lhs.GetOutputField(); err == nil && outF != nil {
			return outF.GetTransform(name)
		}
	}
	return transformRegistryLookup(name)
}

func isSubqueryRHS(rhs any) bool {
	switch rhs.(type) {
	case *Query, *Subquery:
		return true
	}
	if _, ok := rhs.(interface{ RawQuery() *Query }); ok {
		return true
	}
	return false
}

func (q *Query) buildLookup(lookups []string, lhs Expression, rhs any) (Lookup, error) {
	return q.buildLookupWithField(lookups, lhs, nil, false, rhs)
}

func (q *Query) buildLookupWithField(lookups []string, lhs Expression, initialField Field, isRevRel bool, rhs any) (Lookup, error) {
	if len(lookups) == 0 {
		lookups = []string{"exact"}
	}
	curLHS := lhs
	curField := initialField
	for i, trName := range lookups[:len(lookups)-1] {
		trCtor, ok := resolveFieldTransform(curLHS, curField, trName)
		if !ok {
			return nil, unsupportedLookupError(curLHS, curField, lookups[i:], trName, isRevRel && i == 0)
		}
		curLHS = trCtor(curLHS)
		curField = nil
	}
	lookupName := lookups[len(lookups)-1]
	isFirstStep := len(lookups) == 1
	stepField := curField
	var outField Field
	if curLHS != nil {
		outField, _ = curLHS.GetOutputField()
	}

	if ctor, ok := resolveFieldLookup(curLHS, stepField, lookupName); ok {
		if len(bilateralTransformsFor(curLHS)) > 0 && isSubqueryRHS(rhs) {
			return nil, dberr.NewNotSupportedError("Bilateral transformations on nested querysets are not implemented.", nil)
		}
		if sqRhs, okSub, err := resolveSubqueryRHS(q, lookupName, stepField, isRevRel, curLHS, rhs); err != nil {
			return nil, err
		} else if okSub {
			rhs = sqRhs
		}
		if stepField != nil && stepField.IsRelation() {
			if err := validateSavedRelationRHS(lookupName, rhs); err != nil {
				return nil, err
			}
		}
		l := ctor(curLHS, rhs)
		if rhs == nil {
			if canNone, ok := l.(interface{ CanUseNoneAsRHS() bool }); ok && canNone.CanUseNoneAsRHS() {
				return l, nil
			}
			if lookupName == "exact" || lookupName == "iexact" {
				return newIsNullLookup(curLHS, true), nil
			}
			return nil, dberr.NewFieldError("Cannot use None as a query value", nil)
		}
		if (lookupName == "exact" || lookupName == "iexact") && outField != nil && !isRHSQueryOrExpr(rhs) {
			if prep, err := outField.GetPrepValue(rhs); err == nil && prep == nil {
				if canNone, ok := l.(interface{ CanUseNoneAsRHS() bool }); !ok || !canNone.CanUseNoneAsRHS() {
					return newIsNullLookup(curLHS, true), nil
				}
			}
		}
		return l, nil
	}
	// If the trailing token is itself a transform, treat it as transform + exact.
	if trCtor, ok := resolveFieldTransform(curLHS, stepField, lookupName); ok {
		curLHS = trCtor(curLHS)
		if len(bilateralTransformsFor(curLHS)) > 0 && isSubqueryRHS(rhs) {
			return nil, dberr.NewNotSupportedError("Bilateral transformations on nested querysets are not implemented.", nil)
		}
		ctor, okExact := resolveFieldLookup(curLHS, nil, "exact")
		if !okExact || ctor == nil {
			return nil, unsupportedLookupError(curLHS, nil, []string{"exact"}, "exact", false)
		}
		if stepField != nil && stepField.IsRelation() {
			if err := validateSavedRelationRHS(lookupName, rhs); err != nil {
				return nil, err
			}
		}
		l := ctor(curLHS, rhs)
		if rhs == nil {
			if canNone, ok := l.(interface{ CanUseNoneAsRHS() bool }); ok && canNone.CanUseNoneAsRHS() {
				return l, nil
			}
			return newIsNullLookup(curLHS, true), nil
		}
		return l, nil
	}
	return nil, unsupportedLookupError(curLHS, stepField, []string{lookupName}, lookupName, isRevRel && isFirstStep)
}

func checkRelLookupCompatibility(model, targetOpts *ModelMeta, field Field) bool {
	if model == nil || targetOpts == nil {
		return true
	}
	check := func(opts *ModelMeta) bool {
		if opts == nil {
			return true
		}
		return model.GetConcreteModel() == opts.GetConcreteModel() ||
			isMetaSubclass(model.GetConcreteModel(), opts.GetConcreteModel()) ||
			isMetaSubclass(opts, model)
	}
	return check(targetOpts) || (field != nil && field.IsPrimaryKey() && check(field.ModelMeta()))
}

func checkQueryObjectType(val any, opts *ModelMeta, field Field) error {
	m, ok := val.(Model)
	if !ok || isNilModel(m) || m.ModelMeta() == nil {
		return nil
	}
	if !checkRelLookupCompatibility(m.ModelMeta(), opts, field) {
		return dberr.NewFieldError(fmt.Sprintf("Cannot query %q: Must be %q instance.", Str(m), opts.ObjectName), nil)
	}
	return nil
}

func checkRelatedObjects(field Field, val any, opts *ModelMeta) error {
	if field == nil || !field.IsRelation() || opts == nil {
		return nil
	}
	var subq *Query
	switch v := val.(type) {
	case *Query:
		subq = v
	case interface{ RawQuery() *Query }:
		if errP, hasErr := val.(interface{ Err() error }); hasErr && errP.Err() != nil {
			return errP.Err()
		}
		subq = v.RawQuery()
	}
	if subq != nil {
		if !subq.ValuesMode && len(subq.ValuesSelect) == 0 && subq.Model != nil && !checkRelLookupCompatibility(subq.Model, opts, field) {
			return dberr.NewFieldError(fmt.Sprintf("Cannot use QuerySet for %q: Use a QuerySet for %q.", subq.Model.ObjectName, opts.ObjectName), nil)
		}
		return nil
	}
	if m, ok := val.(Model); ok && !isNilModel(m) {
		return checkQueryObjectType(m, opts, field)
	}
	if items, ok := sliceToAny(val); ok {
		for _, it := range items {
			if err := checkQueryObjectType(it, opts, field); err != nil {
				return err
			}
		}
	}
	return nil
}

func validateSavedRelationRHS(lookupName string, rhs any) error {
	if lookupName == "exact" || lookupName == "isnull" {
		if m, ok := rhs.(Model); ok && !isNilModel(m) && !isModelPKSet(m, m.ModelMeta()) {
			return dberr.NewFieldError("Model instances passed to related filters must be saved.", nil)
		}
		return nil
	}
	if lookupName == "in" {
		if items, ok := sliceToAny(rhs); ok {
			for _, it := range items {
				if m, ok := it.(Model); ok && !isNilModel(m) && !isModelPKSet(m, m.ModelMeta()) {
					return dberr.NewFieldError("Model instances passed to related filters must be saved.", nil)
				}
			}
		}
	}
	return nil
}

func resolveSubqueryRHS(q *Query, lookupName string, stepField Field, isRevRel bool, lhs Expression, rhs any) (Expression, bool, error) {
	if lookupName != "exact" && lookupName != "in" {
		return nil, false, nil
	}
	var subq *Query
	switch v := rhs.(type) {
	case *Query:
		subq = v
	case interface{ RawQuery() *Query }:
		if errP, hasErr := rhs.(interface{ Err() error }); hasErr && errP.Err() != nil {
			return nil, false, errP.Err()
		}
		subq = v.RawQuery()
	default:
		return nil, false, nil
	}
	if subq != nil && len(subq.Select) == 0 && len(subq.ValuesSelect) == 0 && subq.DefaultCols && subq.GetMeta() != nil {
		var fk *ForeignKey
		if !isRevRel && stepField != nil {
			fk, _ = asFK(stepField)
		}
		if fk == nil {
			if col, ok := lhs.(*Col); ok && col.Target != nil && !isRevRel {
				fk, _ = asFK(col.Target)
			}
		}
		if fk != nil && fk.ToField != "" && fk.TargetMeta != nil && fk.TargetMeta.GetConcreteModel() == subq.GetMeta().GetConcreteModel() {
			cloned := subq.Clone()
			cloned.ClearSelectClause()
			cloned.DefaultCols = false
			cloned.AnnotationMask = make(map[string]bool)
			if err := cloned.AddFields([]string{fk.ToField}, false); err != nil {
				return nil, false, err
			}
			subq = cloned
		}
	}
	sq, err := prepareSubqueryForLookup(lookupName, subq, q)
	if err != nil {
		return nil, false, err
	}
	if q == nil {
		return sq, true, nil
	}
	res, err := sq.ResolveExpression(q, true, nil, false, false)
	if err != nil {
		return nil, false, err
	}
	return res, true, nil
}

func isRHSQueryOrExpr(rhs any) bool {
	switch rhs.(type) {
	case Expression, *Query, QItem:
		return true
	}
	if _, ok := rhs.(interface{ RawQuery() *Query }); ok {
		return true
	}
	return false
}

func availableLookupNames(f Field) []string {
	var names []string
	seen := make(map[string]struct{})
	add := func(n string) {
		if _, ok := seen[n]; !ok {
			seen[n] = struct{}{}
			names = append(names, n)
		}
	}
	var isRel bool
	if f != nil {
		switch f.InternalType() {
		case "ForeignKey", "OneToOneField", "ManyToManyField", "ForeignObject":
			isRel = true
		}
		if bf := extractBaseField(f); bf != nil {
			for k := range bf.CustomLookups {
				add(k)
			}
			for k := range bf.CustomTransforms {
				add(k)
			}
		}
		fieldClassRegMu.RLock()
		for _, cls := range fieldClassParents(f.InternalType()) {
			for k := range fieldClassLookups[cls] {
				add(k)
			}
			for k := range fieldClassTransforms[cls] {
				add(k)
			}
		}
		fieldClassRegMu.RUnlock()
	}
	if isRel {
		for _, k := range []string{"exact", "in", "isnull", "gt", "gte", "lt", "lte"} {
			add(k)
		}
	} else {
		for k := range builtinLookups {
			add(k)
		}
		for k := range builtinTransforms {
			add(k)
		}
	}
	sort.Strings(names)
	return names
}

func extractBaseField(f Field) *BaseField {
	switch v := f.(type) {
	case *CharField:
		return &v.BaseField
	case *TextField:
		return &v.BaseField
	case *SlugField:
		return &v.BaseField
	case *IntegerField:
		return &v.BaseField
	case *AutoField:
		return &v.BaseField
	case *BigAutoField:
		return &v.BaseField
	case *BigIntegerField:
		return &v.BaseField
	case *SmallIntegerField:
		return &v.BaseField
	case *PositiveIntegerField:
		return &v.BaseField
	case *PositiveSmallIntegerField:
		return &v.BaseField
	case *DateTimeField:
		return &v.BaseField
	case *DateField:
		return &v.BaseField
	case *TimeField:
		return &v.BaseField
	case *FloatField:
		return &v.BaseField
	case *DecimalField:
		return &v.BaseField
	case *BooleanField:
		return &v.BaseField
	case *ForeignKey:
		return &v.BaseField
	case *ForeignObject:
		return &v.BaseField
	case *OneToOneField:
		return &v.BaseField
	case *ManyToManyField:
		return &v.BaseField
	}
	return fieldBase(f)
}

func unsupportedLookupError(lhs Expression, field Field, rest []string, badToken string, isReverseRel bool) error {
	var f Field
	if field != nil {
		f = field
	} else if lhs != nil {
		f, _ = lhs.GetOutputField()
	}
	typeName := "Field"
	if isReverseRel {
		typeName = "ManyToOneRel"
	} else if f != nil {
		typeName = f.InternalType()
		if typeName == "ManyToManyField" {
			typeName = "ForeignKey"
		}
	}
	fullRest := strings.Join(rest, LookupSep)
	matches := closeLookupMatches(badToken, availableLookupNames(f))
	suggestion := "."
	if len(matches) > 0 {
		suggestion = fmt.Sprintf(", perhaps you meant %s?", strings.Join(matches, " or "))
	}
	return dberr.NewFieldError(fmt.Sprintf("Unsupported lookup '%s' for %s or join on the field not permitted%s", fullRest, typeName, suggestion), nil)
}

func closeLookupMatches(word string, possibilities []string) []string {
	type scored struct {
		name  string
		score float64
	}
	var hits []scored
	for _, p := range possibilities {
		s := sequenceSimilarity(word, p)
		if s >= 0.6 {
			hits = append(hits, scored{name: p, score: s})
		}
	}
	sort.Slice(hits, func(i, j int) bool {
		if hits[i].score != hits[j].score {
			return hits[i].score > hits[j].score
		}
		return hits[i].name < hits[j].name
	})
	if len(hits) > 3 {
		hits = hits[:3]
	}
	out := make([]string, len(hits))
	for i, h := range hits {
		out[i] = h.name
	}
	return out
}

func sequenceSimilarity(a, b string) float64 {
	if a == "" && b == "" {
		return 1.0
	}
	if a == "" || b == "" {
		return 0.0
	}
	matches := countMatchingChars(a, b)
	return 2.0 * float64(matches) / float64(len(a)+len(b))
}

func countMatchingChars(a, b string) int {
	bestLen := 0
	bestI, bestJ := 0, 0
	for i := 0; i < len(a); i++ {
		for j := 0; j < len(b); j++ {
			k := 0
			for i+k < len(a) && j+k < len(b) && a[i+k] == b[j+k] {
				k++
			}
			if k > bestLen {
				bestLen = k
				bestI = i
				bestJ = j
			}
		}
	}
	if bestLen == 0 {
		return 0
	}
	return bestLen + countMatchingChars(a[:bestI], b[:bestJ]) + countMatchingChars(a[bestI+bestLen:], b[bestJ+bestLen:])
}

// AddQ adds a QNode to the query's WHERE clause, updating join types via JoinPromoter.
func (q *Query) AddQ(qObj *QNode) error {
	return q.AddQWithReuse(qObj, false)
}

// AddQWithReuse adds a QNode to the query's WHERE clause, optionally allowing reuse of all existing aliases.
func (q *Query) AddQWithReuse(qObj *QNode, reuseAll bool) error {
	if qObj == nil {
		return nil
	}
	existingInner := make(map[string]struct{})
	for alias, entry := range q.AliasMap {
		if entry.GetJoinType() == types.INNER {
			existingInner[alias] = struct{}{}
		}
	}
	if q.UsedAliases == nil {
		q.UsedAliases = make(map[string]struct{})
	}
	var canReuse map[string]struct{}
	if reuseAll {
		canReuse = make(map[string]struct{}, len(q.UsedAliases)+len(q.AliasMap))
		for a := range q.AliasMap {
			canReuse[a] = struct{}{}
		}
	} else {
		canReuse = q.UsedAliases
	}
	clause, _, err := q.buildFilterQ(qObj, false, false, canReuse, true, true, true, false, true)
	if err != nil {
		return err
	}
	if clause != nil && len(clause.Children) > 0 {
		q.Where.Add(clause, types.AND)
	}
	var demoteList []string
	for a := range existingInner {
		demoteList = append(demoteList, a)
	}
	q.DemoteJoins(demoteList)
	return nil
}

// AddFilter adds a single path=val filter to the WHERE clause.
func (q *Query) AddFilter(path string, val any) error {
	return q.AddQ(Q(Predicate{Path: path, Value: val}))
}

// BuildWhere builds a WhereNode for filterExpr without permitting joins (matching Django's Query.build_where).
func (q *Query) BuildWhere(filterExpr QItem) (*WhereNode, error) {
	if expr, ok := filterExpr.(Expression); ok && expr != nil {
		if !expr.Conditional() {
			return nil, dberr.NewFieldError("Cannot filter against a non-conditional expression.", nil)
		}
	}
	clause, _, err := q.buildFilterItem(filterExpr, false, false, nil, false, false, false, false, false)
	if err != nil {
		return nil, err
	}
	if clause != nil && len(clause.Children) == 1 {
		switch ch := clause.Children[0].(type) {
		case Lookup, *WhereNode, *Exists, *NegatedExpression, *RawSQL:
		default:
			clause.Children[0] = newBuiltinLookup("exact", ch, true)
		}
	}
	return clause, nil
}

func (q *Query) buildFilterQ(
	qObj *QNode,
	branchNegated bool,
	currentNegated bool,
	usedAliases map[string]struct{},
	allowJoins bool,
	splitSubq bool,
	checkFilterable bool,
	summarize bool,
	updateJoinTypes bool,
) (*WhereNode, []string, error) {
	if qObj == nil {
		return nil, nil, nil
	}
	conn := qObj.Connector
	if conn == "" {
		conn = types.AND
	}
	nextCurrentNegated := currentNegated != qObj.Negated
	nextBranchNegated := branchNegated || qObj.Negated
	targetClause := NewWhereNodeWith(nil, conn, qObj.Negated)
	jp := NewJoinPromoter(conn, len(qObj.Children), nextCurrentNegated)

	for _, child := range qObj.Children {
		childClause, neededInner, err := q.buildFilterItem(
			child,
			nextBranchNegated,
			nextCurrentNegated,
			usedAliases,
			allowJoins,
			splitSubq,
			checkFilterable,
			summarize,
			updateJoinTypes,
		)
		if err != nil {
			return nil, nil, err
		}
		jp.AddVotes(neededInner)
		if childClause != nil && len(childClause.Children) > 0 {
			targetClause.Add(childClause, conn)
		}
	}

	var neededInner []string
	if updateJoinTypes {
		neededInner = jp.UpdateJoinTypes(q)
	}
	return targetClause, neededInner, nil
}

func (q *Query) buildFilterItem(
	item QItem,
	branchNegated bool,
	currentNegated bool,
	canReuse map[string]struct{},
	allowJoins bool,
	splitSubq bool,
	checkFilterable bool,
	summarize bool,
	updateJoinTypes bool,
) (*WhereNode, []string, error) {
	switch v := item.(type) {
	case *QNode:
		return q.buildFilterQ(v, branchNegated, currentNegated, canReuse, allowJoins, splitSubq, checkFilterable, summarize, updateJoinTypes)
	case KV:
		return q.buildFilterQ(Q(v), branchNegated, currentNegated, canReuse, allowJoins, splitSubq, checkFilterable, summarize, updateJoinTypes)
	case Expression:
		if !v.Conditional() {
			return nil, nil, dberr.NewFieldError("Cannot filter against a non-conditional expression", nil)
		}
		res, err := v.ResolveExpression(q, allowJoins, canReuse, summarize, false)
		if err != nil {
			return nil, nil, err
		}
		return NewWhereNode(res), nil, nil
	case Predicate:
		return q.buildFilterPredicate(v, branchNegated, currentNegated, canReuse, allowJoins, splitSubq, summarize)
	default:
		return nil, nil, dberr.NewFieldError(fmt.Sprintf("unsupported QItem %T", item), nil)
	}
}

func (q *Query) buildFilterPredicate(
	pred Predicate,
	branchNegated bool,
	currentNegated bool,
	canReuse map[string]struct{},
	allowJoins bool,
	splitSubq bool,
	summarize bool,
) (*WhereNode, []string, error) {
	if pred.Path == "" {
		return nil, nil, dberr.NewFieldError("empty filter path", nil)
	}
	lookups, parts, reffedExpr, err := q.SolveLookupType(pred.Path, summarize)
	if err != nil {
		return nil, nil, err
	}

	preJoins := make(map[string]int, len(q.AliasRefcount))
	for k, v := range q.AliasRefcount {
		preJoins[k] = v
	}

	val := pred.Value
	if expr, ok := val.(Expression); ok {
		resolvedVal, err := expr.ResolveExpression(q, allowJoins, canReuse, summarize, false)
		if err != nil {
			return nil, nil, err
		}
		val = resolvedVal
	} else if qn, ok := val.(*QNode); ok {
		resolvedVal, err := qn.ResolveExpression(q, allowJoins, canReuse, summarize, false)
		if err != nil {
			return nil, nil, err
		}
		val = resolvedVal
	} else if items, ok := sliceToAny(val); ok {
		hasExpr := false
		for _, it := range items {
			if _, isExpr := it.(Expression); isExpr {
				hasExpr = true
				break
			}
		}
		if hasExpr {
			resolvedSlice := make([]any, len(items))
			for i, it := range items {
				if expr, isExpr := it.(Expression); isExpr {
					r, err := expr.ResolveExpression(q, allowJoins, canReuse, summarize, false)
					if err != nil {
						return nil, nil, err
					}
					resolvedSlice[i] = r
				} else {
					resolvedSlice[i] = it
				}
			}
			val = resolvedSlice
		}
	} else if r, ok := val.(interface {
		ResolveLookupParams(*Query, bool, map[string]struct{}, bool) (any, error)
	}); ok {
		resolvedVal, err := r.ResolveLookupParams(q, allowJoins, canReuse, summarize)
		if err != nil {
			return nil, nil, err
		}
		val = resolvedVal
	}

	var usedJoins []string
	for k, count := range q.AliasRefcount {
		if count > preJoins[k] {
			usedJoins = append(usedJoins, k)
		}
	}

	if reffedExpr != nil {
		cond, err := q.buildLookup(lookups, reffedExpr, val)
		if err != nil {
			return nil, nil, err
		}
		return NewWhereNode(cond), nil, nil
	}

	// Separate trailing lookup if present at the end of parts (after verifying whether it's a field or lookup).
	opts := q.GetMeta()
	alias := q.GetInitialAlias()
	allowMany := !branchNegated || !splitSubq

	// Probe NamesToPath with failOnMissing=false so genuine field/relation names
	// take precedence over lookup names (e.g. season__gt, season__year).
	probePath, _, _, rest, probeErr := q.NamesToPath(parts, opts, true, false)
	if probeErr != nil {
		return nil, nil, probeErr
	}
	if len(rest) == len(parts) {
		// Even the first keyword could not be resolved; fail with field choices.
		_, _, _, _, err = q.NamesToPath(parts, opts, allowMany, true)
		return nil, nil, err
	}

	resolvedCount := len(parts) - len(rest)
	joinParts := parts[:resolvedCount]

	joinInfo, err := q.SetupJoins(joinParts, opts, alias, canReuse, allowMany)
	if err != nil {
		if mj, ok := err.(*MultiJoinError); ok {
			if !allowJoins {
				return nil, nil, dberr.NewFieldError("Joined field references are not permitted in this query", nil)
			}
			return q.SplitExclude(pred, canReuse, mj.NamesWithPath)
		}
		return nil, nil, err
	}

	usedJoins = append(usedJoins, joinInfo.Joins...)
	targets, targetAlias, joinList := q.TrimJoins(joinInfo.Targets, joinInfo.Joins, joinInfo.Path)
	if !allowJoins && len(joinList) > 1 {
		return nil, nil, dberr.NewFieldError("Joined field references are not permitted in this query", nil)
	}
	if canReuse != nil {
		for _, jl := range joinList {
			canReuse[jl] = struct{}{}
		}
	}

	if len(targets) == 0 {
		return nil, nil, dberr.NewFieldError(fmt.Sprintf("filter %q resolved to no target columns", pred.Path), nil)
	}
	if joinInfo.FinalField != nil && joinInfo.FinalField.IsRelation() {
		if err := checkRelatedObjects(joinInfo.FinalField, val, joinInfo.Opts); err != nil {
			return nil, nil, err
		}
	}

	colAlias := targetAlias
	if !q.AliasCols {
		colAlias = ""
	}
	var cond Lookup
	if len(targets) > 1 {
		resolvedLookups := rest
		if len(resolvedLookups) == 0 {
			resolvedLookups = []string{"exact"}
		}
		if len(resolvedLookups) != 1 {
			return nil, nil, unsupportedLookupError(nil, joinInfo.FinalField, resolvedLookups, resolvedLookups[0], false)
		}
		lookupName := resolvedLookups[0]
		switch lookupName {
		case "exact", "in", "lt", "lte", "gt", "gte", "isnull":
		default:
			return nil, nil, unsupportedLookupError(nil, joinInfo.FinalField, resolvedLookups, lookupName, false)
		}
		lhsExprs := make([]Expression, len(targets))
		for i, t := range targets {
			le, lErr := joinInfo.TransformFunc(t, colAlias)
			if lErr != nil {
				return nil, nil, lErr
			}
			lhsExprs[i] = le
		}
		relFieldName := ""
		if joinInfo.FinalField != nil {
			relFieldName = joinInfo.FinalField.Name()
		} else if resolvedCount > 0 {
			relFieldName = parts[resolvedCount-1]
		}
		rhsVal := val
		if lookupName == "exact" {
			if rhsVal == nil {
				lookupName = "isnull"
				rhsVal = true
			} else if rm, isM := rhsVal.(Model); isM && isNilModel(rm) {
				lookupName = "isnull"
				rhsVal = true
			}
		}
		tl := &TupleLookup{
			Name:         lookupName,
			LHSExprs:     lhsExprs,
			RHSRaw:       rhsVal,
			LHSStr:       fmt.Sprintf("'%s'", relFieldName),
			TargetFields: joinInfo.Targets,
			TargetMeta:   joinInfo.Opts,
			FromRelation: joinInfo.FinalField == nil || joinInfo.FinalField.IsRelation(),
		}
		tl.validateAndPrep(q)
		resExpr, rErr := tl.ResolveExpression(q, allowJoins, canReuse, summarize, false)
		if rErr != nil {
			return nil, nil, rErr
		}
		cond = resExpr.(Lookup)
	} else {
		lhsExpr, lErr := joinInfo.TransformFunc(targets[0], colAlias)
		if lErr != nil {
			return nil, nil, lErr
		}
		isRevRel := len(probePath) > 0 && !probePath[len(probePath)-1].Direct
		cond, err = q.buildLookupWithField(rest, lhsExpr, joinInfo.FinalField, isRevRel, val)
		if err != nil {
			return nil, nil, err
		}
	}

	clause := NewWhereNode(cond)
	lookupType := cond.LookupName()
	condRHS := cond.RHS()
	requireOuter := ((lookupType == "isnull" && condRHS == true) || (lookupType == "exact" && (condRHS == nil || val == nil))) && !currentNegated

	if currentNegated && (lookupType != "isnull" || condRHS == false) && val != nil {
		requireOuter = true
		if lookupType != "isnull" {
			lastJoin := q.AliasMap[joinList[len(joinList)-1]]
			hasNullTarget := false
			for _, t := range targets {
				if t.IsNull() {
					hasNullTarget = true
					break
				}
			}
			if hasNullTarget || (lastJoin != nil && lastJoin.GetJoinType() == types.LOUTER) {
				if len(targets) == 1 {
					isNullCtor, _ := lookupRegistryLookup("isnull")
					col := targets[0].GetCol(targetAlias)
					clause.Add(isNullCtor(col, false), types.AND)
				} else {
					cols := make([]Expression, len(targets))
					for i, t := range targets {
						cols[i] = t.GetCol(targetAlias)
					}
					clause.Add(&TupleLookup{
						Name:      "isnull",
						LHSExprs:  cols,
						RHSIsNull: false,
					}, types.AND)
				}
			}
			if valCol, ok := val.(*Col); ok && valCol.Target != nil && valCol.Target.IsNull() {
				isNullCtor, _ := lookupRegistryLookup("isnull")
				clause.Add(isNullCtor(valCol, false), types.AND)
			}
		}
	}

	if requireOuter {
		q.PromoteJoins(usedJoins)
		return clause, nil, nil
	}
	return clause, usedJoins, nil
}

// TrimStart trims leading single-valued hops in a subquery for split_exclude.
func (q *Query) TrimStart(namesWithPath []NamePath) (string, bool, Field) {
	prefix, louter, fields := q.TrimStartFields(namesWithPath)
	if len(fields) > 0 {
		return prefix, louter, fields[0]
	}
	return prefix, louter, nil
}

// TrimStartFields trims leading single-valued hops in a subquery for split_exclude,
// returning all outer correlation fields for composite ForeignObject relations.
func (q *Query) TrimStartFields(namesWithPath []NamePath) (string, bool, []Field) {
	if len(namesWithPath) == 0 {
		return "", false, nil
	}
	var allPaths []PathInfo
	for _, np := range namesWithPath {
		allPaths = append(allPaths, np.Path...)
	}
	if len(allPaths) == 0 {
		return "", false, nil
	}

	containsLouter := false
	trimmedPaths := 0
	var multiStep PathInfo
	for idx, p := range allPaths {
		multiStep = p
		if p.M2M || (!p.Direct && !p.SingleValued) {
			break
		}
		if idx+1 < len(q.AliasOrder) {
			if nextJoin, ok := q.AliasMap[q.AliasOrder[idx+1]]; ok && nextJoin.GetJoinType() == types.LOUTER {
				containsLouter = true
			}
		}
		if idx < len(q.AliasOrder) {
			q.UnrefAlias(q.AliasOrder[idx], 1)
		}
		trimmedPaths = idx + 1
	}

	var prefixParts []string
	rem := trimmedPaths
	for _, np := range namesWithPath {
		if rem-len(np.Path) < 0 {
			break
		}
		prefixParts = append(prefixParts, np.Name)
		rem -= len(np.Path)
	}
	if rem == 0 && multiStep.JoinField != nil {
		if frf := multiStep.JoinField.ForeignRelatedFields(); len(frf) > 0 && frf[0] != nil {
			prefixParts = append(prefixParts, frf[0].Name())
		}
	}
	var outerCorrFields []Field
	if trimmedPaths > 0 && len(allPaths) > 0 {
		prevStep := allPaths[trimmedPaths-1]
		if prevStep.JoinField != nil {
			for _, pair := range prevStep.JoinField.GetJoiningFields(!prevStep.Direct) {
				if pair[0] != nil {
					outerCorrFields = append(outerCorrFields, pair[0])
				}
			}
		}
	} else if multiStep.JoinField != nil {
		for _, pair := range multiStep.JoinField.GetJoiningFields(!multiStep.Direct) {
			if pair[0] != nil {
				outerCorrFields = append(outerCorrFields, pair[0])
			}
		}
	}

	if trimmedPaths+1 < len(q.AliasOrder) {
		firstJoinAlias := q.AliasOrder[trimmedPaths+1]
		prevAlias := q.AliasOrder[trimmedPaths]
		if firstJoin, ok := q.AliasMap[firstJoinAlias].(*Join); ok {
			if firstJoin.JoinType != types.LOUTER && firstJoin.FilteredRelation == nil && firstJoin.GenericRel == nil && firstJoin.ExtraCondErr == nil && !exprReferencesAlias(firstJoin.ExtraCond, prevAlias) {
				q.UnrefAlias(prevAlias, 1)
				if firstJoin.ExtraCond != nil {
					if q.Where == nil {
						q.Where = NewWhereNode()
					}
					q.Where.Add(firstJoin.ExtraCond, types.AND)
				}
				if multiStep.JoinField != nil {
					pairs := multiStep.JoinField.GetJoiningFields(!multiStep.Direct)
					var sel []Expression
					for _, p := range pairs {
						if p[1] != nil {
							sel = append(sel, p[1].GetCol(firstJoinAlias))
						}
					}
					if len(sel) > 0 {
						q.Select = sel
						q.DefaultCols = false
					}
				} else if len(multiStep.TargetFields) > 0 {
					q.Select = []Expression{multiStep.TargetFields[0].GetCol(firstJoinAlias)}
					q.DefaultCols = false
				}
			} else {
				if multiStep.JoinField != nil {
					pairs := multiStep.JoinField.GetJoiningFields(!multiStep.Direct)
					var sel []Expression
					for _, p := range pairs {
						if p[0] != nil {
							sel = append(sel, p[0].GetCol(prevAlias))
						}
					}
					if len(sel) > 0 {
						q.Select = sel
						q.DefaultCols = false
					}
				}
			}
		} else if len(namesWithPath) > 0 && len(namesWithPath[0].Path) > 0 && namesWithPath[0].Path[0].JoinField != nil {
			pairs := namesWithPath[0].Path[0].JoinField.GetJoiningFields(!namesWithPath[0].Path[0].Direct)
			if len(pairs) > 0 && pairs[0][0] != nil {
				q.Select = []Expression{pairs[0][0].GetCol(q.GetInitialAlias())}
				q.DefaultCols = false
			}
		}
	}

	var newOrder []string
	for _, a := range q.AliasOrder {
		if q.AliasRefcount[a] > 0 {
			newOrder = append(newOrder, a)
		} else {
			delete(q.AliasMap, a)
		}
	}
	q.AliasOrder = newOrder
	if len(q.AliasOrder) > 0 {
		firstAlias := q.AliasOrder[0]
		if entry, ok := q.AliasMap[firstAlias]; ok {
			q.AliasMap[firstAlias] = &BaseTable{TableName: entry.GetTableName(), TableAlias: firstAlias}
			q.BaseTable = firstAlias
		}
	}

	return strings.Join(prefixParts, LookupSep), containsLouter, outerCorrFields
}

func exprReferencesAlias(expr Expression, alias string) bool {
	if expr == nil || alias == "" {
		return false
	}
	if col, ok := expr.(*Col); ok {
		return col.Alias == alias
	}
	for _, s := range expr.GetSourceExpressions() {
		if exprReferencesAlias(s, alias) {
			return true
		}
	}
	return false
}

// SplitExclude converts negated multi-valued relation filters (e.g. ~Q(tags__name="go"))
// into a correlated NOT EXISTS (...) subquery matching Django 5.2's Query.split_exclude.
func (q *Query) SplitExclude(pred Predicate, canReuse map[string]struct{}, namesWithPath []NamePath) (*WhereNode, []string, error) {
	inner := NewQuery(q.Model)
	inner.Registry = q.Registry
	inner.Config = q.Config
	inner.DB = q.DB
	inner.FilteredRelations = q.FilteredRelations

	rhs := pred.Value
	switch v := rhs.(type) {
	case *OuterRefExpr:
		rhs = OuterRef(v)
	case *ResolvedOuterRef:
		cp := *v
		if cp.Level <= 0 {
			cp.Level = 1
		}
		cp.Level++
		rhs = &cp
	case *FExpr:
		rhs = OuterRef(v.Name)
	}
	if err := inner.AddFilter(pred.Path, rhs); err != nil {
		return nil, nil, err
	}
	inner.ClearOrdering(true, true)

	// Build correlation column(s) on the inner multi-valued table before outer aliases are bumped.
	trimmedPrefix, containsLouter, outerFields := inner.TrimStartFields(namesWithPath)
	if len(inner.Select) == 0 && len(namesWithPath) > 0 {
		lastPath := namesWithPath[len(namesWithPath)-1].Path
		if len(lastPath) > 0 {
			innerAlias := inner.GetInitialAlias()
			pairs := lastPath[0].JoinField.GetJoiningFields(!lastPath[0].Direct)
			var sel []Expression
			for _, p := range pairs {
				if p[1] != nil {
					sel = append(sel, p[1].GetCol(innerAlias))
				}
			}
			if len(sel) > 0 {
				inner.Select = sel
				inner.DefaultCols = false
			}
		}
	}

	if len(inner.Select) > 0 {
		exactCtor, _ := lookupRegistryLookup("exact")
		firstCol, isFirstCol := inner.Select[0].(*Col)
		reusable := false
		if isFirstCol && canReuse != nil {
			_, reusable = canReuse[firstCol.Alias]
		}
		if reusable && firstCol.Target != nil && firstCol.Target.ModelMeta() != nil && firstCol.Target.ModelMeta().PK != nil {
			origAlias := firstCol.Alias
			pk := firstCol.Target.ModelMeta().PK
			inner.BumpPrefix(q)
			bumpedAlias := origAlias
			if len(inner.Select) > 0 {
				if bumpedCol, ok := inner.Select[0].(*Col); ok {
					bumpedAlias = bumpedCol.Alias
				}
			}
			inner.Where.Add(exactCtor(pk.GetCol(bumpedAlias), &outerColRef{Col: pk.GetCol(origAlias)}), types.AND)
			if inner.ExternalAliases == nil {
				inner.ExternalAliases = make(map[string]bool)
			}
			inner.ExternalAliases[origAlias] = true
		} else {
			outerAlias := q.GetInitialAlias()
			if trimmedPrefix != "" && strings.Contains(trimmedPrefix, LookupSep) {
				existingOuterInner := make(map[string]struct{})
				for a, entry := range q.AliasMap {
					if entry.GetJoinType() == types.INNER && q.AliasRefcount[a] > 0 {
						existingOuterInner[a] = struct{}{}
					}
				}
				if ji, jErr := q.SetupJoins(strings.Split(trimmedPrefix, LookupSep), q.GetMeta(), outerAlias, canReuse, true); jErr == nil && ji != nil {
					tFields, tAlias, jList := q.TrimJoins(ji.Targets, ji.Joins, ji.Path)
					if len(tFields) > 0 {
						outerAlias = tAlias
						outerFields = tFields
					}
					if len(jList) > 1 {
						var toPromote []string
						for _, a := range jList[1:] {
							if _, wasInner := existingOuterInner[a]; !wasInner {
								toPromote = append(toPromote, a)
							}
						}
						if len(toPromote) > 0 {
							q.PromoteJoins(toPromote)
						}
					}
				}
			}
			if len(outerFields) == 0 && len(namesWithPath) > 0 && len(namesWithPath[0].Path) > 0 {
				pairs := namesWithPath[0].Path[0].JoinField.GetJoiningFields(!namesWithPath[0].Path[0].Direct)
				for _, p := range pairs {
					if p[0] != nil {
						outerFields = append(outerFields, p[0])
					}
				}
			}
			if len(outerFields) == 0 && q.Model != nil && q.Model.PK != nil {
				outerFields = []Field{q.Model.PK}
			}
			inner.BumpPrefix(q)
			if inner.ExternalAliases == nil {
				inner.ExternalAliases = make(map[string]bool)
			}
			inner.ExternalAliases[outerAlias] = true
			for idx, selExpr := range inner.Select {
				innerCol, ok := selExpr.(*Col)
				if !ok {
					continue
				}
				var outerField Field
				if idx < len(outerFields) {
					outerField = outerFields[idx]
				} else if len(outerFields) > 0 {
					outerField = outerFields[0]
				}
				if outerField != nil {
					outerCol := &outerColRef{Col: outerField.GetCol(outerAlias)}
					inner.Where.Add(exactCtor(innerCol, outerCol), types.AND)
				}
			}
		}
	}

	existsExpr := NewExists(inner)
	resExists, err := existsExpr.ResolveExpression(q, true, canReuse, false, false)
	if err != nil {
		return nil, nil, err
	}
	cond := NewWhereNode(resExists)
	if containsLouter && trimmedPrefix != "" {
		orNull, _, err := q.buildFilterPredicate(Predicate{Path: trimmedPrefix + "__isnull", Value: true}, true, true, canReuse, true, false, false)
		if err == nil && orNull != nil {
			cond.Add(orNull, types.OR)
		}
	}
	return cond, nil, nil
}

type outerColRef struct {
	BaseExpression
	Col *Col
}

func (o *outerColRef) ResolveExpression(*Query, bool, map[string]struct{}, bool, bool) (Expression, error) {
	return o, nil
}
func (o *outerColRef) RelabeledClone(changeMap map[string]string) Expression {
	if o == nil || o.Col == nil {
		return o
	}
	return &outerColRef{BaseExpression: o.BaseExpression, Col: o.Col.RelabeledClone(changeMap).(*Col)}
}
func (o *outerColRef) Clone() Expression {
	if o == nil || o.Col == nil {
		return &outerColRef{}
	}
	return &outerColRef{BaseExpression: o.BaseExpression, Col: o.Col.Clone().(*Col)}
}
func (o *outerColRef) GetOutputField() (Field, error)             { return o.Col.GetOutputField() }
func (o *outerColRef) AsSQL(compiler *SQLCompiler, b backend.Backend) (string, []any, error) {
	return o.Col.AsSQL(compiler, b)
}

// checkAlias validates that an annotation or filtered relation alias is non-empty
// and does not contain characters susceptible to SQL injection (matching Django 5.2's check_alias).
func checkAlias(alias string) error {
	if alias == "" {
		return dberr.NewFieldError("Column aliases cannot be empty.", nil)
	}
	for _, r := range alias {
		if r < 0x20 || (r >= 0x7f && r <= 0x9f) {
			return dberr.NewFieldError("Column aliases cannot contain whitespace characters, hashes, control characters, quotation marks, semicolons, or SQL comments.", nil)
		}
		switch r {
		case ' ', '\t', '\n', '\r', '\v', '\f', '#', '"', '\'', '`', ';', '[', ']':
			return dberr.NewFieldError("Column aliases cannot contain whitespace characters, hashes, control characters, quotation marks, semicolons, or SQL comments.", nil)
		}
	}
	if strings.Contains(alias, "--") || strings.Contains(alias, "/*") || strings.Contains(alias, "*/") {
		return dberr.NewFieldError("Column aliases cannot contain whitespace characters, hashes, control characters, quotation marks, semicolons, or SQL comments.", nil)
	}
	return nil
}

// AddAnnotation adds a named annotation expression to the Query.
func (q *Query) AddAnnotation(alias string, expr Expression) error {
	if err := checkAlias(alias); err != nil {
		return err
	}
	if expr == nil {
		return dberr.NewFieldError("annotation expression cannot be nil", nil)
	}
	res, err := expr.ResolveExpression(q, true, nil, false, false)
	if err != nil {
		return err
	}
	if _, exists := q.Annotations[alias]; !exists {
		q.AnnotationOrder = append(q.AnnotationOrder, alias)
	}
	q.Annotations[alias] = res
	return nil
}

// AddFilteredRelation validates and registers a FilteredRelation under alias on the Query.
func (q *Query) AddFilteredRelation(fr *FilteredRelation, alias string) error {
	if fr != nil && fr.Err != nil {
		return fr.Err
	}
	if err := checkAlias(alias); err != nil {
		return err
	}
	if fr == nil || fr.RelationName == "" {
		return dberr.NewFieldError("relation_name cannot be empty.", nil)
	}
	if strings.Contains(alias, ".") {
		return dberr.NewFieldError(fmt.Sprintf("FilteredRelation doesn't support aliases with periods (got '%s').", alias), nil)
	}
	if q.Model != nil {
		if _, err := q.Model.GetField(alias); err == nil {
			return dberr.NewFieldError(fmt.Sprintf("The annotation %q conflicts with a field on the model.", alias), nil)
		}
	}

	relParts := strings.Split(fr.RelationName, LookupSep)
	if q.Model != nil {
		relPath, _, _, relRest, err := q.NamesToPath(relParts, q.Model, true, false)
		if err != nil {
			return err
		}
		if len(relRest) == len(relParts) {
			_, _, _, _, err = q.NamesToPath(relParts, q.Model, true, true)
			return err
		}
		if len(relRest) > 0 {
			return dberr.NewFieldError(fmt.Sprintf("FilteredRelation's relation_name cannot contain lookups (got %q).", fr.RelationName), nil)
		}
		if fr.Condition != nil {
			if err := q.validateFilteredRelationQ(fr.Condition, fr.RelationName, relPath); err != nil {
				return err
			}
		}
	}

	cloned := fr.CloneFilteredRelation()
	cloned.Alias = alias
	if cloned.Condition != nil {
		cloned.Condition = renamePrefixFromQ(fr.RelationName, alias, cloned.Condition)
	}
	if q.FilteredRelations == nil {
		q.FilteredRelations = make(map[string]*FilteredRelation)
	}
	q.FilteredRelations[alias] = cloned
	return nil
}

func valueContainsQuerySet(val any) bool {
	if val == nil {
		return false
	}
	if isSubqueryRHS(val) {
		return true
	}
	if items, ok := sliceToAny(val); ok {
		for _, it := range items {
			if valueContainsQuerySet(it) {
				return true
			}
		}
	}
	if expr, ok := val.(Expression); ok {
		return exprContainsQuerySet(expr)
	}
	return false
}

func exprContainsQuerySet(expr Expression) bool {
	if expr == nil {
		return false
	}
	switch v := expr.(type) {
	case *Subquery, *Exists:
		return true
	case *InLookup:
		if valueContainsQuerySet(v.Rhs) {
			return true
		}
	case *BuiltinLookup:
		if valueContainsQuerySet(v.Rhs) {
			return true
		}
	}
	for _, s := range expr.GetSourceExpressions() {
		if exprContainsQuerySet(s) {
			return true
		}
	}
	return false
}

func (q *Query) validateFilteredRelationQ(qNode *QNode, relationName string, relPath []PathInfo) error {
	if qNode == nil {
		return nil
	}
	relationFieldParts := strings.Split(relationName, LookupSep)
	for _, child := range qNode.Children {
		switch v := child.(type) {
		case *QNode:
			if err := q.validateFilteredRelationQ(v, relationName, relPath); err != nil {
				return err
			}
		case KV:
			if err := q.validateFilteredRelationQ(Q(v), relationName, relPath); err != nil {
				return err
			}
		case Expression:
			if exprContainsQuerySet(v) {
				return dberr.NewFieldError("Passing a QuerySet within a FilteredRelation is not supported.", nil)
			}
		case Predicate:
			if valueContainsQuerySet(v.Value) {
				return dberr.NewFieldError("Passing a QuerySet within a FilteredRelation is not supported.", nil)
			}
			parts := strings.Split(v.Path, LookupSep)
			_, _, _, rest, err := q.NamesToPath(parts, q.Model, true, false)
			if err != nil {
				return err
			}
			if len(rest) == len(parts) {
				_, _, _, _, err = q.NamesToPath(parts, q.Model, true, true)
				return err
			}
			lookupFieldParts := parts[:len(parts)-len(rest)]
			shift := 2
			if len(rest) > 0 {
				shift = 1
			}
			pathLen := len(lookupFieldParts) - shift
			if pathLen < 0 {
				pathLen = 0
			}
			for idx := 0; idx < pathLen; idx++ {
				if idx < len(relationFieldParts) && relationFieldParts[idx] != lookupFieldParts[idx] {
					return dberr.NewFieldError(fmt.Sprintf("FilteredRelation's condition doesn't support relations outside the %q (got %q).", relationName, v.Path), nil)
				}
			}
			if len(lookupFieldParts) > len(relationFieldParts)+1 {
				return dberr.NewFieldError(fmt.Sprintf("FilteredRelation's condition doesn't support nested relations deeper than the relation_name (got %q for %q).", v.Path, relationName), nil)
			}
		}
	}
	return nil
}

func renamePrefixInPath(prefix, replacement, path string) string {
	if path == prefix {
		return replacement
	}
	if strings.HasPrefix(path, prefix+LookupSep) {
		return replacement + path[len(prefix):]
	}
	return path
}

func renamePrefixInQItem(prefix, replacement string, item QItem) QItem {
	switch v := item.(type) {
	case *QNode:
		return renamePrefixFromQ(prefix, replacement, v)
	case KV:
		return renamePrefixFromQ(prefix, replacement, Q(v))
	case Predicate:
		val := v.Value
		if expr, ok := val.(Expression); ok {
			val = renamePrefixInExpr(prefix, replacement, expr)
		}
		return Predicate{
			Path:  renamePrefixInPath(prefix, replacement, v.Path),
			Value: val,
		}
	case Expression:
		return renamePrefixInExpr(prefix, replacement, v)
	default:
		return item
	}
}

func renamePrefixInExpr(prefix, replacement string, expr Expression) Expression {
	if expr == nil {
		return nil
	}
	if fExpr, ok := expr.(*FExpr); ok {
		return F(renamePrefixInPath(prefix, replacement, fExpr.Name))
	}
	if w, ok := expr.(*When); ok {
		cp := *w
		if cp.Condition != nil {
			cp.Condition = renamePrefixInQItem(prefix, replacement, cp.Condition)
		}
		if cp.CondExpr != nil {
			cp.CondExpr = renamePrefixInExpr(prefix, replacement, cp.CondExpr)
		}
		if cp.Then != nil {
			cp.Then = renamePrefixInExpr(prefix, replacement, cp.Then)
		}
		return &cp
	}
	if ew, ok := expr.(*ExpressionWrapper); ok {
		cp := *ew
		if cp.Item != nil {
			cp.Item = renamePrefixInQItem(prefix, replacement, cp.Item)
		}
		if cp.Expr != nil {
			cp.Expr = renamePrefixInExpr(prefix, replacement, cp.Expr)
		}
		return &cp
	}
	cp := expr.Clone()
	srcs := cp.GetSourceExpressions()
	if len(srcs) > 0 {
		updated := make([]Expression, len(srcs))
		for i, s := range srcs {
			updated[i] = renamePrefixInExpr(prefix, replacement, s)
		}
		cp.SetSourceExpressions(updated)
	}
	return cp
}

func renamePrefixFromQ(prefix, replacement string, qNode *QNode) *QNode {
	if qNode == nil {
		return nil
	}
	cp := &QNode{
		Connector: qNode.Connector,
		Negated:   qNode.Negated,
		Children:  make([]QItem, len(qNode.Children)),
	}
	for i, child := range qNode.Children {
		switch v := child.(type) {
		case *QNode:
			cp.Children[i] = renamePrefixFromQ(prefix, replacement, v)
		case KV:
			cp.Children[i] = renamePrefixFromQ(prefix, replacement, Q(v))
		case Predicate:
			val := v.Value
			if expr, ok := val.(Expression); ok {
				val = renamePrefixInExpr(prefix, replacement, expr)
			}
			cp.Children[i] = Predicate{
				Path:  renamePrefixInPath(prefix, replacement, v.Path),
				Value: val,
			}
		case Expression:
			cp.Children[i] = renamePrefixInExpr(prefix, replacement, v)
		default:
			cp.Children[i] = child
		}
	}
	return cp
}

// AddOrdering appends ordering criteria ("-field", "?", or *OrderBy).
func (q *Query) AddOrdering(ordering ...any) error {
	for _, o := range ordering {
		if s, ok := o.(string); ok {
			if s == "" {
				continue
			}
		}
		q.OrderBy = append(q.OrderBy, o)
	}
	return nil
}

// ClearOrdering removes explicit ordering (and optionally Meta.Ordering default ordering).
func (q *Query) ClearOrdering(force bool, clearDefault bool) {
	if force || clearDefault {
		q.OrderBy = nil
		q.ExtraOrderBy = nil
	}
	if clearDefault {
		q.DefaultOrdering = false
	}
}

// ClearLimits resets LowMark and HighMark.
func (q *Query) ClearLimits() {
	q.LowMark = 0
	q.HighMark = nil
}

// IsSliced reports whether LowMark > 0 or HighMark != nil.
func (q *Query) IsSliced() bool {
	return q.LowMark > 0 || q.HighMark != nil
}

// CanFilter reports whether filters can still be added (not sliced).
func (q *Query) CanFilter() bool {
	return !q.IsSliced()
}

// HasFilters reports whether the query has any WHERE conditions.
func (q *Query) HasFilters() bool {
	return q.Where != nil && len(q.Where.Children) > 0
}

// HasOrdering reports whether the query has explicit or default ordering.
func (q *Query) HasOrdering() bool {
	if q.IsEmpty() {
		return true
	}
	if len(q.OrderBy) > 0 || len(q.ExtraOrderBy) > 0 {
		return true
	}
	if q.DefaultOrdering && q.Model != nil && (len(q.Model.Ordering) > 0 || len(q.Model.OrderingExprs) > 0) && !q.GroupByAll && len(q.GroupBy) == 0 {
		return true
	}
	return false
}

// ClearDeferredLoading removes any defer()/only() field restrictions.
func (q *Query) ClearDeferredLoading() {
	q.DeferredLoading = DeferredLoadingState{}
}

// ClearSelectRelated clears select_related joins.
func (q *Query) ClearSelectRelated() {
	q.SelectRelated = nil
	q.SelectRelatedAll = false
}

// SetLimits sets SQL OFFSET (low) and LIMIT (high - low) bounds, clamping to existing bounds.
func (q *Query) SetLimits(low *int64, high *int64) {
	if high != nil {
		h := *high
		if q.HighMark != nil {
			if q.LowMark+h < *q.HighMark {
				v := q.LowMark + h
				q.HighMark = &v
			}
		} else {
			v := q.LowMark + h
			q.HighMark = &v
		}
	}
	if low != nil {
		l := *low
		if q.HighMark != nil {
			q.LowMark = minInt64(*q.HighMark, q.LowMark+l)
		} else {
			q.LowMark = q.LowMark + l
		}
	}
	if q.HighMark != nil && *q.HighMark <= q.LowMark {
		q.SetEmpty()
	}
}

func minInt64(a, b int64) int64 {
	if a < b {
		return a
	}
	return b
}

// SetEmpty marks the query as guaranteed to return zero rows.
func (q *Query) SetEmpty() {
	q.Where.Add(&NothingNode{}, types.AND)
	for _, cq := range q.CombinedQueries {
		cq.SetEmpty()
	}
}

// IsEmpty reports whether SetEmpty has been called on this query.
func (q *Query) IsEmpty() bool {
	for _, c := range q.Where.Children {
		if _, ok := c.(*NothingNode); ok {
			return true
		}
	}
	return false
}

// AddSelect appends an expression to the explicit Select list.
func (q *Query) AddSelect(exprs ...Expression) {
	q.DefaultCols = false
	q.Select = append(q.Select, exprs...)
}

// ClearSelectClause clears Select, DefaultCols, ValuesSelect, and ExtraSelect.
func (q *Query) ClearSelectClause() {
	q.clearSelectFields()
	q.ExtraSelect = make(map[string]ExtraSelectItem)
	q.ExtraSelectOrder = nil
}

func (q *Query) clearSelectFields() {
	q.Select = nil
	q.DefaultCols = false
	q.ValuesSelect = nil
	q.ValuesFieldGroups = nil
	q.ValuesMode = false
}

// AddFields sets explicit field paths for values() / values_list() / only() selection.
func (q *Query) AddFields(fieldNames []string, allowM2M bool) error {
	q.DefaultCols = false
	q.ValuesMode = true
	alias := q.GetInitialAlias()
	for _, name := range fieldNames {
		if ann, ok := q.Annotations[name]; ok {
			q.Select = append(q.Select, ann)
			q.ValuesSelect = append(q.ValuesSelect, name)
			q.ValuesFieldGroups = append(q.ValuesFieldGroups, ValuesFieldGroup{Name: name, Width: 1})
			continue
		}
		if es, ok := q.ExtraSelect[name]; ok {
			q.Select = append(q.Select, NewRawSQL(es.SQL, es.Params))
			q.ValuesSelect = append(q.ValuesSelect, name)
			q.ValuesFieldGroups = append(q.ValuesFieldGroups, ValuesFieldGroup{Name: name, Width: 1})
			continue
		}
		existingInner := make(map[string]struct{})
		for a, entry := range q.AliasMap {
			if entry.GetJoinType() == types.INNER && q.AliasRefcount[a] > 0 {
				existingInner[a] = struct{}{}
			}
		}
		parts := strings.Split(name, LookupSep)
		joinInfo, err := q.SetupJoins(parts, q.GetMeta(), alias, nil, allowM2M)
		if err != nil {
			return err
		}
		if !allowM2M {
			for _, p := range joinInfo.Path {
				if p.M2M || !p.Direct {
					return dberr.NewFieldError(fmt.Sprintf("Multi-valued relation %q is not allowed here", name), nil)
				}
			}
		}
		targets, finalAlias, joinList := q.TrimJoins(joinInfo.Targets, joinInfo.Joins, joinInfo.Path)
		if len(joinList) > 1 {
			var toPromote []string
			for _, a := range joinList[1:] {
				if _, wasInner := existingInner[a]; !wasInner {
					toPromote = append(toPromote, a)
				}
			}
			if len(toPromote) > 0 {
				q.PromoteJoins(toPromote)
			}
		}
		for _, t := range targets {
			if t != nil && t.InternalType() == "JSONField" && len(parts) > 1 {
				if err := checkAlias(name); err != nil {
					return err
				}
			}
			expr, err := joinInfo.TransformFunc(t, finalAlias)
			if err != nil {
				return err
			}
			q.Select = append(q.Select, expr)
			q.ValuesSelect = append(q.ValuesSelect, name)
		}
		if len(targets) > 0 {
			q.ValuesFieldGroups = append(q.ValuesFieldGroups, ValuesFieldGroup{Name: name, Width: len(targets)})
		}
	}
	return nil
}

// AddSelectRelated populates Query.SelectRelated tree for eager-joining FK/O2O relations.
func (q *Query) AddSelectRelated(fields ...string) {
	if q.SelectRelated == nil {
		q.SelectRelated = make(map[string]any)
	}
	if len(fields) == 0 {
		q.SelectRelatedAll = true
		return
	}
	q.SelectRelatedAll = false
	for _, field := range fields {
		cur := q.SelectRelated
		for _, part := range strings.Split(field, LookupSep) {
			next, ok := cur[part].(map[string]any)
			if !ok {
				next = make(map[string]any)
				cur[part] = next
			}
			cur = next
		}
	}
}

// AddDeferredLoading configures defer() (deferMode=true) or only() (deferMode=false).
func (q *Query) AddDeferredLoading(fieldNames []string, deferMode bool) {
	if q.DeferredLoading.Fields == nil {
		q.DeferredLoading.Fields = make(map[string]struct{})
		q.DeferredLoading.ExistingIsDefer = deferMode
	}
	if deferMode {
		if q.DeferredLoading.ExistingIsDefer {
			for _, n := range fieldNames {
				q.DeferredLoading.Fields[n] = struct{}{}
			}
			return
		}
		// Existing was only(), now deferring: remove fieldNames from existing.
		deferSet := make(map[string]struct{}, len(fieldNames))
		for _, n := range fieldNames {
			deferSet[n] = struct{}{}
		}
		newExisting := make(map[string]struct{})
		for k := range q.DeferredLoading.Fields {
			if _, drop := deferSet[k]; !drop {
				newExisting[k] = struct{}{}
			}
		}
		if len(newExisting) > 0 {
			q.DeferredLoading.Fields = newExisting
			return
		}
		// Existing became empty: clear and defer any newly requested names not in old existing.
		newOnly := make(map[string]struct{})
		for _, n := range fieldNames {
			if _, wasExisting := q.DeferredLoading.Fields[n]; !wasExisting {
				newOnly[n] = struct{}{}
			}
		}
		q.ClearDeferredLoading()
		if len(newOnly) > 0 {
			q.DeferredLoading.Fields = newOnly
			q.DeferredLoading.ExistingIsDefer = true
		}
		return
	}

	// deferMode == false (only()):
	// Normalize "pk" to the model's PK field name so later defer(pkName) cancels properly.
	immSet := make(map[string]struct{}, len(fieldNames))
	for _, n := range fieldNames {
		if n == "pk" && q.Model != nil {
			if q.Model.IsCompositePK() {
				for _, pkf := range q.Model.PKFields() {
					immSet[pkf.Name()] = struct{}{}
					if pkf.Attname() != "" {
						immSet[pkf.Attname()] = struct{}{}
					}
				}
				continue
			}
			if q.Model.PK != nil {
				immSet[q.Model.PK.Name()] = struct{}{}
				continue
			}
		}
		immSet[n] = struct{}{}
	}
	if q.DeferredLoading.ExistingIsDefer {
		newSet := make(map[string]struct{})
		for k := range immSet {
			if _, isDeferred := q.DeferredLoading.Fields[k]; !isDeferred {
				newSet[k] = struct{}{}
			}
		}
		q.DeferredLoading.Fields = newSet
		q.DeferredLoading.ExistingIsDefer = false
		return
	}
	q.DeferredLoading.Fields = immSet
	q.DeferredLoading.ExistingIsDefer = false
}

// SetGroupBy marks the query as needing GROUP BY over non-aggregate selected expressions.
func (q *Query) SetGroupBy(allowAliases bool) {
	q.GroupByAll = true
}

// Dates returns a Query configured to select truncated distinct dates (kind: "year", "month", "week", "day")
// ordered by order ("ASC" or "DESC").
func (q *Query) Dates(fieldName, kind, order string) (*Query, error) {
	return q.datesQuery(fieldName, kind, order, false, nil)
}

// Datetimes returns a Query configured to select truncated distinct datetimes in tz
// (kind: "year", "month", "week", "day", "hour", "minute", "second").
func (q *Query) Datetimes(fieldName, kind, order string, tz *time.Location) (*Query, error) {
	return q.datesQuery(fieldName, kind, order, true, tz)
}

func newDateTruncFunc(expr Expression, kind string, isDatetime bool, tzName string) *Func {
	outField := Field(NewDateField(""))
	if isDatetime {
		outField = NewDateTimeField("")
	}
	dtStr := "false"
	if isDatetime {
		dtStr = "true"
	}
	truncFunc := &Func{
		BaseExpression: BaseExpression{OutputField: outField},
		Function:       "TRUNC",
		Expressions:    []Expression{expr},
		Extra: map[string]string{
			"_trunc_kind":     kind,
			"_trunc_tz":       tzName,
			"_trunc_datetime": dtStr,
		},
	}
	truncFunc.CustomSQL = func(fn *Func, compiler *SQLCompiler, b backend.Backend) (string, []any, error) {
		innerSQL, innerParams, err := compiler.Compile(fn.Expressions[0])
		if err != nil {
			return "", nil, err
		}
		effTZ := tzName
		if compiler != nil && compiler.Query != nil && compiler.Query.Config != nil {
			qCfg := compiler.Query.Config
			if effTZ == "" && b != nil && b.Features().SupportsTimezones() && !qCfg.UseTZ && qCfg.Location().String() != "UTC" {
				effTZ = qCfg.Location().String()
			}
			if effTZ != "" && b != nil && !b.Features().SupportsTimezones() && qCfg.ConnTimeZone != nil {
				effTZ = effTZ + "@" + qCfg.ConnTimeZone.String()
			}
		}
		var outSQL string
		var outParams []any
		if isDatetime {
			outSQL, outParams, err = b.Operations().DatetimeTruncSQL(kind, innerSQL, innerParams, effTZ)
		} else {
			outSQL, outParams, err = b.Operations().DateTruncSQL(kind, innerSQL, innerParams, effTZ)
		}
		if err != nil {
			return "", nil, err
		}
		outSQL = compiler.RewriteOperationPlaceholders(outSQL, len(outParams)-len(innerParams))
		return outSQL, outParams, nil
	}
	return truncFunc
}

func (q *Query) datesQuery(fieldName, kind, order string, isDatetime bool, tz *time.Location) (*Query, error) {
	dq := q.Clone()
	dq.ClearSelectClause()
	dq.ClearOrdering(true, true)
	dq.Distinct = true

	tzName := ""
	if tz != nil {
		tzName = tz.String()
	} else if dq.Config != nil {
		tzName = dq.Config.TZName()
	}
	resolvedFieldExpr, err := F(fieldName).ResolveExpression(dq, true, nil, false, false)
	if err != nil {
		return nil, err
	}
	if outF, fErr := resolvedFieldExpr.GetOutputField(); fErr == nil && outF != nil {
		name := outF.Name()
		if name == "" {
			name = fieldName
		}
		it := outF.InternalType()
		if isDatetime {
			if it == "DateField" {
				return nil, dberr.NewFieldError(fmt.Sprintf("Cannot truncate DateField '%s' to DateTimeField", name), nil)
			}
			if it != "DateTimeField" {
				return nil, dberr.NewFieldError(fmt.Sprintf("'%s' isn't a DateField, TimeField, or DateTimeField.", name), nil)
			}
		} else if it != "DateField" && it != "DateTimeField" {
			return nil, dberr.NewFieldError(fmt.Sprintf("'%s' isn't a DateField, TimeField, or DateTimeField.", name), nil)
		}
	}
	truncFunc := newDateTruncFunc(F(fieldName), kind, isDatetime, tzName)

	if err := dq.AddAnnotation("datefield", truncFunc); err != nil {
		return nil, err
	}
	if err := dq.AddFilter(fieldName+LookupSep+"isnull", false); err != nil {
		return nil, err
	}
	dq.ValuesSelect = []string{"datefield"}
	dq.ValuesMode = true
	dq.Select = []Expression{dq.Annotations["datefield"]}

	desc := strings.EqualFold(order, "DESC")
	dq.OrderBy = []any{NewOrderBy(NewRef("datefield", dq.Annotations["datefield"]), desc)}
	return dq, nil
}
