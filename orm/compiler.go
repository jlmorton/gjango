package orm

import (
	"context"
	"fmt"
	"reflect"
	"sort"
	"strings"
	"time"

	"github.com/jlmorton/gjango/db/backend"
	"github.com/jlmorton/gjango/db/dberr"
	"github.com/jlmorton/gjango/db/types"
)

// SelectItem represents a single column or expression in the SELECT list.
type SelectItem struct {
	Expr     Expression
	Alias    string
	SQL      string
	Params   []any
	Target   Field
	ColAlias string
	Hidden   bool
}

// OrderByItem represents a compiled ORDER BY term.
type OrderByItem struct {
	Expr       Expression
	RawExpr    Expression
	SQL        string
	Params     []any
	Descending bool
}

// KlassInfo maps selected column indices to models and select_related children.
type KlassInfo struct {
	Model          *ModelMeta
	Field          Field
	RemoteName     string
	Reverse        bool
	ReverseRel     ReverseRelation
	JoinLen        int
	SelectFields   []int
	RelatedKlasses []*KlassInfo
}

// SQLCompiler compiles a Query into parameterized SQL and executes SELECT queries.
type SQLCompiler struct {
	Query              *Query
	Backend            backend.Backend
	ParamCount         int
	ParamOffset        int
	ColCount           int
	Select             []SelectItem
	OrderBy            []OrderByItem
	GroupBy            []SelectItem
	KlassInfo          *KlassInfo
	Annotations        map[string]int
	ElideEmpty         bool
	IgnoreEmptyElision bool
	ForceAllColAliases bool
	WhereNode          *WhereNode
	HavingNode         *WhereNode
	QualifyNode        *WhereNode
	selectParamMap     map[string]string
	recordSelectParams bool
	reuseSelectParams  bool
}

// NewSQLCompiler constructs a SQLCompiler for query and backend b.
func NewSQLCompiler(q *Query, b backend.Backend) *SQLCompiler {
	return &SQLCompiler{
		Query:   q,
		Backend: b,
	}
}

// String returns Django's SQLCompiler repr string.
func (c *SQLCompiler) String() string {
	modelName := "<nil>"
	if c != nil && c.Query != nil && c.Query.Model != nil {
		modelName = c.Query.Model.ObjectName
	}
	vendor := ""
	alias := "default"
	if c != nil && c.Backend != nil {
		vendor = c.Backend.Vendor()
	}
	if c != nil && c.Query != nil && c.Query.UsingAlias != "" {
		alias = c.Query.UsingAlias
	}
	return fmt.Sprintf("<SQLCompiler model=%s connection=<DatabaseWrapper vendor='%s' alias='%s'> using='%s'>", modelName, vendor, alias, alias)
}

// NextPlaceholder increments ParamCount and returns the backend's 1-based placeholder.
func (c *SQLCompiler) NextPlaceholder() string {
	c.ParamCount++
	if c.Backend != nil {
		return c.Backend.Operations().Placeholder(c.ParamCount)
	}
	return "?"
}

// RewriteOperationPlaceholders advances ParamCount for extra operation parameters and
// rewrites unquoted '?' placeholders when backend uses numbered placeholders ($1, $2, ...).
func (c *SQLCompiler) RewriteOperationPlaceholders(sqlStr string, numExtra int) string {
	if c.Backend == nil || c.Backend.Operations().Placeholder(1) == "?" {
		c.ParamCount += numExtra
		return sqlStr
	}
	// Replace '?' outside single quotes sequentially.
	var sb strings.Builder
	inQuote := false
	for i := 0; i < len(sqlStr); i++ {
		ch := sqlStr[i]
		if ch == '\'' {
			inQuote = !inQuote
			sb.WriteByte(ch)
			continue
		}
		if ch == '?' && !inQuote {
			sb.WriteString(c.NextPlaceholder())
			continue
		}
		sb.WriteByte(ch)
	}
	return sb.String()
}

// QuoteNameUnlessAlias quotes name unless it is an already-quoted or synthetic alias.
func (c *SQLCompiler) QuoteNameUnlessAlias(name string) string {
	if c.Backend != nil {
		return c.Backend.Operations().QuoteName(name)
	}
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}

// Compile compiles an Expression node into SQL and parameters.
func (c *SQLCompiler) Compile(node Expression) (string, []any, error) {
	if node == nil {
		return "", nil, nil
	}
	return node.AsSQL(c, c.Backend)
}

// PreSQLSetup initializes Select, OrderBy, GroupBy, and Where/Having/Qualify splits.
func (c *SQLCompiler) PreSQLSetup(withColAliases bool) ([]SelectItem, []OrderByItem, []SelectItem, error) {
	c.Query.GetInitialAlias()
	sel, klass, annIdx, err := c.GetSelect(withColAliases)
	if err != nil {
		return nil, nil, nil, err
	}
	c.Select = sel
	c.KlassInfo = klass
	c.Annotations = annIdx

	orderBy, err := c.GetOrderBy()
	if err != nil {
		return nil, nil, nil, err
	}
	c.OrderBy = orderBy

	// On SELECT DISTINCT (without DISTINCT ON), SQL requires ORDER BY expressions
	// to be present in the SELECT list (matching Django SQLCompiler.pre_sql_setup).
	if c.Query.Distinct && len(c.Query.DistinctFields) == 0 && len(orderBy) > 0 && c.Query.Combinator == "" && !c.Query.IsSummaryOnly {
		probe := NewSQLCompiler(c.Query, c.Backend)
		seenSel := make(map[string]struct{}, len(sel))
		seenAliases := make(map[string]struct{}, len(sel))
		for _, item := range sel {
			if item.ColAlias != "" {
				seenAliases[item.ColAlias] = struct{}{}
			}
			if item.Expr != nil {
				if fp, ok := c.exprFingerprint(item.Expr); ok {
					seenSel[fp] = struct{}{}
				} else if s, p, cerr := probe.Compile(item.Expr); cerr == nil {
					seenSel[s+"|"+fmt.Sprintf("%#v", p)] = struct{}{}
				}
			}
		}
		qn := func(s string) string { return `"` + s + `"` }
		if c.Backend != nil {
			qn = c.Backend.Operations().QuoteName
		}
		for _, ob := range orderBy {
			if ob.Expr == nil {
				continue
			}
			inner := ob.Expr
			if obNode, isOB := inner.(*OrderBy); isOB {
				inner = obNode.Expr
			}
			if inner == nil {
				continue
			}
			if _, isRef := inner.(*Ref); isRef {
				continue
			}
			if _, isVal := inner.(*Value); isVal {
				continue
			}
			if raw, isRaw := inner.(*RawSQL); isRaw && len(c.Query.ExtraSelect) > 0 {
				matchedExtra := ""
				for _, k := range c.Query.ExtraSelectOrder {
					if raw.SQL == qn(k) || raw.SQL == k {
						matchedExtra = k
						break
					}
				}
				if matchedExtra != "" {
					if _, exists := seenAliases[matchedExtra]; !exists {
						seenAliases[matchedExtra] = struct{}{}
						es := c.Query.ExtraSelect[matchedExtra]
						sel = append(sel, SelectItem{
							Expr:     NewRawSQL(es.SQL, es.Params),
							ColAlias: matchedExtra,
							Hidden:   true,
						})
					}
					continue
				}
			}
			var key string
			if fp, ok := c.exprFingerprint(inner); ok {
				key = fp
			} else if s, p, cerr := probe.Compile(inner); cerr == nil {
				key = s + "|" + fmt.Sprintf("%#v", p)
			}
			if key != "" {
				if _, exists := seenSel[key]; exists {
					continue
				}
				seenSel[key] = struct{}{}
			}
			sel = append(sel, SelectItem{
				Expr:   inner,
				Hidden: true,
			})
		}
		c.Select = sel
	}

	groupBy, err := c.GetGroupBy(sel, orderBy)
	if err != nil {
		return nil, nil, nil, err
	}
	c.GroupBy = groupBy
	return sel, orderBy, groupBy, nil
}

// GetSelect computes the SELECT list, KlassInfo tree (including select_related), and annotation indices.
func (c *SQLCompiler) GetSelect(withColAliases bool) ([]SelectItem, *KlassInfo, map[string]int, error) {
	var items []SelectItem
	annIdx := make(map[string]int)
	q := c.Query
	meta := q.GetMeta()
	var klassInfo *KlassInfo

	if q.DefaultCols && meta != nil && !q.ValuesMode {
		cols, ki := c.getDefaultCols(meta, q.GetInitialAlias(), "")
		klassInfo = ki
		seenColNames := make(map[string]struct{}, len(cols))
		for i, col := range cols {
			var colAlias string
			if withColAliases && col.Target != nil {
				cn := col.Target.Column()
				if _, dup := seenColNames[cn]; dup {
					colAlias = fmt.Sprintf("col%d", i+1)
				} else {
					seenColNames[cn] = struct{}{}
				}
			}
			items = append(items, SelectItem{
				Expr:     col,
				Target:   col.Target,
				ColAlias: colAlias,
			})
		}
		if q.SelectRelatedAll || len(q.SelectRelated) > 0 {
			var relSeen map[string]struct{}
			if withColAliases {
				relSeen = seenColNames
			}
			if err := c.appendSelectRelated(meta, q.GetInitialAlias(), q.SelectRelated, q.SelectRelatedAll, 0, "", &items, klassInfo, relSeen); err != nil {
				return nil, nil, nil, err
			}
		}
	} else {
		for i, expr := range q.Select {
			var colAlias string
			if i < len(q.ValuesSelect) {
				cand := q.ValuesSelect[i]
				isCompositeGroup := false
				for _, g := range q.ValuesFieldGroups {
					if g.Width > 1 && g.Name == cand {
						isCompositeGroup = true
						break
					}
				}
				if !isCompositeGroup {
					colAlias = cand
				}
			} else if withColAliases {
				colAlias = fmt.Sprintf("col%d", i+1)
			}
			var target Field
			if col, ok := expr.(*Col); ok {
				target = col.Target
			}
			items = append(items, SelectItem{
				Expr:     expr,
				Target:   target,
				ColAlias: colAlias,
			})
		}
	}

	// Extra select (for model queries; ValuesMode selects requested ExtraSelect items via ValuesSelect/Select)
	if !q.ValuesMode {
		for _, k := range q.ExtraSelectOrder {
			es := q.ExtraSelect[k]
			items = append(items, SelectItem{
				Expr:     NewRawSQL(es.SQL, es.Params),
				ColAlias: k,
			})
		}
	}

	// Annotations (excluding already selected in ValuesMode)
	for _, k := range q.AnnotationOrder {
		if q.AnnotationMask != nil && !q.AnnotationMask[k] {
			continue
		}
		if q.ValuesMode && containsString(q.ValuesSelect, k) {
			continue
		}
		annExpr := q.Annotations[k]
		if v, ok := annExpr.(*Value); ok && v != nil && v.Val == nil && v.OutputField == nil {
			return nil, nil, nil, dberr.NewFieldError("Cannot resolve expression type, output_field is None", nil)
		}
		annIdx[k] = len(items)
		items = append(items, SelectItem{
			Expr:     annExpr,
			ColAlias: k,
		})
	}

	if withColAliases && c.ForceAllColAliases {
		used := make(map[string]struct{}, len(items))
		for _, it := range items {
			if it.ColAlias != "" {
				used[it.ColAlias] = struct{}{}
			}
		}
		colIdx := 1
		for i := range items {
			if items[i].ColAlias != "" {
				continue
			}
			for {
				cand := fmt.Sprintf("col%d", colIdx)
				colIdx++
				if _, exists := used[cand]; !exists {
					items[i].ColAlias = cand
					used[cand] = struct{}{}
					break
				}
			}
		}
	}

	c.ColCount = len(items)
	return items, klassInfo, annIdx, nil
}

func (c *SQLCompiler) getDefaultCols(meta *ModelMeta, alias string, prefix string) ([]*Col, *KlassInfo) {
	return c.getDefaultColsFromParent(meta, alias, prefix, nil)
}

func (c *SQLCompiler) getDefaultColsFromParent(meta *ModelMeta, alias string, prefix string, fromParent *ModelMeta) ([]*Col, *KlassInfo) {
	q := c.Query
	var cols []*Col
	var indices []int
	onlyFields, isDefer := q.DeferredLoading.Fields, q.DeferredLoading.ExistingIsDefer
	hasDeferredConfig := len(onlyFields) > 0

	hasPrefixOnly := prefix == ""
	if hasDeferredConfig && !isDefer && prefix != "" {
		for k := range onlyFields {
			if strings.HasPrefix(k, prefix) {
				hasPrefixOnly = true
				break
			}
		}
	}

	pkNames := make(map[string]struct{})
	for _, pkf := range meta.PKFields() {
		pkNames[pkf.Name()] = struct{}{}
		pkNames[pkf.Attname()] = struct{}{}
	}

	localAlias := alias
	for _, f := range meta.ConcreteFields {
		if hasDeferredConfig && (isDefer || hasPrefixOnly) {
			nameKey := prefix + f.Name()
			attKey := prefix + f.Attname()
			_, inSet := onlyFields[nameKey]
			if !inSet {
				_, inSet = onlyFields[attKey]
			}
			if !inSet && !isDefer && f.IsRelation() {
				relPrefix := nameKey + LookupSep
				for k := range onlyFields {
					if strings.HasPrefix(k, relPrefix) {
						inSet = true
						break
					}
				}
			}
			_, isPK := pkNames[f.Name()]
			if isDefer && inSet && !isPK {
				continue
			}
			if !isDefer && !inSet && !isPK {
				continue
			}
		}

		// If field belongs to an ancestor model in MTI, skip if already loaded via fromParent, else join parent table.
		colAlias := localAlias
		concreteMeta := meta.GetConcreteModel()
		if f.ModelMeta() != nil && f.ModelMeta() != concreteMeta {
			if fromParent != nil && isMetaSubclass(fromParent.GetConcreteModel(), f.ModelMeta().GetConcreteModel()) {
				continue
			}
			path := concreteMeta.GetPathToParent(f.ModelMeta())
			curAlias := localAlias
			for _, step := range path {
				join := &Join{
					TableName:   step.ToOpts.DBTable,
					ParentAlias: curAlias,
					JoinType:    types.INNER,
					JoinField:   step.JoinField,
					JoinFields:  step.JoinField.GetJoiningFields(false),
					Direct:      true,
					Nullable:    false,
				}
				curAlias = q.Join(join, nil)
			}
			colAlias = curAlias
		}
		cols = append(cols, f.GetCol(colAlias))
		indices = append(indices, len(cols)-1)
	}
	ki := &KlassInfo{
		Model:        meta,
		SelectFields: indices,
	}
	return cols, ki
}

