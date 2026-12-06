package dberr

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"testing"
)

type fakeDriverError struct {
	code string
	msg  string
}

func (e *fakeDriverError) Error() string {
	return fmt.Sprintf("driver[%s]: %s", e.code, e.msg)
}

func TestSentinelHierarchy(t *testing.T) {
	dbSubtypes := []error{
		ErrData,
		ErrOperational,
		ErrIntegrity,
		ErrInternal,
		ErrProgramming,
		ErrNotSupported,
		ErrProtected,
		ErrRestricted,
		ErrTransactionManagement,
	}
	for _, err := range dbSubtypes {
		if !errors.Is(err, ErrDatabase) {
			t.Errorf("errors.Is(%v, ErrDatabase) = false, want true", err)
		}
		if !errors.Is(err, ErrError) {
			t.Errorf("errors.Is(%v, ErrError) = false, want true", err)
		}
	}

	if !errors.Is(ErrInterface, ErrError) {
		t.Error("errors.Is(ErrInterface, ErrError) = false, want true")
	}
	if errors.Is(ErrInterface, ErrDatabase) {
		t.Error("errors.Is(ErrInterface, ErrDatabase) = true, want false")
	}
	if !errors.Is(ErrProtected, ErrIntegrity) {
		t.Error("errors.Is(ErrProtected, ErrIntegrity) = false, want true")
	}
	if !errors.Is(ErrRestricted, ErrIntegrity) {
		t.Error("errors.Is(ErrRestricted, ErrIntegrity) = false, want true")
	}
	if !errors.Is(ErrTransactionManagement, ErrProgramming) {
		t.Error("errors.Is(ErrTransactionManagement, ErrProgramming) = false, want true")
	}
	if errors.Is(ErrIntegrity, ErrOperational) {
		t.Error("errors.Is(ErrIntegrity, ErrOperational) = true, want false")
	}
}

func TestDatabaseErrorHierarchyAndUnwrap(t *testing.T) {
	drvErr := &fakeDriverError{code: "23505", msg: "duplicate key"}

	cases := []struct {
		name     string
		err      error
		sentinel error
		isDB     bool
	}{
		{"InterfaceError", NewInterfaceError("driver closed", drvErr), ErrInterface, false},
		{"DatabaseError", NewDatabaseError("query failed", drvErr), ErrDatabase, true},
		{"DataError", NewDataError("value out of range", drvErr), ErrData, true},
		{"OperationalError", NewOperationalError("connection lost", drvErr), ErrOperational, true},
		{"IntegrityError", NewIntegrityError("unique violation", drvErr), ErrIntegrity, true},
		{"InternalError", NewInternalError("corrupt index", drvErr), ErrInternal, true},
		{"ProgrammingError", NewProgrammingError("syntax error", drvErr), ErrProgramming, true},
		{"NotSupportedError", NewNotSupportedError("feature unavailable", drvErr), ErrNotSupported, true},
		{"TransactionManagementError", NewTransactionManagementError("atomic block broken", drvErr), ErrTransactionManagement, true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			wrapped := fmt.Errorf("context: %w", tc.err)

			if !errors.Is(wrapped, tc.sentinel) {
				t.Errorf("errors.Is(wrapped, %v) = false, want true", tc.sentinel)
			}
			if !errors.Is(wrapped, ErrError) {
				t.Error("errors.Is(wrapped, ErrError) = false, want true")
			}
			if got := errors.Is(wrapped, ErrDatabase); got != tc.isDB {
				t.Errorf("errors.Is(wrapped, ErrDatabase) = %v, want %v", got, tc.isDB)
			}
			if !errors.Is(wrapped, drvErr) {
				t.Error("errors.Is(wrapped, drvErr) = false, want true")
			}

			var gotDrv *fakeDriverError
			if !errors.As(wrapped, &gotDrv) || gotDrv.code != "23505" {
				t.Errorf("errors.As(wrapped, &fakeDriverError) failed: got %+v", gotDrv)
			}

			if tc.isDB {
				var dbErr *DatabaseError
				if !errors.As(wrapped, &dbErr) {
					t.Errorf("errors.As(wrapped, &DatabaseError) = false, want true")
				}
			}

			if !strings.Contains(tc.err.Error(), "driver[23505]") {
				t.Errorf("Error() = %q, expected wrapped driver error", tc.err.Error())
			}
		})
	}
}

