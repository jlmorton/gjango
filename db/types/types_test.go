package types

import (
	"encoding/json"
	"testing"
	"time"
)

func TestNullBasicTypes(t *testing.T) {
	n := Some(42)
	if !n.Valid || n.V != 42 {
		t.Fatalf("Some(42) = %+v", n)
	}
	if p := n.Ptr(); p == nil || *p != 42 {
		t.Fatalf("Ptr() = %v", p)
	}
	if n.Or(99) != 42 {
		t.Fatalf("Or(99) = %d", n.Or(99))
	}

	none := None[int]()
	if none.Valid || none.Ptr() != nil || none.Or(99) != 99 {
		t.Fatalf("None() failed: %+v", none)
	}
	v, err := none.Value()
	if err != nil || v != nil {
		t.Fatalf("None.Value() = (%v, %v), want (nil, nil)", v, err)
	}

	v, err = n.Value()
	if err != nil || v != int64(42) {
		t.Fatalf("Some(42).Value() = (%v, %v), want (int64(42), nil)", v, err)
	}

	var scanned Null[string]
	if err := scanned.Scan("hello"); err != nil || !scanned.Valid || scanned.V != "hello" {
		t.Fatalf("Scan(hello) = (%+v, %v)", scanned, err)
	}
	if err := scanned.Scan(nil); err != nil || scanned.Valid || scanned.V != "" {
		t.Fatalf("Scan(nil) = (%+v, %v)", scanned, err)
	}

	// Numeric conversions in Value()
	if val, err := Some(float32(2.5)).Value(); err != nil || val != float64(2.5) {
		t.Fatalf("Null[float32].Value() = (%v, %v)", val, err)
	}
	if val, err := Some(uint(7)).Value(); err != nil || val != int64(7) {
		t.Fatalf("Null[uint].Value() = (%v, %v)", val, err)
	}
}

func TestNullJSON(t *testing.T) {
	type payload struct {
		Count Null[int]    `json:"count"`
		Name  Null[string] `json:"name"`
	}
	in := payload{Count: Some(5), Name: None[string]()}
	raw, err := json.Marshal(in)
	if err != nil {
		t.Fatalf("Marshal failed: %v", err)
	}
	if string(raw) != `{"count":5,"name":null}` {
		t.Fatalf("Marshal = %s", raw)
	}

	var out payload
	if err := json.Unmarshal([]byte(`{"count":null,"name":"django"}`), &out); err != nil {
		t.Fatalf("Unmarshal failed: %v", err)
	}
	if out.Count.Valid || !out.Name.Valid || out.Name.V != "django" {
		t.Fatalf("Unmarshal = %+v", out)
	}
}

func TestEnums(t *testing.T) {
	onDeletes := []OnDelete{CASCADE, PROTECT, RESTRICT, SET_NULL, SET_DEFAULT, SET, DO_NOTHING}
	for _, od := range onDeletes {
		if !od.IsValid() || od.String() == "" {
			t.Errorf("OnDelete %q invalid", od)
		}
	}
	if OnDelete("UNKNOWN").IsValid() {
		t.Error("UNKNOWN should not be valid OnDelete")
	}

	if AND.String() != "AND" || OR.String() != "OR" || XOR.String() != "XOR" {
		t.Error("Connector String() mismatch")
	}
	if INNER.String() != "INNER JOIN" || LOUTER.String() != "LEFT OUTER JOIN" {
		t.Error("JoinType String() mismatch")
	}
}

func TestDate(t *testing.T) {
	d := NewDate(2025, time.March, 9)
	if d.String() != "2025-03-09" {
		t.Fatalf("Date.String() = %q", d.String())
	}
	if d.Time() != time.Date(2025, 3, 9, 0, 0, 0, 0, time.UTC) {
		t.Fatalf("Date.Time() = %v", d.Time())
	}

	if d.Compare(NewDate(2025, time.March, 10)) >= 0 {
		t.Error("Compare failed")
	}

	var scanned Date
	if err := scanned.Scan([]byte("2025-03-09")); err != nil || scanned != d {
		t.Fatalf("Date.Scan([]byte) = (%+v, %v)", scanned, err)
	}
	if err := scanned.Scan("2025-03-09 12:34:56"); err != nil || scanned != d {
		t.Fatalf("Date.Scan(datetime string) = (%+v, %v)", scanned, err)
	}
	if err := scanned.Scan(time.Date(2025, 3, 9, 14, 0, 0, 0, time.UTC)); err != nil || scanned != d {
		t.Fatalf("Date.Scan(time.Time) = (%+v, %v)", scanned, err)
	}
	if err := scanned.Scan(nil); err == nil {
		t.Error("Date.Scan(nil) should return error")
	}

	var nd Null[Date]
	if err := nd.Scan("2025-03-09"); err != nil || !nd.Valid || nd.V != d {
		t.Fatalf("Null[Date].Scan = (%+v, %v)", nd, err)
	}
	if val, err := nd.Value(); err != nil || val != "2025-03-09" {
		t.Fatalf("Null[Date].Value = (%v, %v)", val, err)
	}
	if err := nd.Scan(nil); err != nil || nd.Valid {
		t.Fatalf("Null[Date].Scan(nil) = (%+v, %v)", nd, err)
	}

	raw, err := json.Marshal(d)
	if err != nil || string(raw) != `"2025-03-09"` {
		t.Fatalf("Date JSON marshal = (%s, %v)", raw, err)
	}
	var decoded Date
	if err := json.Unmarshal(raw, &decoded); err != nil || decoded != d {
		t.Fatalf("Date JSON unmarshal = (%+v, %v)", decoded, err)
	}
}

