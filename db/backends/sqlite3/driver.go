// Package sqlite3 implements the Django 5.2 SQLite3 database backend for gjango.
//
// This package depends only on the Go standard library, github.com/mattn/go-sqlite3,
// db/dberr, db/types, and db/backend.
package sqlite3

import (
	"crypto/md5"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
	"database/sql"
	"encoding/hex"
	"fmt"
	"hash"
	"math"
	"math/rand/v2"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	sqlite3 "github.com/mattn/go-sqlite3"

	"github.com/jlmorton/gjango/db/types"
)

// DriverName is the database/sql driver name registered for Django-compatible SQLite3 connections.
const DriverName = "django-sqlite3"

var registerOnce sync.Once

// EnsureDriverRegistered registers the "django-sqlite3" database/sql driver exactly once.
func EnsureDriverRegistered() {
	registerOnce.Do(func() {
		sql.Register(DriverName, &sqlite3.SQLiteDriver{
			ConnectHook: configureConnection,
		})
	})
}

func init() {
	EnsureDriverRegistered()
}

type customFunc struct {
	name string
	fn   any
	pure bool
}

type customAgg struct {
	name string
	ctor any
	pure bool
}

var (
	customMu    sync.RWMutex
	customFuncs []customFunc
	customAggs  []customAgg
)

// RegisterCustomFunc registers a scalar SQL function on all future SQLite3 connections.
func RegisterCustomFunc(name string, fn any, pure bool) {
	customMu.Lock()
	defer customMu.Unlock()
	customFuncs = append(customFuncs, customFunc{name: name, fn: fn, pure: pure})
}

// RegisterCustomAggregator registers an aggregate SQL function on all future SQLite3 connections.
func RegisterCustomAggregator(name string, ctor any, pure bool) {
	customMu.Lock()
	defer customMu.Unlock()
	customAggs = append(customAggs, customAgg{name: name, ctor: ctor, pure: pure})
}

func configureConnection(conn *sqlite3.SQLiteConn) error {
	if _, err := conn.Exec("PRAGMA foreign_keys = ON", nil); err != nil {
		return fmt.Errorf("sqlite3: enable foreign_keys: %w", err)
	}
	if _, err := conn.Exec("PRAGMA legacy_alter_table = OFF", nil); err != nil {
		return fmt.Errorf("sqlite3: disable legacy_alter_table: %w", err)
	}
	if err := registerScalarFunctions(conn); err != nil {
		return err
	}
	if err := registerAggregates(conn); err != nil {
		return err
	}
	customMu.RLock()
	cfs := append([]customFunc(nil), customFuncs...)
	cas := append([]customAgg(nil), customAggs...)
	customMu.RUnlock()
	for _, f := range cfs {
		if err := conn.RegisterFunc(f.name, f.fn, f.pure); err != nil {
			return fmt.Errorf("sqlite3: register custom function %s: %w", f.name, err)
		}
	}
	for _, a := range cas {
		if err := conn.RegisterAggregator(a.name, a.ctor, a.pure); err != nil {
			return fmt.Errorf("sqlite3: register custom aggregate %s: %w", a.name, err)
		}
	}
	return nil
}

