package orm

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
	"strings"

	"github.com/jlmorton/gjango/db/backend"
	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/db/dberr"
)

// TableSpecFromModel converts a ModelMeta into a backend.TableSpec for DDL execution.
func TableSpecFromModel(reg *Registry, b backend.Backend, meta *ModelMeta) (backend.TableSpec, error) {
	if meta == nil {
		return backend.TableSpec{}, dberr.NewFieldError("cannot build TableSpec from nil ModelMeta", nil)
	}
	supportsTablespaces := b != nil && b.Features() != nil && b.Features().SupportsTablespaces()
	tablespace := ""
	if supportsTablespaces {
		tablespace = meta.DBTablespace
	}
	spec := backend.TableSpec{
		Name:       meta.DBTable,
		Comment:    meta.DBTableComment,
		Tablespace: tablespace,
	}

	if meta.IsCompositePK() {
		pkCols := make([]string, 0, len(meta.CompositePKFields))
		for _, pf := range meta.CompositePKFields {
			pkCols = append(pkCols, pf.Column())
		}
		spec.PrimaryKey = pkCols
	}

	for _, f := range meta.LocalConcreteFields {
		colSpec, err := f.ColumnSpec(reg, b)
		if err != nil {
			return spec, fmt.Errorf("%s.%s: %w", meta.Label(), f.Name(), err)
		}
		if !supportsTablespaces {
			colSpec.Tablespace = ""
		} else if colSpec.Tablespace == "" && (f.IsPrimaryKey() || f.IsUnique() || f.IsDBIndex() || (meta.AutoCreated && f.IsRelation())) {
			colSpec.Tablespace = meta.DBTablespace
		}
		spec.Columns = append(spec.Columns, colSpec)

		if f.IsDBIndex() && !f.IsPrimaryKey() && !f.IsUnique() {
			if f.IsRelation() && b != nil && !b.Features().IndexesForeignKeys() {
				continue
			}
			idxName := backend.NamesDigestLen(8, meta.DBTable, f.Column())
			spec.Indexes = append(spec.Indexes, backend.IndexSpec{
				Name:       truncateDDLName(b, fmt.Sprintf("%s_%s_%s_idx", meta.DBTable, f.Column(), idxName)),
				Table:      meta.DBTable,
				Columns:    []string{f.Column()},
				Tablespace: colSpec.Tablespace,
			})
		}
	}

	// UniqueTogether -> UNIQUE constraints
	for _, ut := range meta.UniqueTogether {
		if len(ut) == 0 {
			continue
		}
		cols := make([]string, 0, len(ut))
		for _, fname := range ut {
			f, err := meta.GetField(fname)
			if err != nil {
				return spec, err
			}
			cols = append(cols, f.Column())
		}
		digest := backend.NamesDigestLen(8, append([]string{meta.DBTable}, cols...)...)
		spec.Constraints = append(spec.Constraints, backend.ConstraintSpec{
			Name:    truncateDDLName(b, fmt.Sprintf("%s_%s_%s_uniq", meta.DBTable, strings.Join(cols, "_"), digest)),
			Type:    backend.ConstraintUnique,
			Columns: cols,
		})
	}

	// ModelMeta.Constraints
	for _, c := range meta.Constraints {
		cs := backend.ConstraintSpec{
			Name:                  c.Name,
			Type:                  c.Kind,
			CheckSQL:              c.CheckSQL,
			Deferrable:            c.Deferrable,
			NullsDistinct:         c.NullsDistinct,
			ViolationErrorMessage: c.ViolationErrorMessage,
		}
		for _, fname := range c.Fields {
			if f, err := meta.GetField(fname); err == nil {
				cs.Columns = append(cs.Columns, f.Column())
			} else {
				cs.Columns = append(cs.Columns, fname)
			}
		}
		for _, inc := range c.Include {
			if f, err := meta.GetField(inc); err == nil {
				cs.Include = append(cs.Include, f.Column())
			} else {
				cs.Include = append(cs.Include, inc)
			}
		}
		if c.Kind == backend.ConstraintUnique && (c.Condition != nil || len(c.Expressions) > 0 || len(c.OpClasses) > 0) {
			if c.Condition != nil && b != nil && !b.Features().SupportsPartialIndexes() {
				continue
			}
			if len(c.Expressions) > 0 && b != nil && !b.Features().SupportsExpressionIndexes() {
				continue
			}
			if len(c.OpClasses) > 0 && b != nil && b.Vendor() != "postgresql" {
				continue
			}
			is := backend.IndexSpec{
				Name:      cs.Name,
				Table:     meta.DBTable,
				Columns:   cs.Columns,
				Unique:    true,
				Include:   cs.Include,
				OpClasses: append([]string(nil), c.OpClasses...),
			}
			if c.Condition != nil {
				compiled, err := compileDDLWhere(b, meta, c.Condition)
				if err != nil {
					return spec, err
				}
				is.Where = compiled
			}
			for _, expr := range c.Expressions {
				compiled, err := compileIndexExpr(b, meta, expr)
				if err != nil {
					return spec, err
				}
				if compiled != "" {
					is.Expressions = append(is.Expressions, compiled)
				}
			}
			if is.Name == "" {
				is.Name = truncateDDLName(b, fmt.Sprintf("%s_%s_uniq", meta.DBTable, backend.NamesDigestLen(8, append([]string{meta.DBTable}, is.Columns...)...)))
			}
			spec.Indexes = append(spec.Indexes, is)
			continue
		}
		if c.Kind == backend.ConstraintExclusion && cs.CheckSQL == "" && (len(c.ExclusionExprs) > 0 || len(c.Expressions) > 0) {
			if b != nil && b.Vendor() != "postgresql" {
				continue
			}
			var terms []string
			if len(c.ExclusionExprs) > 0 {
				terms = make([]string, 0, len(c.ExclusionExprs))
				for _, ex := range c.ExclusionExprs {
					inner := ex.Expr
					if inner == nil && ex.Field != "" {
						inner = F(ex.Field)
					}
					if inner == nil {
						continue
					}
					if ex.OpClass != "" {
						inner = OpClass(inner, ex.OpClass)
					}
					compiled, err := compileIndexExpr(b, meta, inner)
					if err != nil {
						return spec, err
					}
					if compiled == "" {
						continue
					}
					if ex.Op != "" {
						compiled = compiled + " WITH " + ex.Op
					}
					terms = append(terms, compiled)
				}
			} else {
				terms = make([]string, 0, len(c.Expressions))
				for _, expr := range c.Expressions {
					compiled, err := compileIndexExpr(b, meta, expr)
					if err != nil {
						return spec, err
					}
					if compiled != "" {
						terms = append(terms, compiled)
					}
				}
			}
			idxType := c.IndexType
			if idxType == "" {
				idxType = "GIST"
			}
			cs.CheckSQL = fmt.Sprintf("USING %s (%s)", idxType, strings.Join(terms, ", "))
			if c.Condition != nil {
				condSQL, err := compileDDLWhere(b, meta, c.Condition)
				if err != nil {
					return spec, err
				}
				cs.Where = condSQL
			}
		}
		if cs.CheckSQL == "" && c.Check != nil {
			compiled, err := compileDDLWhere(b, meta, c.Check)
			if err != nil {
				return spec, err
			}
			cs.CheckSQL = compiled
		}
		if cs.CheckSQL == "" && c.CheckExpr != nil {
			compiled, err := compileDDLExpr(b, meta, c.CheckExpr)
			if err != nil {
				return spec, err
			}
			cs.CheckSQL = compiled
		}
		if cs.Name == "" {
			cs.Name = truncateDDLName(b, fmt.Sprintf("%s_%s_chk", meta.DBTable, backend.NamesDigestLen(8, meta.DBTable, string(c.Kind), strings.Join(cs.Columns, "_"), cs.CheckSQL)))
		}
		spec.Constraints = append(spec.Constraints, cs)
	}

	// ModelMeta.Indexes
	for _, idx := range meta.Indexes {
		is, err := IndexSpecFromDef(b, meta, idx)
		if err != nil {
			return spec, err
		}
		spec.Indexes = append(spec.Indexes, is)
	}

	return spec, nil
}

