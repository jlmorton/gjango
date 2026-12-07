package orm

import (
	"fmt"
	"strings"

	"github.com/jlmorton/gjango/db/backend"
	"github.com/jlmorton/gjango/db/dberr"
)

// --- SearchVectorField & SearchQueryField ---

// SearchVectorField represents PostgreSQL's tsvector column type.
type SearchVectorField struct {
	BaseField
}

func NewSearchVectorField(name string, opts ...FieldOption) *SearchVectorField {
	return &SearchVectorField{BaseField: newBaseField(name, opts...)}
}

func (f *SearchVectorField) InternalType() string { return "SearchVectorField" }

func (f *SearchVectorField) GetPlaceholder(val any, b backend.Backend) string {
	if b != nil && b.Vendor() == "postgresql" && val != nil {
		return "%s::tsvector"
	}
	return ""
}

func (f *SearchVectorField) GetPrepValue(val any) (any, error) { return val, nil }
func (f *SearchVectorField) GetDBPrepValue(val any, _ backend.Backend, _ bool) (any, error) {
	return val, nil
}
func (f *SearchVectorField) GetDBPrepSave(val any, b backend.Backend) (any, error) {
	if _, ok := val.(Expression); ok {
		return val, nil
	}
	return f.GetDBPrepValue(val, b, false)
}
func (f *SearchVectorField) FromDBValue(val any, _ Expression, _ backend.Backend) (any, error) {
	return fromDBString(val)
}
func (f *SearchVectorField) PreSave(model Model, add bool) (any, error) {
	return f.PreSaveValue(model, add)
}
func (f *SearchVectorField) DBType(b backend.Backend) string {
	if b != nil && b.Vendor() == "postgresql" {
		return "tsvector"
	}
	return "text"
}
func (f *SearchVectorField) ColumnSpec(_ *Registry, b backend.Backend) (backend.ColumnSpec, error) {
	spec := f.buildColumnSpec(f, b)
	if b != nil && b.Vendor() == "postgresql" {
		spec.Type = "tsvector"
	} else {
		spec.Type = "TextField"
	}
	return spec, nil
}
func (f *SearchVectorField) GetCol(alias string) *Col { return NewCol(alias, f, f) }
func (f *SearchVectorField) GetLookup(name string) (LookupConstructor, bool) {
	if name == "exact" {
		return func(lhs Expression, rhs any) Lookup { return newSearchVectorExactLookup(lhs, rhs) }, true
	}
	return f.defaultLookupFor("SearchVectorField", name)
}
func (f *SearchVectorField) GetTransform(name string) (TransformConstructor, bool) {
	return f.defaultTransformFor("SearchVectorField", name)
}
func (f *SearchVectorField) Clone() Field { cp := *f; return &cp }

// SearchQueryField represents PostgreSQL's tsquery type.
type SearchQueryField struct {
	BaseField
}

func NewSearchQueryField(name string) *SearchQueryField {
	return &SearchQueryField{BaseField: newBaseField(name)}
}
func (f *SearchQueryField) InternalType() string { return "SearchQueryField" }
func (f *SearchQueryField) DBType(b backend.Backend) string {
	if b != nil && b.Vendor() == "postgresql" {
		return "tsquery"
	}
	return "text"
}
func (f *SearchQueryField) GetPrepValue(val any) (any, error)                      { return val, nil }
func (f *SearchQueryField) GetDBPrepValue(val any, _ backend.Backend, _ bool) (any, error) { return val, nil }
func (f *SearchQueryField) GetDBPrepSave(val any, _ backend.Backend) (any, error)  { return val, nil }
func (f *SearchQueryField) FromDBValue(val any, _ Expression, _ backend.Backend) (any, error) {
	return fromDBString(val)
}
func (f *SearchQueryField) PreSave(model Model, add bool) (any, error) { return f.PreSaveValue(model, add) }
func (f *SearchQueryField) ColumnSpec(_ *Registry, b backend.Backend) (backend.ColumnSpec, error) {
	return f.buildColumnSpec(f, b), nil
}
func (f *SearchQueryField) GetCol(alias string) *Col                          { return NewCol(alias, f, f) }
func (f *SearchQueryField) GetLookup(name string) (LookupConstructor, bool)   { return f.defaultLookupFor("SearchQueryField", name) }
func (f *SearchQueryField) GetTransform(name string) (TransformConstructor, bool) { return f.defaultTransformFor("SearchQueryField", name) }
func (f *SearchQueryField) Clone() Field                                      { cp := *f; return &cp }

type float4Field struct {
	*FloatField
}

func (f *float4Field) DBType(b backend.Backend) string {
	if b != nil && b.Vendor() == "postgresql" {
		return "float4"
	}
	return f.FloatField.DBType(b)
}
func (f *float4Field) Clone() Field { return &float4Field{FloatField: f.FloatField.Clone().(*FloatField)} }

// --- SearchConfig ---

// SearchConfig represents a PostgreSQL text search configuration cast to ::regconfig.
type SearchConfig struct {
	BaseExpression
	Config Expression
}

// NewSearchConfig constructs a SearchConfig expression, or returns nil if cfg is nil.
func NewSearchConfig(cfg any) *SearchConfig {
	if cfg == nil {
		return nil
	}
	if sc, ok := cfg.(*SearchConfig); ok {
		return sc
	}
	var expr Expression
	if e, ok := cfg.(Expression); ok {
		expr = e
	} else {
		expr = NewValue(cfg)
	}
	return &SearchConfig{Config: expr}
}

