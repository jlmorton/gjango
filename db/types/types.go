// Package types defines database-neutral value types, nullable wrappers, and
// query/schema enums shared across the backend SPI and ORM layers.
package types

import (
	"bytes"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// Null is a generic nullable wrapper implementing sql.Scanner, driver.Valuer,
// json.Marshaler, and json.Unmarshaler.
type Null[T any] struct {
	V     T
	Valid bool
}

// Some returns a valid Null[T] wrapping v.
func Some[T any](v T) Null[T] {
	return Null[T]{V: v, Valid: true}
}

// None returns a null (invalid) Null[T].
func None[T any]() Null[T] {
	return Null[T]{}
}

// Ptr returns a pointer to a copy of V if Valid is true, or nil otherwise.
func (n Null[T]) Ptr() *T {
	if !n.Valid {
		return nil
	}
	v := n.V
	return &v
}

// Or returns V if Valid is true, or fallback otherwise.
func (n Null[T]) Or(fallback T) T {
	if !n.Valid {
		return fallback
	}
	return n.V
}

// Scan implements sql.Scanner.
func (n *Null[T]) Scan(src any) error {
	if src == nil {
		var zero T
		n.V = zero
		n.Valid = false
		return nil
	}
	if scanner, ok := any(&n.V).(sql.Scanner); ok {
		if err := scanner.Scan(src); err != nil {
			n.Valid = false
			return err
		}
		n.Valid = true
		return nil
	}
	var sn sql.Null[T]
	if err := sn.Scan(src); err != nil {
		n.Valid = false
		return err
	}
	n.V = sn.V
	n.Valid = sn.Valid
	return nil
}

// Value implements driver.Valuer.
func (n Null[T]) Value() (driver.Value, error) {
	if !n.Valid {
		return nil, nil
	}
	if valuer, ok := any(n.V).(driver.Valuer); ok {
		return valuer.Value()
	}
	switch v := any(n.V).(type) {
	case int64:
		return v, nil
	case int:
		return int64(v), nil
	case int32:
		return int64(v), nil
	case int16:
		return int64(v), nil
	case int8:
		return int64(v), nil
	case uint:
		if uint64(v) > math.MaxInt64 {
			return nil, fmt.Errorf("types.Null.Value: uint %d overflows int64", v)
		}
		return int64(v), nil
	case uint64:
		if v > math.MaxInt64 {
			return nil, fmt.Errorf("types.Null.Value: uint64 %d overflows int64", v)
		}
		return int64(v), nil
	case uint32:
		return int64(v), nil
	case uint16:
		return int64(v), nil
	case uint8:
		return int64(v), nil
	case float64:
		return v, nil
	case float32:
		return float64(v), nil
	case bool:
		return v, nil
	case string:
		return v, nil
	case []byte:
		return v, nil
	case time.Time:
		return v, nil
	default:
		return driver.DefaultParameterConverter.ConvertValue(n.V)
	}
}

// MarshalJSON implements json.Marshaler.
func (n Null[T]) MarshalJSON() ([]byte, error) {
	if !n.Valid {
		return []byte("null"), nil
	}
	return json.Marshal(n.V)
}

// UnmarshalJSON implements json.Unmarshaler.
func (n *Null[T]) UnmarshalJSON(data []byte) error {
	if bytes.Equal(bytes.TrimSpace(data), []byte("null")) {
		var zero T
		n.V = zero
		n.Valid = false
		return nil
	}
	if err := json.Unmarshal(data, &n.V); err != nil {
		return err
	}
	n.Valid = true
	return nil
}

// OnDelete represents Django's ForeignKey on_delete behavior.
type OnDelete string

const (
	CASCADE     OnDelete = "CASCADE"
	PROTECT     OnDelete = "PROTECT"
	RESTRICT    OnDelete = "RESTRICT"
	SET_NULL    OnDelete = "SET_NULL"
	SET_DEFAULT OnDelete = "SET_DEFAULT"
	SET         OnDelete = "SET"
	DO_NOTHING  OnDelete = "DO_NOTHING"
)

// String returns the canonical OnDelete action name.
func (o OnDelete) String() string {
	return string(o)
}

// IsValid reports whether o is one of the defined OnDelete behaviors.
func (o OnDelete) IsValid() bool {
	switch o {
	case CASCADE, PROTECT, RESTRICT, SET_NULL, SET_DEFAULT, SET, DO_NOTHING:
		return true
	default:
		return false
	}
}

// Connector represents boolean expression node connectors in WHERE trees.
type Connector string

const (
	AND Connector = "AND"
	OR  Connector = "OR"
	XOR Connector = "XOR"
)

// String returns the SQL connector keyword.
func (c Connector) String() string {
	return string(c)
}

// JoinType represents SQL JOIN types matching Django's sql.constants.
type JoinType string

const (
	INNER  JoinType = "INNER JOIN"
	LOUTER JoinType = "LEFT OUTER JOIN"
)

// String returns the SQL JOIN clause keyword.
func (j JoinType) String() string {
	return string(j)
}

// Date represents a civil calendar date (YYYY-MM-DD) without time or timezone.
type Date struct {
	Year  int
	Month time.Month
	Day   int
}

// NewDate constructs a normalized Date value.
func NewDate(year int, month time.Month, day int) Date {
	t := time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
	return Date{Year: t.Year(), Month: t.Month(), Day: t.Day()}
}

// DateFromTime extracts the calendar Date from t in t's location.
func DateFromTime(t time.Time) Date {
	if t.IsZero() {
		return Date{}
	}
	y, m, d := t.Date()
	return Date{Year: y, Month: m, Day: d}
}

// ParseDate parses a civil date in YYYY-MM-DD format.
func ParseDate(s string) (Date, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return Date{}, errors.New("types.ParseDate: empty date string")
	}
	if len(s) > 10 && (s[10] == 'T' || s[10] == ' ') {
		// Accept ISO datetime prefix when scanning database strings.
		if t, err := parseFlexibleTime(s); err == nil {
			return DateFromTime(t), nil
		}
		s = s[:10]
	}
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		return Date{}, fmt.Errorf("types.ParseDate: %w", err)
	}
	return DateFromTime(t), nil
}