func (c *SQLCompiler) appendSelectRelated(
	meta *ModelMeta,
	parentAlias string,
	relMap map[string]any,
	selectAll bool,
	depth int,
	prefix string,
	items *[]SelectItem,
	parentKlass *KlassInfo,
	seenColNames map[string]struct{},
) error {
	maxDepth := c.Query.MaxDepth
	if maxDepth <= 0 {
		maxDepth = 5
	}
	if selectAll && depth >= maxDepth {
		return nil
	}

	restricted := !selectAll && relMap != nil

	checkDeferConflict := func(fieldName, attName string) error {
		if !restricted || len(c.Query.DeferredLoading.Fields) == 0 {
			return nil
		}
		onlyFields, isDefer := c.Query.DeferredLoading.Fields, c.Query.DeferredLoading.ExistingIsDefer
		nameKey := prefix + fieldName
		attKey := prefix + attName
		if isDefer {
			if _, ok := onlyFields[nameKey]; ok {
				return dberr.NewFieldError(fmt.Sprintf("Field %s.%s cannot be both deferred and traversed using select_related at the same time.", meta.ObjectName, fieldName), nil)
			}
			if attName != "" {
				if _, ok := onlyFields[attKey]; ok {
					return dberr.NewFieldError(fmt.Sprintf("Field %s.%s cannot be both deferred and traversed using select_related at the same time.", meta.ObjectName, fieldName), nil)
				}
			}
			return nil
		}
		if _, ok := onlyFields[nameKey]; ok {
			return nil
		}
		if attName != "" {
			if _, ok := onlyFields[attKey]; ok {
				return nil
			}
		}
		subPrefix := nameKey + LookupSep
		for k := range onlyFields {
			if strings.HasPrefix(k, subPrefix) {
				return nil
			}
		}
		return dberr.NewFieldError(fmt.Sprintf("Field %s.%s cannot be both deferred and traversed using select_related at the same time.", meta.ObjectName, fieldName), nil)
	}

	getFieldChoices := func() string {
		var choices []string
		for _, f := range meta.Fields {
			switch f.(type) {
			case *ForeignKey, *OneToOneField, *ForeignObject:
				choices = append(choices, f.Name())
			}
		}
		for _, rel := range meta.RelatedObjects {
			if rel.IsOneToOne() && !rel.IsMultiple() && !rel.IsHidden() {
				choices = append(choices, rel.QueryName())
			}
		}
		if depth == 0 && len(c.Query.FilteredRelations) > 0 {
			frKeys := make([]string, 0, len(c.Query.FilteredRelations))
			for k := range c.Query.FilteredRelations {
				frKeys = append(frKeys, k)
			}
			sort.Strings(frKeys)
			choices = append(choices, frKeys...)
		}
		if len(choices) == 0 {
			return "(none)"
		}
		return strings.Join(choices, ", ")
	}

	appendColsFromParent := func(targetMeta *ModelMeta, targetAlias string, nextPrefix string, fromParent *ModelMeta) ([]*Col, *KlassInfo) {
		startIdx := len(*items)
		cols, childKI := c.getDefaultColsFromParent(targetMeta, targetAlias, nextPrefix, fromParent)
		childKI.SelectFields = make([]int, len(cols))
		for i, col := range cols {
			childKI.SelectFields[i] = startIdx + i
			var colAlias string
			if seenColNames != nil && col.Target != nil {
				cn := col.Target.Column()
				if _, dup := seenColNames[cn]; dup {
					colAlias = fmt.Sprintf("col%d", len(*items)+1)
				} else {
					seenColNames[cn] = struct{}{}
				}
			}
			*items = append(*items, SelectItem{
				Expr:     col,
				Target:   col.Target,
				ColAlias: colAlias,
			})
		}
		return cols, childKI
	}
	appendCols := func(targetMeta *ModelMeta, targetAlias string, nextPrefix string) ([]*Col, *KlassInfo) {
		return appendColsFromParent(targetMeta, targetAlias, nextPrefix, nil)
	}

	fieldsFound := make(map[string]bool, len(meta.Fields)+len(meta.RelatedObjects))

	for _, f := range meta.Fields {
		if restricted {
			if !f.IsRelation() {
				fieldsFound[f.Name()] = true
				if _, inReq := relMap[f.Name()]; inReq {
					return dberr.NewFieldError(
						fmt.Sprintf("Non-relational field given in select_related: '%s'. Choices are: %s", f.Name(), getFieldChoices()),
						nil,
					)
				}
				continue
			}
		}

		var fk *ForeignKey
		switch v := f.(type) {
		case *ForeignKey:
			fk = v
		case *OneToOneField:
			fk = &v.ForeignKey
		case *ForeignObject:
			fk = &v.ForeignKey
		default:
			continue
		}
		fieldsFound[f.Name()] = true
		if fk.TargetMeta == nil || fk.ParentLink {
			continue
		}

		var subMap map[string]any
		var include bool
		if selectAll {
			if !fk.IsNull() {
				include = true
			}
		} else if relMap != nil {
			if rawSub, ok := relMap[fk.Name()]; ok {
				include = true
				subMap, _ = rawSub.(map[string]any)
			}
		}
		if !include {
			continue
		}
		if err := checkDeferConflict(fk.Name(), fk.Attname()); err != nil {
			return err
		}

		joinInfo, err := c.Query.SetupJoins([]string{fk.Name()}, meta, parentAlias, nil, true)
		if err != nil || len(joinInfo.Joins) == 0 {
			if err != nil {
				return err
			}
			continue
		}
		targetAlias := joinInfo.Joins[len(joinInfo.Joins)-1]
		nextPrefix := prefix + fk.Name() + LookupSep
		_, childKI := appendCols(fk.TargetMeta, targetAlias, nextPrefix)
		childKI.Field = f
		parentKlass.RelatedKlasses = append(parentKlass.RelatedKlasses, childKI)
		if selectAll || len(subMap) > 0 {
			if err := c.appendSelectRelated(fk.TargetMeta, targetAlias, subMap, selectAll && len(subMap) == 0, depth+1, nextPrefix, items, childKI, seenColNames); err != nil {
				return err
			}
		}
	}

	if restricted {
		var o2oRels []ReverseRelation
		seenO2O := make(map[string]struct{})
		collectO2O := func(m *ModelMeta, skipParentLinks bool) {
			if m == nil {
				return
			}
			for _, rel := range m.RelatedObjects {
				if !rel.IsOneToOne() || rel.IsMultiple() || rel.IsHidden() {
					continue
				}
				if skipParentLinks {
					if fk, ok := asFK(rel.Field()); ok && fk.ParentLink {
						continue
					}
				}
				relQueryName := rel.QueryName()
				if relQueryName == "" {
					relQueryName = rel.AccessorName()
				}
				if relQueryName == "" {
					continue
				}
				if _, dup := seenO2O[relQueryName]; dup {
					continue
				}
				seenO2O[relQueryName] = struct{}{}
				o2oRels = append(o2oRels, rel)
			}
		}
		collectO2O(meta, false)
		concreteMeta := meta.GetConcreteModel()
		if concreteMeta != nil && concreteMeta != meta {
			collectO2O(concreteMeta, false)
		}
		if concreteMeta != nil {
			for _, p := range concreteMeta.GetParentList() {
				if p != nil && !p.Abstract {
					collectO2O(p, true)
				}
			}
		}
		sort.Slice(o2oRels, func(i, j int) bool {
			qi := o2oRels[i].QueryName()
			if qi == "" {
				qi = o2oRels[i].AccessorName()
			}
			qj := o2oRels[j].QueryName()
			if qj == "" {
				qj = o2oRels[j].AccessorName()
			}
			return qi < qj
		})
		for _, rel := range o2oRels {
			relQueryName := rel.QueryName()
			if relQueryName == "" {
				relQueryName = rel.AccessorName()
			}
			if relQueryName == "" {
				continue
			}
			fieldsFound[relQueryName] = true
			rawSub, ok := relMap[relQueryName]
			if !ok {
				continue
			}
			if err := checkDeferConflict(relQueryName, ""); err != nil {
				return err
			}
			subMap, _ := rawSub.(map[string]any)
			joinInfo, err := c.Query.SetupJoins([]string{relQueryName}, meta, parentAlias, nil, true)
			if err != nil {
				return err
			}
			if len(joinInfo.Joins) == 0 || joinInfo.Opts == nil {
				continue
			}
			targetAlias := joinInfo.Joins[len(joinInfo.Joins)-1]
			nextPrefix := prefix + relQueryName + LookupSep
			var fromParent *ModelMeta
			if meta != nil && rel.RelatedModel() != nil && isMetaSubclass(rel.RelatedModel().GetConcreteModel(), meta.GetConcreteModel()) {
				fromParent = meta
			}
			_, childKI := appendColsFromParent(rel.RelatedModel(), targetAlias, nextPrefix, fromParent)
			childKI.Field = rel.Field()
			childKI.Reverse = true
			childKI.ReverseRel = rel
			childKI.RemoteName = rel.AccessorName()
			parentKlass.RelatedKlasses = append(parentKlass.RelatedKlasses, childKI)
			if len(subMap) > 0 {
				if err := c.appendSelectRelated(rel.RelatedModel(), targetAlias, subMap, false, depth+1, nextPrefix, items, childKI, seenColNames); err != nil {
					return err
				}
			}
		}

		// Support FilteredRelations at the topmost level of select_related.
		if depth == 0 && len(c.Query.FilteredRelations) > 0 {
			frNames := make([]string, 0, len(relMap))
			for name := range relMap {
				if _, ok := c.Query.FilteredRelations[name]; ok {
					frNames = append(frNames, name)
				}
			}
			sort.Strings(frNames)
			for _, name := range frNames {
				fieldsFound[name] = true
				rawSub := relMap[name]
				joinInfo, err := c.Query.SetupJoins([]string{name}, meta, parentAlias, nil, true)
				if err != nil || len(joinInfo.Joins) == 0 || joinInfo.Opts == nil {
					continue
				}
				targetAlias := joinInfo.Joins[len(joinInfo.Joins)-1]
				nextPrefix := prefix + name + LookupSep
				_, childKI := appendCols(joinInfo.Opts, targetAlias, nextPrefix)
				childKI.Field = joinInfo.FinalField
				childKI.RemoteName = name
				childKI.JoinLen = len(joinInfo.Joins)
				if len(joinInfo.Path) == 1 && !joinInfo.Path[0].Direct {
					childKI.Reverse = true
				}
				parentKlass.RelatedKlasses = append(parentKlass.RelatedKlasses, childKI)
				subMap, _ := rawSub.(map[string]any)
				if len(subMap) > 0 {
					if err := c.appendSelectRelated(joinInfo.Opts, targetAlias, subMap, false, depth+1, nextPrefix, items, childKI, seenColNames); err != nil {
						return err
					}
				}
			}
		}

		var notFound []string
		for name := range relMap {
			if !fieldsFound[name] {
				notFound = append(notFound, name)
			}
		}
		if len(notFound) > 0 {
			sort.Strings(notFound)
			quoted := make([]string, len(notFound))
			for i, name := range notFound {
				quoted[i] = fmt.Sprintf("'%s'", name)
			}
			return dberr.NewFieldError(
				fmt.Sprintf("Invalid field name(s) given in select_related: %s. Choices are: %s", strings.Join(quoted, ", "), getFieldChoices()),
				nil,
			)
		}
	}
	return nil
}