func registerScalarFunctions(conn *sqlite3.SQLiteConn) error {
	funcs := []struct {
		name string
		fn   any
		pure bool
	}{
		// Django temporal and regex functions
		{"regexp", sqliteRegexp, true},
		{"django_date_extract", sqliteDateExtract, true},
		{"django_datetime_extract", sqliteDatetimeExtract, true},
		{"django_time_extract", sqliteTimeExtract, true},
		{"django_date_trunc", sqliteDateTrunc, true},
		{"django_datetime_trunc", sqliteDatetimeTrunc, true},
		{"django_time_trunc", sqliteTimeTrunc, true},
		{"django_datetime_cast_date", sqliteDatetimeCastDate, true},
		{"django_datetime_cast_time", sqliteDatetimeCastTime, true},
		{"django_time_diff", sqliteTimeDiff, true},
		{"django_timestamp_diff", sqliteTimestampDiff, true},
		{"django_format_dtdelta", sqliteFormatDtDelta, true},

		// Math functions
		{"ACOS", wrapFloatUnary(math.Acos), true},
		{"ASIN", wrapFloatUnary(math.Asin), true},
		{"ATAN", wrapFloatUnary(math.Atan), true},
		{"ATAN2", wrapFloatBinary(math.Atan2), true},
		{"CEILING", wrapFloatUnary(math.Ceil), true},
		{"COS", wrapFloatUnary(math.Cos), true},
		{"COT", wrapFloatUnary(func(x float64) float64 { return 1.0 / math.Tan(x) }), true},
		{"DEGREES", wrapFloatUnary(func(x float64) float64 { return x * 180.0 / math.Pi }), true},
		{"EXP", wrapFloatUnary(math.Exp), true},
		{"FLOOR", wrapFloatUnary(math.Floor), true},
		{"LN", wrapFloatUnary(math.Log), true},
		{"LOG", wrapFloatBinary(func(base, x float64) float64 { return math.Log(x) / math.Log(base) }), true},
		{"MOD", wrapFloatBinary(math.Mod), true},
		{"PI", func() float64 { return math.Pi }, true},
		{"POWER", wrapFloatBinary(math.Pow), true},
		{"RADIANS", wrapFloatUnary(func(x float64) float64 { return x * math.Pi / 180.0 }), true},
		{"SIGN", sqliteSign, true},
		{"SIN", wrapFloatUnary(math.Sin), true},
		{"SQRT", wrapFloatUnary(math.Sqrt), true},
		{"TAN", wrapFloatUnary(math.Tan), true},
		{"RAND", func() float64 { return rand.Float64() }, false},

		// Bitwise functions
		{"BITAND", wrapBitwiseBinary(func(a, b int64) int64 { return a & b }), true},
		{"BITOR", wrapBitwiseBinary(func(a, b int64) int64 { return a | b }), true},
		{"BITXOR", wrapBitwiseBinary(func(a, b int64) int64 { return a ^ b }), true},

		// String functions
		{"LPAD", sqliteLPad, true},
		{"REPEAT", sqliteRepeat, true},
		{"REVERSE", sqliteReverse, true},
		{"RPAD", sqliteRPad, true},

		// Hash functions
		{"MD5", wrapHashFunc(md5.New), true},
		{"SHA1", wrapHashFunc(sha1.New), true},
		{"SHA224", wrapHashFunc(sha256.New224), true},
		{"SHA256", wrapHashFunc(sha256.New), true},
		{"SHA384", wrapHashFunc(sha512.New384), true},
		{"SHA512", wrapHashFunc(sha512.New), true},
	}

	for _, f := range funcs {
		if err := conn.RegisterFunc(f.name, f.fn, f.pure); err != nil {
			return fmt.Errorf("sqlite3: register function %s: %w", f.name, err)
		}
	}
	return nil
}

func registerAggregates(conn *sqlite3.SQLiteConn) error {
	aggs := []struct {
		name string
		ctor any
	}{
		{"STDDEV_POP", func() *welfordAgg { return &welfordAgg{kind: aggStdDevPop} }},
		{"STDDEV_SAMP", func() *welfordAgg { return &welfordAgg{kind: aggStdDevSamp} }},
		{"VAR_POP", func() *welfordAgg { return &welfordAgg{kind: aggVarPop} }},
		{"VAR_SAMP", func() *welfordAgg { return &welfordAgg{kind: aggVarSamp} }},
	}
	for _, a := range aggs {
		if err := conn.RegisterAggregator(a.name, a.ctor, true); err != nil {
			return fmt.Errorf("sqlite3: register aggregate %s: %w", a.name, err)
		}
	}
	return nil
}

// --- Aggregate implementations (Welford's online algorithm) ---

type aggKind int

const (
	aggStdDevPop aggKind = iota
	aggStdDevSamp
	aggVarPop
	aggVarSamp
)

type welfordAgg struct {
	kind aggKind
	n    int64
	mean float64
	m2   float64
}

func isSQLNull(v any) bool {
	if v == nil {
		return true
	}
	if b, ok := v.([]byte); ok && b == nil {
		return true
	}
	return false
}

func (a *welfordAgg) Step(v any) error {
	if isSQLNull(v) {
		return nil
	}
	x, ok, err := toFloat64(v)
	if err != nil {
		return err
	}
	if !ok {
		return nil
	}
	a.n++
	delta := x - a.mean
	a.mean += delta / float64(a.n)
	delta2 := x - a.mean
	a.m2 += delta * delta2
	return nil
}