// IsZero reports whether d is the zero Date.
func (d Date) IsZero() bool {
	return d.Year == 0 && d.Month == 0 && d.Day == 0
}

// Time returns d as a midnight UTC time.Time (or zero time.Time if d.IsZero()).
func (d Date) Time() time.Time {
	if d.IsZero() {
		return time.Time{}
	}
	return time.Date(d.Year, d.Month, d.Day, 0, 0, 0, 0, time.UTC)
}

// String formats d as YYYY-MM-DD (or "" if zero).
func (d Date) String() string {
	if d.IsZero() {
		return ""
	}
	return fmt.Sprintf("%04d-%02d-%02d", d.Year, d.Month, d.Day)
}

// Compare returns -1 if d < other, 0 if equal, or +1 if d > other.
func (d Date) Compare(other Date) int {
	if d.Year != other.Year {
		if d.Year < other.Year {
			return -1
		}
		return 1
	}
	if d.Month != other.Month {
		if d.Month < other.Month {
			return -1
		}
		return 1
	}
	if d.Day != other.Day {
		if d.Day < other.Day {
			return -1
		}
		return 1
	}
	return 0
}

// Scan implements sql.Scanner for Date.
func (d *Date) Scan(src any) error {
	if src == nil {
		return errors.New("types.Date.Scan: cannot scan nil into Date (use Null[Date])")
	}
	switch v := src.(type) {
	case time.Time:
		*d = DateFromTime(v)
		return nil
	case string:
		parsed, err := ParseDate(v)
		if err != nil {
			return err
		}
		*d = parsed
		return nil
	case []byte:
		parsed, err := ParseDate(string(v))
		if err != nil {
			return err
		}
		*d = parsed
		return nil
	default:
		return fmt.Errorf("types.Date.Scan: unsupported type %T", src)
	}
}