func SearchConfigFromParameter(cfg any) *SearchConfig {
	if cfg == nil {
		return nil
	}
	if sc, ok := cfg.(*SearchConfig); ok {
		return sc
	}
	return NewSearchConfig(cfg)
}

func (s *SearchConfig) Equal(other any) bool {
	o, ok := other.(*SearchConfig)
	if !ok || o == nil || s == nil {
		return s == nil && (!ok || o == nil)
	}
	return lookupArgEqual(s.Config, o.Config)
}

func (s *SearchConfig) GetSourceExpressions() []Expression {
	if s.Config == nil {
		return nil
	}
	return []Expression{s.Config}
}
func (s *SearchConfig) SetSourceExpressions(exprs []Expression) {
	if len(exprs) > 0 {
		s.Config = exprs[0]
	}
}
func (s *SearchConfig) ResolveExpression(q *Query, allowJoins bool, reuse map[string]struct{}, summarize bool, forSave bool) (Expression, error) {
	cp := *s
	if s.Config != nil {
		res, err := s.Config.ResolveExpression(q, allowJoins, reuse, summarize, forSave)
		if err != nil {
			return nil, err
		}
		cp.Config = res
	}
	return &cp, nil
}
func (s *SearchConfig) AsSQL(compiler *SQLCompiler, b backend.Backend) (string, []any, error) {
	sqlStr, params, err := compiler.Compile(s.Config)
	if err != nil {
		return "", nil, err
	}
	return fmt.Sprintf("%s::regconfig", sqlStr), params, nil
}
func (s *SearchConfig) RelabeledClone(changeMap map[string]string) Expression {
	cp := *s
	if s.Config != nil {
		cp.Config = s.Config.RelabeledClone(changeMap)
	}
	return &cp
}
func (s *SearchConfig) Clone() Expression {
	cp := *s
	if s.Config != nil {
		cp.Config = s.Config.Clone()
	}
	return &cp
}

// --- SearchVector & CombinedSearchVector ---

// SearchVectorCombinable is implemented by SearchVectorExpr and CombinedSearchVector.
type SearchVectorCombinable interface {
	Expression
	Add(other SearchVectorCombinable) *CombinedSearchVector
	GetConfig() *SearchConfig
}

// SearchVectorOption configures a SearchVectorExpr.
type SearchVectorOption func(*SearchVectorExpr)

func WithSearchConfig(cfg any) SearchVectorOption {
	return func(s *SearchVectorExpr) { s.Config = SearchConfigFromParameter(cfg) }
}

func WithSearchWeight(weight any) SearchVectorOption {
	return func(s *SearchVectorExpr) {
		if weight == nil {
			return
		}
		if e, ok := weight.(Expression); ok {
			s.Weight = e
		} else {
			s.Weight = NewValue(weight)
		}
	}
}

// SearchVectorExpr represents PostgreSQL's to_tsvector([config, ]expr...) [setweight(..., w)].
type SearchVectorExpr struct {
	BaseExpression
	Expressions []Expression
	Config      *SearchConfig
	Weight      Expression
	Err         error
}

// SearchVector constructs a SearchVectorExpr over expressions or field names.
func SearchVector(exprs ...any) *SearchVectorExpr {
	var parsed []Expression
	var opts []SearchVectorOption
	for _, item := range exprs {
		switch v := item.(type) {
		case SearchVectorOption:
			opts = append(opts, v)
		case string:
			parsed = append(parsed, F(v))
		case Expression:
			parsed = append(parsed, v)
		default:
			parsed = append(parsed, asExpression(v))
		}
	}
	sv := &SearchVectorExpr{
		BaseExpression: BaseExpression{OutputField: NewSearchVectorField("")},
		Expressions:    parsed,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(sv)
		}
	}
	return sv
}

func (s *SearchVectorExpr) GetConfig() *SearchConfig { return s.Config }

func (s *SearchVectorExpr) Add(other SearchVectorCombinable) *CombinedSearchVector {
	return combineSearchVectors(s, other, "||")
}

func (s *SearchVectorExpr) GetSourceExpressions() []Expression {
	return s.Expressions
}
func (s *SearchVectorExpr) SetSourceExpressions(exprs []Expression) {
	s.Expressions = exprs
}
func (s *SearchVectorExpr) ContainsColumnReferences() bool {
	for _, e := range s.Expressions {
		if e != nil && e.ContainsColumnReferences() {
			return true
		}
	}
	return false
}
func (s *SearchVectorExpr) ContainsAggregate() bool {
	for _, e := range s.Expressions {
		if e != nil && e.ContainsAggregate() {
			return true
		}
	}
	return false
}
func (s *SearchVectorExpr) ContainsOverClause() bool {
	for _, e := range s.Expressions {
		if e != nil && e.ContainsOverClause() {
			return true
		}
	}
	return false
}
func (s *SearchVectorExpr) GetGroupByCols() []*Col {
	var cols []*Col
	for _, e := range s.Expressions {
		if e != nil {
			cols = append(cols, e.GetGroupByCols()...)
		}
	}
	if s.Config != nil && s.Config.Config != nil {
		cols = append(cols, s.Config.Config.GetGroupByCols()...)
	}
	return cols
}

