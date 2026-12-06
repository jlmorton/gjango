package orm

import (
	"fmt"
	"strings"

	"github.com/jlmorton/gjango/db/backend"
	"github.com/jlmorton/gjango/db/dberr"
	"github.com/jlmorton/gjango/db/types"
)

// TableOrJoin is implemented by BaseTable and Join entries in Query.AliasMap.
type TableOrJoin interface {
	GetTableName() string
	GetTableAlias() string
	GetParentAlias() string
	GetJoinType() types.JoinType
	IsNullable() bool
	AsSQL(compiler *SQLCompiler, b backend.Backend) (string, []any, error)
	RelabeledClone(changeMap map[string]string) TableOrJoin
}

// BaseTable represents the root FROM table in a Query.
type BaseTable struct {
	TableName  string
	TableAlias string
}

func (b *BaseTable) GetTableName() string        { return b.TableName }
func (b *BaseTable) GetTableAlias() string       { return b.TableAlias }
func (b *BaseTable) GetParentAlias() string      { return "" }
func (b *BaseTable) GetJoinType() types.JoinType { return "" }
func (b *BaseTable) IsNullable() bool            { return false }

func (b *BaseTable) AsSQL(compiler *SQLCompiler, bk backend.Backend) (string, []any, error) {
	qn := bk.Operations().QuoteName
	if b.TableAlias != "" && b.TableAlias != b.TableName {
		return fmt.Sprintf("%s %s", qn(b.TableName), compiler.QuoteNameUnlessAlias(b.TableAlias)), nil, nil
	}
	return qn(b.TableName), nil, nil
}

func (b *BaseTable) RelabeledClone(changeMap map[string]string) TableOrJoin {
	cp := *b
	if mapped, ok := changeMap[b.TableAlias]; ok {
		cp.TableAlias = mapped
	}
	return &cp
}

// FilteredRelation attaches an extra ON condition to a relation join.
type FilteredRelation struct {
	BaseExpression
	RelationName string
	Condition    *QNode
	Alias        string
	Err          error
}

// NewFilteredRelation constructs a FilteredRelation for relationName with optional Q condition.
func NewFilteredRelation(relationName string, condition ...*QNode) *FilteredRelation {
	var cond *QNode
	if len(condition) > 0 {
		cond = condition[0]
	}
	return &FilteredRelation{
		RelationName: relationName,
		Condition:    cond,
	}
}

// NewFilteredRelationAny constructs a FilteredRelation validating that condition is a *QNode or nil.
func NewFilteredRelationAny(relationName string, condition any) *FilteredRelation {
	if relationName == "" {
		return &FilteredRelation{
			RelationName: relationName,
			Err:          dberr.NewFieldError("relation_name cannot be empty.", nil),
		}
	}
	if condition == nil {
		return NewFilteredRelation(relationName)
	}
	qn, ok := condition.(*QNode)
	if !ok {
		return &FilteredRelation{
			RelationName: relationName,
			Err:          dberr.NewFieldError("condition argument must be a Q() instance.", nil),
		}
	}
	return NewFilteredRelation(relationName, qn)
}

func (fr *FilteredRelation) Equal(other any) bool {
	o, ok := other.(*FilteredRelation)
	if !ok || o == nil {
		return fr == nil
	}
	if fr == nil {
		return false
	}
	if fr.RelationName != o.RelationName {
		return false
	}
	if (fr.Condition == nil) != (o.Condition == nil) {
		return false
	}
	if fr.Condition != nil && fr.Condition.String() != o.Condition.String() {
		return false
	}
	return true
}

func (fr *FilteredRelation) CloneFilteredRelation() *FilteredRelation {
	if fr == nil {
		return nil
	}
	cp := *fr
	if fr.Condition != nil {
		cp.Condition = fr.Condition.Clone()
	}
	return &cp
}

func (fr *FilteredRelation) Clone() Expression {
	return fr.CloneFilteredRelation()
}

func (fr *FilteredRelation) RelabeledClone(changeMap map[string]string) Expression {
	cp := fr.CloneFilteredRelation()
	if cp != nil {
		if mapped, ok := changeMap[cp.Alias]; ok {
			cp.Alias = mapped
		}
	}
	return cp
}

func (fr *FilteredRelation) ResolveExpression(q *Query, allowJoins bool, reuse map[string]struct{}, summarize bool, forSave bool) (Expression, error) {
	return fr.CloneFilteredRelation(), nil
}

func (fr *FilteredRelation) AsSQL(compiler *SQLCompiler, b backend.Backend) (string, []any, error) {
	return "", nil, nil
}

// Join represents a SQL JOIN between ParentAlias and TableName/TableAlias.
type Join struct {
	TableName         string
	ParentAlias       string
	TableAlias        string
	JoinType          types.JoinType
	JoinField         RelatedField
	JoinFields        [][2]Field // [0] = parent field, [1] = joined table field
	Direct            bool
	Nullable          bool
	FilteredRelation  *FilteredRelation
	GenericRel        *GenericRelation
	GenericSourceMeta *ModelMeta
	ExtraCond         Expression
	ExtraCondErr      error
}

