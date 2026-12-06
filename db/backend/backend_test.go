package backend

import (
	"database/sql"
	"strings"
	"testing"
	"time"

	"github.com/go-django-orm/go-django-orm/db/types"
)

// Compile-time interface satisfaction checks.
var (
	_ Executor = (*sql.DB)(nil)
	_ Executor = (*sql.Conn)(nil)
	_ Executor = (*sql.Tx)(nil)
	_ Features = BaseFeatures{}
	_ Features = (*BaseFeatures)(nil)
)

func TestDefaultBaseFeatures(t *testing.T) {
	f := DefaultBaseFeatures()
	if !f.SupportsTransactions() {
		t.Error("SupportsTransactions() = false, want true")
	}
	if !f.UsesSavepoints() {
		t.Error("UsesSavepoints() = false, want true")
	}
	if !f.SupportsJSONField() {
		t.Error("SupportsJSONField() = false, want true")
	}
	if f.SupportsUpdateConflicts() {
		t.Error("SupportsUpdateConflicts() = true, want false by default")
	}
	if f.SupportsReturningOnUpdate() {
		t.Error("SupportsReturningOnUpdate() = true, want false by default")
	}
	if f.MaxQueryParams() != 0 {
		t.Errorf("MaxQueryParams() = %d, want 0", f.MaxQueryParams())
	}
}

func TestBaseOperationsHelpers(t *testing.T) {
	var ops BaseOperations

	if got := ops.FormatForLike(`100%_a\b`); got != `100\%\_a\\b` {
		t.Errorf("FormatForLike = %q", got)
	}
	if got := ops.LimitOffsetSQL(10, 20); got != "LIMIT 10 OFFSET 20" {
		t.Errorf("LimitOffsetSQL(10, 20) = %q", got)
	}
	if got := ops.LimitOffsetSQL(-1, 5); got != "OFFSET 5" {
		t.Errorf("LimitOffsetSQL(-1, 5) = %q", got)
	}
	if got := FormatLimitOffsetSQL(-1, 5, 1844674407370955161); got != "LIMIT 1844674407370955161 OFFSET 5" {
		t.Errorf("FormatLimitOffsetSQL with noLimit = %q", got)
	}
	if got := ops.ForUpdateSQL(true, false, []string{"auth_user"}, true); got != "FOR NO KEY UPDATE OF auth_user NOWAIT" {
		t.Errorf("ForUpdateSQL = %q", got)
	}
	if got := ops.ForUpdateSQL(false, true, nil, false); got != "FOR UPDATE SKIP LOCKED" {
		t.Errorf("ForUpdateSQL skipLocked = %q", got)
	}
	if ops.SavepointCreateSQL("s1") != "SAVEPOINT s1" ||
		ops.SavepointReleaseSQL("s1") != "RELEASE SAVEPOINT s1" ||
		ops.SavepointRollbackSQL("s1") != "ROLLBACK TO SAVEPOINT s1" {
		t.Error("Savepoint SQL mismatch")
	}
	if ops.CastSQL("col", "INTEGER") != "CAST(col AS INTEGER)" {
		t.Error("CastSQL mismatch")
	}

	short := "short_name"
	if got := ops.TruncateName(short, 63); got != short {
		t.Errorf("TruncateName short = %q", got)
	}
	long := strings.Repeat("a", 80)
	trunc := ops.TruncateName(long, 63)
	if len(trunc) != 63 {
		t.Errorf("len(TruncateName) = %d, want 63", len(trunc))
	}
	if trunc != ops.TruncateName(long, 63) {
		t.Error("TruncateName not deterministic")
	}
	nsLong := `my_schema"."` + long
	nsTrunc := ops.TruncateName(nsLong, 63)
	if !strings.HasPrefix(nsTrunc, `my_schema"."`) || len(strings.Split(nsTrunc, `"."`)[1]) != 63 {
		t.Errorf("TruncateName with namespace = %q", nsTrunc)
	}
}

func TestBaseOperationsAdaptValues(t *testing.T) {
	var ops BaseOperations

	if v, err := ops.AdaptDateValue(types.NewDate(2025, time.January, 2)); err != nil || v != "2025-01-02" {
		t.Errorf("AdaptDateValue = (%v, %v)", v, err)
	}
	if _, err := ops.AdaptDateValue(types.Date{}); err == nil {
		t.Error("AdaptDateValue(zero) should return error")
	}
	if v, err := ops.AdaptTimeValue(types.NewTime(9, 8, 7, 123)); err != nil || v != "09:08:07.000123" {
		t.Errorf("AdaptTimeValue = (%v, %v)", v, err)
	}
	if v, err := ops.AdaptDurationValue(types.DurationFromMicroseconds(4200)); err != nil || v != int64(4200) {
		t.Errorf("AdaptDurationValue = (%v, %v)", v, err)
	}
	dec, _ := types.ParseDecimal("12.3")
	if v, err := ops.AdaptDecimalValue(dec, 5, 2); err != nil || v != "12.30" {
		t.Errorf("AdaptDecimalValue = (%v, %v)", v, err)
	}
	u := types.NewUUID()
	if v, err := ops.AdaptUUIDValue(u); err != nil || v != u.String() {
		t.Errorf("AdaptUUIDValue = (%v, %v)", v, err)
	}
}