func TestProtectedAndRestrictedErrors(t *testing.T) {
	prot := NewProtectedError("", 2, "Book#1", "Book#2")
	wrappedProt := fmt.Errorf("delete failed: %w", prot)

	for _, target := range []error{ErrProtected, ErrIntegrity, ErrDatabase, ErrError} {
		if !errors.Is(wrappedProt, target) {
			t.Errorf("ProtectedError: errors.Is(..., %v) = false, want true", target)
		}
	}
	var gotProt *ProtectedError
	if !errors.As(wrappedProt, &gotProt) || gotProt.Count != 2 || len(gotProt.Descriptions) != 2 {
		t.Errorf("ProtectedError errors.As failed: %+v", gotProt)
	}
	var gotInt *IntegrityError
	if !errors.As(wrappedProt, &gotInt) {
		t.Error("ProtectedError errors.As(&IntegrityError) = false, want true")
	}
	var gotDB *DatabaseError
	if !errors.As(wrappedProt, &gotDB) {
		t.Error("ProtectedError errors.As(&DatabaseError) = false, want true")
	}
	if !strings.Contains(prot.Error(), "2 protected object(s)") {
		t.Errorf("unexpected ProtectedError.Error(): %q", prot.Error())
	}

	restr := NewRestrictedError("blocked by FK", 0, "Order#9")
	if restr.Count != 1 {
		t.Errorf("RestrictedError.Count = %d, want 1", restr.Count)
	}
	for _, target := range []error{ErrRestricted, ErrIntegrity, ErrDatabase, ErrError} {
		if !errors.Is(restr, target) {
			t.Errorf("RestrictedError: errors.Is(..., %v) = false, want true", target)
		}
	}
	var gotRestr *RestrictedError
	if !errors.As(restr, &gotRestr) || gotRestr.Descriptions[0] != "Order#9" {
		t.Errorf("RestrictedError errors.As failed: %+v", gotRestr)
	}
}

func TestTransactionManagementErrorAsProgramming(t *testing.T) {
	txErr := NewTransactionManagementError("cannot execute queries inside broken atomic block", nil)
	if !errors.Is(txErr, ErrTransactionManagement) || !errors.Is(txErr, ErrProgramming) || !errors.Is(txErr, ErrDatabase) {
		t.Fatal("TransactionManagementError hierarchy check failed")
	}
	var progErr *ProgrammingError
	if !errors.As(txErr, &progErr) {
		t.Fatal("errors.As(&ProgrammingError) = false, want true")
	}
}

