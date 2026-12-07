package backends

import (
	"errors"
	"strings"
	"testing"

	"github.com/jlmorton/gjango/db/backend"
	"github.com/jlmorton/gjango/db/dberr"
	"github.com/jlmorton/gjango/db/types"
	"github.com/jlmorton/gjango/ormtest"
)

func TestUtilsTests(t *testing.T) {
	// TestUtils (4)
	t.Run("TestUtils/test_truncate_name", func(t *testing.T) {
		assertEq(t, "some_table", backend.TruncateNameHashLen("some_table", 10, 4))
		assertEq(t, "some_la38a", backend.TruncateNameHashLen("some_long_table", 10, 4))
		assertEq(t, "some_loa38", backend.TruncateNameHashLen("some_long_table", 10, 3))
		assertEq(t, "some_long_table", backend.TruncateNameHashLen("some_long_table", 0, 4))
		assertEq(t, `username"."some_table`, backend.TruncateNameHashLen(`username"."some_table`, 10, 4))
		assertEq(t, `username"."some_la38a`, backend.TruncateNameHashLen(`username"."some_long_table`, 10, 4))
		assertEq(t, `username"."some_loa38`, backend.TruncateNameHashLen(`username"."some_long_table`, 10, 3))
	})

	t.Run("TestUtils/test_split_identifier", func(t *testing.T) {
		ns, name := backend.SplitIdentifier("some_table")
		assertEq(t, "", ns)
		assertEq(t, "some_table", name)

		ns, name = backend.SplitIdentifier(`"some_table"`)
		assertEq(t, "", ns)
		assertEq(t, "some_table", name)

		ns, name = backend.SplitIdentifier(`namespace"."some_table`)
		assertEq(t, "namespace", ns)
		assertEq(t, "some_table", name)

		ns, name = backend.SplitIdentifier(`"namespace"."some_table"`)
		assertEq(t, "namespace", ns)
		assertEq(t, "some_table", name)
	})

	t.Run("TestUtils/test_format_number", func(t *testing.T) {
		intPtr := func(v int) *int { return &v }
		equal := func(val string, maxD, places *int, want string) {
			t.Helper()
			d, err := types.ParseDecimal(val)
			ormtest.AssertNoError(t, err)
			got, ok, err := backend.FormatNumber(&d, maxD, places)
			ormtest.AssertNoError(t, err)
			if !ok {
				t.Fatalf("expected non-empty result")
			}
			assertEq(t, want, got)
		}

		equal("0", intPtr(12), intPtr(3), "0.000")
		equal("0", intPtr(12), intPtr(8), "0.00000000")
		equal("1", intPtr(12), intPtr(9), "1.000000000")
		equal("0.00000000", intPtr(12), intPtr(8), "0.00000000")
		equal("0.000000004", intPtr(12), intPtr(8), "0.00000000")
		equal("0.000000008", intPtr(12), intPtr(8), "0.00000001")
		equal("0.000000000000000000999", intPtr(10), intPtr(8), "0.00000000")
		equal("0.1234567890", intPtr(12), intPtr(10), "0.1234567890")
		equal("0.1234567890", intPtr(12), intPtr(9), "0.123456789")
		equal("0.1234567890", intPtr(12), intPtr(8), "0.12345679")
		equal("0.1234567890", intPtr(12), intPtr(5), "0.12346")
		equal("0.1234567890", intPtr(12), intPtr(3), "0.123")
		equal("0.1234567890", intPtr(12), intPtr(1), "0.1")
		equal("0.1234567890", intPtr(12), intPtr(0), "0")
		equal("0.1234567890", nil, intPtr(0), "0")
		equal("1234567890.1234567890", nil, intPtr(0), "1234567890")
		equal("1234567890.1234567890", nil, intPtr(2), "1234567890.12")
		equal("0.1234", intPtr(5), nil, "0.1234")
		equal("123.12", intPtr(5), nil, "123.12")

		for _, val := range []string{"0.1234567890", "1234567890.1234"} {
			d, err := types.ParseDecimal(val)
			ormtest.AssertNoError(t, err)
			_, _, err = backend.FormatNumber(&d, intPtr(5), nil)
			if !errors.Is(err, backend.ErrRounded) {
				t.Fatalf("expected ErrRounded for %s, got %v", val, err)
			}
		}
	})

	t.Run("TestUtils/test_split_tzname_delta", func(t *testing.T) {
		cases := []struct {
			tz         string
			name, s, o string
		}{
			{"Asia/Ust+Nera", "Asia/Ust+Nera", "", ""},
			{"Asia/Ust-Nera", "Asia/Ust-Nera", "", ""},
			{"Asia/Ust+Nera-02:00", "Asia/Ust+Nera", "-", "02:00"},
			{"Asia/Ust-Nera+05:00", "Asia/Ust-Nera", "+", "05:00"},
			{"America/Coral_Harbour-01:00", "America/Coral_Harbour", "-", "01:00"},
			{"America/Coral_Harbour+02:30", "America/Coral_Harbour", "+", "02:30"},
			{"UTC+15:00", "UTC", "+", "15:00"},
			{"UTC-04:43", "UTC", "-", "04:43"},
			{"UTC", "UTC", "", ""},
			{"UTC+1", "UTC+1", "", ""},
		}
		for _, tc := range cases {
			name, sign, offset := backend.SplitTznameDelta(tc.tz)
			if name != tc.name || sign != tc.s || offset != tc.o {
				t.Fatalf("SplitTznameDelta(%q) = (%q, %q, %q), want (%q, %q, %q)", tc.tz, name, sign, offset, tc.name, tc.s, tc.o)
			}
		}
	})

	dropProcedure := func(t *testing.T, ttc *ormtest.TransactionTestCase, paramTypes ...string) {
		t.Helper()
		qName := ttc.DB().Operations().QuoteName("test_procedure")
		var stmt string
		if ttc.DB().Backend().Vendor() == "postgresql" {
			stmt = "DROP FUNCTION " + qName + "(" + strings.Join(paramTypes, ",") + ")"
		} else {
			stmt = "DROP PROCEDURE " + qName
		}
		_, err := ttc.DB().ExecContext(ttc.Ctx(), stmt)
		ormtest.AssertNoError(t, err)
	}

	// CursorWrapperTests (4)
	_, suite := newBackendsSuite(t)
	suite.RunTransactionTestCase("CursorWrapperTests/test_callproc_without_params", func(t *testing.T, ttc *ormtest.TransactionTestCase) {
		feat := ttc.DB().Features()
		sqlStmt := ""
		if p, ok := feat.(interface{ CreateTestProcedureWithoutParamsSQL() string }); ok {
			sqlStmt = p.CreateTestProcedureWithoutParamsSQL()
		}
		if sqlStmt == "" {
			t.Skip("backend does not define create_test_procedure_without_params_sql")
		}
		c, err := ttc.DB().Cursor(ttc.Ctx())
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, c.Execute(ttc.Ctx(), sqlStmt))
		_ = c.Close()

		c2, err := ttc.DB().Cursor(ttc.Ctx())
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, c2.CallProc(ttc.Ctx(), "test_procedure", nil, nil))
		_ = c2.Close()
		dropProcedure(t, ttc)
	})

	suite.RunTransactionTestCase("CursorWrapperTests/test_callproc_with_int_params", func(t *testing.T, ttc *ormtest.TransactionTestCase) {
		feat := ttc.DB().Features()
		sqlStmt := ""
		if p, ok := feat.(interface{ CreateTestProcedureWithIntParamSQL() string }); ok {
			sqlStmt = p.CreateTestProcedureWithIntParamSQL()
		}
		if sqlStmt == "" {
			t.Skip("backend does not define create_test_procedure_with_int_param_sql")
		}
		c, err := ttc.DB().Cursor(ttc.Ctx())
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, c.Execute(ttc.Ctx(), sqlStmt))
		_ = c.Close()

		c2, err := ttc.DB().Cursor(ttc.Ctx())
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, c2.CallProc(ttc.Ctx(), "test_procedure", []any{1}, nil))
		_ = c2.Close()
		dropProcedure(t, ttc, "INTEGER")
	})

	suite.RunTransactionTestCase("CursorWrapperTests/test_callproc_kparams", func(t *testing.T, ttc *ormtest.TransactionTestCase) {
		feat := ttc.DB().Features()
		sqlStmt := ""
		if p, ok := feat.(interface{ CreateTestProcedureWithIntParamSQL() string }); ok {
			sqlStmt = p.CreateTestProcedureWithIntParamSQL()
		}
		supportsKwargs := false
		if p, ok := feat.(interface{ SupportsCallprocKwargs() bool }); ok {
			supportsKwargs = p.SupportsCallprocKwargs()
		}
		if sqlStmt == "" || !supportsKwargs {
			t.Skip("backend does not support callproc with kwargs")
		}
		c, err := ttc.DB().Cursor(ttc.Ctx())
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, c.Execute(ttc.Ctx(), sqlStmt))
		_ = c.Close()

		c2, err := ttc.DB().Cursor(ttc.Ctx())
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, c2.CallProc(ttc.Ctx(), "test_procedure", nil, map[string]any{"P_I": 1}))
		_ = c2.Close()
		dropProcedure(t, ttc, "INTEGER")
	})

	suite.RunTransactionTestCase("CursorWrapperTests/test_unsupported_callproc_kparams_raises_error", func(t *testing.T, ttc *ormtest.TransactionTestCase) {
		feat := ttc.DB().Features()
		if p, ok := feat.(interface{ SupportsCallprocKwargs() bool }); ok && p.SupportsCallprocKwargs() {
			t.Skip("backend supports callproc kwargs")
		}
		c, err := ttc.DB().Cursor(ttc.Ctx())
		ormtest.AssertNoError(t, err)
		defer c.Close()
		err = c.CallProc(ttc.Ctx(), "test_procedure", nil, map[string]any{"P_I": 1})
		ormtest.AssertErrorIs(t, err, dberr.ErrNotSupported)
		if !strings.Contains(err.Error(), "Keyword parameters for callproc are not supported on this database backend.") {
			t.Fatalf("unexpected error: %v", err)
		}
	})
}