// Value implements driver.Valuer for Date.
func (d Date) Value() (driver.Value, error) {
	if d.IsZero() {
		return "", nil
	}
	return d.String(), nil
}

// MarshalText implements encoding.TextMarshaler.
func (d Date) MarshalText() ([]byte, error) {
	return []byte(d.String()), nil
}

// UnmarshalText implements encoding.TextUnmarshaler.
func (d *Date) UnmarshalText(text []byte) error {
	if len(bytes.TrimSpace(text)) == 0 {
		*d = Date{}
		return nil
	}
	parsed, err := ParseDate(string(text))
	if err != nil {
		return err
	}
	*d = parsed
	return nil
}

// MarshalJSON implements json.Marshaler.
func (d Date) MarshalJSON() ([]byte, error) {
	if d.IsZero() {
		return []byte("null"), nil
	}
	return json.Marshal(d.String())
}

// UnmarshalJSON implements json.Unmarshaler.
func (d *Date) UnmarshalJSON(data []byte) error {
	if bytes.Equal(bytes.TrimSpace(data), []byte("null")) {
		*d = Date{}
		return nil
	}
	var s string
	if err := json.Unmarshal(data, &s); err != nil {
		return err
	}
	if s == "" {
		*d = Date{}
		return nil
	}
	parsed, err := ParseDate(s)
	if err != nil {
		return err
	}
	*d = parsed
	return nil
}

// NaiveLocation marks a Go time.Time as explicitly timezone-naive (matching Python tzinfo=None).
var NaiveLocation = time.FixedZone("NAIVE", 0)

// NewNaiveDateTime constructs a timezone-naive time.Time value with microsecond precision.
func NewNaiveDateTime(year int, month time.Month, day, hour, minute, second, microsecond int) time.Time {
	return time.Date(year, month, day, hour, minute, second, microsecond*1000, NaiveLocation)
}

// IsNaiveDateTime reports whether t uses NaiveLocation (i.e. explicitly timezone-naive).
func IsNaiveDateTime(t time.Time) bool {
	return !t.IsZero() && t.Location() == NaiveLocation
}

// Time represents a time-of-day with microsecond precision (00:00:00.000000 to 23:59:59.999999).
type Time struct {
	Hour        int
	Minute      int
	Second      int
	Microsecond int
}

// NewTime constructs a normalized Time value.
func NewTime(hour, minute, second, microsecond int) Time {
	t := time.Date(2000, 1, 1, hour, minute, second, microsecond*1000, time.UTC)
	return TimeFromTime(t)
}

// TimeFromTime extracts the time-of-day with microsecond precision from t.
func TimeFromTime(t time.Time) Time {
	return Time{
		Hour:        t.Hour(),
		Minute:      t.Minute(),
		Second:      t.Second(),
		Microsecond: t.Nanosecond() / 1000,
	}
}

// ParseTime parses a time-of-day string (HH:MM:SS[.ffffff] or HH:MM) or
// extracts the time component from an ISO datetime string.
func ParseTime(s string) (Time, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return Time{}, errors.New("types.ParseTime: empty time string")
	}
	if len(s) > 10 && (s[10] == 'T' || s[10] == ' ') {
		if t, err := parseFlexibleTime(s); err == nil {
			return TimeFromTime(t), nil
		}
	}
	for _, layout := range []string{"15:04:05.999999999", "15:04:05", "15:04"} {
		if t, err := time.Parse(layout, s); err == nil {
			return TimeFromTime(t), nil
		}
	}
	return Time{}, fmt.Errorf("types.ParseTime: invalid time %q", s)
}