func TestObjectAndFieldErrors(t *testing.T) {
	dne := NewDoesNotExistError("Author", "", sql.ErrNoRows)
	wrappedDNE := fmt.Errorf("lookup: %w", dne)
	if !errors.Is(wrappedDNE, ErrObjectDoesNotExist) {
		t.Error("errors.Is(wrappedDNE, ErrObjectDoesNotExist) = false, want true")
	}
	if !errors.Is(wrappedDNE, sql.ErrNoRows) {
		t.Error("errors.Is(wrappedDNE, sql.ErrNoRows) = false, want true")
	}
	var gotDNE *DoesNotExistError
	if !errors.As(wrappedDNE, &gotDNE) || gotDNE.Model != "Author" {
		t.Errorf("errors.As(&DoesNotExistError) failed: %+v", gotDNE)
	}
	if gotDNE.Error() != "Author matching query does not exist." {
		t.Errorf("DoesNotExistError.Error() = %q", gotDNE.Error())
	}

	multi := NewMultipleObjectsReturnedError("Author", 3, "", nil)
	if !errors.Is(multi, ErrMultipleObjectsReturned) {
		t.Error("errors.Is(multi, ErrMultipleObjectsReturned) = false, want true")
	}
	var gotMulti *MultipleObjectsReturnedError
	if !errors.As(multi, &gotMulti) || gotMulti.Count != 3 {
		t.Errorf("errors.As(&MultipleObjectsReturnedError) failed: %+v", gotMulti)
	}
	if !strings.Contains(multi.Error(), "Author") || !strings.Contains(multi.Error(), "3") {
		t.Errorf("MultipleObjectsReturnedError.Error() = %q", multi.Error())
	}

	fe := NewFieldError("cannot resolve keyword 'foo'", nil)
	if !errors.Is(fe, ErrFieldError) {
		t.Error("errors.Is(fe, ErrFieldError) = false, want true")
	}
	var gotFE *FieldError
	if !errors.As(fe, &gotFE) {
		t.Error("errors.As(&FieldError) = false, want true")
	}

	fdne := NewFieldDoesNotExistError("Author", "age", "", nil)
	if !errors.Is(fdne, ErrFieldDoesNotExist) {
		t.Error("errors.Is(fdne, ErrFieldDoesNotExist) = false, want true")
	}
	var gotFDNE *FieldDoesNotExistError
	if !errors.As(fdne, &gotFDNE) || gotFDNE.Field != "age" {
		t.Errorf("errors.As(&FieldDoesNotExistError) failed: %+v", gotFDNE)
	}
	if fdne.Error() != `Author has no field "age"` {
		t.Errorf("FieldDoesNotExistError.Error() = %q", fdne.Error())
	}
}

func TestValidationError(t *testing.T) {
	v1 := NewValidationError("Ensure this value is >= %(limit_value)d.", "min_value", map[string]any{"limit_value": 10})
	if !errors.Is(v1, ErrValidation) {
		t.Fatal("errors.Is(v1, ErrValidation) = false, want true")
	}
	if got := v1.Messages(); len(got) != 1 || got[0] != "Ensure this value is >= 10." {
		t.Fatalf("Messages() = %v", got)
	}

	v2 := NewValidationError("This field is required.", "required", nil)
	vList := NewValidationErrorList(v1, v2)
	if len(vList.Messages()) != 2 {
		t.Fatalf("ErrorList Messages() = %v", vList.Messages())
	}

	vDict := NewFieldValidationError(map[string][]*ValidationError{
		"age":  {v1},
		"name": {v2},
	})
	if !errors.Is(vDict, ErrValidation) {
		t.Fatal("errors.Is(vDict, ErrValidation) = false, want true")
	}
	md := vDict.MessageDict()
	if len(md["age"]) != 1 || len(md["name"]) != 1 {
		t.Fatalf("MessageDict() = %v", md)
	}
	if !strings.Contains(vDict.Error(), "age: [Ensure this value is >= 10.]") {
		t.Fatalf("Error() = %q", vDict.Error())
	}

	var gotV *ValidationError
	if !errors.As(fmt.Errorf("clean: %w", vDict), &gotV) || gotV.MessageDict()["name"][0] != "This field is required." {
		t.Fatalf("errors.As(&ValidationError) failed: %+v", gotV)
	}
}

func TestResultSetSentinels(t *testing.T) {
	if errors.Is(ErrEmptyResultSet, ErrFullResultSet) {
		t.Error("ErrEmptyResultSet should not match ErrFullResultSet")
	}
	if !errors.Is(fmt.Errorf("where: %w", ErrEmptyResultSet), ErrEmptyResultSet) {
		t.Error("wrapped ErrEmptyResultSet failed errors.Is")
	}
	if !errors.Is(fmt.Errorf("where: %w", ErrFullResultSet), ErrFullResultSet) {
		t.Error("wrapped ErrFullResultSet failed errors.Is")
	}
}