func (a *welfordAgg) Done() (any, error) {
	switch a.kind {
	case aggVarPop:
		if a.n == 0 {
			return nil, nil
		}
		return a.m2 / float64(a.n), nil
	case aggStdDevPop:
		if a.n == 0 {
			return nil, nil
		}
		return math.Sqrt(a.m2 / float64(a.n)), nil
	case aggVarSamp:
		if a.n < 2 {
			return nil, nil
		}
		return a.m2 / float64(a.n-1), nil
	case aggStdDevSamp:
		if a.n < 2 {
			return nil, nil
		}
		return math.Sqrt(a.m2 / float64(a.n-1)), nil
	default:
		return nil, nil
	}
}

// --- Value conversion helpers ---

func toFloat64(v any) (float64, bool, error) {
	if isSQLNull(v) {
		return 0, false, nil
	}
	switch x := v.(type) {
	case float64:
		return x, true, nil
	case float32:
		return float64(x), true, nil
	case int64:
		return float64(x), true, nil
	case int:
		return float64(x), true, nil
	case bool:
		if x {
			return 1, true, nil
		}
		return 0, true, nil
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(x), 64)
		if err != nil {
			return 0, false, err
		}
		return f, true, nil
	case []byte:
		f, err := strconv.ParseFloat(strings.TrimSpace(string(x)), 64)
		if err != nil {
			return 0, false, err
		}
		return f, true, nil
	default:
		return 0, false, fmt.Errorf("cannot convert %T to float64", v)
	}
}

func toInt64(v any) (int64, bool, error) {
	if isSQLNull(v) {
		return 0, false, nil
	}
	switch x := v.(type) {
	case int64:
		return x, true, nil
	case int:
		return int64(x), true, nil
	case float64:
		return int64(x), true, nil
	case bool:
		if x {
			return 1, true, nil
		}
		return 0, true, nil
	case string:
		n, err := strconv.ParseInt(strings.TrimSpace(x), 10, 64)
		if err != nil {
			return 0, false, err
		}
		return n, true, nil
	case []byte:
		n, err := strconv.ParseInt(strings.TrimSpace(string(x)), 10, 64)
		if err != nil {
			return 0, false, err
		}
		return n, true, nil
	default:
		return 0, false, fmt.Errorf("cannot convert %T to int64", v)
	}
}

func toString(v any) (string, bool) {
	if isSQLNull(v) {
		return "", false
	}
	switch x := v.(type) {
	case string:
		return x, true
	case []byte:
		return string(x), true
	default:
		return fmt.Sprint(x), true
	}
}

// --- Function wrappers ---

func wrapFloatUnary(fn func(float64) float64) func(any) (any, error) {
	return func(v any) (any, error) {
		x, ok, err := toFloat64(v)
		if err != nil || !ok {
			return nil, err
		}
		return fn(x), nil
	}
}

func wrapFloatBinary(fn func(float64, float64) float64) func(any, any) (any, error) {
	return func(a, b any) (any, error) {
		x, okA, err := toFloat64(a)
		if err != nil || !okA {
			return nil, err
		}
		y, okB, err := toFloat64(b)
		if err != nil || !okB {
			return nil, err
		}
		return fn(x, y), nil
	}
}

func wrapBitwiseBinary(fn func(int64, int64) int64) func(any, any) (any, error) {
	return func(a, b any) (any, error) {
		x, okA, err := toInt64(a)
		if err != nil || !okA {
			return nil, err
		}
		y, okB, err := toInt64(b)
		if err != nil || !okB {
			return nil, err
		}
		return fn(x, y), nil
	}
}

func wrapHashFunc(newHash func() hash.Hash) func(any) (any, error) {
	return func(v any) (any, error) {
		s, ok := toString(v)
		if !ok {
			return nil, nil
		}
		h := newHash()
		_, _ = h.Write([]byte(s))
		return hex.EncodeToString(h.Sum(nil)), nil
	}
}

func sqliteSign(v any) (any, error) {
	x, ok, err := toFloat64(v)
	if err != nil || !ok {
		return nil, err
	}
	if x > 0 {
		return int64(1), nil
	}
	if x < 0 {
		return int64(-1), nil
	}
	return int64(0), nil
}