// String formats Time as HH:MM:SS or HH:MM:SS.ffffff when Microsecond != 0.
func (t Time) String() string {
	if t.Microsecond == 0 {
		return fmt.Sprintf("%02d:%02d:%02d", t.Hour, t.Minute, t.Second)
	}
	return fmt.Sprintf("%02d:%02d:%02d.%06d", t.Hour, t.Minute, t.Second, t.Microsecond)
}

// DurationSinceMidnight returns the elapsed time since 00:00:00.
func (t Time) DurationSinceMidnight() time.Duration {
	return time.Duration(t.Hour)*time.Hour +
		time.Duration(t.Minute)*time.Minute +
		time.Duration(t.Second)*time.Second +
		time.Duration(t.Microsecond)*time.Microsecond
}

// Compare returns -1 if t < other, 0 if equal, or +1 if t > other.
func (t Time) Compare(other Time) int {
	a := t.DurationSinceMidnight()
	b := other.DurationSinceMidnight()
	if a < b {
		return -1
	}
	if a > b {
		return 1
	}
	return 0
}

// Scan implements sql.Scanner for Time.
func (t *Time) Scan(src any) error {
	if src == nil {
		return errors.New("types.Time.Scan: cannot scan nil into Time (use Null[Time])")
	}
	switch v := src.(type) {
	case time.Time:
		*t = TimeFromTime(v)
		return nil
	case string:
		parsed, err := ParseTime(v)
		if err != nil {
			return err
		}
		*t = parsed
		return nil
	case []byte:
		parsed, err := ParseTime(string(v))
		if err != nil {
			return err
		}
		*t = parsed
		return nil
	default:
		return fmt.Errorf("types.Time.Scan: unsupported type %T", src)
	}
}

// Value implements driver.Valuer for Time.
func (t Time) Value() (driver.Value, error) {
	return t.String(), nil
}

// MarshalText implements encoding.TextMarshaler.
func (t Time) MarshalText() ([]byte, error) {
	return []byte(t.String()), nil
}

// UnmarshalText implements encoding.TextUnmarshaler.
func (t *Time) UnmarshalText(text []byte) error {
	parsed, err := ParseTime(string(text))
	if err != nil {
		return err
	}
	*t = parsed
	return nil
}

// MarshalJSON implements json.Marshaler.
func (t Time) MarshalJSON() ([]byte, error) {
	return json.Marshal(t.String())
}

// UnmarshalJSON implements json.Unmarshaler.
func (t *Time) UnmarshalJSON(data []byte) error {
	var s string
	if err := json.Unmarshal(data, &s); err != nil {
		return err
	}
	parsed, err := ParseTime(s)
	if err != nil {
		return err
	}
	*t = parsed
	return nil
}

// Duration wraps time.Duration for microsecond-precision database storage
// (matching Django's DurationField integer microsecond storage on SQLite/MySQL).
type Duration time.Duration

// DurationFromMicroseconds constructs a Duration from a microsecond count.
func DurationFromMicroseconds(us int64) Duration {
	return Duration(time.Duration(us) * time.Microsecond)
}

// Std returns the underlying time.Duration.
func (d Duration) Std() time.Duration {
	return time.Duration(d)
}

// Microseconds returns the duration truncated to microseconds.
func (d Duration) Microseconds() int64 {
	return int64(time.Duration(d) / time.Microsecond)
}

// String returns the standard Go duration string.
func (d Duration) String() string {
	return time.Duration(d).String()
}

// Value implements driver.Valuer, returning integer microseconds.
func (d Duration) Value() (driver.Value, error) {
	return d.Microseconds(), nil
}

