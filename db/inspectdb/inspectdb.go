// Package inspectdb implements Django 5.2's inspectdb database introspection
// code generator, producing Django model definitions from live database schemas.
package inspectdb

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"unicode"

	"github.com/jlmorton/gjango/db/backend"
)

// Options configures InspectDB execution.
type Options struct {
	// Tables restricts inspection to the given table names (empty means all tables).
	Tables []string
	// TableNameFilter optionally filters which table names are inspected.
	TableNameFilter func(tableName string) bool
	// IncludeViews also generates models for database views and materialized views.
	IncludeViews bool
	// IncludePartitions also generates models for partition child tables.
	IncludePartitions bool
	// NormalizeTableName optionally overrides default table-to-model name normalization.
	NormalizeTableName func(tableName string) string
	// FieldTypeOverrides optionally maps lowercase DB type names (or FieldType names)
	// to custom Django field class strings (e.g. "text" -> "myfields.TextField").
	FieldTypeOverrides map[string]string
	// TableListOverride optionally overrides GetTableList (useful for testing error handling).
	TableListOverride func(ctx context.Context) ([]backend.TableInfo, error)
}

var pythonKeywords = map[string]bool{
	"False": true, "None": true, "True": true,
	"and": true, "as": true, "assert": true, "async": true, "await": true,
	"break": true, "class": true, "continue": true, "def": true, "del": true,
	"elif": true, "else": true, "except": true, "finally": true, "for": true,
	"from": true, "global": true, "if": true, "import": true, "in": true,
	"is": true, "lambda": true, "nonlocal": true, "not": true, "or": true,
	"pass": true, "raise": true, "return": true, "try": true, "while": true,
	"with": true, "yield": true,
}

type paramKV struct {
	key string
	val any
}

type orderedParams struct {
	items []paramKV
}

func (p *orderedParams) set(k string, v any) {
	for i := range p.items {
		if p.items[i].key == k {
			p.items[i].val = v
			return
		}
	}
	p.items = append(p.items, paramKV{key: k, val: v})
}

func (p *orderedParams) get(k string) (any, bool) {
	for _, it := range p.items {
		if it.key == k {
			return it.val, true
		}
	}
	return nil, false
}

func (p *orderedParams) pop(k string) (any, bool) {
	for i, it := range p.items {
		if it.key == k {
			p.items = append(p.items[:i], p.items[i+1:]...)
			return it.val, true
		}
	}
	return nil, false
}

// Inspect inspects the database via b and exec and returns the generated Django models.py source.
func Inspect(ctx context.Context, b backend.Backend, exec backend.Executor, opts Options) (string, error) {
	lines, err := InspectLines(ctx, b, exec, opts)
	if err != nil {
		return "", err
	}
	return strings.Join(lines, "\n") + "\n", nil
}