// --- String functions ---

func sqliteLPad(textArg, lengthArg, fillArg any) (any, error) {
	text, ok1 := toString(textArg)
	fill, ok2 := toString(fillArg)
	length64, ok3, err := toInt64(lengthArg)
	if err != nil || !ok1 || !ok2 || !ok3 {
		return nil, err
	}
	length := int(length64)
	if length <= 0 {
		return "", nil
	}
	textRunes := []rune(text)
	delta := length - len(textRunes)
	if delta <= 0 {
		return string(textRunes[:length]), nil
	}
	fillRunes := []rune(fill)
	if len(fillRunes) == 0 {
		return text, nil
	}
	var prefix []rune
	for len(prefix) < delta {
		prefix = append(prefix, fillRunes...)
	}
	return string(prefix[:delta]) + text, nil
}

func sqliteRPad(textArg, lengthArg, fillArg any) (any, error) {
	text, ok1 := toString(textArg)
	fill, ok2 := toString(fillArg)
	length64, ok3, err := toInt64(lengthArg)
	if err != nil || !ok1 || !ok2 || !ok3 {
		return nil, err
	}
	length := int(length64)
	if length <= 0 {
		return "", nil
	}
	textRunes := []rune(text)
	if len(textRunes) >= length {
		return string(textRunes[:length]), nil
	}
	fillRunes := []rune(fill)
	if len(fillRunes) == 0 {
		return text, nil
	}
	out := make([]rune, len(textRunes), length)
	copy(out, textRunes)
	for len(out) < length {
		out = append(out, fillRunes...)
	}
	return string(out[:length]), nil
}

func sqliteRepeat(textArg, countArg any) (any, error) {
	text, ok1 := toString(textArg)
	count, ok2, err := toInt64(countArg)
	if err != nil || !ok1 || !ok2 {
		return nil, err
	}
	if count <= 0 {
		return "", nil
	}
	return strings.Repeat(text, int(count)), nil
}

func sqliteReverse(textArg any) (any, error) {
	text, ok := toString(textArg)
	if !ok {
		return nil, nil
	}
	runes := []rune(text)
	for i, j := 0, len(runes)-1; i < j; i, j = i+1, j-1 {
		runes[i], runes[j] = runes[j], runes[i]
	}
	return string(runes), nil
}

// --- Regex function ---

var regexCache sync.Map

func sqliteRegexp(patternArg, textArg any) (any, error) {
	pattern, ok1 := toString(patternArg)
	text, ok2 := toString(textArg)
	if !ok1 || !ok2 {
		return nil, nil
	}
	if cached, ok := regexCache.Load(pattern); ok {
		return cached.(*regexp.Regexp).MatchString(text), nil
	}
	re, err := regexp.Compile(pattern)
	if err != nil {
		return nil, err
	}
	regexCache.Store(pattern, re)
	return re.MatchString(text), nil
}

// --- Django temporal functions ---

func typecastTimestamp(v any) (time.Time, bool, bool) {
	switch x := v.(type) {
	case time.Time:
		return x, false, true
	case string:
		return parseSQLiteTimestamp(x)
	case []byte:
		return parseSQLiteTimestamp(string(x))
	default:
		return time.Time{}, false, false
	}
}

func parseSQLiteTimestamp(s string) (time.Time, bool, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}, false, false
	}
	sepIdx := strings.IndexAny(s, " T")
	if sepIdx < 0 {
		d, err := types.ParseDate(s)
		if err != nil {
			return time.Time{}, false, false
		}
		return d.Time(), true, true
	}
	datePart := s[:sepIdx]
	timePart := s[sepIdx+1:]
	// Strip trailing timezone offset if present.
	timePart = strings.TrimSuffix(timePart, "Z")
	if idx := strings.IndexAny(timePart, "+-"); idx >= 0 {
		timePart = timePart[:idx]
	}
	d, err := types.ParseDate(datePart)
	if err != nil {
		return time.Time{}, false, false
	}
	tm, err := types.ParseTime(timePart)
	if err != nil {
		return time.Time{}, false, false
	}
	return time.Date(d.Year, d.Month, d.Day, tm.Hour, tm.Minute, tm.Second, tm.Microsecond*1000, time.UTC), false, true
}