// Scan implements sql.Scanner for Duration, accepting integer microseconds,
// Go duration strings, and SQL interval strings (e.g. "01:02:03.000004").
func (d *Duration) Scan(src any) error {
	if src == nil {
		return errors.New("types.Duration.Scan: cannot scan nil into Duration (use Null[Duration])")
	}
	switch v := src.(type) {
	case int64:
		*d = DurationFromMicroseconds(v)
		return nil
	case int:
		*d = DurationFromMicroseconds(int64(v))
		return nil
	case int32:
		*d = DurationFromMicroseconds(int64(v))
		return nil
	case uint64:
		if v > math.MaxInt64 {
			return fmt.Errorf("types.Duration.Scan: uint64 %d overflows int64", v)
		}
		*d = DurationFromMicroseconds(int64(v))
		return nil
	case float64:
		*d = DurationFromMicroseconds(int64(v))
		return nil
	case Duration:
		*d = v
		return nil
	case time.Duration:
		*d = Duration(v)
		return nil
	case string:
		parsed, err := parseDurationString(v)
		if err != nil {
			return err
		}
		*d = parsed
		return nil
	case []byte:
		parsed, err := parseDurationString(string(v))
		if err != nil {
			return err
		}
		*d = parsed
		return nil
	default:
		return fmt.Errorf("types.Duration.Scan: unsupported type %T", src)
	}
}

// MarshalJSON implements json.Marshaler.
func (d Duration) MarshalJSON() ([]byte, error) {
	return json.Marshal(d.String())
}

// UnmarshalJSON implements json.Unmarshaler, accepting a duration string or integer nanoseconds.
func (d *Duration) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) > 0 && trimmed[0] == '"' {
		var s string
		if err := json.Unmarshal(trimmed, &s); err != nil {
			return err
		}
		parsed, err := parseDurationString(s)
		if err != nil {
			return err
		}
		*d = parsed
		return nil
	}
	var ns int64
	if err := json.Unmarshal(trimmed, &ns); err != nil {
		return err
	}
	*d = Duration(time.Duration(ns))
	return nil
}

func parseDurationString(s string) (Duration, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, errors.New("types.Duration: empty string")
	}
	if us, err := strconv.ParseInt(s, 10, 64); err == nil {
		return DurationFromMicroseconds(us), nil
	}
	if td, err := time.ParseDuration(s); err == nil {
		return Duration(td), nil
	}
	if td, ok := parseSQLInterval(s); ok {
		return Duration(td), nil
	}
	return 0, fmt.Errorf("types.Duration: invalid duration %q", s)
}

// parseSQLInterval parses SQL interval formats like "[+-][N day[s] ]HH:MM:SS[.ffffff]".
func parseSQLInterval(s string) (time.Duration, bool) {
	sign := time.Duration(1)
	if strings.HasPrefix(s, "-") {
		sign = -1
		s = strings.TrimSpace(s[1:])
	} else if strings.HasPrefix(s, "+") {
		s = strings.TrimSpace(s[1:])
	}

	var days int64
	if idx := strings.Index(s, "day"); idx >= 0 {
		dayPart := strings.TrimSpace(s[:idx])
		d, err := strconv.ParseInt(dayPart, 10, 64)
		if err != nil {
			return 0, false
		}
		days = d
		rest := strings.TrimSpace(s[idx+3:])
		rest = strings.TrimPrefix(rest, "s")
		s = strings.TrimSpace(rest)
		if s == "" {
			return sign * time.Duration(days) * 24 * time.Hour, true
		}
	} else if sp := strings.IndexByte(s, ' '); sp >= 0 {
		dayPart := strings.TrimSpace(s[:sp])
		d, err := strconv.ParseInt(dayPart, 10, 64)
		if err != nil {
			return 0, false
		}
		days = d
		s = strings.TrimSpace(s[sp+1:])
	}

	parts := strings.Split(s, ":")
	if len(parts) != 3 {
		return 0, false
	}
	hours, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		return 0, false
	}
	mins, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil {
		return 0, false
	}
	secStr := parts[2]
	var secs, usecs int64
	if dot := strings.IndexByte(secStr, '.'); dot >= 0 {
		secs, err = strconv.ParseInt(secStr[:dot], 10, 64)
		if err != nil {
			return 0, false
		}
		frac := secStr[dot+1:]
		if len(frac) > 6 {
			frac = frac[:6]
		}
		for len(frac) < 6 {
			frac += "0"
		}
		usecs, err = strconv.ParseInt(frac, 10, 64)
		if err != nil {
			return 0, false
		}
	} else {
		secs, err = strconv.ParseInt(secStr, 10, 64)
		if err != nil {
			return 0, false
		}
	}

	total := time.Duration(days)*24*time.Hour +
		time.Duration(hours)*time.Hour +
		time.Duration(mins)*time.Minute +
		time.Duration(secs)*time.Second +
		time.Duration(usecs)*time.Microsecond
	return sign * total, true
}

