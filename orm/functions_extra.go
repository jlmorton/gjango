package orm

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jlmorton/gjango/db/backend"
	"github.com/jlmorton/gjango/db/dberr"
	"github.com/jlmorton/gjango/db/types"
)

var collationRe = regexp.MustCompile(`^[\w-]+$`)

func compileFuncArgs(fn *Func, compiler *SQLCompiler) ([]string, []any, error) {
	argSQLs := make([]string, 0, len(fn.Expressions))
	var params []any
	for _, e := range fn.Expressions {
		s, p, err := compileFuncArg(compiler, e)
		if err != nil {
			return nil, nil, err
		}
		argSQLs = append(argSQLs, s)
		params = append(params, p...)
	}
	return argSQLs, params, nil
}

func validateNonNegativeConst(v any, argName string) error {
	switch x := v.(type) {
	case int:
		if x < 0 {
			return dberr.NewFieldError(fmt.Sprintf("'%s' must be greater or equal to 0.", argName), nil)
		}
	case int64:
		if x < 0 {
			return dberr.NewFieldError(fmt.Sprintf("'%s' must be greater or equal to 0.", argName), nil)
		}
	}
	return nil
}

func validatePositiveConst(v any, argName string) error {
	switch x := v.(type) {
	case int:
		if x < 1 {
			return dberr.NewFieldError(fmt.Sprintf("'%s' must be greater than 0.", argName), nil)
		}
	case int64:
		if x < 1 {
			return dberr.NewFieldError(fmt.Sprintf("'%s' must be greater than 0.", argName), nil)
		}
	}
	return nil
}

// --- Comparison / Conversion / JSON Functions ---

// NullIf returns a SQL NULLIF(expr1, expr2) function expression.
func NullIf(expr1, expr2 any) *Func {
	return NewFunc("NULLIF", expr1, expr2)
}

// Least returns a SQL LEAST(expr1, expr2, ...) expression (MIN(...) on SQLite).
func Least(exprs ...any) *Func {
	f := NewFunc("LEAST", exprs...)
	if len(exprs) < 2 {
		f.Err = dberr.NewFieldError("Least must take at least two expressions", nil)
	}
	f.CustomSQL = func(fn *Func, compiler *SQLCompiler, b backend.Backend) (string, []any, error) {
		argSQLs, params, err := compileFuncArgs(fn, compiler)
		if err != nil {
			return "", nil, err
		}
		name := "LEAST"
		if b != nil && b.Vendor() == "sqlite" {
			name = "MIN"
		}
		return fmt.Sprintf("%s(%s)", name, strings.Join(argSQLs, ", ")), params, nil
	}
	return f
}

// Greatest returns a SQL GREATEST(expr1, expr2, ...) expression (MAX(...) on SQLite).
func Greatest(exprs ...any) *Func {
	f := NewFunc("GREATEST", exprs...)
	if len(exprs) < 2 {
		f.Err = dberr.NewFieldError("Greatest must take at least two expressions", nil)
	}
	f.CustomSQL = func(fn *Func, compiler *SQLCompiler, b backend.Backend) (string, []any, error) {
		argSQLs, params, err := compileFuncArgs(fn, compiler)
		if err != nil {
			return "", nil, err
		}
		name := "GREATEST"
		if b != nil && b.Vendor() == "sqlite" {
			name = "MAX"
		}
		return fmt.Sprintf("%s(%s)", name, strings.Join(argSQLs, ", ")), params, nil
	}
	return f
}

// Collate returns a SQL <expr> COLLATE <collation> expression.
func Collate(expr any, collation string) *Func {
	f := NewFunc("COLLATE", expr)
	f.DisallowedDefault = true
	if collation == "" || !collationRe.MatchString(collation) {
		f.Err = dberr.NewFieldError(fmt.Sprintf("Invalid collation name: %q.", collation), nil)
		return f
	}
	f.CustomSQL = func(fn *Func, compiler *SQLCompiler, b backend.Backend) (string, []any, error) {
		s, p, err := compiler.Compile(fn.Expressions[0])
		if err != nil {
			return "", nil, err
		}
		quoted := `"` + collation + `"`
		if b != nil {
			quoted = b.Operations().QuoteName(collation)
		}
		return fmt.Sprintf("%s COLLATE %s", s, quoted), p, nil
	}
	return f
}