func typecastTime(v any) (types.Time, bool) {
	switch x := v.(type) {
	case time.Time:
		return types.TimeFromTime(x), true
	case string:
		tm, err := types.ParseTime(x)
		if err != nil {
			return types.Time{}, false
		}
		return tm, true
	case []byte:
		tm, err := types.ParseTime(string(x))
		if err != nil {
			return types.Time{}, false
		}
		return tm, true
	default:
		return types.Time{}, false
	}
}

func splitTznameDelta(tzname string) (string, string, string) {
	if _, err := loadLocation(tzname); err == nil {
		return tzname, "", ""
	}
	for _, sign := range []string{"+", "-"} {
		if idx := strings.LastIndex(tzname, sign); idx >= 0 {
			name := tzname[:idx]
			offset := tzname[idx+1:]
			if offset != "" {
				if _, err := types.ParseTime(offset); err == nil {
					if !strings.Contains(offset, ":") {
						offset += ":00"
					}
					return name, sign, offset
				}
				// Also support hour-only offsets like "+3" or "-05".
				if h, err := strconv.Atoi(offset); err == nil && h >= 0 && h <= 23 {
					return name, sign, fmt.Sprintf("%02d:00", h)
				}
			}
		}
	}
	return tzname, "", ""
}

func loadLocation(name string) (*time.Location, error) {
	if name == "" || strings.EqualFold(name, "UTC") {
		return time.UTC, nil
	}
	return time.LoadLocation(name)
}

func sqliteDatetimeParse(dtArg, tznameArg, connTznameArg any) (time.Time, bool, error) {
	if isSQLNull(dtArg) {
		return time.Time{}, false, nil
	}
	dt, _, ok := typecastTimestamp(dtArg)
	if !ok {
		return time.Time{}, false, nil
	}
	connTzname, _ := toString(connTznameArg)
	tzname, hasTzname := toString(tznameArg)

	if connTzname != "" {
		loc, err := loadLocation(connTzname)
		if err != nil {
			return time.Time{}, false, err
		}
		dt = time.Date(dt.Year(), dt.Month(), dt.Day(), dt.Hour(), dt.Minute(), dt.Second(), dt.Nanosecond(), loc)
	}
	if hasTzname && tzname != "" && tzname != connTzname {
		baseTz, sign, offset := splitTznameDelta(tzname)
		if offset != "" {
			parts := strings.Split(offset, ":")
			hours, _ := strconv.Atoi(parts[0])
			mins, _ := strconv.Atoi(parts[1])
			delta := time.Duration(hours)*time.Hour + time.Duration(mins)*time.Minute
			if sign == "+" {
				dt = dt.Add(delta)
			} else {
				dt = dt.Add(-delta)
			}
		}
		targetName := baseTz
		if targetName == "" {
			targetName = connTzname
		}
		targetLoc, err := loadLocation(targetName)
		if err != nil {
			return time.Time{}, false, err
		}
		dt = dt.In(targetLoc)
	}
	return dt, true, nil
}

func extractFromTime(lookupType string, dt time.Time) (int64, error) {
	switch strings.ToLower(lookupType) {
	case "year":
		return int64(dt.Year()), nil
	case "quarter":
		return int64((int(dt.Month())-1)/3 + 1), nil
	case "month":
		return int64(dt.Month()), nil
	case "day":
		return int64(dt.Day()), nil
	case "week_day":
		// Django: Sunday=1, Monday=2, ..., Saturday=7
		return int64(dt.Weekday()) + 1, nil
	case "iso_week_day":
		if dt.Weekday() == time.Sunday {
			return 7, nil
		}
		return int64(dt.Weekday()), nil
	case "week":
		_, week := dt.ISOWeek()
		return int64(week), nil
	case "iso_year":
		isoYear, _ := dt.ISOWeek()
		return int64(isoYear), nil
	case "hour":
		return int64(dt.Hour()), nil
	case "minute":
		return int64(dt.Minute()), nil
	case "second":
		return int64(dt.Second()), nil
	case "microsecond":
		return int64(dt.Nanosecond() / 1000), nil
	default:
		return 0, fmt.Errorf("unsupported lookup type: %q", lookupType)
	}
}

func sqliteDateExtract(lookupArg, dtArg any) (any, error) {
	return sqliteDatetimeExtract(lookupArg, dtArg, nil, nil)
}

