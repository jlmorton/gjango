package orm

import (
	"fmt"
	"reflect"
	"strings"

	"github.com/jlmorton/gjango/db/backend"
	"github.com/jlmorton/gjango/db/dberr"
)

func argToExpr(a any) Expression {
	switch v := a.(type) {
	case string:
		return F(v)
	case Expression:
		return v
	case *Query:
		return NewSubquery(v)
	case interface{ RawQuery() *Query }:
		sq := NewSubquery(v.RawQuery())
		if errP, ok := v.(interface{ Err() error }); ok && errP.Err() != nil {
			sq.Query = nil
		}
		return sq
	default:
		return asExpression(a)
	}
}

func argsToExprs(args ...any) []Expression {
	out := make([]Expression, len(args))
	for i, a := range args {
		out[i] = argToExpr(a)
	}
	return out
}

// Lower returns a SQL LOWER(expr) function expression.
func Lower(expr any) *Func {
	f := NewFunc("LOWER", expr)
	f.OutputField = NewTextField("")
	return f
}

// Upper returns a SQL UPPER(expr) function expression.
func Upper(expr any) *Func {
	f := NewFunc("UPPER", expr)
	f.OutputField = NewTextField("")
	return f
}

// Length returns a SQL LENGTH(expr) function expression (CHAR_LENGTH on MySQL).
func Length(expr any) *Func {
	f := NewFunc("LENGTH", expr)
	f.OutputField = NewIntegerField("")
	f.CustomSQL = func(fn *Func, compiler *SQLCompiler, b backend.Backend) (string, []any, error) {
		if len(fn.Expressions) != 1 {
			return "", nil, dberr.NewFieldError("Length requires 1 expression", nil)
		}
		s, p, err := compiler.Compile(fn.Expressions[0])
		if err != nil {
			return "", nil, err
		}
		funcName := "LENGTH"
		if b != nil && b.Vendor() == "mysql" {
			funcName = "CHAR_LENGTH"
		}
		return fmt.Sprintf("%s(%s)", funcName, s), p, nil
	}
	return f
}

// Abs returns a SQL ABS(expr) function expression.
func Abs(expr any) *Func {
	return NewFunc("ABS", expr)
}

// Coalesce returns a SQL COALESCE(expr1, expr2, ...) function expression.
func Coalesce(exprs ...any) *Func {
	f := &Func{
		Function:    "COALESCE",
		Template:    "%(function)s(%(expressions)s)",
		ArgJoiner:   ", ",
		Expressions: argsToExprs(exprs...),
	}
	if len(exprs) < 2 {
		f.Err = dberr.NewFieldError("Coalesce must take at least two expressions", nil)
	}
	return f
}

func isTextLikeInternalType(t string) bool {
	switch t {
	case "CharField", "TextField", "SlugField", "EmailField", "URLField", "FileField", "FilePathField":
		return true
	}
	return false
}

// Concat returns a string concatenation expression (COALESCE(x, '') || ... on SQLite/PG, CONCAT_WS('', ...) on MySQL).
func Concat(exprs ...any) *Func {
	f := &Func{
		Function:    "CONCAT",
		Expressions: argsToExprs(exprs...),
	}
	f.OutputField = NewTextField("")
	if len(exprs) < 2 {
		f.Err = dberr.NewFieldError("Concat must take at least two expressions", nil)
	}
	f.CustomSQL = func(fn *Func, compiler *SQLCompiler, b backend.Backend) (string, []any, error) {
		if len(fn.Expressions) < 2 {
			return "", nil, dberr.NewFieldError("Concat must take at least two expressions", nil)
		}
		var parts []string
		var params []any
		for _, e := range fn.Expressions {
			s, p, err := compileFuncArg(compiler, e)
			if err != nil {
				return "", nil, err
			}
			params = append(params, p...)
			if b != nil && b.Vendor() == "postgresql" {
				isText := false
				if e != nil {
					if of, ferr := e.GetOutputField(); ferr == nil && of != nil && isTextLikeInternalType(of.InternalType()) {
						isText = true
					}
				}
				if !isText {
					s = fmt.Sprintf("(%s)::text", s)
				}
			}
			if b != nil && (b.Vendor() == "sqlite" || b.Vendor() == "postgresql") {
				parts = append(parts, fmt.Sprintf("COALESCE(%s, '')", s))
			} else {
				parts = append(parts, s)
			}
		}
		if b != nil && (b.Vendor() == "sqlite" || b.Vendor() == "postgresql") {
			return "(" + strings.Join(parts, " || ") + ")", params, nil
		}
		if b != nil && b.Vendor() == "mysql" {
			return fmt.Sprintf("CONCAT_WS('', %s)", strings.Join(parts, ", ")), params, nil
		}
		return fmt.Sprintf("CONCAT(%s)", strings.Join(parts, ", ")), params, nil
	}
	return f
}