// JSONObject constructs a JSON object from a deterministic sorted map of key -> field/value expressions.
func JSONObject(fields map[string]any) *Func {
	keys := make([]string, 0, len(fields))
	for k := range fields {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	exprs := make([]Expression, 0, len(keys)*2)
	for _, k := range keys {
		exprs = append(exprs, NewValue(k), argToExpr(fields[k]))
	}
	f := &Func{
		BaseExpression: BaseExpression{OutputField: NewJSONField("")},
		Function:       "JSON_OBJECT",
		Expressions:    exprs,
	}
	f.CustomSQL = func(fn *Func, compiler *SQLCompiler, b backend.Backend) (string, []any, error) {
		if b != nil && !b.Features().SupportsJSONField() {
			return "", nil, dberr.NewNotSupportedError("JSONObject() is not supported on this database backend.", nil)
		}
		if b != nil && b.Vendor() == "postgresql" {
			var parts []string
			var params []any
			for i := 0; i+1 < len(fn.Expressions); i += 2 {
				ks, kp, err := compiler.Compile(fn.Expressions[i])
				if err != nil {
					return "", nil, err
				}
				vs, vp, err := compiler.Compile(fn.Expressions[i+1])
				if err != nil {
					return "", nil, err
				}
				parts = append(parts, fmt.Sprintf("CAST(%s AS text)", ks), vs)
				params = append(params, kp...)
				params = append(params, vp...)
			}
			return fmt.Sprintf("JSONB_BUILD_OBJECT(%s)", strings.Join(parts, ", ")), params, nil
		}
		argSQLs, params, err := compileFuncArgs(fn, compiler)
		if err != nil {
			return "", nil, err
		}
		return fmt.Sprintf("JSON_OBJECT(%s)", strings.Join(argSQLs, ", ")), params, nil
	}
	return f
}

// JSONArray constructs a JSON array from expressions.
func JSONArray(exprs ...any) *Func {
	f := &Func{
		BaseExpression: BaseExpression{OutputField: NewJSONField("")},
		Function:       "JSON_ARRAY",
		Expressions:    argsToExprs(exprs...),
	}
	f.CustomSQL = func(fn *Func, compiler *SQLCompiler, b backend.Backend) (string, []any, error) {
		if b != nil && !b.Features().SupportsJSONField() {
			return "", nil, dberr.NewNotSupportedError("JSONFields are not supported on this database backend.", nil)
		}
		if b != nil && b.Vendor() == "postgresql" {
			var argSQLs []string
			var params []any
			for _, e := range fn.Expressions {
				isCast := false
				if subFn, ok := e.(*Func); ok && subFn.Function == "CAST" {
					isCast = true
				}
				if !isCast && e != nil {
					if of, ferr := e.GetOutputField(); ferr == nil && of != nil {
						e = Cast(e, of)
					}
				}
				s, p, err := compileFuncArg(compiler, e)
				if err != nil {
					return "", nil, err
				}
				argSQLs = append(argSQLs, s)
				params = append(params, p...)
			}
			return fmt.Sprintf("JSONB_BUILD_ARRAY(%s)", strings.Join(argSQLs, ", ")), params, nil
		}
		argSQLs, params, err := compileFuncArgs(fn, compiler)
		if err != nil {
			return "", nil, err
		}
		return fmt.Sprintf("JSON_ARRAY(%s)", strings.Join(argSQLs, ", ")), params, nil
	}
	return f
}

// --- Text Functions ---

// Chr returns the character corresponding to Unicode code point expr (CHR on PG, CHAR on SQLite, CHAR(... USING utf16) on MySQL).
func Chr(expr any) *Func {
	f := NewFunc("CHR", expr)
	f.OutputField = NewCharField("")
	f.CustomSQL = func(fn *Func, compiler *SQLCompiler, b backend.Backend) (string, []any, error) {
		s, p, err := compiler.Compile(fn.Expressions[0])
		if err != nil {
			return "", nil, err
		}
		if b != nil {
			switch b.Vendor() {
			case "sqlite":
				return fmt.Sprintf("CHAR(%s)", s), p, nil
			case "mysql":
				return fmt.Sprintf("CHAR(%s USING utf16)", s), p, nil
			}
		}
		return fmt.Sprintf("CHR(%s)", s), p, nil
	}
	return f
}

// ConcatPair concatenates two expressions (matching Django's ConcatPair).
func ConcatPair(lhs, rhs any) *Func {
	return Concat(lhs, rhs)
}

// Left returns the leftmost length characters of expr (SUBSTR(expr, 1, length) on SQLite).
func Left(expr any, length any) *Func {
	f := NewFunc("LEFT", expr, length)
	f.OutputField = NewCharField("")
	if err := validatePositiveConst(length, "length"); err != nil {
		f.Err = err
	}
	f.CustomSQL = func(fn *Func, compiler *SQLCompiler, b backend.Backend) (string, []any, error) {
		argSQLs, params, err := compileFuncArgs(fn, compiler)
		if err != nil {
			return "", nil, err
		}
		if b != nil && b.Vendor() == "sqlite" {
			return fmt.Sprintf("SUBSTR(%s, 1, %s)", argSQLs[0], argSQLs[1]), params, nil
		}
		return fmt.Sprintf("LEFT(%s, %s)", argSQLs[0], argSQLs[1]), params, nil
	}
	return f
}

// Right returns the rightmost length characters of expr (SUBSTR(expr, (length * -1), length) on SQLite).
func Right(expr any, length any) *Func {
	f := NewFunc("RIGHT", expr, length)
	f.OutputField = NewCharField("")
	if err := validatePositiveConst(length, "length"); err != nil {
		f.Err = err
	}
	f.CustomSQL = func(fn *Func, compiler *SQLCompiler, b backend.Backend) (string, []any, error) {
		if b != nil && b.Vendor() == "sqlite" {
			s0, p0, err := compiler.Compile(fn.Expressions[0])
			if err != nil {
				return "", nil, err
			}
			negExpr := NewCombinedExpression(fn.Expressions[1], "*", NewValue(-1))
			sNeg, pNeg, err := compiler.Compile(negExpr)
			if err != nil {
				return "", nil, err
			}
			s1, p1, err := compiler.Compile(fn.Expressions[1])
			if err != nil {
				return "", nil, err
			}
			var params []any
			params = append(params, p0...)
			params = append(params, pNeg...)
			params = append(params, p1...)
			return fmt.Sprintf("SUBSTR(%s, %s, %s)", s0, sNeg, s1), params, nil
		}
		argSQLs, params, err := compileFuncArgs(fn, compiler)
		if err != nil {
			return "", nil, err
		}
		return fmt.Sprintf("RIGHT(%s, %s)", argSQLs[0], argSQLs[1]), params, nil
	}
	return f
}

// LPad pads expr on the left to length using fillText (default " ").
func LPad(expr any, length any, fillText ...any) *Func {
	var fill any = NewValue(" ")
	if len(fillText) > 0 && fillText[0] != nil {
		fill = fillText[0]
	}
	f := NewFunc("LPAD", expr, length, fill)
	f.OutputField = NewCharField("")
	if err := validateNonNegativeConst(length, "length"); err != nil {
		f.Err = err
	}
	return f
}

// RPad pads expr on the right to length using fillText (default " ").
func RPad(expr any, length any, fillText ...any) *Func {
	var fill any = NewValue(" ")
	if len(fillText) > 0 && fillText[0] != nil {
		fill = fillText[0]
	}
	f := NewFunc("RPAD", expr, length, fill)
	f.OutputField = NewCharField("")
	if err := validateNonNegativeConst(length, "length"); err != nil {
		f.Err = err
	}
	return f
}

// Ord returns the Unicode/ASCII code point of the first character of expr
// (UNICODE on SQLite, ASCII on PostgreSQL, ORD on MySQL).
func Ord(expr any) *Func {
	f := NewFunc("ASCII", expr)
	f.OutputField = NewIntegerField("")
	f.CustomSQL = func(fn *Func, compiler *SQLCompiler, b backend.Backend) (string, []any, error) {
		s, p, err := compiler.Compile(fn.Expressions[0])
		if err != nil {
			return "", nil, err
		}
		name := "ASCII"
		if b != nil {
			switch b.Vendor() {
			case "sqlite":
				name = "UNICODE"
			case "mysql":
				name = "ORD"
			}
		}
		return fmt.Sprintf("%s(%s)", name, s), p, nil
	}
	return f
}

// Repeat repeats expr count times.
func Repeat(expr any, number any) *Func {
	f := NewFunc("REPEAT", expr, number)
	f.OutputField = NewCharField("")
	if err := validateNonNegativeConst(number, "number"); err != nil {
		f.Err = err
	}
	return f
}

// Replace replaces occurrences of text in expr with replacement (default "").
func Replace(expr any, text any, replacement ...any) *Func {
	var repl any = NewValue("")
	if len(replacement) > 0 && replacement[0] != nil {
		repl = replacement[0]
	}
	return NewFunc("REPLACE", expr, text, repl)
}

// Reverse reverses the characters in expr.
func Reverse(expr any) *Func {
	return NewFunc("REVERSE", expr)
}

// StrIndex returns the 1-based position of substr in expr, or 0 if not found
// (INSTR on SQLite/MySQL, STRPOS on PostgreSQL).
func StrIndex(expr any, substr any) *Func {
	f := NewFunc("INSTR", expr, substr)
	f.OutputField = NewIntegerField("")
	f.CustomSQL = func(fn *Func, compiler *SQLCompiler, b backend.Backend) (string, []any, error) {
		argSQLs, params, err := compileFuncArgs(fn, compiler)
		if err != nil {
			return "", nil, err
		}
		name := "INSTR"
		if b != nil && b.Vendor() == "postgresql" {
			name = "STRPOS"
		}
		return fmt.Sprintf("%s(%s, %s)", name, argSQLs[0], argSQLs[1]), params, nil
	}
	return f
}

func newHashFunc(name string, expr any) *Func {
	f := NewFunc(name, expr)
	f.OutputField = NewTextField("")
	f.CustomSQL = func(fn *Func, compiler *SQLCompiler, b backend.Backend) (string, []any, error) {
		s, p, err := compiler.Compile(fn.Expressions[0])
		if err != nil {
			return "", nil, err
		}
		if b != nil {
			switch b.Vendor() {
			case "postgresql":
				if name != "MD5" {
					return fmt.Sprintf("ENCODE(DIGEST(%s, '%s'), 'hex')", s, strings.ToLower(name)), p, nil
				}
			case "mysql":
				if strings.HasPrefix(name, "SHA") && len(name) > 3 && name != "SHA1" {
					return fmt.Sprintf("SHA2(%s, %s)", s, name[3:]), p, nil
				}
			}
		}
		return fmt.Sprintf("%s(%s)", name, s), p, nil
	}
	return f
}

// MD5 returns the lowercase hex MD5 digest of expr.
func MD5(expr any) *Func { return newHashFunc("MD5", expr) }

// SHA1 returns the lowercase hex SHA-1 digest of expr.
func SHA1(expr any) *Func { return newHashFunc("SHA1", expr) }

// SHA224 returns the lowercase hex SHA-224 digest of expr.
func SHA224(expr any) *Func { return newHashFunc("SHA224", expr) }

// SHA256 returns the lowercase hex SHA-256 digest of expr.
func SHA256(expr any) *Func { return newHashFunc("SHA256", expr) }

// SHA384 returns the lowercase hex SHA-384 digest of expr.
func SHA384(expr any) *Func { return newHashFunc("SHA384", expr) }

// SHA512 returns the lowercase hex SHA-512 digest of expr.
func SHA512(expr any) *Func { return newHashFunc("SHA512", expr) }

// --- Math Functions ---

func resolveNumericMathOutputField(fn *Func) (Field, error) {
	var sourceFields []Field
	for _, e := range fn.Expressions {
		if e == nil {
			continue
		}
		if f, err := e.GetOutputField(); err == nil && f != nil {
			sourceFields = append(sourceFields, f)
		}
	}
	for _, f := range sourceFields {
		if f.InternalType() == "DecimalField" {
			return NewDecimalField("", 1000, 15), nil
		}
	}
	for _, f := range sourceFields {
		if isIntegerInternalType(f.InternalType()) {
			return NewFloatField(""), nil
		}
	}
	if len(sourceFields) > 0 {
		return sourceFields[0], nil
	}
	return NewFloatField(""), nil
}

func newFloatMathFunc(name string, exprs ...any) *Func {
	f := NewFunc(name, exprs...)
	f.ResolveOutputField = resolveNumericMathOutputField
	return f
}

func compileFixDecimalArgs(fn *Func, compiler *SQLCompiler, b backend.Backend) ([]string, []any, error) {
	argSQLs := make([]string, 0, len(fn.Expressions))
	var params []any
	for _, e := range fn.Expressions {
		s, p, err := compileFuncArg(compiler, e)
		if err != nil {
			return nil, nil, err
		}
		if b != nil && b.Vendor() == "postgresql" && e != nil {
			if of, ferr := e.GetOutputField(); ferr == nil && of != nil && of.InternalType() == "FloatField" {
				s = fmt.Sprintf("(%s)::numeric", s)
			}
		}
		argSQLs = append(argSQLs, s)
		params = append(params, p...)
	}
	return argSQLs, params, nil
}

func newFixDecimalNumericMathFunc(name string, exprs ...any) *Func {
	f := newFloatMathFunc(name, exprs...)
	f.CustomSQL = func(fn *Func, compiler *SQLCompiler, b backend.Backend) (string, []any, error) {
		argSQLs, params, err := compileFixDecimalArgs(fn, compiler, b)
		if err != nil {
			return "", nil, err
		}
		return fmt.Sprintf("%s(%s)", fn.Function, strings.Join(argSQLs, ", ")), params, nil
	}
	return f
}

// ACos returns ACOS(expr).
func ACos(expr any) *Func { return newFloatMathFunc("ACOS", expr) }

// ASin returns ASIN(expr).
func ASin(expr any) *Func { return newFloatMathFunc("ASIN", expr) }

// ATan returns ATAN(expr).
func ATan(expr any) *Func { return newFloatMathFunc("ATAN", expr) }

// ATan2 returns ATAN2(y, x).
func ATan2(y, x any) *Func { return newFloatMathFunc("ATAN2", y, x) }

// Ceil returns CEILING(expr).
func Ceil(expr any) *Func { return NewFunc("CEILING", expr) }

// Cos returns COS(expr).
func Cos(expr any) *Func { return newFloatMathFunc("COS", expr) }

// Cot returns COT(expr).
func Cot(expr any) *Func { return newFloatMathFunc("COT", expr) }

// Degrees returns DEGREES(expr).
func Degrees(expr any) *Func { return newFloatMathFunc("DEGREES", expr) }

// Exp returns EXP(expr).
func Exp(expr any) *Func { return newFloatMathFunc("EXP", expr) }

// Floor returns FLOOR(expr).
func Floor(expr any) *Func { return NewFunc("FLOOR", expr) }

// Ln returns LN(expr).
func Ln(expr any) *Func { return newFloatMathFunc("LN", expr) }

// Log returns LOG(base, x).
func Log(base, x any) *Func { return newFixDecimalNumericMathFunc("LOG", base, x) }

// Pi returns PI().
func Pi() *Func { return newFloatMathFunc("PI") }

// Power returns POWER(lhs, rhs).
func Power(lhs, rhs any) *Func { return newFloatMathFunc("POWER", lhs, rhs) }

// Radians returns RADIANS(expr).
func Radians(expr any) *Func { return newFloatMathFunc("RADIANS", expr) }

// Random returns a random float in [0, 1) (RAND() on SQLite/MySQL, RANDOM() on PostgreSQL).
func Random() *Func {
	f := newFloatMathFunc("RANDOM")
	f.CustomSQL = func(_ *Func, _ *SQLCompiler, b backend.Backend) (string, []any, error) {
		if b != nil {
			return b.Operations().RandomFunctionSQL(), nil, nil
		}
		return "RANDOM()", nil, nil
	}
	return f
}

// Round returns ROUND(expr, precision) (default precision = 0).
func Round(expr any, precision ...any) *Func {
	var prec any = 0
	if len(precision) > 0 && precision[0] != nil {
		prec = precision[0]
	}
	f := NewFunc("ROUND", expr, prec)
	f.CustomSQL = func(fn *Func, compiler *SQLCompiler, b backend.Backend) (string, []any, error) {
		if b != nil && b.Vendor() == "sqlite" && len(fn.Expressions) > 1 {
			if val, ok := fn.Expressions[1].(*Value); ok {
				switch n := val.Val.(type) {
				case int:
					if n < 0 {
						return "", nil, dberr.NewFieldError("SQLite does not support negative precision.", nil)
					}
				case int64:
					if n < 0 {
						return "", nil, dberr.NewFieldError("SQLite does not support negative precision.", nil)
					}
				}
			}
		}
		argSQLs, params, err := compileFixDecimalArgs(fn, compiler, b)
		if err != nil {
			return "", nil, err
		}
		sqlStr := fmt.Sprintf("ROUND(%s)", strings.Join(argSQLs, ", "))
		if b != nil && b.Vendor() == "postgresql" && len(fn.Expressions) > 0 && fn.Expressions[0] != nil {
			if of, ferr := fn.Expressions[0].GetOutputField(); ferr == nil && of != nil && isIntegerInternalType(of.InternalType()) {
				sqlStr = fmt.Sprintf("(%s)::%s", sqlStr, of.DBType(b))
			}
		}
		return sqlStr, params, nil
	}
	return f
}

// Sign returns SIGN(expr).
func Sign(expr any) *Func { return NewFunc("SIGN", expr) }

// Sin returns SIN(expr).
func Sin(expr any) *Func { return newFloatMathFunc("SIN", expr) }

// Sqrt returns SQRT(expr).
func Sqrt(expr any) *Func { return newFloatMathFunc("SQRT", expr) }

// Tan returns TAN(expr).
func Tan(expr any) *Func { return newFloatMathFunc("TAN", expr) }

// --- Datetime Functions ---

func extractTZName(tz []*time.Location, compiler *SQLCompiler) string {
	if len(tz) > 0 && tz[0] != nil {
		return tz[0].String()
	}
	if compiler != nil && compiler.Query != nil && compiler.Query.Config != nil {
		return compiler.Query.Config.TZName()
	}
	return ""
}

// Extract extracts a component (year, month, day, week, week_day, iso_week_day, iso_year, quarter, hour, minute, second)
// from a DateField, TimeField, or DateTimeField expression.
func Extract(expr any, lookupName string, tz ...*time.Location) *Func {
	f := NewFunc("EXTRACT", expr)
	f.OutputField = NewIntegerField("")
	if lookupName == "" {
		f.Err = dberr.NewFieldError("lookupName must be provided", nil)
		return f
	}
	var explicitTZ *time.Location
	if len(tz) > 0 {
		explicitTZ = tz[0]
	}
	lookup := strings.ToLower(lookupName)
	f.CustomSQL = func(fn *Func, compiler *SQLCompiler, b backend.Backend) (string, []any, error) {
		lhs := fn.Expressions[0]
		lhsSQL, lhsParams, err := compiler.Compile(lhs)
		if err != nil {
			return "", nil, err
		}
		var outFieldType string
		if lhs != nil {
			if of, err := lhs.GetOutputField(); err == nil && of != nil {
				outFieldType = of.InternalType()
			}
		}
		if outFieldType != "" {
			switch outFieldType {
			case "DateField", "DateTimeField", "TimeField", "DurationField":
			default:
				return "", nil, dberr.NewFieldError("Extract input expression must be DateField, DateTimeField, TimeField, or DurationField.", nil)
			}
		}
		if outFieldType == "DateField" && (lookup == "hour" || lookup == "minute" || lookup == "second") {
			return "", nil, dberr.NewFieldError(fmt.Sprintf("Cannot extract time component %q from DateField.", lookup), nil)
		}
		if outFieldType == "DurationField" && (lookup == "year" || lookup == "iso_year" || lookup == "month" || lookup == "week" || lookup == "week_day" || lookup == "iso_week_day" || lookup == "quarter") {
			return "", nil, dberr.NewFieldError(fmt.Sprintf("Cannot extract component %q from DurationField.", lookup), nil)
		}

		ops := b.Operations()
		var sqlStr string
		var params []any
		switch outFieldType {
		case "DateField":
			if explicitTZ != nil {
				return "", nil, dberr.NewFieldError("tzinfo can only be used with DateTimeField.", nil)
			}
			sqlStr, params, err = ops.DateExtractSQL(lookup, lhsSQL, lhsParams)
		case "TimeField":
			if explicitTZ != nil {
				return "", nil, dberr.NewFieldError("tzinfo can only be used with DateTimeField.", nil)
			}
			sqlStr, params, err = ops.TimeExtractSQL(lookup, lhsSQL, lhsParams)
		case "DurationField":
			if !b.Features().HasNativeDurationField() {
				return "", nil, dberr.NewFieldError("Extract requires native DurationField database support.", nil)
			}
			if explicitTZ != nil {
				return "", nil, dberr.NewFieldError("tzinfo can only be used with DateTimeField.", nil)
			}
			targetSQL := lhsSQL
			if b.Vendor() == "postgresql" && lookup == "day" {
				targetSQL = fmt.Sprintf("JUSTIFY_HOURS(%s)", lhsSQL)
			}
			sqlStr, params, err = ops.TimeExtractSQL(lookup, targetSQL, lhsParams)
		default:
			tzName := extractTZName(tz, compiler)
			sqlStr, params, err = ops.DatetimeExtractSQL(lookup, lhsSQL, lhsParams, tzName)
		}
		if err != nil {
			return "", nil, err
		}
		if b != nil && b.Vendor() == "postgresql" && lookup == "second" {
			sqlStr = fmt.Sprintf("(%s)::integer", sqlStr)
		}
		sqlStr = compiler.RewriteOperationPlaceholders(sqlStr, len(params)-len(lhsParams))
		return sqlStr, params, nil
	}
	return f
}

func ExtractYear(expr any, tz ...*time.Location) *Func {
	return Extract(expr, "year", tz...)
}
func ExtractIsoYear(expr any, tz ...*time.Location) *Func {
	return Extract(expr, "iso_year", tz...)
}
func ExtractMonth(expr any, tz ...*time.Location) *Func {
	return Extract(expr, "month", tz...)
}
func ExtractDay(expr any, tz ...*time.Location) *Func {
	return Extract(expr, "day", tz...)
}
func ExtractWeek(expr any, tz ...*time.Location) *Func {
	return Extract(expr, "week", tz...)
}
func ExtractWeekDay(expr any, tz ...*time.Location) *Func {
	return Extract(expr, "week_day", tz...)
}
func ExtractIsoWeekDay(expr any, tz ...*time.Location) *Func {
	return Extract(expr, "iso_week_day", tz...)
}
func ExtractQuarter(expr any, tz ...*time.Location) *Func {
	return Extract(expr, "quarter", tz...)
}
func ExtractHour(expr any, tz ...*time.Location) *Func {
	return Extract(expr, "hour", tz...)
}
func ExtractMinute(expr any, tz ...*time.Location) *Func {
	return Extract(expr, "minute", tz...)
}
func ExtractSecond(expr any, tz ...*time.Location) *Func {
	return Extract(expr, "second", tz...)
}

// TruncOption configures a Trunc* datetime truncation function.
type TruncOption func(*truncConfig)

type truncConfig struct {
	outputField Field
	tz          *time.Location
}

// WithTruncOutputField overrides the OutputField on a Trunc* function (e.g. DateField vs DateTimeField).
func WithTruncOutputField(f Field) TruncOption {
	return func(c *truncConfig) { c.outputField = f }
}

// WithTruncTZ specifies an explicit timezone for Trunc* on a DateTimeField.
func WithTruncTZ(tz *time.Location) TruncOption {
	return func(c *truncConfig) { c.tz = tz }
}

// Trunc truncates a date, time, or datetime expression to the specified kind
// ("year", "quarter", "month", "week", "day", "hour", "minute", "second").
func Trunc(expr any, kind string, opts ...TruncOption) *Func {
	cfg := &truncConfig{}
	for _, opt := range opts {
		if opt != nil {
			opt(cfg)
		}
	}
	k := strings.ToLower(kind)
	f := &Func{
		BaseExpression: BaseExpression{OutputField: cfg.outputField},
		Function:       "TRUNC",
		Expressions:    []Expression{argToExpr(expr)},
	}
	f.CustomSQL = func(fn *Func, compiler *SQLCompiler, b backend.Backend) (string, []any, error) {
		lhs := fn.Expressions[0]
		lhsSQL, lhsParams, err := compiler.Compile(lhs)
		if err != nil {
			return "", nil, err
		}
		var inType string
		if lhs != nil {
			if inf, err := lhs.GetOutputField(); err == nil && inf != nil {
				inType = inf.InternalType()
			}
		}
		if inType != "" && inType != "DateField" && inType != "DateTimeField" && inType != "TimeField" {
			return "", nil, dberr.NewFieldError(fmt.Sprintf("%s isn't a DateField, TimeField, or DateTimeField.", inType), nil)
		}

		outField, _ := fn.GetOutputField()
		var outType string
		if outField != nil {
			outType = outField.InternalType()
		}
		if outType != "" && outType != "DateField" && outType != "DateTimeField" && outType != "TimeField" {
			return "", nil, dberr.NewFieldError("output_field must be either DateField, TimeField, or DateTimeField", nil)
		}
		if inType == "DateField" && (outType == "DateTimeField" || k == "hour" || k == "minute" || k == "second" || k == "time") {
			return "", nil, dberr.NewFieldError(fmt.Sprintf("Cannot truncate DateField to %s.", k), nil)
		}
		if inType == "TimeField" && (outType == "DateTimeField" || k == "year" || k == "quarter" || k == "month" || k == "week" || k == "day" || k == "date") {
			return "", nil, dberr.NewFieldError(fmt.Sprintf("Cannot truncate TimeField to %s.", k), nil)
		}

		tzName := ""
		if inType == "DateTimeField" || inType == "" {
			if cfg.tz != nil {
				tzName = cfg.tz.String()
			} else if compiler != nil && compiler.Query != nil && compiler.Query.Config != nil {
				tzName = compiler.Query.Config.TZName()
			}
		} else if cfg.tz != nil {
			return "", nil, dberr.NewFieldError("tzinfo can only be used with DateTimeField.", nil)
		}

		ops := b.Operations()
		var sqlStr string
		var params []any
		switch outType {
		case "DateField":
			sqlStr, params, err = ops.DateTruncSQL(k, lhsSQL, lhsParams, tzName)
		case "TimeField":
			sqlStr, params, err = ops.TimeTruncSQL(k, lhsSQL, lhsParams, tzName)
		default:
			sqlStr, params, err = ops.DatetimeTruncSQL(k, lhsSQL, lhsParams, tzName)
		}
		if err != nil {
			return "", nil, err
		}
		sqlStr = compiler.RewriteOperationPlaceholders(sqlStr, len(params)-len(lhsParams))
		return sqlStr, params, nil
	}
	return f
}

// TruncDate casts a datetime expression to a DateField.
func TruncDate(expr any, tz ...*time.Location) *Func {
	var explicitTZ *time.Location
	if len(tz) > 0 {
		explicitTZ = tz[0]
	}
	f := &Func{
		BaseExpression: BaseExpression{OutputField: NewDateField("")},
		Function:       "TRUNC_DATE",
		Expressions:    []Expression{argToExpr(expr)},
	}
	f.CustomSQL = func(fn *Func, compiler *SQLCompiler, b backend.Backend) (string, []any, error) {
		lhs := fn.Expressions[0]
		lhsSQL, lhsParams, err := compiler.Compile(lhs)
		if err != nil {
			return "", nil, err
		}
		var inType string
		if lhs != nil {
			if inf, ferr := lhs.GetOutputField(); ferr == nil && inf != nil {
				inType = inf.InternalType()
			}
		}
		if inType == "TimeField" {
			return "", nil, dberr.NewFieldError("Cannot truncate TimeField to DateField.", nil)
		}
		if inType != "" && inType != "DateField" && inType != "DateTimeField" {
			return "", nil, dberr.NewFieldError(fmt.Sprintf("%s isn't a DateField, TimeField, or DateTimeField.", inType), nil)
		}
		if inType == "DateField" && explicitTZ != nil {
			return "", nil, dberr.NewFieldError("tzinfo can only be used with DateTimeField.", nil)
		}
		tzName := ""
		if inType == "DateTimeField" || inType == "" {
			tzName = extractTZName([]*time.Location{explicitTZ}, compiler)
		}
		sqlStr, params, err := b.Operations().DatetimeCastDateSQL(lhsSQL, lhsParams, tzName)
		if err != nil {
			return "", nil, err
		}
		sqlStr = compiler.RewriteOperationPlaceholders(sqlStr, len(params)-len(lhsParams))
		return sqlStr, params, nil
	}
	return f
}

// TruncTime casts a datetime expression to a TimeField.
func TruncTime(expr any, tz ...*time.Location) *Func {
	var explicitTZ *time.Location
	if len(tz) > 0 {
		explicitTZ = tz[0]
	}
	f := &Func{
		BaseExpression: BaseExpression{OutputField: NewTimeField("")},
		Function:       "TRUNC_TIME",
		Expressions:    []Expression{argToExpr(expr)},
	}
	f.CustomSQL = func(fn *Func, compiler *SQLCompiler, b backend.Backend) (string, []any, error) {
		lhs := fn.Expressions[0]
		lhsSQL, lhsParams, err := compiler.Compile(lhs)
		if err != nil {
			return "", nil, err
		}
		var inType string
		if lhs != nil {
			if inf, ferr := lhs.GetOutputField(); ferr == nil && inf != nil {
				inType = inf.InternalType()
			}
		}
		if inType == "DateField" {
			return "", nil, dberr.NewFieldError("Cannot truncate DateField to TimeField.", nil)
		}
		if inType != "" && inType != "TimeField" && inType != "DateTimeField" {
			return "", nil, dberr.NewFieldError(fmt.Sprintf("%s isn't a DateField, TimeField, or DateTimeField.", inType), nil)
		}
		if inType == "TimeField" && explicitTZ != nil {
			return "", nil, dberr.NewFieldError("tzinfo can only be used with DateTimeField.", nil)
		}
		tzName := ""
		if inType == "DateTimeField" || inType == "" {
			tzName = extractTZName([]*time.Location{explicitTZ}, compiler)
		}
		sqlStr, params, err := b.Operations().DatetimeCastTimeSQL(lhsSQL, lhsParams, tzName)
		if err != nil {
			return "", nil, err
		}
		sqlStr = compiler.RewriteOperationPlaceholders(sqlStr, len(params)-len(lhsParams))
		return sqlStr, params, nil
	}
	return f
}

func TruncYear(expr any, opts ...TruncOption) *Func    { return Trunc(expr, "year", opts...) }
func TruncQuarter(expr any, opts ...TruncOption) *Func { return Trunc(expr, "quarter", opts...) }
func TruncMonth(expr any, opts ...TruncOption) *Func   { return Trunc(expr, "month", opts...) }
func TruncWeek(expr any, opts ...TruncOption) *Func    { return Trunc(expr, "week", opts...) }
func TruncDay(expr any, opts ...TruncOption) *Func     { return Trunc(expr, "day", opts...) }
func TruncHour(expr any, opts ...TruncOption) *Func    { return Trunc(expr, "hour", opts...) }
func TruncMinute(expr any, opts ...TruncOption) *Func  { return Trunc(expr, "minute", opts...) }
func TruncSecond(expr any, opts ...TruncOption) *Func  { return Trunc(expr, "second", opts...) }

// KeyTransform extracts a JSON key or array index from a JSONField expression.
func KeyTransform(key string, expr any) *Transform {
	return newJSONKeyTransform(key, expr, false)
}

// KeyTextTransform extracts a JSON key or array index as text from a JSONField expression.
func KeyTextTransform(key string, expr any) *Transform {
	return newJSONKeyTransform(key, expr, true)
}

func isCanonicalNonNegInt(k string) bool {
	if k == "" {
		return false
	}
	n, err := strconv.Atoi(k)
	return err == nil && n >= 0 && strconv.Itoa(n) == k
}

func quoteJSONString(s string) string {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(s)
	return strings.TrimSuffix(buf.String(), "\n")
}

func formatPGTextArray(keys []string) string {
	var sb strings.Builder
	sb.WriteByte('{')
	for i, k := range keys {
		if i > 0 {
			sb.WriteByte(',')
		}
		sb.WriteByte('"')
		esc := strings.ReplaceAll(k, `\`, `\\`)
		esc = strings.ReplaceAll(esc, `"`, `\"`)
		sb.WriteString(esc)
		sb.WriteByte('"')
	}
	sb.WriteByte('}')
	return sb.String()
}

func collectJSONKeyChain(t *Transform) (Expression, []string) {
	if t == nil {
		return nil, nil
	}
	keys := []string{strings.TrimPrefix(t.LookupName, "json_key:")}
	cur := t.Lhs
	for {
		prev, ok := cur.(*Transform)
		if !ok || !prev.IsJSONKeyTransform {
			break
		}
		keys = append([]string{strings.TrimPrefix(prev.LookupName, "json_key:")}, keys...)
		cur = prev.Lhs
	}
	return cur, keys
}

func asTextKeyTransform(t *Transform) *Transform {
	if t == nil {
		return nil
	}
	return newJSONKeyTransform(strings.TrimPrefix(t.LookupName, "json_key:"), t.Lhs, true)
}

func newJSONKeyTransform(key string, expr any, asText bool) *Transform {
	outField := Field(NewJSONField(""))
	if asText {
		outField = NewTextField("")
	}
	tr := &Transform{
		BaseExpression:     BaseExpression{OutputField: outField},
		LookupName:         "json_key:" + key,
		Lhs:                argToExpr(expr),
		IsJSONKeyTransform: true,
		JSONAsText:         asText,
	}
	tr.CustomSQL = func(t *Transform, compiler *SQLCompiler, b backend.Backend) (string, []any, error) {
		if t.Err != nil {
			return "", nil, t.Err
		}
		if b != nil && !b.Features().SupportsJSONField() {
			return "", nil, dberr.NewNotSupportedError("JSONFields are not supported on this database backend.", nil)
		}
		cur, keys := collectJSONKeyChain(t)
		jsonPath := compileJSONPath(keys)
		if b != nil && b.Vendor() == "postgresql" {
			lhsSQL, params, err := compiler.Compile(cur)
			if err != nil {
				return "", nil, err
			}
			allocOrReusePGParam := func(cacheKey string, val any) (string, bool) {
				if compiler != nil && compiler.reuseSelectParams && compiler.selectParamMap != nil {
					if existing, ok := compiler.selectParamMap[cacheKey]; ok {
						return existing, true
					}
				}
				ph := compiler.NextPlaceholder()
				if compiler != nil && compiler.recordSelectParams {
					if compiler.selectParamMap == nil {
						compiler.selectParamMap = make(map[string]string)
					}
					if _, exists := compiler.selectParamMap[cacheKey]; !exists {
						compiler.selectParamMap[cacheKey] = ph
					}
				}
				return ph, false
			}
			if len(keys) > 1 || isCanonicalNonNegInt(keys[0]) {
				op := "#>"
				if t.JSONAsText {
					op = "#>>"
				}
				arrLit := formatPGTextArray(keys)
				ph, reused := allocOrReusePGParam("jsonpath|"+arrLit, arrLit)
				if !reused {
					params = append(params, arrLit)
				}
				return fmt.Sprintf("(%s %s %s::text[])", lhsSQL, op, ph), params, nil
			}
			op := "->"
			if t.JSONAsText {
				op = "->>"
			}
			ph, reused := allocOrReusePGParam("jsonkey|"+keys[0], keys[0])
			if !reused {
				params = append(params, keys[0])
			}
			return fmt.Sprintf("(%s %s %s)", lhsSQL, op, ph), params, nil
		}
		lhsSQL, params, err := compiler.Compile(cur)
		if err != nil {
			return "", nil, err
		}
		if b != nil && b.Vendor() == "mysql" && t.JSONAsText {
			ph := compiler.NextPlaceholder()
			return fmt.Sprintf("JSON_UNQUOTE(JSON_EXTRACT(%s, %s))", lhsSQL, ph), append(params, jsonPath), nil
		}
		if t.JSONAsText && (b == nil || b.Vendor() == "sqlite") {
			ph := compiler.NextPlaceholder()
			return fmt.Sprintf("CAST(JSON_EXTRACT(%s, %s) AS TEXT)", lhsSQL, ph), append(params, jsonPath), nil
		}
		if b == nil || b.Vendor() == "sqlite" {
			ph1 := compiler.NextPlaceholder()
			lhsSQL2, params2, err := compiler.Compile(cur)
			if err != nil {
				return "", nil, err
			}
			ph2 := compiler.NextPlaceholder()
			lhsSQL3, params3, err := compiler.Compile(cur)
			if err != nil {
				return "", nil, err
			}
			ph3 := compiler.NextPlaceholder()
			allParams := make([]any, 0, len(params)+len(params2)+len(params3)+3)
			allParams = append(allParams, params...)
			allParams = append(allParams, jsonPath)
			allParams = append(allParams, params2...)
			allParams = append(allParams, jsonPath)
			allParams = append(allParams, params3...)
			allParams = append(allParams, jsonPath)
			return fmt.Sprintf(
				"(CASE WHEN JSON_TYPE(%s, %s) IN ('null', 'true', 'false') THEN JSON_TYPE(%s, %s) ELSE JSON_EXTRACT(%s, %s) END)",
				lhsSQL, ph1, lhsSQL2, ph2, lhsSQL3, ph3,
			), allParams, nil
		}
		ph := compiler.NextPlaceholder()
		return fmt.Sprintf("JSON_EXTRACT(%s, %s)", lhsSQL, ph), append(params, jsonPath), nil
	}
	return tr
}

// KT parses a double-underscore JSON lookup path (e.g. "value__a__b") into chained KeyTextTransforms.
func KT(lookup string) *Transform {
	parts := strings.Split(lookup, LookupSep)
	if len(parts) < 2 {
		return &Transform{Err: dberr.NewFieldError("Lookup must contain key or index transforms.", nil)}
	}
	var expr Expression = F(parts[0])
	for _, k := range parts[1:] {
		expr = KeyTextTransform(k, expr)
	}
	return expr.(*Transform)
}

// HasKeyExpr represents a standalone HasKey/HasKeys/HasAnyKeys conditional expression for JSONField.
type HasKeyExpr struct {
	*JSONHasKeyLookup
}

func (e *HasKeyExpr) Conditional() bool { return true }
func (e *HasKeyExpr) ResolveExpression(q *Query, allowJoins bool, reuse map[string]struct{}, summarize bool, forSave bool) (Expression, error) {
	res, err := e.JSONHasKeyLookup.ResolveExpression(q, allowJoins, reuse, summarize, forSave)
	if err != nil {
		return nil, err
	}
	return &HasKeyExpr{JSONHasKeyLookup: res.(*JSONHasKeyLookup)}, nil
}
func (e *HasKeyExpr) RelabeledClone(changeMap map[string]string) Expression {
	return &HasKeyExpr{JSONHasKeyLookup: e.JSONHasKeyLookup.RelabeledClone(changeMap).(*JSONHasKeyLookup)}
}
func (e *HasKeyExpr) Clone() Expression {
	return &HasKeyExpr{JSONHasKeyLookup: e.JSONHasKeyLookup.Clone().(*JSONHasKeyLookup)}
}
func (e *HasKeyExpr) And(other Expression) *WhereNode {
	return NewWhereNodeWith([]Expression{e, other}, types.AND, false)
}
func (e *HasKeyExpr) Or(other Expression) *WhereNode {
	return NewWhereNodeWith([]Expression{e, other}, types.OR, false)
}
func (e *HasKeyExpr) Xor(other Expression) *WhereNode {
	return NewWhereNodeWith([]Expression{e, other}, types.XOR, false)
}
func (e *HasKeyExpr) Not() *WhereNode {
	return NewWhereNodeWith([]Expression{e}, types.AND, true)
}

// HasKey returns a conditional lookup expression checking if JSON expr contains key.
func HasKey(expr any, key any) *HasKeyExpr {
	return &HasKeyExpr{JSONHasKeyLookup: newJSONHasKeyLookup("has_key", argToExpr(expr), key)}
}

// HasKeys returns a conditional lookup expression checking if JSON expr contains all keys.
func HasKeys(expr any, keys ...string) *HasKeyExpr {
	return &HasKeyExpr{JSONHasKeyLookup: newJSONHasKeyLookup("has_keys", argToExpr(expr), keys)}
}

// HasAnyKeys returns a conditional lookup expression checking if JSON expr contains any of keys.
func HasAnyKeys(expr any, keys ...string) *HasKeyExpr {
	return &HasKeyExpr{JSONHasKeyLookup: newJSONHasKeyLookup("has_any_keys", argToExpr(expr), keys)}
}

func compileJSONPath(keys []string) string {
	return compileJSONPathHelper(keys, false)
}

func compileJSONPathObjectKeys(keys []string) string {
	return compileJSONPathHelper(keys, true)
}

func compileJSONPathHelper(keys []string, forceFinalObjectKey bool) string {
	var sb strings.Builder
	sb.WriteByte('$')
	for i, k := range keys {
		isLast := i == len(keys)-1
		if !(forceFinalObjectKey && isLast) && isCanonicalNonNegInt(k) {
			sb.WriteByte('[')
			sb.WriteString(k)
			sb.WriteByte(']')
			continue
		}
		sb.WriteByte('.')
		sb.WriteString(quoteJSONString(k))
	}
	return sb.String()
}

// NewFuncTransform wraps a unary *Func constructor into a *Transform for use with RegisterTransform.
func NewFuncTransform(lookupName string, lhs Expression, bilateral bool, ctor func(any) *Func) *Transform {
	return &Transform{
		LookupName: lookupName,
		Lhs:        lhs,
		Bilateral:  bilateral,
		ResolveOutputField: func(t *Transform) (Field, error) {
			return ctor(t.Lhs).GetOutputField()
		},
		CustomSQL: func(t *Transform, compiler *SQLCompiler, b backend.Backend) (string, []any, error) {
			return ctor(t.Lhs).AsSQL(compiler, b)
		},
	}
}