// IndexSpecFromDef converts an IndexDef for meta into a backend.IndexSpec for SchemaEditor DDL.
func IndexSpecFromDef(b backend.Backend, meta *ModelMeta, idx IndexDef) (backend.IndexSpec, error) {
	if meta == nil {
		return backend.IndexSpec{}, dberr.NewFieldError("IndexSpecFromDef requires non-nil ModelMeta", nil)
	}
	is := backend.IndexSpec{
		Name:       idx.Name,
		Table:      meta.DBTable,
		Unique:     idx.Unique,
		Type:       idx.Type,
		OpClasses:  append([]string(nil), idx.OpClasses...),
		With:       append([]string(nil), idx.With...),
		Tablespace: idx.DBTablespace,
	}
	exprs := append([]Expression(nil), idx.Expressions...)
	if len(idx.Fields) > 0 {
		hasTransform := false
		for _, fieldSpec := range idx.Fields {
			name := strings.TrimPrefix(fieldSpec, "-")
			if _, err := meta.GetField(name); err != nil && strings.Contains(name, "__") {
				hasTransform = true
				break
			}
		}
		if hasTransform {
			for _, fieldSpec := range idx.Fields {
				desc := strings.HasPrefix(fieldSpec, "-")
				name := strings.TrimPrefix(fieldSpec, "-")
				if desc {
					exprs = append(exprs, F(name).Desc())
				} else {
					exprs = append(exprs, F(name))
				}
			}
		} else {
			for _, fieldSpec := range idx.Fields {
				desc := false
				name := fieldSpec
				if strings.HasPrefix(name, "-") {
					desc = true
					name = name[1:]
				}
				colName := name
				if f, err := meta.GetField(name); err == nil {
					colName = f.Column()
				}
				is.Columns = append(is.Columns, colName)
				if desc {
					is.Orders = append(is.Orders, "DESC")
				} else {
					is.Orders = append(is.Orders, "ASC")
				}
			}
		}
	}
	for _, inc := range idx.Include {
		if f, err := meta.GetField(inc); err == nil {
			is.Include = append(is.Include, f.Column())
		} else {
			is.Include = append(is.Include, inc)
		}
	}
	if idx.Condition != nil && (b == nil || b.Features() == nil || b.Features().SupportsPartialIndexes()) {
		compiled, err := compileDDLWhere(b, meta, idx.Condition)
		if err != nil {
			return is, err
		}
		is.Where = compiled
	}
	for _, expr := range exprs {
		compiled, err := compileIndexExpr(b, meta, expr)
		if err != nil {
			return is, err
		}
		if compiled != "" {
			is.Expressions = append(is.Expressions, compiled)
		}
	}
	if is.Name == "" {
		cp := idx.Clone()
		_ = SetIndexName(meta, &cp)
		if cp.Name != "" {
			is.Name = cp.Name
		} else {
			is.Name = fmt.Sprintf("%s_%s_idx", meta.DBTable, backend.NamesDigestLen(8, append([]string{meta.DBTable}, is.Columns...)...))
		}
	}
	return is, nil
}