func sqliteDatetimeExtract(lookupArg, dtArg, tznameArg, connTznameArg any) (any, error) {
	lookupType, ok := toString(lookupArg)
	if !ok {
		return nil, nil
	}
	dt, parsed, err := sqliteDatetimeParse(dtArg, tznameArg, connTznameArg)
	if err != nil || !parsed {
		return nil, err
	}
	val, err := extractFromTime(lookupType, dt)
	if err != nil {
		return nil, err
	}
	return val, nil
}

func sqliteTimeExtract(lookupArg, dtArg any) (any, error) {
	lookupType, ok := toString(lookupArg)
	if !ok {
		return nil, nil
	}
	tm, ok := typecastTime(dtArg)
	if !ok {
		return nil, nil
	}
	switch strings.ToLower(lookupType) {
	case "hour":
		return int64(tm.Hour), nil
	case "minute":
		return int64(tm.Minute), nil
	case "second":
		return int64(tm.Second), nil
	case "microsecond":
		return int64(tm.Microsecond), nil
	default:
		return nil, fmt.Errorf("Unsupported lookup type: '%s'", lookupType)
	}
}

func mondayOfWeek(dt time.Time) time.Time {
	isoWeekday := int(dt.Weekday())
	if isoWeekday == 0 {
		isoWeekday = 7
	}
	return dt.AddDate(0, 0, -(isoWeekday - 1))
}

func sqliteDateTrunc(lookupArg, dtArg, tznameArg, connTznameArg any) (any, error) {
	lookupType, ok := toString(lookupArg)
	if !ok {
		return nil, nil
	}
	dt, parsed, err := sqliteDatetimeParse(dtArg, tznameArg, connTznameArg)
	if err != nil || !parsed {
		return nil, err
	}
	switch strings.ToLower(lookupType) {
	case "year":
		return fmt.Sprintf("%04d-01-01", dt.Year()), nil
	case "quarter":
		m := int(dt.Month())
		qm := m - (m-1)%3
		return fmt.Sprintf("%04d-%02d-01", dt.Year(), qm), nil
	case "month":
		return fmt.Sprintf("%04d-%02d-01", dt.Year(), dt.Month()), nil
	case "week":
		mon := mondayOfWeek(dt)
		return fmt.Sprintf("%04d-%02d-%02d", mon.Year(), mon.Month(), mon.Day()), nil
	case "day":
		return fmt.Sprintf("%04d-%02d-%02d", dt.Year(), dt.Month(), dt.Day()), nil
	default:
		return nil, fmt.Errorf("Unsupported lookup type: '%s'", lookupType)
	}
}

// SQLiteDateTrunc exposes sqliteDateTrunc for direct unit testing.
func SQLiteDateTrunc(lookupType string, dtArg, tznameArg, connTznameArg any) (any, error) {
	return sqliteDateTrunc(lookupType, dtArg, tznameArg, connTznameArg)
}

func sqliteDatetimeTrunc(lookupArg, dtArg, tznameArg, connTznameArg any) (any, error) {
	lookupType, ok := toString(lookupArg)
	if !ok {
		return nil, nil
	}
	dt, parsed, err := sqliteDatetimeParse(dtArg, tznameArg, connTznameArg)
	if err != nil || !parsed {
		return nil, err
	}
	switch strings.ToLower(lookupType) {
	case "year":
		return fmt.Sprintf("%04d-01-01 00:00:00", dt.Year()), nil
	case "quarter":
		m := int(dt.Month())
		qm := m - (m-1)%3
		return fmt.Sprintf("%04d-%02d-01 00:00:00", dt.Year(), qm), nil
	case "month":
		return fmt.Sprintf("%04d-%02d-01 00:00:00", dt.Year(), dt.Month()), nil
	case "week":
		mon := mondayOfWeek(dt)
		return fmt.Sprintf("%04d-%02d-%02d 00:00:00", mon.Year(), mon.Month(), mon.Day()), nil
	case "day":
		return fmt.Sprintf("%04d-%02d-%02d 00:00:00", dt.Year(), dt.Month(), dt.Day()), nil
	case "hour":
		return fmt.Sprintf("%04d-%02d-%02d %02d:00:00", dt.Year(), dt.Month(), dt.Day(), dt.Hour()), nil
	case "minute":
		return fmt.Sprintf("%04d-%02d-%02d %02d:%02d:00", dt.Year(), dt.Month(), dt.Day(), dt.Hour(), dt.Minute()), nil
	case "second":
		return fmt.Sprintf("%04d-%02d-%02d %02d:%02d:%02d", dt.Year(), dt.Month(), dt.Day(), dt.Hour(), dt.Minute(), dt.Second()), nil
	default:
		return nil, fmt.Errorf("Unsupported lookup type: '%s'", lookupType)
	}
}