// GetOrderBy compiles the ORDER BY expressions from Query.OrderBy, ExtraOrderBy, or ModelMeta.Ordering.
func (c *SQLCompiler) GetOrderBy() ([]OrderByItem, error) {
	q := c.Query
	var rawOrdering []any
	isExtraOrderBy := false
	if len(q.OrderBy) > 0 {
		rawOrdering = q.OrderBy
	} else if len(q.ExtraOrderBy) > 0 {
		isExtraOrderBy = true
		for _, o := range q.ExtraOrderBy {
			rawOrdering = append(rawOrdering, o)
		}
	} else if q.DefaultOrdering && q.Model != nil && !q.GroupByAll && len(q.GroupBy) == 0 {
		if len(q.Model.OrderingExprs) > 0 {
			rawOrdering = q.Model.OrderingExprs
		} else if len(q.Model.Ordering) > 0 {
			for _, o := range q.Model.Ordering {
				rawOrdering = append(rawOrdering, o)
			}
		}
	}
	if len(rawOrdering) == 0 {
		return nil, nil
	}

	var result []OrderByItem
	seenExprs := make(map[string]struct{})
	appendItem := func(item OrderByItem) {
		if item.SQL == "" {
			return
		}
		if item.Expr != nil {
			key := stripOrderByDirection(item.SQL) + "|" + fmt.Sprintf("%v", item.Params)
			if _, seen := seenExprs[key]; seen {
				return
			}
			seenExprs[key] = struct{}{}
		}
		result = append(result, item)
	}

	probe := NewSQLCompiler(c.Query, c.Backend)
	if isExtraOrderBy {
		qn := c.Backend.Operations().QuoteName
		for _, item := range rawOrdering {
			s, _ := item.(string)
			if s == "" {
				continue
			}
			desc := false
			name := s
			if strings.HasPrefix(name, "-") {
				desc = true
				name = name[1:]
			} else if strings.HasPrefix(name, "+") {
				name = name[1:]
			}
			if q.Reversed {
				desc = !desc
			}
			var raw *RawSQL
			if es, isExtra := q.ExtraSelect[name]; isExtra && q.ValuesMode && !containsString(q.ValuesSelect, name) && !q.Distinct {
				raw = NewRawSQL(es.SQL, es.Params)
			} else {
				var colSQL string
				if isExtra {
					colSQL = qn(name)
				} else if dot := strings.IndexByte(name, '.'); dot > 0 {
					colSQL = qn(name[:dot]) + "." + qn(name[dot+1:])
				} else {
					colSQL = qn(name)
				}
				raw = NewRawSQL(colSQL, nil)
			}
			ob := NewOrderBy(raw, desc)
			sqlStr, params, err := probe.Compile(ob)
			if err != nil {
				return nil, err
			}
			appendItem(OrderByItem{
				Expr:       ob,
				RawExpr:    F(name),
				SQL:        sqlStr,
				Params:     params,
				Descending: desc,
			})
		}
		return result, nil
	}

	for _, item := range rawOrdering {
		switch v := item.(type) {
		case string:
			if v == "?" {
				randSQL := "RANDOM()"
				if c.Backend != nil {
					randSQL = c.Backend.Operations().RandomFunctionSQL()
				}
				appendItem(OrderByItem{
					SQL: randSQL,
				})
				continue
			}
			desc := false
			fieldPath := v
			if strings.HasPrefix(fieldPath, "-") {
				desc = true
				fieldPath = fieldPath[1:]
			} else if strings.HasPrefix(fieldPath, "+") {
				fieldPath = fieldPath[1:]
			}
			if q.Reversed {
				desc = !desc
			}
			if ann, ok := q.Annotations[fieldPath]; ok {
				_, inSelectAnn := c.Annotations[fieldPath]
				inSelect := inSelectAnn || (q.ValuesMode && containsString(q.ValuesSelect, fieldPath))
				orderExpr := ann
				if inSelect && (ann.ContainsAggregate() || ann.ContainsOverClause()) {
					orderExpr = NewRef(fieldPath, ann)
				}
				ob := NewOrderBy(orderExpr, desc)
				sqlStr, params, err := probe.Compile(ob)
				if err != nil {
					return nil, err
				}
				appendItem(OrderByItem{
					Expr:       ob,
					RawExpr:    F(fieldPath),
					SQL:        sqlStr,
					Params:     params,
					Descending: desc,
				})
				continue
			}
			// Also support ordering by annotation + transforms (e.g. "sum_pages__mod100").
			parts := strings.Split(fieldPath, LookupSep)
			matchedAnnTransform := false
			for pivot := len(parts) - 1; pivot >= 1; pivot-- {
				cand := strings.Join(parts[:pivot], LookupSep)
				ann, ok := q.Annotations[cand]
				if !ok {
					continue
				}
				var baseExpr Expression = ann
				allTrOK := true
				curExpr := baseExpr
				for _, trName := range parts[pivot:] {
					var trCtor TransformConstructor
					var trOK bool
					if outF, err := curExpr.GetOutputField(); err == nil && outF != nil {
						trCtor, trOK = outF.GetTransform(trName)
					}
					if !trOK {
						trCtor, trOK = transformRegistryLookup(trName)
					}
					if !trOK {
						allTrOK = false
						break
					}
					curExpr = trCtor(curExpr)
				}
				if allTrOK {
					ob := NewOrderBy(curExpr, desc)
					sqlStr, params, err := probe.Compile(ob)
					if err != nil {
						return nil, err
					}
					appendItem(OrderByItem{
						Expr:       ob,
						RawExpr:    F(fieldPath),
						SQL:        sqlStr,
						Params:     params,
						Descending: desc,
					})
					matchedAnnTransform = true
					break
				}
			}
			if matchedAnnTransform {
				continue
			}
			if es, ok := q.ExtraSelect[fieldPath]; ok {
				qn := c.Backend.Operations().QuoteName
				var ob *OrderBy
				if q.ValuesMode && !containsString(q.ValuesSelect, fieldPath) && !q.Distinct {
					ob = NewOrderBy(NewRawSQL(es.SQL, es.Params), desc)
				} else {
					ob = NewOrderBy(NewRawSQL(qn(fieldPath), nil), desc)
				}
				sqlStr, params, err := probe.Compile(ob)
				if err != nil {
					return nil, err
				}
				appendItem(OrderByItem{
					Expr:       ob,
					RawExpr:    F(fieldPath),
					SQL:        sqlStr,
					Params:     params,
					Descending: desc,
				})
				continue
			}
			expanded, err := c.findOrderingName(fieldPath, q.GetMeta(), q.GetInitialAlias(), !desc, nil)
			if err != nil {
				return nil, err
			}
			for _, ob := range expanded {
				if ob == nil {
					randSQL := "RANDOM()"
					if c.Backend != nil {
						randSQL = c.Backend.Operations().RandomFunctionSQL()
					}
					appendItem(OrderByItem{SQL: randSQL})
					continue
				}
				sqlStr, params, err := probe.Compile(ob)
				if err != nil {
					return nil, err
				}
				appendItem(OrderByItem{
					Expr:       ob,
					RawExpr:    F(fieldPath),
					SQL:        sqlStr,
					Params:     params,
					Descending: ob.Descending,
				})
			}
		case *OrderBy:
			res, err := v.ResolveExpression(q, true, nil, false, false)
			if err != nil {
				return nil, err
			}
			obRes := res.(*OrderBy)
			if q.Reversed {
				obRes = obRes.ReverseOrdering()
			}
			if cpExpr, isCP := obRes.Expr.(*ColPairs); isCP {
				for _, col := range cpExpr.GetCols() {
					subOB := &OrderBy{
						Expr:       col,
						Descending: obRes.Descending,
						NullsFirst: obRes.NullsFirst,
						NullsLast:  obRes.NullsLast,
					}
					sqlStr, params, err := probe.Compile(subOB)
					if err != nil {
						return nil, err
					}
					appendItem(OrderByItem{
						Expr:       subOB,
						SQL:        sqlStr,
						Params:     params,
						Descending: subOB.Descending,
					})
				}
				continue
			}
			if q.Distinct && len(q.DistinctFields) == 0 {
				if fExpr, ok := v.Expr.(*FExpr); ok {
					if _, inAnn := c.Annotations[fExpr.Name]; inAnn && !c.hasSelectedColumnNamed(fExpr.Name) {
						obCopy := *obRes
						obCopy.Expr = NewRef(fExpr.Name, obRes.Expr)
						obRes = &obCopy
					}
				}
			}
			sqlStr, params, err := probe.Compile(obRes)
			if err != nil {
				return nil, err
			}
			appendItem(OrderByItem{
				Expr:       obRes,
				RawExpr:    v.Expr,
				SQL:        sqlStr,
				Params:     params,
				Descending: obRes.Descending,
			})
		case Expression:
			if v.ContainsAggregate() {
				if fExpr, isF := v.(*FExpr); isF {
					if _, isAnn := q.Annotations[fExpr.Name]; !isAnn {
						return nil, dberr.NewFieldError(fmt.Sprintf("Using an aggregate in order_by() without also including it in annotate() is not allowed: %v", v), nil)
					}
				} else {
					return nil, dberr.NewFieldError(fmt.Sprintf("Using an aggregate in order_by() without also including it in annotate() is not allowed: %v", v), nil)
				}
			}
			res, err := v.ResolveExpression(q, true, nil, false, false)
			if err != nil {
				return nil, err
			}
			if cpExpr, isCP := res.(*ColPairs); isCP {
				for _, col := range cpExpr.GetCols() {
					ob := NewOrderBy(col, q.Reversed)
					sqlStr, params, err := probe.Compile(ob)
					if err != nil {
						return nil, err
					}
					appendItem(OrderByItem{
						Expr:       ob,
						SQL:        sqlStr,
						Params:     params,
						Descending: q.Reversed,
					})
				}
				continue
			}
			ob := NewOrderBy(res, q.Reversed)
			sqlStr, params, err := probe.Compile(ob)
			if err != nil {
				return nil, err
			}
			appendItem(OrderByItem{
				Expr:       ob,
				RawExpr:    v,
				SQL:        sqlStr,
				Params:     params,
				Descending: q.Reversed,
			})
		default:
			return nil, dberr.NewFieldError(fmt.Sprintf("unsupported OrderBy item %T", item), nil)
		}
	}
	return result, nil
}

func stripOrderByDirection(sqlStr string) string {
	for _, suf := range []string{" NULLS FIRST", " NULLS LAST"} {
		sqlStr = strings.TrimSuffix(sqlStr, suf)
	}
	for _, suf := range []string{" ASC", " DESC"} {
		if strings.HasSuffix(sqlStr, suf) {
			return strings.TrimSuffix(sqlStr, suf)
		}
	}
	return sqlStr
}

func (c *SQLCompiler) hasSelectedColumnNamed(name string) bool {
	for _, si := range c.Select {
		if si.Target != nil && (si.Target.Column() == name || si.Target.Name() == name) {
			return true
		}
	}
	return false
}

func (c *SQLCompiler) findOrderingName(
	name string,
	opts *ModelMeta,
	alias string,
	defaultAsc bool,
	seen map[string]struct{},
) ([]*OrderBy, error) {
	q := c.Query
	if strings.HasPrefix(name, "-") {
		defaultAsc = !defaultAsc
		name = name[1:]
	} else if strings.HasPrefix(name, "+") {
		name = name[1:]
	}
	if name == "?" {
		return []*OrderBy{nil}, nil
	}

	existingInner := make(map[string]struct{})
	for a, entry := range q.AliasMap {
		if entry.GetJoinType() == types.INNER && q.AliasRefcount[a] > 0 {
			existingInner[a] = struct{}{}
		}
	}
	parts := strings.Split(name, LookupSep)
	joinInfo, err := q.SetupJoins(parts, opts, alias, nil, true)
	if err != nil {
		return nil, err
	}

	promoteNew := func(joins []string) {
		var toPromote []string
		for _, a := range joins {
			if _, wasInner := existingInner[a]; !wasInner {
				toPromote = append(toPromote, a)
			}
		}
		if len(toPromote) > 0 {
			q.PromoteJoins(toPromote)
		}
	}

	// If ordering directly by a relation field name (e.g. "author", not "author_id" or "pk"),
	// inherit the target model's Meta.Ordering when defined.
	if len(parts) > 0 && parts[len(parts)-1] != "pk" && !joinInfo.HasTransforms {
		if rf, ok := joinInfo.FinalField.(RelatedField); ok && parts[len(parts)-1] == rf.Name() {
			targetMeta := rf.TargetModelMeta()
			if targetMeta != nil && (len(targetMeta.OrderingExprs) > 0 || len(targetMeta.Ordering) > 0) {
				seenKey := fmt.Sprintf("%p:%s", opts, rf.Name())
				if _, already := seen[seenKey]; already {
					return nil, dberr.NewFieldError("Infinite loop caused by ordering.", nil)
				}
				nextSeen := make(map[string]struct{}, len(seen)+1)
				for k := range seen {
					nextSeen[k] = struct{}{}
				}
				nextSeen[seenKey] = struct{}{}
				targetAlias := joinInfo.Joins[len(joinInfo.Joins)-1]
				// Promote relation joins to LEFT OUTER if nullable so NULL FKs aren't dropped.
				if len(joinInfo.Joins) > 1 {
					promoteNew(joinInfo.Joins[1:])
				}
				var out []*OrderBy
				if len(targetMeta.Ordering) > 0 {
					for _, subOrd := range targetMeta.Ordering {
						subItems, err := c.findOrderingName(subOrd, targetMeta, targetAlias, defaultAsc, nextSeen)
						if err != nil {
							return nil, err
						}
						out = append(out, subItems...)
					}
					return out, nil
				}
			}
		}
	}

	targets, finalAlias, joinList := q.TrimJoins(joinInfo.Targets, joinInfo.Joins, joinInfo.Path)
	if len(joinList) > 1 {
		promoteNew(joinList[1:])
	}
	if len(targets) == 0 {
		return nil, dberr.NewFieldError(fmt.Sprintf("ordering %q resolved to no target columns", name), nil)
	}
	out := make([]*OrderBy, 0, len(targets))
	for _, tgt := range targets {
		expr, err := joinInfo.TransformFunc(tgt, finalAlias)
		if err != nil {
			return nil, err
		}
		out = append(out, NewOrderBy(expr, !defaultAsc))
	}
	return out, nil
}

func isAliasMultivalued(alias string, outer *Query) bool {
	if outer == nil || alias == "" {
		return false
	}
	cur := alias
	for cur != "" {
		entry, ok := outer.AliasMap[cur]
		if !ok {
			return false
		}
		j, isJoin := entry.(*Join)
		if !isJoin {
			return false
		}
		if j.GenericRel != nil || (j.JoinField != nil && (!j.Direct || j.JoinField.InternalType() == "ManyToManyField")) {
			return true
		}
		cur = j.ParentAlias
	}
	return false
}

func collectExternalCols(e Expression, outer *Query, out *[]*Col, seen map[string]struct{}) {
	if e == nil || outer == nil {
		return
	}
	switch v := e.(type) {
	case *Col:
		if _, inOuter := outer.AliasMap[v.Alias]; inOuter {
			key := ""
			if v.Target != nil {
				key = v.Alias + "." + v.Target.Column()
			}
			if key == "" {
				*out = append(*out, v)
			} else if _, dup := seen[key]; !dup {
				seen[key] = struct{}{}
				*out = append(*out, v)
			}
		}
	case *Subquery:
		collectQueryExternalCols(v.Query, outer, out, seen)
	case *Exists:
		collectQueryExternalCols(v.Query, outer, out, seen)
	case *WhereNode:
		for _, ch := range v.Children {
			collectExternalCols(ch, outer, out, seen)
		}
	case *BuiltinLookup:
		collectExternalCols(v.Lhs, outer, out, seen)
		if v.RhsIsExpr {
			if rhsE, ok := v.Rhs.(Expression); ok {
				collectExternalCols(rhsE, outer, out, seen)
			}
		}
	case *InLookup:
		collectExternalCols(v.Lhs, outer, out, seen)
		if v.RhsIsExpr {
			if rhsE, ok := v.Rhs.(Expression); ok {
				collectExternalCols(rhsE, outer, out, seen)
			}
		}
		if items, ok := sliceToAny(v.Rhs); ok {
			for _, it := range items {
				if itE, isE := it.(Expression); isE {
					collectExternalCols(itE, outer, out, seen)
				}
			}
		}
	default:
		for _, src := range e.GetSourceExpressions() {
			collectExternalCols(src, outer, out, seen)
		}
	}
}

func collectQueryExternalCols(q *Query, outer *Query, out *[]*Col, seen map[string]struct{}) {
	if q == nil || outer == nil {
		return
	}
	for _, s := range q.Select {
		collectExternalCols(s, outer, out, seen)
	}
	for _, k := range q.AnnotationOrder {
		collectExternalCols(q.Annotations[k], outer, out, seen)
	}
	collectExternalCols(q.Where, outer, out, seen)
	for _, ob := range q.OrderBy {
		if obExpr, ok := ob.(Expression); ok {
			collectExternalCols(obExpr, outer, out, seen)
		}
	}
	for _, gb := range q.GroupBy {
		collectExternalCols(gb, outer, out, seen)
	}
}

func subqueryGroupByExprs(wrapper Expression, subq *Query, outer *Query) []Expression {
	if outer == nil || subq == nil {
		return []Expression{wrapper}
	}
	var extCols []*Col
	seen := make(map[string]struct{})
	collectQueryExternalCols(subq, outer, &extCols, seen)
	for _, col := range extCols {
		if isAliasMultivalued(col.Alias, outer) {
			return []Expression{wrapper}
		}
	}
	out := make([]Expression, len(extCols))
	for i, col := range extCols {
		out[i] = col
	}
	return out
}