func (s *SearchVectorExpr) ResolveExpression(q *Query, allowJoins bool, reuse map[string]struct{}, summarize bool, forSave bool) (Expression, error) {
	if s.Err != nil {
		return nil, s.Err
	}
	cp := *s
	cp.Expressions = make([]Expression, len(s.Expressions))
	for i, e := range s.Expressions {
		res, err := e.ResolveExpression(q, allowJoins, reuse, summarize, forSave)
		if err != nil {
			return nil, err
		}
		cp.Expressions[i] = res
	}
	if s.Config != nil {
		res, err := s.Config.ResolveExpression(q, allowJoins, reuse, summarize, forSave)
		if err != nil {
			return nil, err
		}
		cp.Config = res.(*SearchConfig)
	}
	if s.Weight != nil {
		res, err := s.Weight.ResolveExpression(q, allowJoins, reuse, summarize, forSave)
		if err != nil {
			return nil, err
		}
		cp.Weight = res
	}
	return &cp, nil
}

func (s *SearchVectorExpr) AsSQL(compiler *SQLCompiler, b backend.Backend) (string, []any, error) {
	if s.Err != nil {
		return "", nil, s.Err
	}
	var allParams []any
	var configSQL string
	if s.Config != nil {
		cs, cp, err := compiler.Compile(s.Config)
		if err != nil {
			return "", nil, err
		}
		configSQL = cs
		allParams = append(allParams, cp...)
	}
	parts := make([]string, 0, len(s.Expressions))
	for _, expr := range s.Expressions {
		target := expr
		if outF, err := expr.GetOutputField(); err == nil && outF != nil {
			switch outF.InternalType() {
			case "CharField", "TextField", "SlugField", "EmailField", "URLField", "FilePathField":
			default:
				target = Cast(expr, NewTextField(""))
			}
		} else {
			target = Cast(expr, NewTextField(""))
		}
		// Avoid double COALESCE(COALESCE(...))
		isAlreadyCoalesce := false
		if fn, ok := target.(*Func); ok && strings.EqualFold(fn.Function, "COALESCE") {
			isAlreadyCoalesce = true
		}
		if !isAlreadyCoalesce {
			target = Coalesce(target, NewValue(""))
		}
		es, ep, err := compiler.Compile(target)
		if err != nil {
			return "", nil, err
		}
		parts = append(parts, es)
		allParams = append(allParams, ep...)
	}
	joined := strings.Join(parts, " || ' ' || ")
	var sqlStr string
	if configSQL != "" {
		sqlStr = fmt.Sprintf("to_tsvector(%s, %s)", configSQL, joined)
	} else {
		sqlStr = fmt.Sprintf("to_tsvector(%s)", joined)
	}
	if s.Weight != nil {
		ws, wp, err := compiler.Compile(s.Weight)
		if err != nil {
			return "", nil, err
		}
		sqlStr = fmt.Sprintf("setweight(%s, %s)", sqlStr, ws)
		allParams = append(allParams, wp...)
	}
	return sqlStr, allParams, nil
}

func (s *SearchVectorExpr) RelabeledClone(changeMap map[string]string) Expression {
	cp := *s
	cp.Expressions = make([]Expression, len(s.Expressions))
	for i, e := range s.Expressions {
		cp.Expressions[i] = e.RelabeledClone(changeMap)
	}
	if s.Config != nil {
		cp.Config = s.Config.RelabeledClone(changeMap).(*SearchConfig)
	}
	if s.Weight != nil {
		cp.Weight = s.Weight.RelabeledClone(changeMap)
	}
	return &cp
}

func (s *SearchVectorExpr) Clone() Expression {
	cp := *s
	cp.Expressions = make([]Expression, len(s.Expressions))
	for i, e := range s.Expressions {
		cp.Expressions[i] = e.Clone()
	}
	if s.Config != nil {
		cp.Config = s.Config.Clone().(*SearchConfig)
	}
	if s.Weight != nil {
		cp.Weight = s.Weight.Clone()
	}
	return &cp
}

func (s *SearchVectorExpr) GetLookup(name string) (LookupConstructor, bool) {
	if name == "exact" {
		return func(lhs Expression, rhs any) Lookup { return newSearchVectorExactLookup(lhs, rhs) }, true
	}
	return nil, false
}

// CombinedSearchVector combines two SearchVectorCombinable expressions with ||.
type CombinedSearchVector struct {
	CombinedExpression
	Config *SearchConfig
	Err    error
}

func combineSearchVectors(lhs, rhs SearchVectorCombinable, op string) *CombinedSearchVector {
	if lhs == nil || rhs == nil {
		var bad any = rhs
		if lhs == nil {
			bad = lhs
		}
		return &CombinedSearchVector{
			Err: dberr.NewFieldError(fmt.Sprintf("SearchVector can only be combined with other SearchVector instances, got %T.", bad), nil),
		}
	}
	return &CombinedSearchVector{
		CombinedExpression: *NewCombinedExpression(lhs, op, rhs, NewSearchVectorField("")),
		Config:             lhs.GetConfig(),
	}
}