// SQLiteDatetimeTrunc exposes sqliteDatetimeTrunc for direct unit testing.
func SQLiteDatetimeTrunc(lookupType string, dtArg, tznameArg, connTznameArg any) (any, error) {
	return sqliteDatetimeTrunc(lookupType, dtArg, tznameArg, connTznameArg)
}

func sqliteTimeTrunc(lookupArg, dtArg, tznameArg, connTznameArg any) (any, error) {
	lookupType, ok := toString(lookupArg)
	if !ok || isSQLNull(dtArg) {
		return nil, nil
	}
	var tm types.Time
	dt, parsed, err := sqliteDatetimeParse(dtArg, tznameArg, connTznameArg)
	if err != nil {
		return nil, err
	}
	if parsed {
		tm = types.TimeFromTime(dt)
	} else {
		var okTime bool
		tm, okTime = typecastTime(dtArg)
		if !okTime {
			return nil, nil
		}
	}
	switch strings.ToLower(lookupType) {
	case "hour":
		return fmt.Sprintf("%02d:00:00", tm.Hour), nil
	case "minute":
		return fmt.Sprintf("%02d:%02d:00", tm.Hour, tm.Minute), nil
	case "second":
		return fmt.Sprintf("%02d:%02d:%02d", tm.Hour, tm.Minute, tm.Second), nil
	default:
		return nil, fmt.Errorf("Unsupported lookup type: '%s'", lookupType)
	}
}

// SQLiteTimeTrunc exposes sqliteTimeTrunc for direct unit testing.
func SQLiteTimeTrunc(lookupType string, dtArg, tznameArg, connTznameArg any) (any, error) {
	return sqliteTimeTrunc(lookupType, dtArg, tznameArg, connTznameArg)
}

func sqliteDatetimeCastDate(dtArg, tznameArg, connTznameArg any) (any, error) {
	dt, parsed, err := sqliteDatetimeParse(dtArg, tznameArg, connTznameArg)
	if err != nil || !parsed {
		return nil, err
	}
	return fmt.Sprintf("%04d-%02d-%02d", dt.Year(), dt.Month(), dt.Day()), nil
}

func sqliteDatetimeCastTime(dtArg, tznameArg, connTznameArg any) (any, error) {
	dt, parsed, err := sqliteDatetimeParse(dtArg, tznameArg, connTznameArg)
	if err != nil || !parsed {
		return nil, err
	}
	return types.TimeFromTime(dt).String(), nil
}

func sqliteTimeDiff(lhsArg, rhsArg any) (any, error) {
	if isSQLNull(lhsArg) || isSQLNull(rhsArg) {
		return nil, nil
	}
	left, ok1 := typecastTime(lhsArg)
	right, ok2 := typecastTime(rhsArg)
	if !ok1 || !ok2 {
		return nil, nil
	}
	diff := left.DurationSinceMidnight() - right.DurationSinceMidnight()
	return int64(diff / time.Microsecond), nil
}

func sqliteTimestampDiff(lhsArg, rhsArg any) (any, error) {
	if isSQLNull(lhsArg) || isSQLNull(rhsArg) {
		return nil, nil
	}
	left, _, ok1 := typecastTimestamp(lhsArg)
	right, _, ok2 := typecastTimestamp(rhsArg)
	if !ok1 || !ok2 {
		return nil, nil
	}
	return int64(left.Sub(right) / time.Microsecond), nil
}

func formatSQLiteDatetimeResult(t time.Time, dateOnly bool) string {
	if dateOnly {
		return fmt.Sprintf("%04d-%02d-%02d", t.Year(), t.Month(), t.Day())
	}
	us := t.Nanosecond() / 1000
	if us == 0 {
		return t.Format("2006-01-02 15:04:05")
	}
	return fmt.Sprintf("%s.%06d", t.Format("2006-01-02 15:04:05"), us)
}