// InspectLines inspects the database and returns the generated lines of Python model code.
func InspectLines(ctx context.Context, b backend.Backend, exec backend.Executor, opts Options) ([]string, error) {
	intro := b.Introspection(exec)
	features := b.Features()

	normalizeTable := opts.NormalizeTableName
	if normalizeTable == nil {
		normalizeTable = DefaultNormalizeTableName
	}

	lines := []string{
		"# This is an auto-generated Django model module.",
		"# You'll have to do the following manually to clean this up:",
		"#   * Rearrange models' order",
		"#   * Make sure each model has one field with primary_key=True",
		"#   * Make sure each ForeignKey and OneToOneField has `on_delete` set to the desired behavior",
		"#   * Remove `managed = False` lines if you wish to allow Django to create, modify, and delete the table",
		"# Feel free to rename the models, but don't rename db_table values or field names.",
		"from django.db import models",
	}

	allowedTypes := map[string]bool{"t": true}
	if opts.IncludePartitions {
		allowedTypes["p"] = true
	}
	if opts.IncludeViews {
		allowedTypes["v"] = true
	}

	var rawTableList []backend.TableInfo
	var err error
	if opts.TableListOverride != nil {
		rawTableList, err = opts.TableListOverride(ctx)
	} else {
		rawTableList, err = backend.GetTableList(ctx, intro)
	}
	if err != nil {
		return nil, err
	}

	tableInfoMap := make(map[string]backend.TableInfo, len(rawTableList))
	for _, ti := range rawTableList {
		if allowedTypes[ti.Type] {
			tableInfoMap[ti.Name] = ti
		}
	}

	tableNames := opts.Tables
	if len(tableNames) == 0 {
		tableNames = make([]string, 0, len(tableInfoMap))
		for name := range tableInfoMap {
			tableNames = append(tableNames, name)
		}
		sort.Strings(tableNames)
	}

	knownModels := make(map[string]bool)

	for _, tableName := range tableNames {
		if opts.TableNameFilter != nil && !opts.TableNameFilter(tableName) {
			continue
		}

		relations, err := backend.GetRelations(ctx, intro, tableName)
		if err != nil {
			relations = map[string]backend.ForeignKeyTarget{}
		}
		constraints, err := intro.Constraints(ctx, tableName)
		if err != nil {
			constraints = map[string]backend.ConstraintInfo{}
		}
		pkCols, err := backend.GetPrimaryKeyColumns(ctx, intro, tableName)
		if err != nil {
			lines = append(lines,
				fmt.Sprintf("# Unable to inspect table '%s'", tableName),
				fmt.Sprintf("# The error was: %v", err),
			)
			continue
		}
		tableDesc, err := intro.TableDescription(ctx, tableName)
		if err != nil {
			lines = append(lines,
				fmt.Sprintf("# Unable to inspect table '%s'", tableName),
				fmt.Sprintf("# The error was: %v", err),
			)
			continue
		}

		pkCol := ""
		if len(pkCols) == 1 {
			pkCol = pkCols[0]
		}

		uniqueCols := make(map[string]bool)
		for _, c := range constraints {
			if c.Unique && len(c.Columns) == 1 {
				uniqueCols[c.Columns[0]] = true
			}
		}

		modelName := normalizeTable(tableName)
		lines = append(lines, "", "", fmt.Sprintf("class %s(models.Model):", modelName))
		knownModels[modelName] = true

		if len(pkCols) > 1 {
			quotedCols := make([]string, len(pkCols))
			for i, c := range pkCols {
				quotedCols[i] = fmt.Sprintf("'%s'", c)
			}
			lines = append(lines, fmt.Sprintf("    pk = models.CompositePrimaryKey(%s)", strings.Join(quotedCols, ", ")))
		}

		usedColumnNames := make(map[string]bool)
		columnToFieldName := make(map[string]string)
		usedRelations := make(map[string]bool)

		for _, row := range tableDesc {
			var commentNotes []string
			var extraParams orderedParams
			colName := row.Name
			_, isRelation := relations[colName]

			attName, params, notes := NormalizeColName(colName, usedColumnNames, isRelation)
			for _, kv := range params.items {
				extraParams.set(kv.key, kv.val)
			}
			commentNotes = append(commentNotes, notes...)

			usedColumnNames[attName] = true
			columnToFieldName[colName] = attName

			if colName == pkCol {
				extraParams.set("primary_key", true)
			} else if uniqueCols[colName] {
				extraParams.set("unique", true)
			}

			var fieldType string
			if isRelation {
				target := relations[colName]
				uniqVal, hasUniq := extraParams.pop("unique")
				isUniq, _ := uniqVal.(bool)
				pkVal, hasPK := extraParams.get("primary_key")
				isPK, _ := pkVal.(bool)
				var relType string
				if (hasUniq && isUniq) || (hasPK && isPK) {
					relType = "OneToOneField"
				} else {
					relType = "ForeignKey"
					refPKCol, _ := backend.GetPrimaryKeyColumn(ctx, intro, target.Table)
					if refPKCol != "" && refPKCol != target.Column {
						extraParams.set("to_field", target.Column)
					}
				}
				relTo := "self"
				if target.Table != tableName {
					relTo = normalizeTable(target.Table)
				}
				if knownModels[relTo] {
					fieldType = fmt.Sprintf("%s(%s", relType, relTo)
				} else {
					fieldType = fmt.Sprintf("%s('%s'", relType, relTo)
				}
				if usedRelations[relTo] {
					extraParams.set("related_name", fmt.Sprintf("%s_%s_set", strings.ToLower(modelName), attName))
				}
				usedRelations[relTo] = true
			} else {
				var fParams orderedParams
				var fNotes []string
				fieldType, fParams, fNotes = resolveFieldType(b, features, row, opts.FieldTypeOverrides)
				for _, kv := range fParams.items {
					extraParams.set(kv.key, kv.val)
				}
				commentNotes = append(commentNotes, fNotes...)
				fieldType += "("
			}

			// Omit implicit AutoField primary key named 'id'.
			if attName == "id" && len(extraParams.items) == 1 && extraParams.items[0].key == "primary_key" && extraParams.items[0].val == true {
				if fieldType == "AutoField(" {
					continue
				}
				if features != nil {
					if autoType, ok := features.IntrospectedFieldTypes()["AutoField"]; ok && fieldType == autoType+"(" {
						commentNotes = append(commentNotes, "AutoField?")
					}
				}
			}

			if row.Nullable {
				extraParams.set("blank", true)
				extraParams.set("null", true)
			}

			prefix := "models."
			if strings.Contains(fieldType, ".") {
				prefix = ""
			}
			fieldDesc := fmt.Sprintf("%s = %s%s", attName, prefix, fieldType)
			if strings.HasPrefix(fieldType, "ForeignKey(") || strings.HasPrefix(fieldType, "OneToOneField(") {
				fieldDesc += ", models.DO_NOTHING"
			}

			if features != nil && features.SupportsComments() && row.Comment != "" {
				extraParams.set("db_comment", row.Comment)
			}

			if len(extraParams.items) > 0 {
				if !strings.HasSuffix(fieldDesc, "(") {
					fieldDesc += ", "
				}
				kvStrs := make([]string, len(extraParams.items))
				for i, kv := range extraParams.items {
					kvStrs[i] = fmt.Sprintf("%s=%s", kv.key, pyRepr(kv.val))
				}
				fieldDesc += strings.Join(kvStrs, ", ")
			}
			fieldDesc += ")"
			if len(commentNotes) > 0 {
				fieldDesc += "  # " + strings.Join(commentNotes, " ")
			}
			lines = append(lines, "    "+fieldDesc)
		}

		var isView, isPartition bool
		var tableComment string
		if ti, ok := tableInfoMap[tableName]; ok {
			isView = ti.Type == "v"
			isPartition = ti.Type == "p"
			if features != nil && features.SupportsComments() {
				tableComment = ti.Comment
			}
		}
		lines = append(lines, buildMetaLines(tableName, constraints, columnToFieldName, isView, isPartition, tableComment)...)
	}

	return lines, nil
}