// CombineSearchVectors combines two SearchVector values, returning a TypeError-wrapped expression if either is non-SearchVector.
func CombineSearchVectors(lhs, rhs any) *CombinedSearchVector {
	l, lok := lhs.(SearchVectorCombinable)
	r, rok := rhs.(SearchVectorCombinable)
	if !lok || l == nil {
		return &CombinedSearchVector{
			Err: dberr.NewFieldError(fmt.Sprintf("SearchVector can only be combined with other SearchVector instances, got %T.", lhs), nil),
		}
	}
	if !rok || r == nil {
		return &CombinedSearchVector{
			Err: dberr.NewFieldError(fmt.Sprintf("SearchVector can only be combined with other SearchVector instances, got %T.", rhs), nil),
		}
	}
	return combineSearchVectors(l, r, "||")
}

func (c *CombinedSearchVector) GetConfig() *SearchConfig { return c.Config }
func (c *CombinedSearchVector) Add(other SearchVectorCombinable) *CombinedSearchVector {
	return combineSearchVectors(c, other, "||")
}
func (c *CombinedSearchVector) ResolveExpression(q *Query, allowJoins bool, reuse map[string]struct{}, summarize bool, forSave bool) (Expression, error) {
	if c.Err != nil {
		return nil, c.Err
	}
	res, err := c.CombinedExpression.ResolveExpression(q, allowJoins, reuse, summarize, forSave)
	if err != nil {
		return nil, err
	}
	ce := res.(*CombinedExpression)
	cp := *c
	cp.CombinedExpression = *ce
	return &cp, nil
}
func (c *CombinedSearchVector) AsSQL(compiler *SQLCompiler, b backend.Backend) (string, []any, error) {
	if c.Err != nil {
		return "", nil, c.Err
	}
	return c.CombinedExpression.AsSQL(compiler, b)
}
func (c *CombinedSearchVector) RelabeledClone(changeMap map[string]string) Expression {
	cp := *c
	cp.CombinedExpression = *c.CombinedExpression.RelabeledClone(changeMap).(*CombinedExpression)
	return &cp
}
func (c *CombinedSearchVector) Clone() Expression {
	cp := *c
	cp.CombinedExpression = *c.CombinedExpression.Clone().(*CombinedExpression)
	return &cp
}
func (c *CombinedSearchVector) GetLookup(name string) (LookupConstructor, bool) {
	if name == "exact" {
		return func(lhs Expression, rhs any) Lookup { return newSearchVectorExactLookup(lhs, rhs) }, true
	}
	return nil, false
}

// --- SearchQuery & CombinedSearchQuery ---

// SearchQueryCombinable is implemented by SearchQueryExpr and CombinedSearchQuery.
type SearchQueryCombinable interface {
	Expression
	And(other SearchQueryCombinable) *CombinedSearchQuery
	Or(other SearchQueryCombinable) *CombinedSearchQuery
	GetConfig() *SearchConfig
}

type SearchQueryOption func(*SearchQueryExpr)

func WithQueryConfig(cfg any) SearchQueryOption {
	return func(s *SearchQueryExpr) { s.Config = SearchConfigFromParameter(cfg) }
}

func WithSearchType(searchType string) SearchQueryOption {
	return func(s *SearchQueryExpr) { s.SearchType = searchType }
}

func WithInvert(invert bool) SearchQueryOption {
	return func(s *SearchQueryExpr) { s.InvertFlag = invert }
}

var searchQueryFunctions = map[string]string{
	"plain":     "plainto_tsquery",
	"phrase":    "phraseto_tsquery",
	"raw":       "to_tsquery",
	"websearch": "websearch_to_tsquery",
}

// SearchQueryExpr represents PostgreSQL's plainto_tsquery / phraseto_tsquery / to_tsquery / websearch_to_tsquery.
type SearchQueryExpr struct {
	BaseExpression
	ValueExpr  Expression
	Config     *SearchConfig
	InvertFlag bool
	SearchType string
	Function   string
	Err        error
}

// SearchQuery constructs a SearchQueryExpr from a string or Expression and optional SearchQueryOptions.
func SearchQuery(val any, opts ...SearchQueryOption) *SearchQueryExpr {
	var valExpr Expression
	if e, ok := val.(Expression); ok {
		valExpr = e
	} else {
		valExpr = NewValue(val)
	}
	sq := &SearchQueryExpr{
		BaseExpression: BaseExpression{OutputField: NewSearchQueryField("")},
		ValueExpr:      valExpr,
		SearchType:     "plain",
	}
	for _, opt := range opts {
		if opt != nil {
			opt(sq)
		}
	}
	fn, ok := searchQueryFunctions[sq.SearchType]
	if !ok {
		sq.Err = dberr.NewFieldError(fmt.Sprintf("Unknown search_type argument '%s'.", sq.SearchType), nil)
	} else {
		sq.Function = fn
	}
	return sq
}

func (s *SearchQueryExpr) GetConfig() *SearchConfig { return s.Config }
func (s *SearchQueryExpr) Invert() *SearchQueryExpr {
	cp := s.Clone().(*SearchQueryExpr)
	cp.InvertFlag = !cp.InvertFlag
	return cp
}
func (s *SearchQueryExpr) And(other SearchQueryCombinable) *CombinedSearchQuery {
	return combineSearchQueries(s, other, "&&")
}
func (s *SearchQueryExpr) Or(other SearchQueryCombinable) *CombinedSearchQuery {
	return combineSearchQueries(s, other, "||")
}