func collectGroupByExprs(e Expression, outer *Query, explicit bool) []Expression {
	if e == nil {
		return nil
	}
	switch v := e.(type) {
	case *Value, *Star, *Aggregate:
		return nil
	case *OrderBy:
		return collectGroupByExprs(v.Expr, outer, explicit)
	case *When:
		var out []Expression
		for _, src := range v.GetSourceExpressions() {
			out = append(out, collectGroupByExprs(src, outer, explicit)...)
		}
		return out
	case *Case:
		if len(v.Cases) == 0 {
			return collectGroupByExprs(v.Default, outer, explicit)
		}
		if !v.ContainsColumnReferences() {
			return nil
		}
		if !v.ContainsAggregate() {
			return []Expression{v}
		}
		var out []Expression
		for _, src := range v.GetSourceExpressions() {
			out = append(out, collectGroupByExprs(src, outer, explicit)...)
		}
		return out
	case *Ref:
		return collectGroupByExprs(v.Source, outer, explicit)
	case *Window:
		cols := v.GetGroupByCols()
		out := make([]Expression, len(cols))
		for i, col := range cols {
			out[i] = col
		}
		return out
	case *Func:
		if strings.EqualFold(v.Function, "RANDOM") {
			return nil
		}
		if !v.ContainsAggregate() {
			return []Expression{v}
		}
		var out []Expression
		for _, src := range v.GetSourceExpressions() {
			out = append(out, collectGroupByExprs(src, outer, explicit)...)
		}
		return out
	case *Col, *RawSQL:
		return []Expression{v}
	case *Subquery:
		if explicit {
			return []Expression{v}
		}
		return subqueryGroupByExprs(v, v.Query, outer)
	case *Exists:
		if explicit {
			return []Expression{v}
		}
		return subqueryGroupByExprs(v, v.Query, outer)
	default:
		if !e.ContainsAggregate() {
			return []Expression{e}
		}
		var out []Expression
		for _, src := range e.GetSourceExpressions() {
			out = append(out, collectGroupByExprs(src, outer, explicit)...)
		}
		return out
	}
}

func containsAggregateOrAggRef(e Expression) bool {
	if e == nil {
		return false
	}
	if e.ContainsAggregate() {
		return true
	}
	if r, ok := e.(*Ref); ok && r != nil {
		if r.Source != nil && containsAggregateOrAggRef(r.Source) {
			return true
		}
	}
	for _, src := range e.GetSourceExpressions() {
		if containsAggregateOrAggRef(src) {
			return true
		}
	}
	return false
}

// GetGroupBy computes GROUP BY items when aggregates or explicit GroupBy are present.
func (c *SQLCompiler) GetGroupBy(selectItems []SelectItem, orderBy []OrderByItem) ([]SelectItem, error) {
	q := c.Query
	if q.IsSummaryOnly {
		return nil, nil
	}
	needsGroupBy := q.GroupByAll || len(q.GroupBy) > 0
	if !needsGroupBy {
		for _, item := range selectItems {
			if item.Expr != nil && item.Expr.ContainsAggregate() {
				needsGroupBy = true
				break
			}
		}
	}
	if !needsGroupBy && q.Where != nil && q.Where.ContainsAggregate() {
		needsGroupBy = true
	}
	if !needsGroupBy {
		return nil, nil
	}

	var exprs []Expression
	groupByRefs := make(map[string]struct{})
	if len(q.GroupBy) > 0 {
		for _, g := range q.GroupBy {
			if r, ok := g.(*Ref); ok && r != nil && r.Refs != "" {
				groupByRefs[r.Refs] = struct{}{}
			}
			exprs = append(exprs, collectGroupByExprs(g, q, true)...)
		}
		for _, item := range selectItems {
			if item.Expr == nil {
				continue
			}
			if item.ColAlias != "" {
				if _, already := groupByRefs[item.ColAlias]; already {
					continue
				}
			}
			exprs = append(exprs, collectGroupByExprs(item.Expr, q, false)...)
		}
	} else {
		for _, item := range selectItems {
			if item.Expr == nil {
				continue
			}
			exprs = append(exprs, collectGroupByExprs(item.Expr, q, false)...)
		}
	}

	for _, ob := range orderBy {
		if ob.Expr == nil {
			continue
		}
		if obWrap, ok := ob.Expr.(*OrderBy); ok {
			if _, isRef := obWrap.Expr.(*Ref); isRef {
				continue
			}
		} else if _, isRef := ob.Expr.(*Ref); isRef {
			continue
		}
		exprs = append(exprs, collectGroupByExprs(ob.Expr, q, false)...)
	}

	_, havingNode, _, _ := q.Where.SplitHavingQualify(false, true)
	if havingNode != nil {
		for _, hc := range havingNode.GetGroupByCols() {
			if hc != nil {
				exprs = append(exprs, hc)
			}
		}
	}

	if len(exprs) == 0 {
		return nil, nil
	}

	// Functional dependency reduction on PostgreSQL: when a table's primary key is in GROUP BY,
	// non-PK columns from that same table alias (outside HAVING) are functionally dependent.
	if c.Backend != nil && c.Backend.Features().AllowsGroupBySelectedPKs() {
		havingCols := make(map[string]struct{})
		if havingNode != nil {
			for _, hc := range havingNode.GetGroupByCols() {
				if hc != nil && hc.Target != nil {
					havingCols[hc.Alias+"."+hc.Target.Column()] = struct{}{}
				}
			}
		}
		pkSet := make(map[*Col]struct{})
		pkAliases := make(map[string]struct{})
		for _, expr := range exprs {
			if col, ok := expr.(*Col); ok && col != nil && col.Target != nil && col.Target.IsPrimaryKey() {
				if col.Target.ModelMeta() == nil || col.Target.ModelMeta().Managed || q.AllowsGroupBySelectedPKsUnmanaged {
					pkSet[col] = struct{}{}
					pkAliases[col.Alias] = struct{}{}
				}
			}
		}
		if len(pkAliases) > 0 {
			collapsed := make([]Expression, 0, len(exprs))
			for _, expr := range exprs {
				col, isCol := expr.(*Col)
				if !isCol || col == nil {
					collapsed = append(collapsed, expr)
					continue
				}
				if _, isPK := pkSet[col]; isPK {
					collapsed = append(collapsed, expr)
					continue
				}
				if col.Target != nil {
					if _, inHaving := havingCols[col.Alias+"."+col.Target.Column()]; inHaving {
						collapsed = append(collapsed, expr)
						continue
					}
				}
				if _, hasPK := pkAliases[col.Alias]; !hasPK {
					collapsed = append(collapsed, expr)
				}
			}
			exprs = collapsed
		}
	}

	probe := NewSQLCompiler(c.Query, c.Backend)
	out := make([]SelectItem, 0, len(exprs))
	seen := make(map[string]struct{}, len(exprs))
	for _, expr := range exprs {
		sqlStr, params, err := probe.compileGroupByExpr(expr)
		if err != nil {
			return nil, err
		}
		if sqlStr == "" {
			continue
		}
		key := sqlStr + "|" + fmt.Sprintf("%#v", params)
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, SelectItem{
			Expr:   expr,
			SQL:    sqlStr,
			Params: params,
		})
	}
	return out, nil
}

func (c *SQLCompiler) compileGroupByExpr(expr Expression) (string, []any, error) {
	sqlStr, params, err := c.Compile(expr)
	if err == dberr.ErrEmptyResultSet || err == dberr.ErrFullResultSet {
		return "", nil, nil
	}
	return sqlStr, params, err
}

func (c *SQLCompiler) getDistinct() ([]string, []any, error) {
	q := c.Query
	opts := q.GetMeta()
	var result []string
	var params []any
	for _, name := range q.DistinctFields {
		if ann, ok := q.Annotations[name]; ok {
			if q.AnnotationMask != nil && !q.AnnotationMask[name] {
				return nil, nil, dberr.NewFieldError(fmt.Sprintf("Cannot resolve keyword %q into field.", name), nil)
			}
			sqlStr, p, err := c.Compile(ann)
			if err != nil {
				return nil, nil, err
			}
			result = append(result, sqlStr)
			params = append(params, p...)
			continue
		}
		if opts == nil {
			return nil, nil, dberr.NewFieldError(fmt.Sprintf("Cannot resolve keyword %q into field.", name), nil)
		}
		parts := strings.Split(name, LookupSep)
		joinInfo, err := q.SetupJoins(parts, opts, q.GetInitialAlias(), nil, true)
		if err != nil {
			return nil, nil, err
		}
		targets, alias, _ := q.TrimJoins(joinInfo.Targets, joinInfo.Joins, joinInfo.Path)
		for _, target := range targets {
			expr, err := joinInfo.TransformFunc(target, alias)
			if err != nil {
				return nil, nil, err
			}
			sqlStr, p, err := c.Compile(expr)
			if err != nil {
				return nil, nil, err
			}
			result = append(result, sqlStr)
			params = append(params, p...)
		}
	}
	return result, params, nil
}

// GetFromClause builds the FROM and JOIN clauses for active aliases (refcount > 0).
func (c *SQLCompiler) GetFromClause() ([]string, []any, error) {
	var result []string
	var params []any
	q := c.Query
	activeTables := make(map[string]struct{}, len(q.AliasOrder))
	for _, alias := range q.AliasOrder {
		if q.AliasRefcount[alias] <= 0 {
			continue
		}
		entry, ok := q.AliasMap[alias]
		if !ok {
			continue
		}
		activeTables[entry.GetTableName()] = struct{}{}
		sqlStr, p, err := entry.AsSQL(c, c.Backend)
		if err != nil {
			return nil, nil, err
		}
		result = append(result, sqlStr)
		params = append(params, p...)
	}
	for _, tbl := range q.ExtraTables {
		if tbl == "" {
			continue
		}
		if _, exists := activeTables[tbl]; exists {
			continue
		}
		qn := tbl
		if c.Backend != nil {
			qn = c.Backend.Operations().QuoteName(tbl)
		}
		result = append(result, ", "+qn)
	}
	return result, params, nil
}

// AsSQL compiles the Query into a complete SELECT SQL statement and parameter slice.
func (c *SQLCompiler) AsSQL(withLimits bool, withColAliases bool) (string, []any, error) {
	q := c.Query
	if len(q.CombinedQueries) > 0 && q.Combinator != "" {
		return c.compileCombinedQuery(withLimits)
	}

	if q.IsEmpty() && !c.IgnoreEmptyElision {
		return "", nil, dberr.ErrEmptyResultSet
	}

	q.GetInitialAlias()
	refcountsBefore := make(map[string]int, len(q.AliasRefcount))
	for a, cnt := range q.AliasRefcount {
		refcountsBefore[a] = cnt
	}
	defer func() {
		for a := range q.AliasRefcount {
			q.AliasRefcount[a] = refcountsBefore[a]
		}
	}()

	selItems, orderBy, groupBy, err := c.PreSQLSetup(withColAliases)
	if err != nil {
		return "", nil, err
	}

	whereNode, havingNode, qualifyNode, err := q.Where.SplitHavingQualify(false, len(groupBy) > 0)
	if err != nil {
		return "", nil, err
	}
	c.WhereNode = whereNode
	c.HavingNode = havingNode
	c.QualifyNode = qualifyNode

	if c.Backend != nil && c.Backend.Vendor() == "postgresql" {
		for _, item := range selItems {
			if strings.Contains(item.ColAlias, "$") {
				return "", nil, dberr.NewFieldError("Dollar signs are not permitted in column aliases on PostgreSQL.", nil)
			}
		}
		for frAlias := range q.FilteredRelations {
			if strings.Contains(frAlias, "$") {
				return "", nil, dberr.NewFieldError("Dollar signs are not permitted in column aliases on PostgreSQL.", nil)
			}
		}
		for _, alias := range q.AliasOrder {
			if q.AliasRefcount[alias] > 0 && strings.Contains(alias, "$") {
				return "", nil, dberr.NewFieldError("Dollar signs are not permitted in column aliases on PostgreSQL.", nil)
			}
		}
	}

	if qualifyNode != nil && len(qualifyNode.Children) > 0 && (c.Backend == nil || !c.Backend.Features().SupportsWindowQualify()) {
		return c.compileQualifySQL(withLimits, withColAliases, selItems, orderBy, whereNode, havingNode, qualifyNode)
	}

	var params []any
	var distinctSQLs []string
	var distinctParams []any
	if q.Distinct && len(q.DistinctFields) > 0 && c.Backend != nil && c.Backend.Features().CanDistinctOnFields() {
		if len(groupBy) > 0 {
			return "", nil, dberr.NewNotSupportedError("annotate() + distinct(fields) is not implemented.", nil)
		}
		for _, ann := range q.Annotations {
			if ann != nil && ann.ContainsAggregate() {
				return "", nil, dberr.NewNotSupportedError("annotate() + distinct(fields) is not implemented.", nil)
			}
		}
		var err error
		distinctSQLs, distinctParams, err = c.getDistinct()
		if err != nil {
			return "", nil, err
		}
	}

	// Compile SELECT expressions
	var selectSQLs []string
	isPG := c.Backend != nil && c.Backend.Vendor() == "postgresql"
	selectedExprPos := make(map[string]int, len(selItems))
	if isPG {
		c.recordSelectParams = true
		c.selectParamMap = make(map[string]string)
	}
	for i, item := range selItems {
		if item.Expr != nil {
			if _, err := item.Expr.GetOutputField(); err != nil {
				c.recordSelectParams = false
				return "", nil, err
			}
			if item.ColAlias != "" {
				if fp, ok := c.exprFingerprint(item.Expr); ok {
					if _, exists := selectedExprPos[fp]; !exists {
						selectedExprPos[fp] = i + 1
					}
				}
			}
		}
		exprSQL, exprParams, err := c.Compile(item.Expr)
		if err == dberr.ErrEmptyResultSet {
			if val, ok := emptyResultSetValue(item.Expr); ok {
				exprSQL, exprParams, err = c.Compile(NewValue(val))
			} else {
				exprSQL, exprParams, err = "0", nil, nil
			}
		} else if err == dberr.ErrFullResultSet {
			exprSQL, exprParams, err = c.Compile(NewValue(true))
		}
		if err != nil {
			c.recordSelectParams = false
			return "", nil, err
		}
		if item.Expr != nil {
			exprSQL, exprParams = item.Expr.SelectFormat(c, exprSQL, exprParams)
		}
		if item.ColAlias != "" {
			exprSQL = fmt.Sprintf("%s AS %s", exprSQL, c.Backend.Operations().QuoteName(item.ColAlias))
		}
		selectSQLs = append(selectSQLs, exprSQL)
		params = append(params, exprParams...)
	}
	c.recordSelectParams = false

	var result []string
	result = append(result, "SELECT")
	if q.Distinct {
		if len(distinctSQLs) > 0 {
			result = append(result, fmt.Sprintf("DISTINCT ON (%s)", strings.Join(distinctSQLs, ", ")))
			if len(distinctParams) > 0 {
				params = append(append([]any(nil), distinctParams...), params...)
			}
		} else {
			result = append(result, "DISTINCT")
		}
	}
	if len(selectSQLs) == 0 {
		result = append(result, "1")
	} else {
		result = append(result, strings.Join(selectSQLs, ", "))
	}

	// FROM & JOIN
	fromClauses, fromParams, err := c.GetFromClause()
	if err != nil {
		return "", nil, err
	}
	if len(fromClauses) > 0 {
		result = append(result, "FROM", strings.Join(fromClauses, " "))
		params = append(params, fromParams...)
	}

	// WHERE
	if whereNode != nil && len(whereNode.Children) > 0 {
		whereSQL, whereParams, err := c.Compile(whereNode)
		if err == nil && whereSQL != "" {
			result = append(result, "WHERE", whereSQL)
			params = append(params, whereParams...)
		} else if err == dberr.ErrEmptyResultSet && c.IgnoreEmptyElision {
			result = append(result, "WHERE", "0 = 1")
		} else if err != nil && err != dberr.ErrFullResultSet {
			return "", nil, err
		}
	}

	if isPG {
		c.reuseSelectParams = true
		defer func() { c.reuseSelectParams = false }()
	}

	// GROUP BY
	if len(groupBy) > 0 {
		gbSQLs := make([]string, 0, len(groupBy))
		seenGB := make(map[string]struct{}, len(groupBy))
		for _, gb := range groupBy {
			var s string
			var p []any
			usedOrdinal := false
			if gb.Expr != nil {
				if fp, ok := c.exprFingerprint(gb.Expr); ok {
					if pos, found := selectedExprPos[fp]; found {
						s = fmt.Sprintf("%d", pos)
						usedOrdinal = true
					}
				}
				if !usedOrdinal {
					var err error
					s, p, err = c.compileGroupByExpr(gb.Expr)
					if err != nil {
						return "", nil, err
					}
					if s == "" {
						continue
					}
				}
			} else {
				s = gb.SQL
				p = gb.Params
			}
			key := s + "|" + fmt.Sprintf("%#v", p)
			if _, dup := seenGB[key]; dup {
				continue
			}
			seenGB[key] = struct{}{}
			gbSQLs = append(gbSQLs, s)
			params = append(params, p...)
		}
		if len(gbSQLs) > 0 {
			result = append(result, "GROUP BY", strings.Join(gbSQLs, ", "))
		}
	}

	// HAVING
	if havingNode != nil && len(havingNode.Children) > 0 {
		havingSQL, havingParams, err := c.Compile(havingNode)
		if err == nil && havingSQL != "" {
			result = append(result, "HAVING", havingSQL)
			params = append(params, havingParams...)
		} else if err != nil && err != dberr.ErrFullResultSet {
			return "", nil, err
		}
	}

	// QUALIFY
	if qualifyNode != nil && len(qualifyNode.Children) > 0 {
		qSQL, qParams, err := c.Compile(qualifyNode)
		if err == nil && qSQL != "" {
			result = append(result, "QUALIFY", qSQL)
			params = append(params, qParams...)
		} else if err != nil && err != dberr.ErrFullResultSet {
			return "", nil, err
		}
	}

	// ORDER BY
	if len(orderBy) > 0 {
		obSQLs := make([]string, 0, len(orderBy))
		for _, ob := range orderBy {
			if ob.Expr != nil {
				if len(groupBy) > 0 && c.Backend != nil && c.Backend.Vendor() == "postgresql" {
					if obWrap, isOB := ob.Expr.(*OrderBy); isOB && obWrap.Expr != nil {
						if fp, ok := c.exprFingerprint(obWrap.Expr); ok {
							if pos, found := selectedExprPos[fp]; found {
								ordStr := fmt.Sprintf("%d", pos)
								if obWrap.Descending {
									ordStr += " DESC"
								}
								if obWrap.NullsFirst {
									ordStr += " NULLS FIRST"
								} else if obWrap.NullsLast {
									ordStr += " NULLS LAST"
								}
								obSQLs = append(obSQLs, ordStr)
								continue
							}
						}
					}
				}
				s, p, err := c.Compile(ob.Expr)
				if err != nil {
					return "", nil, err
				}
				obSQLs = append(obSQLs, s)
				params = append(params, p...)
			} else {
				obSQLs = append(obSQLs, ob.SQL)
				params = append(params, ob.Params...)
			}
		}
		result = append(result, "ORDER BY", strings.Join(obSQLs, ", "))
	}

	// LIMIT / OFFSET
	if withLimits && (q.HighMark != nil || q.LowMark > 0) {
		limit := int64(-1)
		if q.HighMark != nil {
			limit = *q.HighMark - q.LowMark
			if limit < 0 {
				limit = 0
			}
		}
		if c.Backend != nil {
			loSQL := c.Backend.Operations().LimitOffsetSQL(limit, q.LowMark)
			if loSQL != "" {
				result = append(result, loSQL)
			}
		} else if limit >= 0 {
			result = append(result, fmt.Sprintf("LIMIT %d", limit))
		}
	}

	// FOR UPDATE
	if q.SelectForUpdate && c.Backend != nil && c.Backend.Features().SupportsSelectForUpdate() {
		features := c.Backend.Features()
		if withLimits && (q.HighMark != nil || q.LowMark > 0) && !features.SupportsSelectForUpdateWithLimit() {
			return "", nil, dberr.NewNotSupportedError("LIMIT/OFFSET is not supported with select_for_update on this database backend.", nil)
		}
		if q.ForUpdateNowait && !features.SupportsSelectForUpdateNowait() {
			return "", nil, dberr.NewNotSupportedError("NOWAIT is not supported on this database backend.", nil)
		}
		if q.ForUpdateSkipLock && !features.SupportsSelectForUpdateSkipLocked() {
			return "", nil, dberr.NewNotSupportedError("SKIP LOCKED is not supported on this database backend.", nil)
		}
		if len(q.ForUpdateOf) > 0 && !features.SupportsSelectForUpdateOf() {
			return "", nil, dberr.NewNotSupportedError("FOR UPDATE OF is not supported on this database backend.", nil)
		}
		if q.ForUpdateNoKey && c.Backend.Vendor() != "postgresql" {
			return "", nil, dberr.NewNotSupportedError("FOR NO KEY UPDATE is not supported on this database backend.", nil)
		}
		var ofArgs []string
		if len(q.ForUpdateOf) > 0 {
			var err error
			ofArgs, err = c.getSelectForUpdateOfArguments()
			if err != nil {
				return "", nil, err
			}
		}
		fuSQL := c.Backend.Operations().ForUpdateSQL(q.ForUpdateNowait, q.ForUpdateSkipLock, ofArgs, q.ForUpdateNoKey)
		if fuSQL != "" {
			result = append(result, fuSQL)
		}
	}

	return strings.Join(result, " "), params, nil
}