func parseFlexibleTime(s string) (time.Time, error) {
	layouts := []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02 15:04:05.999999999-07:00",
		"2006-01-02 15:04:05.999999999Z07:00",
		"2006-01-02 15:04:05.999999999",
		"2006-01-02 15:04:05",
		"2006-01-02T15:04:05.999999999",
		"2006-01-02T15:04:05",
	}
	for _, layout := range layouts {
		if t, err := time.Parse(layout, s); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("cannot parse timestamp %q", s)
}

// Decimal re-exports shopspring/decimal.Decimal for database-neutral fixed-point decimals.
type Decimal = decimal.Decimal

// NullDecimal is a nullable Decimal wrapper.
type NullDecimal = Null[Decimal]

// FormatDurationDjango formats d in Django's "[DD] HH:MM:SS[.ffffff]" duration serialization format.
func FormatDurationDjango(d Duration) string {
	td := d.Std()
	prefix := ""
	if td < 0 {
		prefix = "-"
		td = -td
	}
	usTotal := td / time.Microsecond
	us := usTotal % 1_000_000
	secsTotal := usTotal / 1_000_000
	secs := secsTotal % 60
	minsTotal := secsTotal / 60
	mins := minsTotal % 60
	hoursTotal := minsTotal / 60
	hours := hoursTotal % 24
	days := hoursTotal / 24
	core := fmt.Sprintf("%02d:%02d:%02d", hours, mins, secs)
	if days > 0 {
		core = fmt.Sprintf("%d %s", days, core)
	}
	if us > 0 {
		core = fmt.Sprintf("%s.%06d", core, us)
	}
	return prefix + core
}

// ParseDecimal parses a decimal string.
func ParseDecimal(s string) (Decimal, error) {
	return decimal.NewFromString(s)
}

// NewDecimalFromInt constructs a Decimal equal to value * 10^exp.
func NewDecimalFromInt(value int64, exp int32) Decimal {
	return decimal.New(value, exp)
}

// FormatDecimal formats d with a fixed number of decimal places.
func FormatDecimal(d Decimal, decimalPlaces int32) string {
	return d.StringFixed(decimalPlaces)
}

// UUID re-exports google/uuid.UUID for database-neutral UUID values.
type UUID = uuid.UUID

// NullUUID is a nullable UUID wrapper.
type NullUUID = Null[UUID]

// NewUUID generates a random v4 UUID.
func NewUUID() UUID {
	return uuid.New()
}

// ParseUUID parses a UUID string (standard hyphenated or 32-char hex).
func ParseUUID(s string) (UUID, error) {
	return uuid.Parse(s)
}

// ParseUUIDFlexible parses a UUID string accepting hyphens at arbitrary positions as long as 32 hex digits remain.
func ParseUUIDFlexible(s string) (UUID, error) {
	if u, err := uuid.Parse(s); err == nil {
		return u, nil
	}
	stripped := strings.ReplaceAll(s, "-", "")
	if len(stripped) == 32 {
		if u, err := uuid.Parse(stripped); err == nil {
			return u, nil
		}
	}
	return UUID{}, fmt.Errorf("“%s” is not a valid UUID.", s)
}

// UUIDCompact returns the 32-character lowercase hexadecimal form without hyphens
// used by Django on backends without native UUID columns (SQLite, MySQL).
func UUIDCompact(u UUID) string {
	return strings.ReplaceAll(u.String(), "-", "")
}