func (s *SearchQueryExpr) String() string {
	valStr := ""
	if v, ok := s.ValueExpr.(*Value); ok {
		valStr = fmt.Sprintf("Value('%v')", v.Val)
	} else if s.ValueExpr != nil {
		valStr = fmt.Sprint(s.ValueExpr)
	}
	res := fmt.Sprintf("SearchQuery(%s)", valStr)
	if s.InvertFlag {
		return "~" + res
	}
	return res
}

func (s *SearchQueryExpr) GetSourceExpressions() []Expression {
	if s.Config != nil {
		return []Expression{s.Config, s.ValueExpr}
	}
	return []Expression{s.ValueExpr}
}
func (s *SearchQueryExpr) SetSourceExpressions(exprs []Expression) {
	if len(exprs) == 2 {
		if sc, ok := exprs[0].(*SearchConfig); ok {
			s.Config = sc
		}
		s.ValueExpr = exprs[1]
	} else if len(exprs) == 1 {
		s.ValueExpr = exprs[0]
	}
}
func (s *SearchQueryExpr) ContainsColumnReferences() bool {
	return (s.ValueExpr != nil && s.ValueExpr.ContainsColumnReferences()) ||
		(s.Config != nil && s.Config.Config != nil && s.Config.Config.ContainsColumnReferences())
}
func (s *SearchQueryExpr) ResolveExpression(q *Query, allowJoins bool, reuse map[string]struct{}, summarize bool, forSave bool) (Expression, error) {
	if s.Err != nil {
		return nil, s.Err
	}
	cp := *s
	if s.Config != nil {
		res, err := s.Config.ResolveExpression(q, allowJoins, reuse, summarize, forSave)
		if err != nil {
			return nil, err
		}
		cp.Config = res.(*SearchConfig)
	}
	if s.ValueExpr != nil {
		res, err := s.ValueExpr.ResolveExpression(q, allowJoins, reuse, summarize, forSave)
		if err != nil {
			return nil, err
		}
		cp.ValueExpr = res
	}
	return &cp, nil
}
func (s *SearchQueryExpr) AsSQL(compiler *SQLCompiler, b backend.Backend) (string, []any, error) {
	if s.Err != nil {
		return "", nil, s.Err
	}
	var params []any
	var argSQLs []string
	if s.Config != nil {
		cs, cp, err := compiler.Compile(s.Config)
		if err != nil {
			return "", nil, err
		}
		argSQLs = append(argSQLs, cs)
		params = append(params, cp...)
	}
	vs, vp, err := compiler.Compile(s.ValueExpr)
	if err != nil {
		return "", nil, err
	}
	argSQLs = append(argSQLs, vs)
	params = append(params, vp...)

	sqlStr := fmt.Sprintf("%s(%s)", s.Function, strings.Join(argSQLs, ", "))
	if s.InvertFlag {
		sqlStr = fmt.Sprintf("!!(%s)", sqlStr)
	}
	return sqlStr, params, nil
}
func (s *SearchQueryExpr) RelabeledClone(changeMap map[string]string) Expression {
	cp := *s
	if s.Config != nil {
		cp.Config = s.Config.RelabeledClone(changeMap).(*SearchConfig)
	}
	if s.ValueExpr != nil {
		cp.ValueExpr = s.ValueExpr.RelabeledClone(changeMap)
	}
	return &cp
}
func (s *SearchQueryExpr) Clone() Expression {
	cp := *s
	if s.Config != nil {
		cp.Config = s.Config.Clone().(*SearchConfig)
	}
	if s.ValueExpr != nil {
		cp.ValueExpr = s.ValueExpr.Clone()
	}
	return &cp
}

// CombinedSearchQuery combines two SearchQueryCombinable expressions with && or ||.
type CombinedSearchQuery struct {
	CombinedExpression
	Config *SearchConfig
	Err    error
}

func combineSearchQueries(lhs, rhs SearchQueryCombinable, op string) *CombinedSearchQuery {
	if lhs == nil || rhs == nil {
		var bad any = rhs
		if lhs == nil {
			bad = lhs
		}
		return &CombinedSearchQuery{
			Err: dberr.NewFieldError(fmt.Sprintf("SearchQuery can only be combined with other SearchQuery instances, got %T.", bad), nil),
		}
	}
	return &CombinedSearchQuery{
		CombinedExpression: *NewCombinedExpression(lhs, op, rhs, NewSearchQueryField("")),
		Config:             lhs.GetConfig(),
	}
}

// CombineSearchQueries combines two SearchQuery values, returning a TypeError-wrapped expression if either is invalid.
func CombineSearchQueries(lhs any, op string, rhs any) *CombinedSearchQuery {
	return combineSearchQueriesAny(lhs, op, rhs)
}

func combineSearchQueriesAny(lhs any, op string, rhs any) *CombinedSearchQuery {
	l, lok := lhs.(SearchQueryCombinable)
	r, rok := rhs.(SearchQueryCombinable)
	if !lok || l == nil {
		return &CombinedSearchQuery{
			Err: dberr.NewFieldError(fmt.Sprintf("SearchQuery can only be combined with other SearchQuery instances, got %T.", lhs), nil),
		}
	}
	if !rok || r == nil {
		return &CombinedSearchQuery{
			Err: dberr.NewFieldError(fmt.Sprintf("SearchQuery can only be combined with other SearchQuery instances, got %T.", rhs), nil),
		}
	}
	return combineSearchQueries(l, r, op)
}