func (c *SQLCompiler) getSelectForUpdateOfArguments() ([]string, error) {
	if c.KlassInfo == nil {
		return nil, nil
	}

	getParentKlassInfos := func(ki *KlassInfo) []*KlassInfo {
		if ki == nil || ki.Model == nil {
			return nil
		}
		concreteModel := ki.Model.GetConcreteModel()
		if concreteModel == nil || len(concreteModel.Parents) == 0 {
			return nil
		}
		var out []*KlassInfo
		for _, parentModel := range concreteModel.orderedParents() {
			parentLink := concreteModel.Parents[parentModel]
			if parentLink == nil {
				continue
			}
			allParentSet := map[*ModelMeta]struct{}{parentModel: {}}
			for _, ap := range parentModel.GetParentList() {
				allParentSet[ap] = struct{}{}
			}
			var selFields []int
			for _, idx := range ki.SelectFields {
				if idx < 0 || idx >= len(c.Select) {
					continue
				}
				col, ok := c.Select[idx].Expr.(*Col)
				if !ok || col.Target == nil {
					continue
				}
				tm := col.Target.ModelMeta()
				if _, ok := allParentSet[tm]; ok {
					selFields = append(selFields, idx)
				}
			}
			out = append(out, &KlassInfo{
				Model:        parentModel,
				Field:        parentLink,
				Reverse:      false,
				SelectFields: selFields,
			})
		}
		return out
	}

	getFirstSelectedColFromModel := func(ki *KlassInfo) *Col {
		if ki == nil || ki.Model == nil {
			return nil
		}
		concreteModel := ki.Model.GetConcreteModel()
		for _, idx := range ki.SelectFields {
			if idx < 0 || idx >= len(c.Select) {
				continue
			}
			col, ok := c.Select[idx].Expr.(*Col)
			if !ok || col.Target == nil {
				continue
			}
			if col.Target.ModelMeta() == concreteModel {
				return col
			}
		}
		return nil
	}

	klassRelationName := func(ki *KlassInfo) string {
		if ki == nil {
			return ""
		}
		if ki.Reverse {
			if ki.ReverseRel != nil && ki.ReverseRel.QueryName() != "" {
				return ki.ReverseRel.QueryName()
			}
			if ki.RemoteName != "" {
				return ki.RemoteName
			}
			if ki.Field != nil {
				return ki.Field.Name()
			}
			return ""
		}
		if ki.RemoteName != "" {
			return ki.RemoteName
		}
		if ki.Field != nil {
			return ki.Field.Name()
		}
		return ""
	}

	getFieldChoices := func() []string {
		type queueItem struct {
			parentPath []string
			ki         *KlassInfo
		}
		queue := []queueItem{{parentPath: nil, ki: c.KlassInfo}}
		var choices []string
		for len(queue) > 0 {
			item := queue[0]
			queue = queue[1:]
			var path []string
			if item.parentPath == nil {
				path = nil
				choices = append(choices, "self")
			} else {
				name := klassRelationName(item.ki)
				path = append(append([]string(nil), item.parentPath...), name)
				choices = append(choices, strings.Join(path, LookupSep))
			}
			for _, pki := range getParentKlassInfos(item.ki) {
				queue = append(queue, queueItem{parentPath: path, ki: pki})
			}
			for _, rki := range item.ki.RelatedKlasses {
				queue = append(queue, queueItem{parentPath: path, ki: rki})
			}
		}
		return choices
	}

	var result []string
	var invalidNames []string
	for _, name := range c.Query.ForUpdateOf {
		ki := c.KlassInfo
		if name != "self" {
			parts := strings.Split(name, LookupSep)
			for _, part := range parts {
				candidates := make([]*KlassInfo, 0, len(ki.RelatedKlasses)+2)
				candidates = append(candidates, ki.RelatedKlasses...)
				candidates = append(candidates, getParentKlassInfos(ki)...)
				var matched *KlassInfo
				for _, rki := range candidates {
					if klassRelationName(rki) == part {
						matched = rki
						break
					}
				}
				ki = matched
				if ki == nil {
					break
				}
			}
			if ki == nil {
				invalidNames = append(invalidNames, name)
				continue
			}
		}
		col := getFirstSelectedColFromModel(ki)
		if col != nil {
			result = append(result, c.QuoteNameUnlessAlias(col.Alias))
		}
	}
	if len(invalidNames) > 0 {
		return nil, dberr.NewFieldError(
			fmt.Sprintf(
				"Invalid field name(s) given in select_for_update(of=(...)): %s. Only relational fields followed in the query are allowed. Choices are: %s.",
				strings.Join(invalidNames, ", "),
				strings.Join(getFieldChoices(), ", "),
			),
			nil,
		)
	}
	return result, nil
}

func selectItemOutputName(si SelectItem, idx int) string {
	if si.ColAlias != "" {
		return si.ColAlias
	}
	if si.Target != nil {
		return si.Target.Column()
	}
	return fmt.Sprintf("col%d", idx+1)
}

func (c *SQLCompiler) exprFingerprint(expr Expression) (string, bool) {
	if expr == nil {
		return "", false
	}
	probe := NewSQLCompiler(c.Query, c.Backend)
	sqlStr, params, err := probe.Compile(expr)
	if err != nil {
		return "", false
	}
	return sqlStr + "|" + fmt.Sprintf("%#v", params), true
}