func compileDDLExpr(b backend.Backend, meta *ModelMeta, expr Expression) (string, error) {
	if expr == nil {
		return "", nil
	}
	q := NewQuery(meta)
	q.AliasCols = false
	res, err := expr.ResolveExpression(q, false, nil, false, false)
	if err != nil {
		return "", err
	}
	compiler := NewSQLCompiler(q, b)
	sqlStr, params, err := compiler.Compile(res)
	if err != nil {
		return "", err
	}
	return substituteDDLParams(b, sqlStr, params)
}

type rawIndexSQL struct {
	BaseExpression
	sql string
}

func (r *rawIndexSQL) ResolveExpression(*Query, bool, map[string]struct{}, bool, bool) (Expression, error) {
	return r, nil
}
func (r *rawIndexSQL) AsSQL(*SQLCompiler, backend.Backend) (string, []any, error) {
	return r.sql, nil, nil
}
func (r *rawIndexSQL) RelabeledClone(map[string]string) Expression { return r }
func (r *rawIndexSQL) Clone() Expression                         { return r }

func compileIndexExpr(b backend.Backend, meta *ModelMeta, expr Expression) (string, error) {
	if expr == nil {
		return "", nil
	}
	collateAsExpr := b != nil && b.Features() != nil && b.Features().CollateAsIndexExpression()
	var orderWrapper *OrderBy
	var opClassWrapper *OpClassExpr
	var collateWrapper *Func
	cur := expr
	for cur != nil {
		if ob, ok := cur.(*OrderBy); ok && orderWrapper == nil {
			orderWrapper = ob
			cur = ob.Expr
			continue
		}
		if oc, ok := cur.(*OpClassExpr); ok && opClassWrapper == nil {
			opClassWrapper = oc
			cur = oc.Expr
			continue
		}
		if !collateAsExpr {
			if fn, ok := cur.(*Func); ok && fn.Function == "COLLATE" && collateWrapper == nil && len(fn.Expressions) > 0 {
				collateWrapper = fn
				cur = fn.Expressions[0]
				continue
			}
		}
		break
	}
	q := NewQuery(meta)
	q.AliasCols = false
	res, err := cur.ResolveExpression(q, false, nil, false, false)
	if err != nil {
		return "", err
	}
	compiler := NewSQLCompiler(q, b)
	rootSQL, params, err := compiler.Compile(res)
	if err != nil {
		return "", err
	}
	rootSQL, err = substituteDDLParams(b, rootSQL, params)
	if err != nil {
		return "", err
	}
	if _, isCol := res.(*Col); !isCol && !hasMatchingOuterParens(rootSQL) {
		rootSQL = "(" + rootSQL + ")"
	}
	if collateWrapper != nil {
		if collateWrapper.Err != nil {
			return "", collateWrapper.Err
		}
		cp := *collateWrapper
		cp.Expressions = []Expression{&rawIndexSQL{sql: rootSQL}}
		s, p, cErr := compiler.Compile(&cp)
		if cErr != nil {
			return "", cErr
		}
		rootSQL, cErr = substituteDDLParams(b, s, p)
		if cErr != nil {
			return "", cErr
		}
	}
	if opClassWrapper != nil && opClassWrapper.Name != "" {
		rootSQL = rootSQL + " " + opClassWrapper.Name
	}
	if orderWrapper != nil {
		cp := *orderWrapper
		cp.Expr = &rawIndexSQL{sql: rootSQL}
		s, p, oErr := compiler.Compile(&cp)
		if oErr != nil {
			return "", oErr
		}
		rootSQL, oErr = substituteDDLParams(b, s, p)
		if oErr != nil {
			return "", oErr
		}
	}
	return rootSQL, nil
}