// DefaultNormalizeTableName translates a database table name into a PascalCase Python model name.
func DefaultNormalizeTableName(tableName string) string {
	titled := pythonTitle(tableName)
	var b strings.Builder
	for _, r := range titled {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func pythonTitle(s string) string {
	var b strings.Builder
	prevIsLetter := false
	for _, r := range s {
		isLetter := unicode.IsLetter(r)
		if isLetter {
			if prevIsLetter {
				b.WriteRune(unicode.ToLower(r))
			} else {
				b.WriteRune(unicode.ToUpper(r))
			}
		} else {
			b.WriteRune(r)
		}
		prevIsLetter = isLetter
	}
	return b.String()
}

// NormalizeColName converts a database column name into a valid Python attribute name,
// returning (attrName, extraParams, commentNotes).
func NormalizeColName(colName string, usedColumnNames map[string]bool, isRelation bool) (string, orderedParams, []string) {
	var params orderedParams
	var notes []string

	newName := strings.ToLower(colName)
	if newName != colName {
		notes = append(notes, "Field name made lowercase.")
	}

	if isRelation {
		if strings.HasSuffix(newName, "_id") {
			newName = strings.TrimSuffix(newName, "_id")
		} else {
			params.set("db_column", colName)
		}
	}

	var replacedBuf strings.Builder
	numRepl := 0
	for _, r := range newName {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' {
			replacedBuf.WriteRune(r)
		} else {
			replacedBuf.WriteByte('_')
			numRepl++
		}
	}
	newName = replacedBuf.String()
	if numRepl > 0 {
		notes = append(notes, "Field renamed to remove unsuitable characters.")
	}

	if strings.Contains(newName, "__") {
		for strings.Contains(newName, "__") {
			newName = strings.ReplaceAll(newName, "__", "_")
		}
		if strings.Contains(strings.ToLower(colName), "__") {
			notes = append(notes, "Field renamed because it contained more than one '_' in a row.")
		}
	}

	if strings.HasPrefix(newName, "_") {
		newName = "field" + newName
		notes = append(notes, "Field renamed because it started with '_'.")
	}

	if strings.HasSuffix(newName, "_") {
		newName = newName + "field"
		notes = append(notes, "Field renamed because it ended with '_'.")
	}

	if pythonKeywords[newName] {
		newName += "_field"
		notes = append(notes, "Field renamed because it was a Python reserved word.")
	}

	if len(newName) > 0 && unicode.IsDigit(rune(newName[0])) {
		newName = "number_" + newName
		notes = append(notes, "Field renamed because it wasn't a valid Python identifier.")
	}

	if usedColumnNames[newName] {
		num := 0
		for usedColumnNames[fmt.Sprintf("%s_%d", newName, num)] {
			num++
		}
		newName = fmt.Sprintf("%s_%d", newName, num)
		notes = append(notes, "Field renamed because of name conflict.")
	}

	if colName != newName && len(notes) > 0 {
		params.set("db_column", colName)
	}

	return newName, params, notes
}

func resolveFieldType(b backend.Backend, features backend.Features, row backend.ColumnInfo, overrides map[string]string) (string, orderedParams, []string) {
	var params orderedParams
	var notes []string

	fieldType := row.FieldType
	if len(overrides) > 0 {
		baseKey := strings.ToLower(strings.TrimSpace(strings.SplitN(row.TypeName, "(", 2)[0]))
		if custom, ok := overrides[baseKey]; ok {
			fieldType = custom
		} else if custom, ok := overrides[strings.ToLower(row.TypeName)]; ok {
			fieldType = custom
		}
	}
	if fieldType == "" {
		fieldType = "TextField"
		notes = append(notes, "This field type is a guess.")
	}

	if fieldType == "CharField" && row.DisplaySize > 0 {
		params.set("max_length", row.DisplaySize)
	}
	if (fieldType == "CharField" || fieldType == "TextField") && row.Collation != "" {
		params.set("db_collation", row.Collation)
	}
	if fieldType == "DecimalField" {
		isSQLite := b != nil && b.Vendor() == "sqlite"
		if isSQLite || (row.Precision == 0 && row.Scale == 0) {
			notes = append(notes, "max_digits and decimal_places have been guessed, as this database handles decimal fields as float")
			p := row.Precision
			if p == 0 {
				p = 10
			}
			s := row.Scale
			if s == 0 && row.Precision == 0 {
				s = 5
			}
			params.set("max_digits", p)
			params.set("decimal_places", s)
		} else {
			params.set("max_digits", row.Precision)
			params.set("decimal_places", row.Scale)
		}
	}

	return fieldType, params, notes
}

func buildMetaLines(
	tableName string,
	constraints map[string]backend.ConstraintInfo,
	columnToFieldName map[string]string,
	isView bool,
	isPartition bool,
	comment string,
) []string {
	var uniqueTogether []string
	hasUnsupported := false

	// Deterministic ordering over constraint names.
	conNames := make([]string, 0, len(constraints))
	for k := range constraints {
		conNames = append(conNames, k)
	}
	sort.Strings(conNames)

	for _, name := range conNames {
		c := constraints[name]
		if !c.Unique {
			continue
		}
		var cols []string
		for _, col := range c.Columns {
			if col == "" {
				hasUnsupported = true
				continue
			}
			if _, ok := columnToFieldName[col]; ok {
				cols = append(cols, col)
			}
		}
		if len(cols) > 1 && !c.PrimaryKey {
			quoted := make([]string, len(cols))
			for i, col := range cols {
				quoted[i] = pyRepr(columnToFieldName[col])
			}
			uniqueTogether = append(uniqueTogether, "("+strings.Join(quoted, ", ")+")")
		}
	}

	managedComment := ""
	if isView {
		managedComment = "  # Created from a view. Don't remove."
	} else if isPartition {
		managedComment = "  # Created from a partition. Don't remove."
	}

	meta := []string{""}
	if hasUnsupported {
		meta = append(meta, "    # A unique constraint could not be introspected.")
	}
	meta = append(meta,
		"    class Meta:",
		"        managed = False"+managedComment,
		"        db_table = "+pyRepr(tableName),
	)
	if len(uniqueTogether) > 0 {
		tup := "(" + strings.Join(uniqueTogether, ", ") + ",)"
		meta = append(meta, "        unique_together = "+tup)
	}
	if comment != "" {
		meta = append(meta, "        db_table_comment = "+pyRepr(comment))
	}
	return meta
}

func pyRepr(v any) string {
	switch x := v.(type) {
	case bool:
		if x {
			return "True"
		}
		return "False"
	case int:
		return fmt.Sprintf("%d", x)
	case string:
		if strings.Contains(x, "'") && !strings.Contains(x, `"`) {
			escaped := strings.ReplaceAll(x, `\`, `\\`)
			return `"` + escaped + `"`
		}
		escaped := strings.ReplaceAll(x, `\`, `\\`)
		escaped = strings.ReplaceAll(escaped, `'`, `\'`)
		return "'" + escaped + "'"
	default:
		return fmt.Sprintf("%v", v)
	}
}