func (c *SQLCompiler) compileQualifySQL(
	withLimits bool,
	withColAliases bool,
	selItems []SelectItem,
	orderBy []OrderByItem,
	whereNode *WhereNode,
	havingNode *WhereNode,
	qualifyNode *WhereNode,
) (string, []any, error) {
	q := c.Query
	innerSelItems := selItems
	if !withColAliases {
		origSelect := c.Select
		origKlass := c.KlassInfo
		origAnn := c.Annotations
		origColCount := c.ColCount
		var err error
		innerSelItems, _, _, err = c.GetSelect(true)
		c.Select = origSelect
		c.KlassInfo = origKlass
		c.Annotations = origAnn
		c.ColCount = origColCount
		if err != nil {
			return "", nil, err
		}
	}

	innerQuery := q.Clone()
	innerQuery.Subquery = true
	innerQuery.Where = NewWhereNode()
	if whereNode != nil && len(whereNode.Children) > 0 {
		innerQuery.Where.Add(whereNode.Clone(), types.AND)
	}
	if havingNode != nil && len(havingNode.Children) > 0 {
		innerQuery.Where.Add(havingNode.Clone(), types.AND)
	}
	innerQuery.ClearOrdering(true, true)

	selectAliases := make(map[string]struct{}, len(innerSelItems))
	selectByKey := make(map[string]string, len(innerSelItems))
	for i, si := range innerSelItems {
		outName := selectItemOutputName(si, i)
		selectAliases[outName] = struct{}{}
		if key, ok := c.exprFingerprint(si.Expr); ok {
			if _, exists := selectByKey[key]; !exists {
				selectByKey[key] = outName
			}
		}
	}

	qualAliases := make(map[string]struct{})
	replacements := make(map[string]string)

	var rewriteExpr func(e Expression) Expression
	rewriteExpr = func(e Expression) Expression {
		if e == nil {
			return nil
		}
		switch v := e.(type) {
		case *WhereNode:
			cp := NewWhereNodeWith(make([]Expression, len(v.Children)), v.Connector, v.Negated)
			cp.Resolved = v.Resolved
			for i, child := range v.Children {
				cp.Children[i] = rewriteExpr(child)
			}
			return cp
		case Lookup:
			cp := v.Clone()
			srcs := cp.GetSourceExpressions()
			newSrcs := make([]Expression, len(srcs))
			for i, s := range srcs {
				newSrcs[i] = rewriteExpr(s)
			}
			cp.SetSourceExpressions(newSrcs)
			return cp
		case *Ref:
			if _, ok := selectAliases[v.Refs]; ok {
				return v
			}
			if v.Source != nil {
				return rewriteExpr(v.Source)
			}
			return v
		case *OrderBy:
			cp := v.Clone().(*OrderBy)
			cp.Expr = rewriteExpr(cp.Expr)
			return cp
		}

		if !e.ContainsOverClause() && !e.ContainsColumnReferences() && !e.ContainsAggregate() {
			return e
		}
		key, ok := c.exprFingerprint(e)
		if !ok {
			return e
		}
		if alias, found := selectByKey[key]; found {
			return NewRef(alias, e)
		}
		if alias, found := replacements[key]; found {
			return NewRef(alias, e)
		}
		qualAlias := fmt.Sprintf("qual%d", len(qualAliases))
		qualAliases[qualAlias] = struct{}{}
		replacements[key] = qualAlias
		if _, exists := innerQuery.Annotations[qualAlias]; !exists {
			innerQuery.AnnotationOrder = append(innerQuery.AnnotationOrder, qualAlias)
		}
		innerQuery.Annotations[qualAlias] = e.Clone()
		if innerQuery.AnnotationMask != nil {
			innerQuery.AnnotationMask[qualAlias] = true
		}
		return NewRef(qualAlias, e)
	}

	rewrittenQualify := rewriteExpr(qualifyNode)

	var rewrittenOrderBy []Expression
	var rawOrderItems []OrderByItem
	orderUsesQualAlias := false
	for _, ob := range orderBy {
		if ob.Expr == nil {
			rawOrderItems = append(rawOrderItems, ob)
			continue
		}
		rw := rewriteExpr(ob.Expr)
		rewrittenOrderBy = append(rewrittenOrderBy, rw)
		if obExpr, ok := rw.(*OrderBy); ok {
			if ref, isRef := obExpr.Expr.(*Ref); isRef {
				if _, isQual := qualAliases[ref.Refs]; isQual {
					orderUsesQualAlias = true
				}
			}
		}
	}

	innerCompiler := NewSQLCompiler(innerQuery, c.Backend)
	innerCompiler.ParamOffset = c.ParamCount
	innerCompiler.ParamCount = c.ParamCount
	innerSQL, innerParams, err := innerCompiler.AsSQL(false, true)
	if err != nil {
		return "", nil, err
	}
	c.ParamCount = innerCompiler.ParamCount

	qualifySQL, qualifyParams, err := c.Compile(rewrittenQualify)
	if err != nil {
		if err == dberr.ErrEmptyResultSet {
			return "", nil, dberr.ErrEmptyResultSet
		}
		if err != dberr.ErrFullResultSet {
			return "", nil, err
		}
		qualifySQL = ""
		qualifyParams = nil
	}

	params := append([]any(nil), innerParams...)
	qualifyAlias := c.QuoteNameUnlessAlias("qualify")
	var sqlStr string
	if qualifySQL != "" {
		sqlStr = fmt.Sprintf("SELECT * FROM (%s) %s WHERE %s", innerSQL, qualifyAlias, qualifySQL)
		params = append(params, qualifyParams...)
	} else {
		sqlStr = fmt.Sprintf("SELECT * FROM (%s) %s", innerSQL, qualifyAlias)
	}

	compileOrderClause := func() (string, []any, error) {
		var obSQLs []string
		var obParams []any
		for _, rw := range rewrittenOrderBy {
			s, p, err := c.Compile(rw)
			if err != nil {
				return "", nil, err
			}
			obSQLs = append(obSQLs, s)
			obParams = append(obParams, p...)
		}
		for _, raw := range rawOrderItems {
			obSQLs = append(obSQLs, raw.SQL)
			obParams = append(obParams, raw.Params...)
		}
		if len(obSQLs) == 0 {
			return "", nil, nil
		}
		return "ORDER BY " + strings.Join(obSQLs, ", "), obParams, nil
	}

	if len(qualAliases) > 0 {
		if orderUsesQualAlias {
			obClause, obParams, err := compileOrderClause()
			if err != nil {
				return "", nil, err
			}
			if obClause != "" {
				sqlStr += " " + obClause
				params = append(params, obParams...)
			}
		}
		projCols := make([]string, len(innerSelItems))
		for i, si := range innerSelItems {
			projCols[i] = c.QuoteNameUnlessAlias(selectItemOutputName(si, i))
		}
		maskAlias := c.QuoteNameUnlessAlias("qualify_mask")
		sqlStr = fmt.Sprintf("SELECT %s FROM (%s) %s", strings.Join(projCols, ", "), sqlStr, maskAlias)
		if !orderUsesQualAlias {
			obClause, obParams, err := compileOrderClause()
			if err != nil {
				return "", nil, err
			}
			if obClause != "" {
				sqlStr += " " + obClause
				params = append(params, obParams...)
			}
		}
	} else {
		obClause, obParams, err := compileOrderClause()
		if err != nil {
			return "", nil, err
		}
		if obClause != "" {
			sqlStr += " " + obClause
			params = append(params, obParams...)
		}
	}

	if withLimits && (q.HighMark != nil || q.LowMark > 0) {
		limit := int64(-1)
		if q.HighMark != nil {
			limit = *q.HighMark - q.LowMark
			if limit < 0 {
				limit = 0
			}
		}
		if c.Backend != nil {
			if loSQL := c.Backend.Operations().LimitOffsetSQL(limit, q.LowMark); loSQL != "" {
				sqlStr += " " + loSQL
			}
		} else if limit >= 0 {
			sqlStr += fmt.Sprintf(" LIMIT %d", limit)
		}
	}

	return sqlStr, params, nil
}

func propagateValuesToSubquery(subQ *Query, fields []string) error {
	if subQ == nil || subQ.ValuesMode {
		return nil
	}
	if subQ.Combinator != "" && len(subQ.CombinedQueries) > 0 {
		subQ.ValuesMode = true
		subQ.ValuesSelect = append([]string(nil), fields...)
		for _, child := range subQ.CombinedQueries {
			if err := propagateValuesToSubquery(child, fields); err != nil {
				return err
			}
		}
		return nil
	}
	if len(fields) > 0 && len(subQ.Annotations) > 0 {
		mask := make(map[string]bool)
		for _, f := range fields {
			parts := strings.Split(f, LookupSep)
			for i := len(parts); i >= 1; i-- {
				cand := strings.Join(parts[:i], LookupSep)
				if _, ok := subQ.Annotations[cand]; ok {
					mask[cand] = true
					break
				}
			}
		}
		subQ.AnnotationMask = mask
	}
	subQ.clearSelectFields()
	return subQ.AddFields(fields, true)
}

func firstLeafSelect(pq *Query, b backend.Backend) ([]SelectItem, *KlassInfo, map[string]int, error) {
	if pq == nil {
		return nil, nil, nil, nil
	}
	if pq.Combinator != "" && len(pq.CombinedQueries) > 0 {
		return firstLeafSelect(pq.CombinedQueries[0], b)
	}
	sc := NewSQLCompiler(pq, b)
	sc.ForceAllColAliases = true
	return sc.GetSelect(true)
}

func addCombinedOrderByAnnotation(pq *Query, colAlias string, rawExpr Expression) error {
	if pq == nil {
		return nil
	}
	if pq.Combinator != "" && len(pq.CombinedQueries) > 0 {
		for _, child := range pq.CombinedQueries {
			if err := addCombinedOrderByAnnotation(child, colAlias, rawExpr); err != nil {
				return err
			}
		}
		return nil
	}
	var resolved Expression
	var err error
	if fExpr, ok := rawExpr.(*FExpr); ok {
		if es, isExtra := pq.ExtraSelect[fExpr.Name]; isExtra {
			resolved = NewRawSQL(es.SQL, es.Params)
		}
	}
	if resolved == nil {
		resolved, err = rawExpr.ResolveExpression(pq, true, nil, false, false)
		if err != nil {
			return err
		}
	}
	if pq.Annotations == nil {
		pq.Annotations = make(map[string]Expression)
	}
	pq.Annotations[colAlias] = resolved
	if !containsString(pq.AnnotationOrder, colAlias) {
		pq.AnnotationOrder = append(pq.AnnotationOrder, colAlias)
	}
	if pq.AnnotationMask != nil {
		pq.AnnotationMask[colAlias] = true
	}
	return nil
}

func wrapCombinedPartSQL(sqlStr string, pq *Query, parent *Query, useParens, supportsSliceOrder bool) string {
	if pq.Combinator != "" {
		if !useParens {
			sqlStr = "SELECT * FROM (" + sqlStr + ")"
		} else if parent.Subquery || !supportsSliceOrder {
			sqlStr = "(" + sqlStr + ")"
		}
	} else if parent.Subquery && supportsSliceOrder {
		sqlStr = "(" + sqlStr + ")"
	} else if pq.IsSliced() && !supportsSliceOrder {
		sqlStr = "SELECT * FROM (" + sqlStr + ")"
	}
	if !parent.Subquery && supportsSliceOrder {
		sqlStr = "(" + sqlStr + ")"
	}
	return sqlStr
}

func (c *SQLCompiler) compileCombinedQuery(withLimits bool) (string, []any, error) {
	q := c.Query
	op := strings.ToUpper(q.Combinator)
	if op == "INTERSECTION" {
		op = "INTERSECT"
	} else if op == "DIFFERENCE" {
		op = "EXCEPT"
	}
	if q.CombinatorAll {
		op += " ALL"
	}

	supportsSliceOrder := c.Backend != nil && c.Backend.Features().SupportsSlicingOrderingInCompound()
	useParens := c.Backend != nil && c.Backend.Features().SupportsParenthesesInCompound()

	origHasSelectFields := make([]bool, len(q.CombinedQueries))
	partQueries := make([]*Query, len(q.CombinedQueries))
	for idx, sub := range q.CombinedQueries {
		origHasSelectFields[idx] = sub.ValuesMode
		subQ := sub.Clone()
		if q.ValuesMode && !subQ.ValuesMode && len(q.ValuesSelect) > 0 {
			if err := propagateValuesToSubquery(subQ, q.ValuesSelect); err != nil {
				return "", nil, err
			}
		}
		if !supportsSliceOrder {
			if subQ.IsSliced() {
				return "", nil, dberr.NewDatabaseError("LIMIT/OFFSET not allowed in subqueries of compound statements.", nil)
			}
			if len(subQ.OrderBy) == 0 && len(subQ.ExtraOrderBy) == 0 {
				subQ.DefaultOrdering = false
			}
			scCheck := NewSQLCompiler(subQ, c.Backend)
			if subOB, err := scCheck.GetOrderBy(); err != nil {
				return "", nil, err
			} else if len(subOB) > 0 {
				return "", nil, dberr.NewDatabaseError("ORDER BY not allowed in subqueries of compound statements.", nil)
			}
		}
		partQueries[idx] = subQ
	}

	if len(partQueries) > 0 {
		sel0, klass0, ann0, err := firstLeafSelect(partQueries[0], c.Backend)
		if err != nil {
			return "", nil, err
		}
		c.Select = sel0
		c.KlassInfo = klass0
		c.Annotations = ann0
		c.ColCount = len(sel0)
	}

	ob, err := c.GetOrderBy()
	if err != nil {
		return "", nil, err
	}
	for oi := range ob {
		o := &ob[oi]
		if o.Expr == nil {
			continue
		}
		obExpr, isOB := o.Expr.(*OrderBy)
		if !isOB {
			continue
		}
		src := obExpr.Expr
		rawSrc := o.RawExpr
		if rawSrc == nil {
			rawSrc = src
		}
		var rawFName string
		if fExpr, isF := rawSrc.(*FExpr); isF {
			rawFName = fExpr.Name
		}

		srcFP, hasFP := c.exprFingerprint(src)
		matchedAlias := ""
		for _, si := range c.Select {
			if si.Hidden {
				continue
			}
			// Match exact annotation alias or selected expression.
			isMatch := false
			if rawFName != "" && si.ColAlias == rawFName {
				isMatch = true
			} else if hasFP && si.Expr != nil {
				if siFP, ok := c.exprFingerprint(si.Expr); ok && siFP == srcFP {
					isMatch = true
				}
			}
			if !isMatch {
				continue
			}
			// When values() is used, annotations can only be ordered by their exact alias.
			if q.ValuesMode && si.ColAlias != "" {
				_, inSelAnn := c.Annotations[si.ColAlias]
				_, inQueryAnn := q.Annotations[si.ColAlias]
				if (inSelAnn || inQueryAnn) && rawFName != si.ColAlias {
					continue
				}
			}
			matchedAlias = si.ColAlias
			break
		}

		if matchedAlias != "" {
			obCopy := *obExpr
			obCopy.Expr = NewRef(matchedAlias, src)
			o.Expr = &obCopy
		} else {
			colAlias := fmt.Sprintf("__orderbycol%d", len(c.Select)+1)
			for idx, pq := range partQueries {
				if origHasSelectFields[idx] {
					return "", nil, dberr.NewDatabaseError("ORDER BY term does not match any column in the result set.", nil)
				}
				if err := addCombinedOrderByAnnotation(pq, colAlias, rawSrc); err != nil {
					return "", nil, err
				}
			}
			c.Select = append(c.Select, SelectItem{
				Expr:     src,
				ColAlias: colAlias,
				Hidden:   true,
			})
			c.ColCount = len(c.Select)
			obCopy := *obExpr
			obCopy.Expr = NewRef(colAlias, src)
			o.Expr = &obCopy
		}
	}

	var parts []string
	var params []any
	var emptyQuery *Query
	var firstCompiler *SQLCompiler
	for idx, subQ := range partQueries {
		sc := NewSQLCompiler(subQ, c.Backend)
		sc.ParamOffset = c.ParamCount
		sc.ParamCount = c.ParamCount
		sc.ForceAllColAliases = len(parts) == 0
		sqlStr, p, err := sc.AsSQL(true, len(parts) == 0)
		if err == dberr.ErrEmptyResultSet {
			emptyQuery = subQ
			if op == "INTERSECT" || op == "INTERSECT ALL" {
				return "", nil, dberr.ErrEmptyResultSet
			}
			if (op == "EXCEPT" || op == "EXCEPT ALL") && len(parts) == 0 && idx == 0 {
				return "", nil, dberr.ErrEmptyResultSet
			}
			continue
		}
		if err != nil {
			return "", nil, err
		}
		if firstCompiler == nil {
			firstCompiler = sc
		}
		c.ParamCount = sc.ParamCount
		parts = append(parts, wrapCombinedPartSQL(sqlStr, subQ, q, useParens, supportsSliceOrder))
		params = append(params, p...)
	}
	if len(parts) == 0 {
		return "", nil, dberr.ErrEmptyResultSet
	}
	if len(parts) == 1 && (op == "UNION" || op == "UNION ALL") && (q.HighMark != nil || q.LowMark > 0) && emptyQuery != nil {
		sc := NewSQLCompiler(emptyQuery, c.Backend)
		sc.ParamOffset = c.ParamCount
		sc.ParamCount = c.ParamCount
		sc.IgnoreEmptyElision = true
		sqlStr, p, err := sc.AsSQL(true, false)
		if err != nil {
			return "", nil, err
		}
		c.ParamCount = sc.ParamCount
		parts = append(parts, wrapCombinedPartSQL(sqlStr, emptyQuery, q, useParens, supportsSliceOrder))
		params = append(params, p...)
	}
	if firstCompiler != nil && c.KlassInfo == nil {
		c.KlassInfo = firstCompiler.KlassInfo
	}

	combined := strings.Join(parts, " "+op+" ")
	if len(ob) > 0 {
		obSQLs := make([]string, 0, len(ob))
		for _, o := range ob {
			var s string
			var p []any
			if o.Expr != nil {
				var err error
				s, p, err = c.Compile(o.Expr)
				if err != nil {
					return "", nil, err
				}
			} else {
				s = o.SQL
				p = o.Params
			}
			obSQLs = append(obSQLs, s)
			params = append(params, p...)
		}
		combined += " ORDER BY " + strings.Join(obSQLs, ", ")
	}
	if withLimits && (q.HighMark != nil || q.LowMark > 0) && c.Backend != nil {
		limit := int64(-1)
		if q.HighMark != nil {
			limit = *q.HighMark - q.LowMark
			if limit < 0 {
				limit = 0
			}
		}
		if lo := c.Backend.Operations().LimitOffsetSQL(limit, q.LowMark); lo != "" {
			combined += " " + lo
		}
	}
	return combined, params, nil
}