func (j *Join) GetTableName() string        { return j.TableName }
func (j *Join) GetTableAlias() string       { return j.TableAlias }
func (j *Join) GetParentAlias() string      { return j.ParentAlias }
func (j *Join) GetJoinType() types.JoinType { return j.JoinType }
func (j *Join) IsNullable() bool            { return j.Nullable }

// Promote returns a copy of Join with JoinType set to LEFT OUTER JOIN.
func (j *Join) Promote() *Join {
	cp := *j
	cp.JoinType = types.LOUTER
	return &cp
}

// Demote returns a copy of Join with JoinType set to INNER JOIN.
func (j *Join) Demote() *Join {
	cp := *j
	cp.JoinType = types.INNER
	return &cp
}

// Equals checks whether two joins refer to the exact same table/parent/join fields/filtered relation.
func (j *Join) Equals(other *Join) bool {
	if j == nil || other == nil {
		return j == other
	}
	if j.TableName != other.TableName || j.ParentAlias != other.ParentAlias {
		return false
	}
	if j.Direct != other.Direct {
		return false
	}
	if j.GenericRel != other.GenericRel || j.GenericSourceMeta != other.GenericSourceMeta {
		return false
	}
	if j.JoinField != other.JoinField {
		if cmp, ok := j.JoinField.(interface{ SameJoinField(RelatedField) bool }); !ok || !cmp.SameJoinField(other.JoinField) {
			return false
		}
	}
	if (j.FilteredRelation == nil) != (other.FilteredRelation == nil) {
		return false
	}
	if j.FilteredRelation != nil && j.FilteredRelation.Alias != other.FilteredRelation.Alias {
		return false
	}
	return true
}

func (j *Join) RelabeledClone(changeMap map[string]string) TableOrJoin {
	cp := *j
	if mapped, ok := changeMap[j.ParentAlias]; ok {
		cp.ParentAlias = mapped
	}
	if mapped, ok := changeMap[j.TableAlias]; ok {
		cp.TableAlias = mapped
	}
	if j.FilteredRelation != nil {
		cp.FilteredRelation = j.FilteredRelation.RelabeledClone(changeMap).(*FilteredRelation)
	}
	if j.ExtraCond != nil {
		cp.ExtraCond = j.ExtraCond.RelabeledClone(changeMap)
	}
	return &cp
}

func (j *Join) AsSQL(compiler *SQLCompiler, b backend.Backend) (string, []any, error) {
	qn := b.Operations().QuoteName
	var tableExpr string
	if j.TableAlias != "" && j.TableAlias != j.TableName {
		tableExpr = fmt.Sprintf("%s %s", qn(j.TableName), compiler.QuoteNameUnlessAlias(j.TableAlias))
	} else {
		tableExpr = qn(j.TableName)
	}

	parentRef := compiler.QuoteNameUnlessAlias(j.ParentAlias)
	tableRef := compiler.QuoteNameUnlessAlias(j.TableAlias)
	if j.TableAlias == "" {
		tableRef = qn(j.TableName)
	}

	pairs := j.JoinFields
	if len(pairs) == 0 && j.JoinField != nil {
		pairs = j.JoinField.GetJoiningFields(!j.Direct)
	}

	var conds []string
	var params []any
	for _, pair := range pairs {
		lhsField, rhsField := pair[0], pair[1]
		if lhsField == nil || rhsField == nil {
			continue
		}
		lhsSQL := fmt.Sprintf("%s.%s", parentRef, qn(lhsField.Column()))
		rhsSQL := fmt.Sprintf("%s.%s", tableRef, qn(rhsField.Column()))
		if b != nil && b.Vendor() == "postgresql" {
			lhsType := lhsField.DBType(b)
			rhsType := rhsField.DBType(b)
			if isPGStringDBType(lhsType) != isPGStringDBType(rhsType) && lhsType != "" && rhsType != "" {
				if isPGStringDBType(lhsType) {
					rhsSQL = fmt.Sprintf("CAST(%s AS %s)", rhsSQL, lhsType)
				} else {
					lhsSQL = fmt.Sprintf("CAST(%s AS %s)", lhsSQL, rhsType)
				}
			}
		}
		conds = append(conds, fmt.Sprintf("%s = %s", lhsSQL, rhsSQL))
	}

	if j.GenericRel != nil && j.GenericSourceMeta != nil && j.GenericRel.TargetMeta != nil {
		ctFieldName := j.GenericRel.ContentTypeFieldName
		if ctFieldName == "" {
			ctFieldName = "content_type"
		}
		if ctField, ferr := j.GenericRel.TargetMeta.GetField(ctFieldName); ferr == nil && ctField != nil {
			ctSrc := j.GenericSourceMeta
			if j.GenericRel.ForConcreteModel {
				ctSrc = j.GenericSourceMeta.GetConcreteModel()
			}
			ctTable := ContentTypeMeta.DBTable
			if j.GenericSourceMeta.registry != nil {
				if ctM, ok := j.GenericSourceMeta.registry.GetModel("contenttypes", "contenttype"); ok && ctM != nil {
					ctTable = ctM.DBTable
				}
			}
			ph1 := compiler.NextPlaceholder()
			ph2 := compiler.NextPlaceholder()
			conds = append(conds, fmt.Sprintf("%s.%s = (SELECT %s FROM %s WHERE %s = %s AND %s = %s)",
				tableRef, qn(ctField.Column()), qn("id"), qn(ctTable), qn("app_label"), ph1, qn("model"), ph2))
			params = append(params, ctSrc.AppLabel, ctSrc.ModelName)
		}
	}

	if j.ExtraCondErr != nil {
		return "", nil, j.ExtraCondErr
	}
	if j.ExtraCond != nil {
		extraSQL, extraParams, err := compiler.Compile(j.ExtraCond)
		if err != nil {
			if err == dberr.ErrEmptyResultSet {
				conds = append(conds, "0 = 1")
			} else if err != dberr.ErrFullResultSet {
				return "", nil, err
			}
		} else if extraSQL != "" {
			conds = append(conds, extraSQL)
			params = append(params, extraParams...)
		}
	}

	onClause := strings.Join(conds, " AND ")
	if onClause == "" {
		if j.JoinField != nil {
			return "", nil, dberr.NewFieldError("Join generated an empty ON clause.", nil)
		}
		onClause = "1 = 1"
	}
	return fmt.Sprintf("%s %s ON (%s)", j.JoinType.String(), tableExpr, onClause), params, nil
}