func (c *CombinedSearchQuery) GetConfig() *SearchConfig { return c.Config }
func (c *CombinedSearchQuery) And(other SearchQueryCombinable) *CombinedSearchQuery {
	return combineSearchQueries(c, other, "&&")
}
func (c *CombinedSearchQuery) Or(other SearchQueryCombinable) *CombinedSearchQuery {
	return combineSearchQueries(c, other, "||")
}
func (c *CombinedSearchQuery) String() string {
	return fmt.Sprintf("(%v %s %v)", c.LHS, c.Connector, c.RHS)
}
func (c *CombinedSearchQuery) ResolveExpression(q *Query, allowJoins bool, reuse map[string]struct{}, summarize bool, forSave bool) (Expression, error) {
	if c.Err != nil {
		return nil, c.Err
	}
	res, err := c.CombinedExpression.ResolveExpression(q, allowJoins, reuse, summarize, forSave)
	if err != nil {
		return nil, err
	}
	ce := res.(*CombinedExpression)
	cp := *c
	cp.CombinedExpression = *ce
	return &cp, nil
}
func (c *CombinedSearchQuery) AsSQL(compiler *SQLCompiler, b backend.Backend) (string, []any, error) {
	if c.Err != nil {
		return "", nil, c.Err
	}
	return c.CombinedExpression.AsSQL(compiler, b)
}
func (c *CombinedSearchQuery) RelabeledClone(changeMap map[string]string) Expression {
	cp := *c
	cp.CombinedExpression = *c.CombinedExpression.RelabeledClone(changeMap).(*CombinedExpression)
	return &cp
}
func (c *CombinedSearchQuery) Clone() Expression {
	cp := *c
	cp.CombinedExpression = *c.CombinedExpression.Clone().(*CombinedExpression)
	return &cp
}

// --- SearchVectorExact & SearchLookup ---

func newSearchVectorExactLookup(lhs Expression, rhs any) Lookup {
	l := newBuiltinLookup("exact", lhs, rhs)
	l.CustomSQL = func(bl *BuiltinLookup, compiler *SQLCompiler, b backend.Backend) (string, []any, error) {
		lhsSQL, lhsParams, err := compiler.Compile(bl.Lhs)
		if err != nil {
			return "", nil, err
		}
		var rhsExpr Expression
		if sq, ok := bl.Rhs.(SearchQueryCombinable); ok {
			rhsExpr = sq
		} else {
			var cfg *SearchConfig
			if sv, ok := bl.Lhs.(*SearchVectorExpr); ok {
				cfg = sv.Config
			} else if csv, ok := bl.Lhs.(*CombinedSearchVector); ok {
				cfg = csv.Config
			}
			sq := SearchQuery(bl.Rhs)
			if cfg != nil {
				sq.Config = cfg
			}
			rhsExpr = sq
		}
		res, err := rhsExpr.ResolveExpression(compiler.Query, true, nil, false, false)
		if err != nil {
			return "", nil, err
		}
		rhsSQL, rhsParams, err := compiler.Compile(res)
		if err != nil {
			return "", nil, err
		}
		return fmt.Sprintf("%s @@ %s", lhsSQL, rhsSQL), append(lhsParams, rhsParams...), nil
	}
	return l
}

func newSearchLookup(lhs Expression, rhs any) Lookup {
	l := newBuiltinLookup("search", lhs, rhs)
	l.CustomSQL = func(bl *BuiltinLookup, compiler *SQLCompiler, b backend.Backend) (string, []any, error) {
		lhsTarget := bl.Lhs
		var rhsCfg *SearchConfig
		if sq, ok := bl.Rhs.(SearchQueryCombinable); ok {
			rhsCfg = sq.GetConfig()
		}
		outF, _ := lhsTarget.GetOutputField()
		if outF == nil || outF.InternalType() != "SearchVectorField" {
			sv := SearchVector(lhsTarget)
			if rhsCfg != nil {
				sv.Config = rhsCfg
			}
			resolved, err := sv.ResolveExpression(compiler.Query, true, nil, false, false)
			if err != nil {
				return "", nil, err
			}
			lhsTarget = resolved
		}
		exact := newSearchVectorExactLookup(lhsTarget, bl.Rhs).(*BuiltinLookup)
		return exact.CustomSQL(exact, compiler, b)
	}
	return l
}

// --- SearchRank ---

type SearchRankOption func(*searchRankConfig)

type searchRankConfig struct {
	weights       any
	normalization any
	coverDensity  bool
}

func WithRankWeights(weights any) SearchRankOption {
	return func(c *searchRankConfig) { c.weights = weights }
}

func WithRankNormalization(norm any) SearchRankOption {
	return func(c *searchRankConfig) { c.normalization = norm }
}

func WithCoverDensity(enabled bool) SearchRankOption {
	return func(c *searchRankConfig) { c.coverDensity = enabled }
}