// --- SQLInsertCompiler ---

// SQLInsertCompiler compiles and executes INSERT queries.
type SQLInsertCompiler struct {
	*SQLCompiler
	InsertQuery *InsertQuery
}

// NewSQLInsertCompiler constructs a SQLInsertCompiler.
func NewSQLInsertCompiler(iq *InsertQuery, b backend.Backend) *SQLInsertCompiler {
	return &SQLInsertCompiler{
		SQLCompiler: NewSQLCompiler(iq.Query, b),
		InsertQuery: iq,
	}
}

func (c *SQLInsertCompiler) prepareValue(field Field, val any) (any, error) {
	if expr, ok := val.(Expression); ok {
		if expr.ContainsOverClause() {
			return nil, dberr.NewFieldError(fmt.Sprintf("Window expressions are not allowed in insert (%s)", field.Name()), nil)
		}
		res, err := expr.ResolveExpression(c.Query, false, nil, false, true)
		if err != nil {
			return nil, err
		}
		if res.ContainsOverClause() {
			return nil, dberr.NewFieldError(fmt.Sprintf("Window expressions are not allowed in insert (%s)", field.Name()), nil)
		}
		if res.ContainsColumnReferences() {
			return nil, dberr.NewFieldError(fmt.Sprintf("Failed to insert expression on %s: F() expressions can only be used to update, not to insert.", field.Name()), nil)
		}
		if res.ContainsAggregate() {
			return nil, dberr.NewFieldError(fmt.Sprintf("Aggregate functions are not allowed in insert (%s)", field.Name()), nil)
		}
		return res, nil
	}
	return field.GetDBPrepSave(val, c.Backend)
}

func (c *SQLInsertCompiler) preSaveVal(field Field, obj Model) (any, error) {
	if pending, ok := obj.State().GetPendingExpr(field.Name(), field.Attname()); ok {
		return pending, nil
	}
	var rawVal any
	var err error
	if c.InsertQuery.Raw {
		rawVal, err = obj.GetFieldValue(field.Attname())
	} else {
		rawVal, err = field.PreSave(obj, true)
	}
	if err != nil {
		return nil, err
	}
	if obj.State().IsFieldUnset(field.Attname()) {
		unset := false
		if rawVal == nil {
			unset = true
		} else if empty, isNullWrap := isNullWrapperEmpty(rawVal); isNullWrap {
			unset = empty
		} else if isGoZeroValue(rawVal) {
			unset = true
		}
		if unset {
			if field.HasDBDefault() {
				return NewDatabaseDefault(field), nil
			}
			return nil, nil
		}
	}
	return rawVal, nil
}

func (c *SQLInsertCompiler) fieldAsSQL(field Field, val any) (string, []any, error) {
	if field == nil {
		return fmt.Sprint(val), nil, nil
	}
	if expr, ok := val.(Expression); ok {
		return c.Compile(expr)
	}
	if val == nil {
		return "NULL", nil, nil
	}
	ph := c.NextPlaceholder()
	if pf, ok := field.(interface {
		GetPlaceholder(any, backend.Backend) string
	}); ok {
		if tmpl := pf.GetPlaceholder(val, c.Backend); tmpl != "" {
			ph = strings.ReplaceAll(tmpl, "%s", ph)
		}
	}
	return ph, []any{val}, nil
}

func isGoZeroValue(val any) bool {
	if val == nil {
		return true
	}
	return reflect.ValueOf(val).IsZero()
}

// AsSQL builds one or more SQL INSERT statements for InsertQuery.
func (c *SQLInsertCompiler) AsSQL(returningFields []Field) ([]backend.SQLFragment, error) {
	iq := c.InsertQuery
	meta := iq.GetMeta()
	qn := c.Backend.Operations().QuoteName

	fields := iq.Fields
	emptyInsert := len(fields) == 0
	if emptyInsert && meta.PK != nil {
		fields = []Field{meta.PK}
	}

	colNames := make([]string, len(fields))
	for i, f := range fields {
		colNames[i] = qn(f.Column())
	}
	insertVerb := "INSERT"
	if iq.OnConflict == "ignore" && c.Backend != nil && c.Backend.Vendor() == "mysql" {
		insertVerb = "INSERT IGNORE"
	}
	header := fmt.Sprintf("%s INTO %s (%s)", insertVerb, qn(meta.GetConcreteModel().DBTable), strings.Join(colNames, ", "))

	var placeholderRows [][]string
	var paramRows [][]any
	var preppedRows [][]any
	hasNonLiteralExpr := false

	if emptyInsert {
		pkDefault := "NULL"
		if c.Backend.Features().SupportsDefaultKeywordInInsert() {
			pkDefault = "DEFAULT"
		}
		for range iq.Objs {
			placeholderRows = append(placeholderRows, []string{pkDefault})
			paramRows = append(paramRows, nil)
		}
	} else {
		for _, obj := range iq.Objs {
			var rowPrepped []any
			for _, f := range fields {
				rawVal, err := c.preSaveVal(f, obj)
				if err != nil {
					return nil, err
				}
				if _, isExpr := rawVal.(Expression); isExpr {
					hasNonLiteralExpr = true
				}
				// If field has db_default and value is nil (or unset Go zero value on add), emit DEFAULT / db_default
				if f.HasDBDefault() && !f.IsNull() && (rawVal == nil || (!f.HasDefault() && obj.State().Adding && isGoZeroValue(rawVal))) {
					rawVal = NewDatabaseDefault(f)
					hasNonLiteralExpr = true
				}
				prepped, err := c.prepareValue(f, rawVal)
				if err != nil {
					return nil, err
				}
				if _, isExpr := prepped.(Expression); isExpr {
					hasNonLiteralExpr = true
				}
				rowPrepped = append(rowPrepped, prepped)
			}
			preppedRows = append(preppedRows, rowPrepped)
		}
	}

	var conflictSQL string
	switch iq.OnConflict {
	case "ignore":
		if c.Backend == nil || c.Backend.Vendor() != "mysql" {
			conflictSQL = " ON CONFLICT DO NOTHING"
		}
	case "update":
		if c.Backend != nil && c.Backend.Vendor() == "mysql" {
			sets := make([]string, 0, len(iq.UpdateFields))
			for _, uf := range iq.UpdateFields {
				col := qn(uf.Column())
				sets = append(sets, fmt.Sprintf("%s = VALUES(%s)", col, col))
			}
			if len(sets) > 0 {
				conflictSQL = " ON DUPLICATE KEY UPDATE " + strings.Join(sets, ", ")
			}
		} else {
			uniqCols := make([]string, 0, len(iq.UniqueFields))
			for _, uf := range iq.UniqueFields {
				uniqCols = append(uniqCols, qn(uf.Column()))
			}
			sets := make([]string, 0, len(iq.UpdateFields))
			for _, uf := range iq.UpdateFields {
				col := qn(uf.Column())
				sets = append(sets, fmt.Sprintf("%s = EXCLUDED.%s", col, col))
			}
			if len(uniqCols) > 0 && len(sets) > 0 {
				conflictSQL = fmt.Sprintf(" ON CONFLICT (%s) DO UPDATE SET %s", strings.Join(uniqCols, ", "), strings.Join(sets, ", "))
			}
		}
	}

	var returningSQL string
	if len(returningFields) > 0 && c.Backend.Features().CanReturnColumnsFromInsert() {
		retCols := make([]string, len(returningFields))
		for i, rf := range returningFields {
			retCols[i] = qn(rf.Column())
		}
		returningSQL = " RETURNING " + strings.Join(retCols, ", ")
	}

	canBulk := c.Backend.Features().HasBulkInsert() &&
		(len(returningFields) == 0 || c.Backend.Features().CanReturnColumnsFromBulkInsert())

	if c.Backend != nil && c.Backend.Vendor() == "postgresql" && canBulk && !emptyInsert && len(preppedRows) > 1 && !hasNonLiteralExpr {
		if baseTypes, ok := pgUnnestFieldTypes(fields, c.Backend); ok {
			unnestExprs := make([]string, len(fields))
			unnestArgs := make([]any, len(fields))
			for colIdx := range fields {
				colVals := make([]any, len(preppedRows))
				for rowIdx, row := range preppedRows {
					colVals[rowIdx] = pgNormalizeArrayElem(row[colIdx])
				}
				unnestArgs[colIdx] = formatPGArrayLiteral(colVals)
				unnestExprs[colIdx] = fmt.Sprintf("(%s)::%s[]", c.NextPlaceholder(), baseTypes[colIdx])
			}
			sqlStr := fmt.Sprintf("%s SELECT * FROM UNNEST(%s)%s%s", header, strings.Join(unnestExprs, ", "), conflictSQL, returningSQL)
			return []backend.SQLFragment{{SQL: sqlStr, Args: unnestArgs}}, nil
		}
	}

	if !emptyInsert {
		for _, rowPrepped := range preppedRows {
			var rowPH []string
			var rowParams []any
			for i, prepped := range rowPrepped {
				ph, p, err := c.fieldAsSQL(fields[i], prepped)
				if err != nil {
					return nil, err
				}
				rowPH = append(rowPH, ph)
				rowParams = append(rowParams, p...)
			}
			placeholderRows = append(placeholderRows, rowPH)
			paramRows = append(paramRows, rowParams)
		}
	}

	if canBulk && len(placeholderRows) > 0 {
		var valueTuples []string
		var allParams []any
		for i, phRow := range placeholderRows {
			valueTuples = append(valueTuples, fmt.Sprintf("(%s)", strings.Join(phRow, ", ")))
			allParams = append(allParams, paramRows[i]...)
		}
		sqlStr := fmt.Sprintf("%s VALUES %s%s%s", header, strings.Join(valueTuples, ", "), conflictSQL, returningSQL)
		return []backend.SQLFragment{{SQL: sqlStr, Args: allParams}}, nil
	}

	fragments := make([]backend.SQLFragment, len(placeholderRows))
	for i, phRow := range placeholderRows {
		sqlStr := fmt.Sprintf("%s VALUES (%s)%s%s", header, strings.Join(phRow, ", "), conflictSQL, returningSQL)
		fragments[i] = backend.SQLFragment{SQL: sqlStr, Args: paramRows[i]}
	}
	return fragments, nil
}

func pgUnnestFieldTypes(fields []Field, b backend.Backend) ([]string, bool) {
	if len(fields) == 0 {
		return nil, false
	}
	out := make([]string, len(fields))
	for i, f := range fields {
		if f == nil {
			return nil, false
		}
		it := f.InternalType()
		if fk, ok := f.(*ForeignKey); ok {
			if tf := fk.resolveLeafTargetField(); tf != nil {
				it = tf.InternalType()
			}
		}
		switch it {
		case "ArrayField", "BinaryField", "GeneratedField", "JSONField",
			"HStoreField", "SearchVectorField",
			"IntegerRangeField", "BigIntegerRangeField", "DecimalRangeField",
			"DateTimeRangeField", "DateRangeField":
			return nil, false
		}
		if pf, ok := f.(interface {
			GetPlaceholder(any, backend.Backend) string
		}); ok {
			if tmpl := pf.GetPlaceholder(nil, b); tmpl != "" && tmpl != "%s" {
				return nil, false
			}
		}
		dt := f.DBType(b)
		if dt == "" || strings.Contains(dt, "[]") {
			return nil, false
		}
		if idx := strings.IndexByte(dt, '('); idx >= 0 {
			dt = dt[:idx]
		}
		out[i] = strings.TrimSpace(dt)
	}
	return out, true
}

func pgNormalizeArrayElem(v any) any {
	switch x := v.(type) {
	case time.Time:
		return x.Format("2006-01-02T15:04:05.999999999Z07:00")
	case *time.Time:
		if x == nil {
			return nil
		}
		return x.Format("2006-01-02T15:04:05.999999999Z07:00")
	}
	return v
}

// ExecuteSQL executes the INSERT and returns any returned column values (via RETURNING or LastInsertID).
func (c *SQLInsertCompiler) ExecuteSQL(ctx context.Context, exec backend.Executor, returningFields []Field) ([][]any, error) {
	fragments, err := c.AsSQL(returningFields)
	if err != nil {
		return nil, err
	}
	if len(fragments) == 0 {
		return nil, nil
	}

	if len(returningFields) > 0 && c.Backend.Features().CanReturnColumnsFromInsert() {
		var out [][]any
		for _, frag := range fragments {
			rows, err := exec.QueryContext(ctx, frag.SQL, frag.Args...)
			if err != nil {
				return nil, c.Backend.TranslateError(err)
			}
			for rows.Next() {
				vals := make([]any, len(returningFields))
				ptrs := make([]any, len(returningFields))
				for i := range vals {
					ptrs[i] = &vals[i]
				}
				if err := rows.Scan(ptrs...); err != nil {
					_ = rows.Close()
					return nil, c.Backend.TranslateError(err)
				}
				for i, rf := range returningFields {
					conv, err := rf.FromDBValue(vals[i], nil, c.Backend)
					if err != nil {
						_ = rows.Close()
						return nil, err
					}
					vals[i] = conv
				}
				out = append(out, vals)
			}
			if err := rows.Err(); err != nil {
				_ = rows.Close()
				return nil, c.Backend.TranslateError(err)
			}
			_ = rows.Close()
		}
		return out, nil
	}

	for _, frag := range fragments {
		if _, err := exec.ExecContext(ctx, frag.SQL, frag.Args...); err != nil {
			return nil, c.Backend.TranslateError(err)
		}
	}

	if len(returningFields) > 0 && returningFields[0].IsAutoField() {
		meta := c.InsertQuery.GetMeta()
		id, err := c.Backend.Operations().LastInsertID(ctx, exec, meta.GetConcreteModel().DBTable, returningFields[0].Column())
		if err != nil {
			return nil, err
		}
		return [][]any{{id}}, nil
	}
	return nil, nil
}

// --- SQLUpdateCompiler ---

// SQLUpdateCompiler compiles and executes UPDATE queries.
type SQLUpdateCompiler struct {
	*SQLCompiler
	UpdateQuery *UpdateQuery
}

// NewSQLUpdateCompiler constructs a SQLUpdateCompiler.
func NewSQLUpdateCompiler(uq *UpdateQuery, b backend.Backend) *SQLUpdateCompiler {
	return &SQLUpdateCompiler{
		SQLCompiler: NewSQLCompiler(uq.Query, b),
		UpdateQuery: uq,
	}
}