func hasMatchingOuterParens(s string) bool {
	if len(s) < 2 || s[0] != '(' || s[len(s)-1] != ')' {
		return false
	}
	depth := 0
	inQuote := false
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if ch == '\'' {
			inQuote = !inQuote
			continue
		}
		if inQuote {
			continue
		}
		switch ch {
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 && i < len(s)-1 {
				return false
			}
		}
	}
	return depth == 0
}

// CompileDDLWhere compiles a QNode condition into a DDL WHERE/CHECK SQL string.
func CompileDDLWhere(b backend.Backend, meta *ModelMeta, qNode *QNode) (string, error) {
	return compileDDLWhere(b, meta, qNode)
}

func compileDDLWhere(b backend.Backend, meta *ModelMeta, qNode *QNode) (string, error) {
	q := NewQuery(meta)
	q.AliasCols = false
	if err := q.AddQ(qNode); err != nil {
		return "", err
	}
	compiler := NewSQLCompiler(q, b)
	whereSQL, params, err := compiler.Compile(q.Where)
	if err == dberr.ErrFullResultSet {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return substituteDDLParams(b, whereSQL, params)
}

func substituteDDLParams(b backend.Backend, sqlStr string, params []any) (string, error) {
	if len(params) == 0 || b == nil {
		return sqlStr, nil
	}
	editor := b.SchemaEditor(nil)
	if editor == nil {
		return sqlStr, nil
	}
	// Substitute placeholders sequentially with quoted SQL literals (DDL forbids bound parameters).
	var sb strings.Builder
	inQuote := false
	paramIdx := 0
	ph := b.Operations().Placeholder(1)
	for i := 0; i < len(sqlStr); i++ {
		ch := sqlStr[i]
		if ch == '\'' {
			inQuote = !inQuote
			sb.WriteByte(ch)
			continue
		}
		if !inQuote && paramIdx < len(params) {
			if ph == "?" && ch == '?' {
				quoted, qErr := editor.QuoteValue(params[paramIdx])
				if qErr != nil {
					return "", qErr
				}
				sb.WriteString(quoted)
				paramIdx++
				continue
			}
			if ph != "?" {
				curPH := b.Operations().Placeholder(paramIdx + 1)
				if strings.HasPrefix(sqlStr[i:], curPH) {
					quoted, qErr := editor.QuoteValue(params[paramIdx])
					if qErr != nil {
						return "", qErr
					}
					sb.WriteString(quoted)
					paramIdx++
					i += len(curPH) - 1
					continue
				}
			}
		}
		sb.WriteByte(ch)
	}
	return sb.String(), nil
}

// CreateSchema finalizes reg, topologically sorts managed concrete models (including
// auto-created M2M through tables), and creates their tables via db.SchemaEditor().
func CreateSchema(ctx context.Context, db *conn.DB, reg *Registry) error {
	return CreateSchemaFiltered(ctx, db, reg, nil)
}

// CreateSchemaFiltered behaves like CreateSchema but only includes managed concrete
// models for which include returns true (all models when include is nil).
func CreateSchemaFiltered(ctx context.Context, db *conn.DB, reg *Registry, include func(*ModelMeta) bool) error {
	if db == nil {
		return dberr.NewInterfaceError("database connection must not be nil", nil)
	}
	if reg == nil {
		reg = DefaultRegistry
	}
	if err := reg.Finalize(); err != nil {
		return err
	}
	editor := db.SchemaEditor()
	if editor == nil {
		return dberr.NewInterfaceError("backend SchemaEditor is nil", nil)
	}

	ordered, cyclicFKs := topologicalModelOrderFiltered(reg, include)
	b := db.Backend()
	canInlineDeferred := b != nil && b.Vendor() == "sqlite"

	var deferredConstraints []struct {
		table string
		spec  backend.ConstraintSpec
	}

	for _, meta := range ordered {
		spec, err := TableSpecFromModel(reg, b, meta)
		if err != nil {
			return err
		}
		if !canInlineDeferred && len(cyclicFKs[meta]) > 0 {
			stripSet := cyclicFKs[meta]
			for i := range spec.Columns {
				if spec.Columns[i].References != nil {
					if _, strip := stripSet[spec.Columns[i].Name]; strip {
						fkRef := spec.Columns[i].References
						spec.Columns[i].References = nil
						deferredConstraints = append(deferredConstraints, struct {
							table string
							spec  backend.ConstraintSpec
						}{
							table: meta.DBTable,
							spec: backend.ConstraintSpec{
								Name:       fmt.Sprintf("%s_%s_fk", meta.DBTable, spec.Columns[i].Name),
								Type:       backend.ConstraintForeignKey,
								Columns:    []string{spec.Columns[i].Name},
								ForeignKey: fkRef,
							},
						})
					}
				}
			}
		}
		if err := editor.CreateTable(ctx, spec); err != nil {
			return err
		}
	}

	for _, dc := range deferredConstraints {
		if err := editor.AddConstraint(ctx, dc.table, dc.spec); err != nil {
			return err
		}
	}
	return nil
}

// DropSchema drops all managed concrete tables in reg in reverse topological dependency order.
func DropSchema(ctx context.Context, db *conn.DB, reg *Registry) error {
	return DropSchemaFiltered(ctx, db, reg, nil)
}

// DropSchemaFiltered behaves like DropSchema but only includes managed concrete
// models for which include returns true (all models when include is nil).
func DropSchemaFiltered(ctx context.Context, db *conn.DB, reg *Registry, include func(*ModelMeta) bool) error {
	if db == nil {
		return dberr.NewInterfaceError("database connection must not be nil", nil)
	}
	if reg == nil {
		reg = DefaultRegistry
	}
	if err := reg.Finalize(); err != nil {
		return err
	}
	editor := db.SchemaEditor()
	if editor == nil {
		return dberr.NewInterfaceError("backend SchemaEditor is nil", nil)
	}
	ordered, _ := topologicalModelOrderFiltered(reg, include)
	cascade := db.Backend() != nil && db.Backend().Vendor() == "postgresql"
	for i := len(ordered) - 1; i >= 0; i-- {
		if err := editor.DropTable(ctx, ordered[i].DBTable, cascade); err != nil {
			return err
		}
	}
	return nil
}

func managedConcreteModels(reg *Registry, include func(*ModelMeta) bool) []*ModelMeta {
	var models []*ModelMeta
	seenTable := make(map[string]struct{})
	for _, m := range reg.AllModels() {
		if m.Abstract || m.Proxy || !m.Managed {
			continue
		}
		if include != nil && !include(m) {
			continue
		}
		if _, ok := seenTable[m.DBTable]; ok {
			continue
		}
		seenTable[m.DBTable] = struct{}{}
		models = append(models, m)
	}
	return models
}

// topologicalModelOrder returns models ordered so referenced target tables appear before
// dependent tables, plus a map of back-edge FK column names that broke any cycles.
func topologicalModelOrder(reg *Registry) ([]*ModelMeta, map[*ModelMeta]map[string]struct{}) {
	return topologicalModelOrderFiltered(reg, nil)
}

func topologicalModelOrderFiltered(reg *Registry, include func(*ModelMeta) bool) ([]*ModelMeta, map[*ModelMeta]map[string]struct{}) {
	models := managedConcreteModels(reg, include)
	modelSet := make(map[*ModelMeta]struct{}, len(models))
	for _, m := range models {
		modelSet[m] = struct{}{}
	}

	deps := make(map[*ModelMeta][]*ModelMeta, len(models))
	depCols := make(map[*ModelMeta]map[*ModelMeta][]string, len(models))
	for _, m := range models {
		depCols[m] = make(map[*ModelMeta][]string)
		seenDep := make(map[*ModelMeta]struct{})
		for _, f := range m.LocalConcreteFields {
			rf, ok := f.(RelatedField)
			if !ok {
				continue
			}
			target := rf.TargetModelMeta()
			if target == nil || target == m {
				continue
			}
			target = target.GetConcreteModel()
			if _, ok := modelSet[target]; !ok || target == m {
				continue
			}
			depCols[m][target] = append(depCols[m][target], f.Column())
			if _, ok := seenDep[target]; !ok {
				seenDep[target] = struct{}{}
				deps[m] = append(deps[m], target)
			}
		}
	}

	// Deterministic Kahn-like DFS with cycle breaking.
	sortedModels := append([]*ModelMeta(nil), models...)
	sort.SliceStable(sortedModels, func(i, j int) bool {
		// Put non-autocreated before autocreated M2M tables, then by DBTable.
		if sortedModels[i].AutoCreated != sortedModels[j].AutoCreated {
			return !sortedModels[i].AutoCreated
		}
		return sortedModels[i].DBTable < sortedModels[j].DBTable
	})

	state := make(map[*ModelMeta]int, len(models)) // 0=unvisited, 1=visiting, 2=visited
	var ordered []*ModelMeta
	cyclicFKs := make(map[*ModelMeta]map[string]struct{})

	var visit func(m *ModelMeta)
	visit = func(m *ModelMeta) {
		if state[m] == 2 {
			return
		}
		state[m] = 1
		for _, d := range deps[m] {
			if state[d] == 1 {
				// Cycle detected: break edge m -> d
				if cyclicFKs[m] == nil {
					cyclicFKs[m] = make(map[string]struct{})
				}
				for _, col := range depCols[m][d] {
					cyclicFKs[m][col] = struct{}{}
				}
				continue
			}
			if state[d] == 0 {
				visit(d)
			}
		}
		state[m] = 2
		ordered = append(ordered, m)
	}

	for _, m := range sortedModels {
		if state[m] == 0 {
			visit(m)
		}
	}
	return ordered, cyclicFKs
}

func truncateDDLName(b backend.Backend, name string) string {
	if b != nil {
		if maxLen := b.Operations().MaxNameLength(); maxLen > 0 {
			return b.Operations().TruncateName(name, maxLen)
		}
	}
	return name
}

type sqlCollectExecutor struct {
	stmts []string
}

type noopSQLResult struct{}

func (noopSQLResult) LastInsertId() (int64, error) { return 0, nil }
func (noopSQLResult) RowsAffected() (int64, error) { return 0, nil }

func (e *sqlCollectExecutor) ExecContext(_ context.Context, query string, _ ...any) (sql.Result, error) {
	e.stmts = append(e.stmts, query)
	return noopSQLResult{}, nil
}

func (e *sqlCollectExecutor) QueryContext(_ context.Context, query string, _ ...any) (*sql.Rows, error) {
	e.stmts = append(e.stmts, query)
	return nil, nil
}

func (e *sqlCollectExecutor) QueryRowContext(_ context.Context, _ string, _ ...any) *sql.Row {
	return nil
}

// CollectCreateTableSQL returns all DDL statements emitted by SchemaEditor.CreateTable
// for meta on backend b without executing them against a database.
func CollectCreateTableSQL(ctx context.Context, reg *Registry, b backend.Backend, meta *ModelMeta) ([]string, error) {
	if b == nil {
		return nil, dberr.NewInterfaceError("backend must not be nil", nil)
	}
	spec, err := TableSpecFromModel(reg, b, meta)
	if err != nil {
		return nil, err
	}
	exec := &sqlCollectExecutor{}
	ed := b.SchemaEditor(exec)
	if err := ed.CreateTable(ctx, spec); err != nil {
		return nil, err
	}
	return exec.stmts, nil
}