// Substr returns a SQL SUBSTR(expr, pos[, length]) function expression (1-based pos, matching Django).
func Substr(expr any, pos any, length ...any) *Func {
	args := []any{expr, pos}
	if len(length) > 0 && length[0] != nil {
		args = append(args, length[0])
	}
	f := NewFunc("SUBSTR", args...)
	f.OutputField = NewTextField("")
	if posInt, ok := pos.(int); ok && posInt < 1 {
		f.Err = dberr.NewFieldError("'pos' must be greater than 0", nil)
	}
	f.CustomSQL = func(fn *Func, compiler *SQLCompiler, b backend.Backend) (string, []any, error) {
		argSQLs := make([]string, 0, len(fn.Expressions))
		var params []any
		for _, e := range fn.Expressions {
			s, p, err := compiler.Compile(e)
			if err != nil {
				return "", nil, err
			}
			argSQLs = append(argSQLs, s)
			params = append(params, p...)
		}
		funcName := "SUBSTR"
		if b != nil && b.Vendor() == "mysql" {
			funcName = "SUBSTRING"
		}
		return fmt.Sprintf("%s(%s)", funcName, strings.Join(argSQLs, ", ")), params, nil
	}
	return f
}

// Trim returns a SQL TRIM(expr) function expression.
func Trim(expr any) *Func {
	f := NewFunc("TRIM", expr)
	f.OutputField = NewTextField("")
	return f
}

// LTrim returns a SQL LTRIM(expr) function expression.
func LTrim(expr any) *Func {
	f := NewFunc("LTRIM", expr)
	f.OutputField = NewTextField("")
	return f
}

// RTrim returns a SQL RTRIM(expr) function expression.
func RTrim(expr any) *Func {
	f := NewFunc("RTRIM", expr)
	f.OutputField = NewTextField("")
	return f
}

// Mod returns a SQL MOD(lhs, rhs) function expression.
func Mod(lhs, rhs any) *Func {
	return newFixDecimalNumericMathFunc("MOD", lhs, rhs)
}

// Cast returns a SQL CAST(expr AS dbType) function expression.
func Cast(expr any, outputField Field) *Func {
	f := &Func{
		BaseExpression: BaseExpression{OutputField: outputField},
		Function:       "CAST",
		Expressions:    []Expression{argToExpr(expr)},
	}
	f.CustomSQL = func(fn *Func, compiler *SQLCompiler, b backend.Backend) (string, []any, error) {
		if outputField == nil {
			return "", nil, dberr.NewFieldError("Cast requires an outputField", nil)
		}
		innerSQL, params, err := compileFuncArg(compiler, fn.Expressions[0])
		if err != nil {
			return "", nil, err
		}
		dbType := outputField.DBType(b)
		if b != nil {
			switch b.Vendor() {
			case "sqlite":
				switch dbType {
				case "datetime":
					ph := compiler.NextPlaceholder()
					return fmt.Sprintf("strftime(%s, %s)", ph, innerSQL), append([]any{"%Y-%m-%d %H:%M:%f"}, params...), nil
				case "time":
					ph := compiler.NextPlaceholder()
					return fmt.Sprintf("strftime(%s, %s)", ph, innerSQL), append([]any{"%H:%M:%f"}, params...), nil
				case "date":
					return fmt.Sprintf("date(%s)", innerSQL), params, nil
				}
			case "postgresql":
				return fmt.Sprintf("(%s)::%s", innerSQL, dbType), params, nil
			}
		}
		return b.Operations().CastSQL(innerSQL, dbType), params, nil
	}
	return f
}

// Now returns the database current timestamp expression (CURRENT_TIMESTAMP on SQLite).
func Now() *Func {
	f := &Func{
		BaseExpression: BaseExpression{OutputField: NewDateTimeField("")},
		Function:       "CURRENT_TIMESTAMP",
	}
	f.CustomSQL = func(fn *Func, compiler *SQLCompiler, b backend.Backend) (string, []any, error) {
		if b != nil {
			switch b.Vendor() {
			case "postgresql":
				return "STATEMENT_TIMESTAMP()", nil, nil
			case "sqlite":
				return "STRFTIME('%Y-%m-%d %H:%M:%f', 'NOW')", nil, nil
			case "mysql":
				return "CURRENT_TIMESTAMP(6)", nil, nil
			}
		}
		return "CURRENT_TIMESTAMP", nil, nil
	}
	return f
}

// Equal reports whether two Func expressions have the same function, output field, and arguments.
func (f *Func) Equal(other any) bool {
	o, ok := other.(*Func)
	if !ok || o == nil {
		return f == nil
	}
	if f == nil {
		return false
	}
	if f.Function != o.Function || f.Template != o.Template || f.ArgJoiner != o.ArgJoiner {
		return false
	}
	if len(f.Expressions) != len(o.Expressions) {
		return false
	}
	of1, _ := f.GetOutputField()
	of2, _ := o.GetOutputField()
	if (of1 == nil) != (of2 == nil) {
		return false
	}
	if of1 != nil && of1.InternalType() != of2.InternalType() {
		return false
	}
	for i := range f.Expressions {
		a, b := f.Expressions[i], o.Expressions[i]
		if eq, ok := a.(interface{ Equal(any) bool }); ok {
			if !eq.Equal(b) {
				return false
			}
			continue
		}
		if fa, okA := a.(*FExpr); okA {
			if fb, okB := b.(*FExpr); okB {
				if fa.Name != fb.Name {
					return false
				}
				continue
			}
			return false
		}
		if !reflect.DeepEqual(a, b) {
			return false
		}
	}
	return true
}