// SearchRank constructs a PostgreSQL ts_rank / ts_rank_cd expression.
func SearchRank(vector, query any, opts ...SearchRankOption) *Func {
	var cfg searchRankConfig
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	var vecExpr Expression
	if e, ok := vector.(Expression); ok {
		if _, isF := e.(*FExpr); isF {
			vecExpr = SearchVector(e)
		} else {
			vecExpr = e
		}
	} else if s, ok := vector.(string); ok {
		vecExpr = SearchVector(s)
	} else {
		vecExpr = SearchVector(asExpression(vector))
	}
	var qExpr Expression
	if e, ok := query.(Expression); ok {
		qExpr = e
	} else {
		qExpr = SearchQuery(query)
	}
	exprs := []Expression{}
	if cfg.weights != nil {
		var wExpr Expression
		if e, ok := cfg.weights.(Expression); ok {
			wExpr = e
		} else {
			wExpr = NewValue(cfg.weights)
		}
		wExpr = Cast(wExpr, NewArrayField("", &float4Field{FloatField: NewFloatField("")}))
		exprs = append(exprs, wExpr)
	}
	exprs = append(exprs, vecExpr, qExpr)
	if cfg.normalization != nil {
		if e, ok := cfg.normalization.(Expression); ok {
			exprs = append(exprs, e)
		} else {
			exprs = append(exprs, NewValue(cfg.normalization))
		}
	}
	fnName := "ts_rank"
	if cfg.coverDensity {
		fnName = "ts_rank_cd"
	}
	fn := &Func{
		BaseExpression: BaseExpression{OutputField: NewFloatField("")},
		Function:       fnName,
		Template:       "%(function)s(%(expressions)s)",
		ArgJoiner:      ", ",
		Expressions:    exprs,
	}
	return fn
}

// --- SearchHeadline ---

type SearchHeadlineOption func(*searchHeadlineConfig)

type searchHeadlineConfig struct {
	config            any
	startSel          *string
	stopSel           *string
	maxWords          *int
	minWords          *int
	shortWord         *int
	highlightAll      *bool
	maxFragments      *int
	fragmentDelimiter *string
}

func WithHeadlineConfig(cfg any) SearchHeadlineOption {
	return func(c *searchHeadlineConfig) { c.config = cfg }
}
func WithStartSel(s string) SearchHeadlineOption {
	return func(c *searchHeadlineConfig) { c.startSel = &s }
}
func WithStopSel(s string) SearchHeadlineOption {
	return func(c *searchHeadlineConfig) { c.stopSel = &s }
}
func WithMaxWords(n int) SearchHeadlineOption {
	return func(c *searchHeadlineConfig) { c.maxWords = &n }
}
func WithMinWords(n int) SearchHeadlineOption {
	return func(c *searchHeadlineConfig) { c.minWords = &n }
}
func WithShortWord(n int) SearchHeadlineOption {
	return func(c *searchHeadlineConfig) { c.shortWord = &n }
}
func WithHighlightAll(b bool) SearchHeadlineOption {
	return func(c *searchHeadlineConfig) { c.highlightAll = &b }
}
func WithMaxFragments(n int) SearchHeadlineOption {
	return func(c *searchHeadlineConfig) { c.maxFragments = &n }
}
func WithFragmentDelimiter(s string) SearchHeadlineOption {
	return func(c *searchHeadlineConfig) { c.fragmentDelimiter = &s }
}

// SearchHeadline constructs a PostgreSQL ts_headline(...) expression.
func SearchHeadline(expr, query any, opts ...SearchHeadlineOption) *Func {
	var cfg searchHeadlineConfig
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	var docExpr Expression
	if s, ok := expr.(string); ok {
		docExpr = F(s)
	} else {
		docExpr = argToExpr(expr)
	}
	var qExpr Expression
	if e, ok := query.(Expression); ok {
		qExpr = e
	} else {
		qExpr = SearchQuery(query)
	}
	exprs := []Expression{}
	if cfg.config != nil {
		exprs = append(exprs, SearchConfigFromParameter(cfg.config))
	}
	exprs = append(exprs, docExpr, qExpr)

	var optPairs []string
	if cfg.startSel != nil {
		optPairs = append(optPairs, fmt.Sprintf("StartSel=%s", quoteHeadlineOpt(*cfg.startSel)))
	}
	if cfg.stopSel != nil {
		optPairs = append(optPairs, fmt.Sprintf("StopSel=%s", quoteHeadlineOpt(*cfg.stopSel)))
	}
	if cfg.maxWords != nil {
		optPairs = append(optPairs, fmt.Sprintf("MaxWords=%d", *cfg.maxWords))
	}
	if cfg.minWords != nil {
		optPairs = append(optPairs, fmt.Sprintf("MinWords=%d", *cfg.minWords))
	}
	if cfg.shortWord != nil {
		optPairs = append(optPairs, fmt.Sprintf("ShortWord=%d", *cfg.shortWord))
	}
	if cfg.highlightAll != nil {
		if *cfg.highlightAll {
			optPairs = append(optPairs, "HighlightAll=true")
		} else {
			optPairs = append(optPairs, "HighlightAll=false")
		}
	}
	if cfg.maxFragments != nil {
		optPairs = append(optPairs, fmt.Sprintf("MaxFragments=%d", *cfg.maxFragments))
	}
	if cfg.fragmentDelimiter != nil {
		optPairs = append(optPairs, fmt.Sprintf("FragmentDelimiter=%s", quoteHeadlineOpt(*cfg.fragmentDelimiter)))
	}
	if len(optPairs) > 0 {
		exprs = append(exprs, NewValue(strings.Join(optPairs, ", ")))
	}
	return &Func{
		BaseExpression: BaseExpression{OutputField: NewTextField("")},
		Function:       "ts_headline",
		Template:       "%(function)s(%(expressions)s)",
		ArgJoiner:      ", ",
		Expressions:    exprs,
	}
}