// PathInfo describes a single hop along a relation traversal path.
type PathInfo struct {
	FromOpts          *ModelMeta
	ToOpts            *ModelMeta
	TargetFields      []Field
	JoinField         RelatedField
	JoinFields        [][2]Field
	M2M               bool
	Direct            bool
	SingleValued      bool
	FilteredRelation  *FilteredRelation
	GenericRel        *GenericRelation
	GenericSourceMeta *ModelMeta
}

func isPGStringDBType(dbType string) bool {
	low := strings.ToLower(dbType)
	return strings.Contains(low, "char") || strings.Contains(low, "text")
}

// JoinInfo is returned by Query.SetupJoins.
type JoinInfo struct {
	FinalField    Field
	Targets       []Field
	Opts          *ModelMeta
	Joins         []string
	Path          []PathInfo
	TransformFunc func(field Field, alias string) (Expression, error)
	HasTransforms bool
}

// NamePath pairs a lookup name part with its PathInfo slice for split_exclude.
type NamePath struct {
	Name string
	Path []PathInfo
}

// MultiJoinError is raised internally by SetupJoins when allowMany is false
// and a multi-valued relation is encountered, triggering split_exclude.
type MultiJoinError struct {
	Index         int
	NamesWithPath []NamePath
}

func (e *MultiJoinError) Error() string {
	return fmt.Sprintf("multi-join encountered at index %d", e.Index)
}

// JoinPromoter implements Django 5.2's join promotion/demotion voting algorithm
// for AND/OR/XOR/negated filter trees.
type JoinPromoter struct {
	Connector          types.Connector
	NumChildren        int
	Negated            bool
	EffectiveConnector types.Connector
	Votes              map[string]int
}

// NewJoinPromoter constructs a JoinPromoter for a WhereNode / QNode level.
func NewJoinPromoter(connector types.Connector, numChildren int, negated bool) *JoinPromoter {
	eff := connector
	if negated {
		if connector == types.AND {
			eff = types.OR
		} else {
			eff = types.AND
		}
	}
	return &JoinPromoter{
		Connector:          connector,
		NumChildren:        numChildren,
		Negated:            negated,
		EffectiveConnector: eff,
		Votes:              make(map[string]int),
	}
}

// AddVotes records one vote per alias in votes.
func (jp *JoinPromoter) AddVotes(votes []string) {
	seen := make(map[string]struct{}, len(votes))
	for _, v := range votes {
		if _, ok := seen[v]; ok {
			continue
		}
		seen[v] = struct{}{}
		jp.Votes[v]++
	}
}

// UpdateJoinTypes promotes/demotes joins in q based on collected votes and returns
// the set of aliases guaranteed to remain INNER joins.
func (jp *JoinPromoter) UpdateJoinTypes(q *Query) []string {
	var toPromote []string
	var toDemote []string
	for table, votes := range jp.Votes {
		if jp.EffectiveConnector == types.OR && votes < jp.NumChildren {
			toPromote = append(toPromote, table)
		}
		if jp.EffectiveConnector == types.AND || (jp.EffectiveConnector == types.OR && votes == jp.NumChildren) {
			toDemote = append(toDemote, table)
		}
	}
	q.PromoteJoins(toPromote)
	q.DemoteJoins(toDemote)
	return toDemote
}

// String returns Django's JoinPromoter repr format.
func (jp *JoinPromoter) String() string {
	negStr := "False"
	if jp.Negated {
		negStr = "True"
	}
	return fmt.Sprintf("JoinPromoter(connector='%s', num_children=%d, negated=%s)", jp.Connector, jp.NumChildren, negStr)
}