// PreSQLSetup rewrites multi-table WHERE clauses into a pk__in subquery when needed.
func (c *SQLUpdateCompiler) PreSQLSetup(ctx context.Context, exec backend.Executor) error {
	uq := c.UpdateQuery
	uq.GetInitialAlias()
	count := uq.CountActiveTables()
	if len(uq.RelatedUpdates) == 0 && count == 1 {
		return nil
	}
	selQ := uq.Query.Clone()
	selQ.SelectRelated = nil
	selQ.ClearOrdering(true, true)
	selQ.ClearSelectClause()
	selQ.ValuesMode = false
	selQ.AnnotationMask = make(map[string]bool)
	meta := selQ.GetMeta()
	var fields []string
	pkCount := 1
	if meta.IsCompositePK() {
		pkFields := meta.PKFields()
		pkCount = len(pkFields)
		for _, pf := range pkFields {
			fields = append(fields, pf.Attname())
		}
	} else {
		fields = append(fields, meta.PK.Attname())
	}
	type relIdx struct {
		model *ModelMeta
		idx   int
		count int
	}
	var relatedIndices []relIdx
	for relModel := range uq.RelatedUpdates {
		if relModel.IsCompositePK() {
			rPKs := relModel.PKFields()
			relatedIndices = append(relatedIndices, relIdx{model: relModel, idx: len(fields), count: len(rPKs)})
			for _, pf := range rPKs {
				fields = append(fields, pf.Attname())
			}
		} else {
			relatedIndices = append(relatedIndices, relIdx{model: relModel, idx: len(fields), count: 1})
			fields = append(fields, relModel.PK.Attname())
		}
	}
	if err := selQ.AddFields(fields, false); err != nil {
		return err
	}

	uq.Where = NewWhereNode()
	if len(uq.RelatedUpdates) > 0 && exec != nil {
		sc := NewSQLCompiler(selQ, c.Backend)
		sqlStr, args, err := sc.AsSQL(true, false)
		if err != nil {
			return err
		}
		rows, err := exec.QueryContext(ctx, sqlStr, args...)
		if err != nil {
			return c.Backend.TranslateError(err)
		}
		defer rows.Close()
		var idents []any
		relatedIDs := make(map[*ModelMeta][]any)
		for rows.Next() {
			vals := make([]any, len(fields))
			ptrs := make([]any, len(fields))
			for i := range vals {
				ptrs[i] = &vals[i]
			}
			if err := rows.Scan(ptrs...); err != nil {
				return c.Backend.TranslateError(err)
			}
			if meta.IsCompositePK() {
				tup := make([]any, pkCount)
				copy(tup, vals[:pkCount])
				idents = append(idents, tup)
			} else {
				idents = append(idents, vals[0])
			}
			for _, ri := range relatedIndices {
				if ri.count > 1 {
					tup := make([]any, ri.count)
					copy(tup, vals[ri.idx:ri.idx+ri.count])
					relatedIDs[ri.model] = append(relatedIDs[ri.model], tup)
				} else {
					relatedIDs[ri.model] = append(relatedIDs[ri.model], vals[ri.idx])
				}
			}
		}
		if err := rows.Err(); err != nil {
			return c.Backend.TranslateError(err)
		}
		uq.RelatedIDs = relatedIDs
		return uq.AddFilter("pk__in", idents)
	}
	return uq.AddFilter("pk__in", selQ)
}

// AsSQL builds the UPDATE SQL statement and parameters.
func (c *SQLUpdateCompiler) AsSQL() (string, []any, error) {
	uq := c.UpdateQuery
	uq.GetInitialAlias()
	if len(uq.Values) == 0 {
		return "", nil, nil
	}
	qn := c.Backend.Operations().QuoteName
	var setClauses []string
	var params []any

	for _, item := range uq.Values {
		field := item.Field
		val := item.Val
		if expr, ok := val.(Expression); ok {
			res, err := expr.ResolveExpression(uq.Query, false, nil, false, true)
			if err != nil {
				return "", nil, err
			}
			if _, isCP := res.(*ColPairs); isCP {
				return "", nil, dberr.NewFieldError(fmt.Sprintf("Composite primary keys expressions are not allowed in this query (%s=%v).", field.Name(), val), nil)
			}
			if res.ContainsAggregate() {
				return "", nil, dberr.NewFieldError(fmt.Sprintf("Aggregate functions are not allowed in update (%s)", field.Name()), nil)
			}
			if res.ContainsOverClause() {
				return "", nil, dberr.NewFieldError(fmt.Sprintf("Window expressions are not allowed in update (%s)", field.Name()), nil)
			}
			val = res
		} else if _, ok := val.(Model); ok {
			if !field.IsRelation() {
				return "", nil, dberr.NewFieldError(fmt.Sprintf("Tried to update field %s with a model instance", field.Name()), nil)
			}
		}

		prepped, err := field.GetDBPrepSave(val, c.Backend)
		if err != nil {
			return "", nil, err
		}
		colQuoted := qn(field.Column())
		if expr, ok := prepped.(Expression); ok {
			exprSQL, exprParams, err := c.Compile(expr)
			if err != nil {
				return "", nil, err
			}
			setClauses = append(setClauses, fmt.Sprintf("%s = %s", colQuoted, exprSQL))
			params = append(params, exprParams...)
		} else if prepped == nil {
			setClauses = append(setClauses, fmt.Sprintf("%s = NULL", colQuoted))
		} else {
			ph := c.NextPlaceholder()
			if pf, ok := field.(interface {
				GetPlaceholder(any, backend.Backend) string
			}); ok {
				if tmpl := pf.GetPlaceholder(prepped, c.Backend); tmpl != "" {
					ph = strings.ReplaceAll(tmpl, "%s", ph)
				}
			}
			setClauses = append(setClauses, fmt.Sprintf("%s = %s", colQuoted, ph))
			params = append(params, prepped)
		}
	}

	table := uq.GetMeta().GetConcreteModel().DBTable
	result := []string{
		fmt.Sprintf("UPDATE %s SET %s", qn(table), strings.Join(setClauses, ", ")),
	}

	if uq.Where != nil && len(uq.Where.Children) > 0 {
		whereSQL, whereParams, err := c.Compile(uq.Where)
		if err == nil && whereSQL != "" {
			result = append(result, "WHERE "+whereSQL)
			params = append(params, whereParams...)
		} else if err != nil && err != dberr.ErrFullResultSet {
			return "", nil, err
		}
	}

	return strings.Join(result, " "), params, nil
}

// ExecuteSQL executes the UPDATE (and any related parent updates) and returns rows affected.
func (c *SQLUpdateCompiler) ExecuteSQL(ctx context.Context, exec backend.Executor) (int64, error) {
	if err := c.PreSQLSetup(ctx, exec); err != nil {
		return 0, err
	}
	sqlStr, params, err := c.AsSQL()
	if err != nil {
		if err == dberr.ErrEmptyResultSet {
			return 0, nil
		}
		return 0, err
	}
	var totalAffected int64
	if sqlStr != "" {
		res, err := exec.ExecContext(ctx, sqlStr, params...)
		if err != nil {
			return 0, c.Backend.TranslateError(err)
		}
		n, err := res.RowsAffected()
		if err == nil {
			totalAffected = n
		}
	}
	for _, rq := range c.UpdateQuery.GetRelatedUpdates() {
		n, err := NewSQLUpdateCompiler(rq, c.Backend).ExecuteSQL(ctx, exec)
		if err != nil {
			return totalAffected, err
		}
		if sqlStr == "" && totalAffected == 0 {
			totalAffected = n
		}
	}
	return totalAffected, nil
}

// --- SQLDeleteCompiler ---

// SQLDeleteCompiler compiles and executes DELETE queries.
type SQLDeleteCompiler struct {
	*SQLCompiler
	DeleteQuery *DeleteQuery
}

// NewSQLDeleteCompiler constructs a SQLDeleteCompiler.
func NewSQLDeleteCompiler(dq *DeleteQuery, b backend.Backend) *SQLDeleteCompiler {
	return &SQLDeleteCompiler{
		SQLCompiler: NewSQLCompiler(dq.Query, b),
		DeleteQuery: dq,
	}
}

func (c *SQLDeleteCompiler) singleAlias() bool {
	c.DeleteQuery.GetInitialAlias()
	return c.DeleteQuery.CountActiveTables() == 1
}

// AsSQL builds the DELETE SQL statement and parameters.
func (c *SQLDeleteCompiler) AsSQL() (string, []any, error) {
	dq := c.DeleteQuery
	if dq.IsEmpty() {
		return "", nil, dberr.ErrEmptyResultSet
	}
	if c.singleAlias() {
		return c.asSQLForQuery(dq.Query)
	}
	inner := dq.Query.Clone()
	inner.ClearSelectClause()
	inner.ClearOrdering(true, true)
	inner.AnnotationMask = map[string]bool{}
	meta := dq.GetMeta()
	initAlias := dq.GetInitialAlias()
	if meta.IsCompositePK() {
		pkFields := meta.PKFields()
		sel := make([]Expression, len(pkFields))
		for i, pf := range pkFields {
			sel[i] = pf.GetCol(initAlias)
		}
		inner.Select = sel
	} else {
		pk := meta.PK
		inner.Select = []Expression{pk.GetCol(initAlias)}
	}

	outer := NewQuery(dq.GetMeta())
	if err := outer.AddFilter("pk__in", inner); err != nil {
		return "", nil, err
	}
	return c.asSQLForQuery(outer)
}

func (c *SQLDeleteCompiler) asSQLForQuery(q *Query) (string, []any, error) {
	qn := c.Backend.Operations().QuoteName
	table := q.GetMeta().GetConcreteModel().DBTable
	del := fmt.Sprintf("DELETE FROM %s", qn(table))
	if q.Where == nil || len(q.Where.Children) == 0 {
		return del, nil, nil
	}
	whereSQL, params, err := c.Compile(q.Where)
	if err == dberr.ErrFullResultSet {
		return del, nil, nil
	}
	if err != nil {
		return "", nil, err
	}
	if whereSQL == "" {
		return del, nil, nil
	}
	return fmt.Sprintf("%s WHERE %s", del, whereSQL), params, nil
}

// ExecuteSQL executes the DELETE and returns the number of rows deleted.
func (c *SQLDeleteCompiler) ExecuteSQL(ctx context.Context, exec backend.Executor) (int64, error) {
	sqlStr, params, err := c.AsSQL()
	if err != nil {
		if err == dberr.ErrEmptyResultSet {
			return 0, nil
		}
		return 0, err
	}
	res, err := exec.ExecContext(ctx, sqlStr, params...)
	if err != nil {
		return 0, c.Backend.TranslateError(err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, nil
	}
	return n, nil
}

// --- SQLAggregateCompiler ---

// SQLAggregateCompiler compiles and executes wrapped AggregateQuery statements.
type SQLAggregateCompiler struct {
	*SQLCompiler
	AggQuery *AggregateQuery
}

// NewSQLAggregateCompiler constructs a SQLAggregateCompiler.
func NewSQLAggregateCompiler(aq *AggregateQuery, b backend.Backend) *SQLAggregateCompiler {
	return &SQLAggregateCompiler{
		SQLCompiler: NewSQLCompiler(aq.Query, b),
		AggQuery:    aq,
	}
}

// AsSQL builds `SELECT <aggs> FROM (<inner_query>) subquery`.
func (c *SQLAggregateCompiler) AsSQL() (string, []any, error) {
	aq := c.AggQuery
	qn := c.Backend.Operations().QuoteName

	innerCompiler := NewSQLCompiler(aq.InnerQuery, c.Backend)
	innerCompiler.ParamOffset = c.ParamCount
	innerCompiler.ParamCount = c.ParamCount
	innerSQL, innerParams, err := innerCompiler.AsSQL(true, true)
	if err != nil {
		return "", nil, err
	}

	// Build alias relabel map from inner query aliases -> "subquery".
	relabelMap := make(map[string]string, len(aq.InnerQuery.AliasMap)+1)
	for alias := range aq.InnerQuery.AliasMap {
		relabelMap[alias] = "subquery"
	}
	if aq.GetMeta() != nil {
		relabelMap[aq.GetMeta().GetConcreteModel().DBTable] = "subquery"
	}

	var aggSQLs []string
	var params []any
	for _, k := range aq.AnnotationOrder {
		ann := aq.Annotations[k].RelabeledClone(relabelMap)
		annSQL, annParams, err := c.Compile(ann)
		if err != nil {
			return "", nil, err
		}
		annSQL, annParams = ann.SelectFormat(c.SQLCompiler, annSQL, annParams)
		aggSQLs = append(aggSQLs, annSQL)
		params = append(params, annParams...)
	}
	c.ColCount = len(aq.AnnotationOrder)
	_ = qn

	// Recompile inner query if outer aggregates consumed placeholders, so param order matches SQL order.
	if len(params) > 0 && innerCompiler.ParamCount != c.ParamCount+len(innerParams) {
		innerCompiler2 := NewSQLCompiler(aq.InnerQuery, c.Backend)
		innerCompiler2.ParamOffset = c.ParamCount
		innerCompiler2.ParamCount = c.ParamCount
		innerSQL, innerParams, err = innerCompiler2.AsSQL(true, true)
		if err != nil {
			return "", nil, err
		}
		c.ParamCount = innerCompiler2.ParamCount
	} else {
		c.ParamCount = innerCompiler.ParamCount
	}
	params = append(params, innerParams...)

	sqlStr := fmt.Sprintf("SELECT %s FROM (%s) subquery", strings.Join(aggSQLs, ", "), innerSQL)
	return sqlStr, params, nil
}

// ExecuteSQL executes the aggregate query and returns a map of alias -> converted value.
func (c *SQLAggregateCompiler) ExecuteSQL(ctx context.Context, exec backend.Executor) (map[string]any, error) {
	sqlStr, params, err := c.AsSQL()
	if err != nil {
		if err == dberr.ErrEmptyResultSet {
			out := make(map[string]any, len(c.AggQuery.AnnotationOrder))
			for _, k := range c.AggQuery.AnnotationOrder {
				if val, ok := aggEmptyResultSetValue(c.AggQuery.Annotations[k]); ok {
					out[k] = val
				} else {
					out[k] = nil
				}
			}
			return out, nil
		}
		return nil, err
	}
	rows, err := exec.QueryContext(ctx, sqlStr, params...)
	if err != nil {
		return nil, c.Backend.TranslateError(err)
	}
	defer rows.Close()

	out := make(map[string]any, len(c.AggQuery.AnnotationOrder))
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return nil, c.Backend.TranslateError(err)
		}
		return out, nil
	}
	vals := make([]any, len(c.AggQuery.AnnotationOrder))
	ptrs := make([]any, len(c.AggQuery.AnnotationOrder))
	for i := range vals {
		ptrs[i] = &vals[i]
	}
	if err := rows.Scan(ptrs...); err != nil {
		return nil, c.Backend.TranslateError(err)
	}
	for i, k := range c.AggQuery.AnnotationOrder {
		ann := c.AggQuery.Annotations[k]
		v := vals[i]
		if v != nil && ann != nil {
			if outF, err := ann.GetOutputField(); err == nil && outF != nil {
				if conv, err := outF.FromDBValue(v, ann, c.Backend); err == nil {
					v = conv
				}
			}
		}
		out[k] = v
	}
	return out, nil
}