func quoteHeadlineOpt(s string) string {
	if s == "" || strings.ContainsAny(s, " ,=\"'") {
		return `"` + strings.ReplaceAll(s, `"`, `\"`) + `"`
	}
	return s
}

// --- Trigram Functions ---

func trigramFunc(fn string, arg1, arg2 any, joiner string) *Func {
	f := &Func{
		BaseExpression: BaseExpression{OutputField: NewFloatField("")},
		Function:       fn,
		ArgJoiner:      joiner,
		Expressions:    []Expression{argToExpr(arg1), argToExpr(arg2)},
	}
	if fn == "" {
		f.Template = "(%(expressions)s)"
	} else {
		f.Template = "%(function)s(%(expressions)s)"
	}
	return f
}

func trigramBase(fn string, expr any, s any, joiner string) *Func {
	var rhs Expression
	if e, ok := s.(Expression); ok {
		rhs = e
	} else {
		rhs = NewValue(s)
	}
	return trigramFunc(fn, expr, rhs, joiner)
}

func trigramWordBase(fn string, s any, expr any, joiner string) *Func {
	var lhs Expression
	if e, ok := s.(Expression); ok {
		lhs = e
	} else {
		lhs = NewValue(s)
	}
	return trigramFunc(fn, lhs, expr, joiner)
}

func TrigramSimilarity(expr, s any) *Func {
	return trigramBase("SIMILARITY", expr, s, ", ")
}

func TrigramDistance(expr, s any) *Func {
	return trigramBase("", expr, s, " <-> ")
}

func TrigramWordSimilarity(s, expr any) *Func {
	return trigramWordBase("WORD_SIMILARITY", s, expr, ", ")
}

func TrigramWordDistance(s, expr any) *Func {
	return trigramWordBase("", s, expr, " <<-> ")
}

func TrigramStrictWordSimilarity(s, expr any) *Func {
	return trigramWordBase("STRICT_WORD_SIMILARITY", s, expr, ", ")
}

func TrigramStrictWordDistance(s, expr any) *Func {
	return trigramWordBase("", s, expr, " <<<-> ")
}

// --- ArraySubquery ---

// ArraySubquery wraps a subquery in PostgreSQL's ARRAY(subquery) expression.
type ArraySubquery struct {
	Subquery
}

// NewArraySubquery constructs an ArraySubquery for qOrQS (*Query or *QuerySet[T]).
func NewArraySubquery(qOrQS any) *ArraySubquery {
	var q *Query
	switch v := qOrQS.(type) {
	case *Query:
		q = v
	case interface{ RawQuery() *Query }:
		q = v.RawQuery()
	}
	sq := NewSubquery(q)
	sq.Template = "ARRAY(%(subquery)s)"
	as := &ArraySubquery{Subquery: *sq}
	as.OutputField = as.resolveArrayOutputField()
	return as
}

func (a *ArraySubquery) resolveArrayOutputField() Field {
	if a.Query != nil {
		if len(a.Query.Select) == 1 {
			if f, err := a.Query.Select[0].GetOutputField(); err == nil && f != nil {
				return NewArrayField("", f)
			}
		}
		if len(a.Query.ValuesSelect) == 1 && a.Query.GetMeta() != nil {
			if f, err := a.Query.GetMeta().GetField(a.Query.ValuesSelect[0]); err == nil {
				return NewArrayField("", f)
			}
		}
		for _, vName := range a.Query.ValuesSelect {
			if ann, ok := a.Query.Annotations[vName]; ok && ann != nil {
				if f, err := ann.GetOutputField(); err == nil && f != nil {
					return NewArrayField("", f)
				}
			}
		}
		if len(a.Query.Annotations) == 1 {
			for _, ann := range a.Query.Annotations {
				if ann != nil {
					if f, err := ann.GetOutputField(); err == nil && f != nil {
						return NewArrayField("", f)
					}
				}
			}
		}
	}
	return NewArrayField("", NewTextField(""))
}

func (a *ArraySubquery) GetOutputField() (Field, error) {
	return a.resolveArrayOutputField(), nil
}

func (a *ArraySubquery) ResolveExpression(q *Query, allowJoins bool, reuse map[string]struct{}, summarize bool, forSave bool) (Expression, error) {
	res, err := a.Subquery.ResolveExpression(q, allowJoins, reuse, summarize, forSave)
	if err != nil {
		return nil, err
	}
	sq := res.(*Subquery)
	out := &ArraySubquery{Subquery: *sq}
	out.OutputField = out.resolveArrayOutputField()
	return out, nil
}

func (a *ArraySubquery) RelabeledClone(changeMap map[string]string) Expression {
	res := a.Subquery.RelabeledClone(changeMap).(*Subquery)
	return &ArraySubquery{Subquery: *res}
}

func (a *ArraySubquery) Clone() Expression {
	res := a.Subquery.Clone().(*Subquery)
	return &ArraySubquery{Subquery: *res}
}