func formatPythonTimedelta(d time.Duration) string {
	us := int64(d / time.Microsecond)
	sign := ""
	if us < 0 {
		// Python str(timedelta(days=-1, seconds=...)) is "-N days, H:MM:SS" or "-1 day, ..."
		totalDays := int64(math.Floor(float64(us) / float64(24*time.Hour/time.Microsecond)))
		remUs := us - totalDays*int64(24*time.Hour/time.Microsecond)
		if totalDays == 0 {
			sign = "-"
			remUs = -remUs
		}
		return formatTimedeltaParts(sign, totalDays, remUs)
	}
	dayUs := int64(24 * time.Hour / time.Microsecond)
	days := us / dayUs
	remUs := us % dayUs
	return formatTimedeltaParts("", days, remUs)
}

func formatTimedeltaParts(sign string, days, remUs int64) string {
	hours := remUs / (3600 * 1_000_000)
	remUs %= 3600 * 1_000_000
	mins := remUs / (60 * 1_000_000)
	remUs %= 60 * 1_000_000
	secs := remUs / 1_000_000
	us := remUs % 1_000_000

	var timeStr string
	if us == 0 {
		timeStr = fmt.Sprintf("%d:%02d:%02d", hours, mins, secs)
	} else {
		timeStr = fmt.Sprintf("%d:%02d:%02d.%06d", hours, mins, secs, us)
	}
	if days == 0 {
		return sign + timeStr
	}
	dayWord := "days"
	if days == 1 || days == -1 {
		dayWord = "day"
	}
	return fmt.Sprintf("%d %s, %s", days, dayWord, timeStr)
}

func sqliteFormatDtDelta(connectorArg, lhsArg, rhsArg any) (any, error) {
	if isSQLNull(connectorArg) || isSQLNull(lhsArg) || isSQLNull(rhsArg) {
		return nil, nil
	}
	connector, ok := toString(connectorArg)
	if !ok {
		return nil, nil
	}
	connector = strings.TrimSpace(connector)

	switch connector {
	case "+", "-":
		lhsDur, lhsIsDur := lhsArg.(int64)
		rhsDur, rhsIsDur := rhsArg.(int64)

		if lhsIsDur && rhsIsDur {
			d1 := time.Duration(lhsDur) * time.Microsecond
			d2 := time.Duration(rhsDur) * time.Microsecond
			if connector == "-" {
				d2 = -d2
			}
			return formatPythonTimedelta(d1 + d2), nil
		}
		if !lhsIsDur && rhsIsDur {
			t, dateOnly, ok := typecastTimestamp(lhsArg)
			if !ok {
				return nil, nil
			}
			d := time.Duration(rhsDur) * time.Microsecond
			if connector == "-" {
				d = -d
			}
			return formatSQLiteDatetimeResult(t.Add(d), dateOnly), nil
		}
		if lhsIsDur && !rhsIsDur && connector == "+" {
			t, dateOnly, ok := typecastTimestamp(rhsArg)
			if !ok {
				return nil, nil
			}
			d := time.Duration(lhsDur) * time.Microsecond
			return formatSQLiteDatetimeResult(t.Add(d), dateOnly), nil
		}
		if !lhsIsDur && !rhsIsDur && connector == "-" {
			t1, _, ok1 := typecastTimestamp(lhsArg)
			t2, _, ok2 := typecastTimestamp(rhsArg)
			if !ok1 || !ok2 {
				return nil, nil
			}
			return formatPythonTimedelta(t1.Sub(t2)), nil
		}
		return nil, nil
	case "*":
		a, ok1, err := toFloat64(lhsArg)
		if err != nil || !ok1 {
			return nil, nil
		}
		b, ok2, err := toFloat64(rhsArg)
		if err != nil || !ok2 {
			return nil, nil
		}
		return a * b, nil
	case "/":
		a, ok1, err := toFloat64(lhsArg)
		if err != nil || !ok1 {
			return nil, nil
		}
		b, ok2, err := toFloat64(rhsArg)
		if err != nil || !ok2 || b == 0 {
			return nil, nil
		}
		return a / b, nil
	default:
		return nil, nil
	}
}