func TestTime(t *testing.T) {
	tm := NewTime(14, 5, 9, 123456)
	if tm.String() != "14:05:09.123456" {
		t.Fatalf("Time.String() = %q", tm.String())
	}
	if NewTime(8, 30, 0, 0).String() != "08:30:00" {
		t.Fatalf("Time without usec = %q", NewTime(8, 30, 0, 0).String())
	}

	var scanned Time
	if err := scanned.Scan("14:05:09.123456"); err != nil || scanned != tm {
		t.Fatalf("Time.Scan = (%+v, %v)", scanned, err)
	}
	if err := scanned.Scan([]byte("2025-03-09T14:05:09.123456Z")); err != nil || scanned != tm {
		t.Fatalf("Time.Scan RFC3339 = (%+v, %v)", scanned, err)
	}
	if err := scanned.Scan(time.Date(2025, 1, 1, 14, 5, 9, 123456789, time.UTC)); err != nil || scanned != tm {
		t.Fatalf("Time.Scan time.Time = (%+v, %v)", scanned, err)
	}

	val, err := tm.Value()
	if err != nil || val != "14:05:09.123456" {
		t.Fatalf("Time.Value = (%v, %v)", val, err)
	}

	raw, err := json.Marshal(tm)
	if err != nil || string(raw) != `"14:05:09.123456"` {
		t.Fatalf("Time JSON = (%s, %v)", raw, err)
	}
	var decoded Time
	if err := json.Unmarshal(raw, &decoded); err != nil || decoded != tm {
		t.Fatalf("Time JSON unmarshal = (%+v, %v)", decoded, err)
	}
}

func TestDuration(t *testing.T) {
	d := Duration(2*time.Hour + 3*time.Minute + 4*time.Second + 500*time.Microsecond)
	if d.Microseconds() != 7384000500 {
		t.Fatalf("Microseconds() = %d", d.Microseconds())
	}
	val, err := d.Value()
	if err != nil || val != int64(7384000500) {
		t.Fatalf("Duration.Value() = (%v, %v)", val, err)
	}

	for _, src := range []any{
		int64(7384000500),
		"7384000500",
		"2h3m4.0005s",
		[]byte("02:03:04.000500"),
	} {
		var got Duration
		if err := got.Scan(src); err != nil || got != d {
			t.Errorf("Duration.Scan(%v) = (%v, %v), want %v", src, got, err, d)
		}
	}

	var pgInterval Duration
	if err := pgInterval.Scan("-1 day 02:03:04.000005"); err != nil {
		t.Fatalf("Scan SQL interval failed: %v", err)
	}
	wantPG := -Duration(24*time.Hour + 2*time.Hour + 3*time.Minute + 4*time.Second + 5*time.Microsecond)
	if pgInterval != wantPG {
		t.Fatalf("pgInterval = %v, want %v", pgInterval, wantPG)
	}

	var nd Null[Duration]
	if err := nd.Scan(int64(1500)); err != nil || !nd.Valid || nd.V != DurationFromMicroseconds(1500) {
		t.Fatalf("Null[Duration].Scan = (%+v, %v)", nd, err)
	}
	raw, err := json.Marshal(d)
	if err != nil {
		t.Fatalf("Duration JSON marshal: %v", err)
	}
	var decoded Duration
	if err := json.Unmarshal(raw, &decoded); err != nil || decoded != d {
		t.Fatalf("Duration JSON unmarshal = (%v, %v)", decoded, err)
	}
}

func TestDecimalAndUUIDHelpers(t *testing.T) {
	dec, err := ParseDecimal("123.45")
	if err != nil || FormatDecimal(dec, 2) != "123.45" {
		t.Fatalf("Decimal = (%v, %v)", dec, err)
	}
	var nd NullDecimal
	if err := nd.Scan("99.95"); err != nil || !nd.Valid || nd.V.String() != "99.95" {
		t.Fatalf("NullDecimal.Scan = (%+v, %v)", nd, err)
	}
	if dv, err := nd.Value(); err != nil || dv != "99.95" {
		t.Fatalf("NullDecimal.Value = (%v, %v)", dv, err)
	}
	if err := nd.Scan(nil); err != nil || nd.Valid {
		t.Fatalf("NullDecimal.Scan(nil) = (%+v, %v)", nd, err)
	}

	u := NewUUID()
	compact := UUIDCompact(u)
	if len(compact) != 32 {
		t.Fatalf("UUIDCompact len = %d (%q)", len(compact), compact)
	}
	parsed, err := ParseUUID(compact)
	if err != nil || parsed != u {
		t.Fatalf("ParseUUID(compact) = (%v, %v)", parsed, err)
	}

	var nu NullUUID
	if err := nu.Scan(compact); err != nil || !nu.Valid || nu.V != u {
		t.Fatalf("NullUUID.Scan(compact) = (%+v, %v)", nu, err)
	}
	if uv, err := nu.Value(); err != nil || uv != u.String() {
		t.Fatalf("NullUUID.Value() = (%v, %v)", uv, err)
	}
}
