// Package dberr defines the Django 5.2 database and ORM error hierarchy for Go.
//
// All database errors support Go standard library errors.Is and errors.As
// inspection across both the Django exception hierarchy (for example,
// IntegrityError is a DatabaseError and Error) and wrapped underlying driver
// errors via Unwrap.
package dberr

import (
	"errors"
	"fmt"
	"sort"
	"strings"
)

// sentinelError is an internal sentinel type that supports parent hierarchy
// matching via errors.Is while remaining comparable as an error sentinel.
type sentinelError struct {
	msg     string
	parents []error
}

func (e *sentinelError) Error() string {
	return e.msg
}

func (e *sentinelError) Is(target error) bool {
	if target == e {
		return true
	}
	for _, p := range e.parents {
		if errors.Is(p, target) {
			return true
		}
	}
	return false
}

// Sentinel errors matching Django 5.2's database and ORM exception hierarchy.
var (
	// ErrError is the root sentinel for all PEP-249 / django.db database errors.
	ErrError error = &sentinelError{msg: "database error"}

	// ErrInterface is returned for errors related to the database interface rather than the database itself.
	ErrInterface error = &sentinelError{msg: "interface error", parents: []error{ErrError}}

	// ErrDatabase is the base sentinel for errors related to the database.
	ErrDatabase error = &sentinelError{msg: "database error", parents: []error{ErrError}}

	// ErrData is returned for errors due to problems with the processed data (division by zero, out of range, etc.).
	ErrData error = &sentinelError{msg: "data error", parents: []error{ErrDatabase}}

	// ErrOperational is returned for errors related to database operation (disconnect, memory, etc.).
	ErrOperational error = &sentinelError{msg: "operational error", parents: []error{ErrDatabase}}

	// ErrIntegrity is returned when relational integrity is affected (FK, unique, check, NOT NULL).
	ErrIntegrity error = &sentinelError{msg: "integrity error", parents: []error{ErrDatabase}}

	// ErrInternal is returned when the database encounters an internal error.
	ErrInternal error = &sentinelError{msg: "internal error", parents: []error{ErrDatabase}}

	// ErrProgramming is returned for programming errors (table not found, syntax error, bad params).
	ErrProgramming error = &sentinelError{msg: "programming error", parents: []error{ErrDatabase}}

	// ErrNotSupported is returned when a method or database API is not supported by the backend.
	ErrNotSupported error = &sentinelError{msg: "not supported error", parents: []error{ErrDatabase}}

	// ErrProtected is returned when deletion is prevented by a PROTECT foreign key.
	ErrProtected error = &sentinelError{msg: "protected error", parents: []error{ErrIntegrity}}

	// ErrRestricted is returned when deletion is prevented by a RESTRICT foreign key.
	ErrRestricted error = &sentinelError{msg: "restricted error", parents: []error{ErrIntegrity}}

	// ErrTransactionManagement is returned when transaction management is used improperly.
	ErrTransactionManagement error = &sentinelError{msg: "transaction management error", parents: []error{ErrProgramming}}

	// ErrObjectDoesNotExist is returned when a requested object does not exist.
	ErrObjectDoesNotExist error = &sentinelError{msg: "object does not exist"}

	// ErrMultipleObjectsReturned is returned when a query returned multiple objects when only one was expected.
	ErrMultipleObjectsReturned error = &sentinelError{msg: "multiple objects returned"}

	// ErrFieldError is returned for problems with a model field or query expression.
	ErrFieldError error = &sentinelError{msg: "field error"}

	// ErrFieldDoesNotExist is returned when a requested model field does not exist.
	ErrFieldDoesNotExist error = &sentinelError{msg: "field does not exist"}

	// ErrValidation is returned when data validation fails.
	ErrValidation error = &sentinelError{msg: "validation error"}

	// ErrEmptyResultSet is returned when a database query predicate is impossible.
	ErrEmptyResultSet error = &sentinelError{msg: "empty result set"}

	// ErrFullResultSet is returned when a database query predicate matches everything.
	ErrFullResultSet error = &sentinelError{msg: "full result set"}

	// ErrImproperlyConfigured is returned when database or ORM configuration is invalid.
	ErrImproperlyConfigured error = &sentinelError{msg: "improperly configured"}

	// ErrConnectionDoesNotExist is returned when a named database connection alias does not exist.
	ErrConnectionDoesNotExist error = &sentinelError{msg: "connection does not exist"}

	// ErrDeserialization is returned when deserialization of serialized objects fails.
	ErrDeserialization error = &sentinelError{msg: "deserialization error"}

	// ErrSerializerDoesNotExist is returned when a requested serializer format is unknown.
	ErrSerializerDoesNotExist error = &sentinelError{msg: "serializer does not exist"}
)

func formatWrappedError(fallback, msg string, err error) string {
	switch {
	case msg != "" && err != nil:
		return fmt.Sprintf("%s: %v", msg, err)
	case msg != "":
		return msg
	case err != nil:
		return err.Error()
	default:
		return fallback
	}
}

// InterfaceError represents a django.db.InterfaceError.
type InterfaceError struct {
	Message string
	Err     error
}

// NewInterfaceError constructs an InterfaceError.
func NewInterfaceError(msg string, err error) *InterfaceError {
	return &InterfaceError{Message: msg, Err: err}
}

func (e *InterfaceError) Error() string {
	return formatWrappedError("interface error", e.Message, e.Err)
}

func (e *InterfaceError) Unwrap() error {
	return e.Err
}

func (e *InterfaceError) Is(target error) bool {
	return target == ErrInterface || target == ErrError
}

// DatabaseError represents a django.db.DatabaseError.
type DatabaseError struct {
	Message string
	Err     error
}

// NewDatabaseError constructs a DatabaseError.
func NewDatabaseError(msg string, err error) *DatabaseError {
	return &DatabaseError{Message: msg, Err: err}
}

func (e *DatabaseError) Error() string {
	return formatWrappedError("database error", e.Message, e.Err)
}

func (e *DatabaseError) Unwrap() error {
	return e.Err
}

func (e *DatabaseError) Is(target error) bool {
	return target == ErrDatabase || target == ErrError
}

func (e *DatabaseError) matchDatabaseAs(target any) bool {
	if t, ok := target.(**DatabaseError); ok {
		*t = e
		return true
	}
	return false
}

// DataError represents a django.db.DataError (subclass of DatabaseError).
type DataError struct {
	DatabaseError
}

// NewDataError constructs a DataError.
func NewDataError(msg string, err error) *DataError {
	return &DataError{DatabaseError: DatabaseError{Message: msg, Err: err}}
}

func (e *DataError) Error() string {
	return formatWrappedError("data error", e.Message, e.Err)
}

func (e *DataError) Is(target error) bool {
	return target == ErrData || e.DatabaseError.Is(target)
}

func (e *DataError) As(target any) bool {
	return e.DatabaseError.matchDatabaseAs(target)
}

// OperationalError represents a django.db.OperationalError (subclass of DatabaseError).
type OperationalError struct {
	DatabaseError
}

// NewOperationalError constructs an OperationalError.
func NewOperationalError(msg string, err error) *OperationalError {
	return &OperationalError{DatabaseError: DatabaseError{Message: msg, Err: err}}
}

func (e *OperationalError) Error() string {
	return formatWrappedError("operational error", e.Message, e.Err)
}

func (e *OperationalError) Is(target error) bool {
	return target == ErrOperational || e.DatabaseError.Is(target)
}

func (e *OperationalError) As(target any) bool {
	return e.DatabaseError.matchDatabaseAs(target)
}

// IntegrityError represents a django.db.IntegrityError (subclass of DatabaseError).
type IntegrityError struct {
	DatabaseError
}

// NewIntegrityError constructs an IntegrityError.
func NewIntegrityError(msg string, err error) *IntegrityError {
	return &IntegrityError{DatabaseError: DatabaseError{Message: msg, Err: err}}
}

func (e *IntegrityError) Error() string {
	return formatWrappedError("integrity error", e.Message, e.Err)
}

func (e *IntegrityError) Is(target error) bool {
	return target == ErrIntegrity || e.DatabaseError.Is(target)
}

func (e *IntegrityError) As(target any) bool {
	return e.DatabaseError.matchDatabaseAs(target)
}

// InternalError represents a django.db.InternalError (subclass of DatabaseError).
type InternalError struct {
	DatabaseError
}

// NewInternalError constructs an InternalError.
func NewInternalError(msg string, err error) *InternalError {
	return &InternalError{DatabaseError: DatabaseError{Message: msg, Err: err}}
}

func (e *InternalError) Error() string {
	return formatWrappedError("internal error", e.Message, e.Err)
}

func (e *InternalError) Is(target error) bool {
	return target == ErrInternal || e.DatabaseError.Is(target)
}

func (e *InternalError) As(target any) bool {
	return e.DatabaseError.matchDatabaseAs(target)
}

// ProgrammingError represents a django.db.ProgrammingError (subclass of DatabaseError).
type ProgrammingError struct {
	DatabaseError
}

// NewProgrammingError constructs a ProgrammingError.
func NewProgrammingError(msg string, err error) *ProgrammingError {
	return &ProgrammingError{DatabaseError: DatabaseError{Message: msg, Err: err}}
}

func (e *ProgrammingError) Error() string {
	return formatWrappedError("programming error", e.Message, e.Err)
}

func (e *ProgrammingError) Is(target error) bool {
	return target == ErrProgramming || e.DatabaseError.Is(target)
}

func (e *ProgrammingError) As(target any) bool {
	return e.DatabaseError.matchDatabaseAs(target)
}

// NotSupportedError represents a django.db.NotSupportedError (subclass of DatabaseError).
type NotSupportedError struct {
	DatabaseError
}

// NewNotSupportedError constructs a NotSupportedError.
func NewNotSupportedError(msg string, err error) *NotSupportedError {
	return &NotSupportedError{DatabaseError: DatabaseError{Message: msg, Err: err}}
}

func (e *NotSupportedError) Error() string {
	return formatWrappedError("not supported error", e.Message, e.Err)
}

func (e *NotSupportedError) Is(target error) bool {
	return target == ErrNotSupported || e.DatabaseError.Is(target)
}

func (e *NotSupportedError) As(target any) bool {
	return e.DatabaseError.matchDatabaseAs(target)
}

// ProtectedError represents a django.db.models.ProtectedError (subclass of IntegrityError).
type ProtectedError struct {
	IntegrityError
	Count        int
	Descriptions []string
}

// NewProtectedError constructs a ProtectedError carrying the count and descriptions
// of the protected objects preventing deletion.
func NewProtectedError(msg string, count int, descriptions ...string) *ProtectedError {
	if count == 0 && len(descriptions) > 0 {
		count = len(descriptions)
	}
	return &ProtectedError{
		IntegrityError: IntegrityError{DatabaseError: DatabaseError{Message: msg}},
		Count:          count,
		Descriptions:   append([]string(nil), descriptions...),
	}
}

func (e *ProtectedError) Error() string {
	if e.Message != "" {
		return e.Message
	}
	if len(e.Descriptions) > 0 {
		return fmt.Sprintf("cannot delete object(s): %d protected object(s) (%s)", e.Count, strings.Join(e.Descriptions, ", "))
	}
	return fmt.Sprintf("cannot delete object(s): %d protected object(s)", e.Count)
}

func (e *ProtectedError) Is(target error) bool {
	return target == ErrProtected || e.IntegrityError.Is(target)
}

func (e *ProtectedError) As(target any) bool {
	if t, ok := target.(**IntegrityError); ok {
		*t = &e.IntegrityError
		return true
	}
	return e.IntegrityError.As(target)
}

// RestrictedError represents a django.db.models.RestrictedError (subclass of IntegrityError).
type RestrictedError struct {
	IntegrityError
	Count        int
	Descriptions []string
}

// NewRestrictedError constructs a RestrictedError carrying the count and descriptions
// of the restricted objects preventing deletion.
func NewRestrictedError(msg string, count int, descriptions ...string) *RestrictedError {
	if count == 0 && len(descriptions) > 0 {
		count = len(descriptions)
	}
	return &RestrictedError{
		IntegrityError: IntegrityError{DatabaseError: DatabaseError{Message: msg}},
		Count:          count,
		Descriptions:   append([]string(nil), descriptions...),
	}
}

func (e *RestrictedError) Error() string {
	if e.Message != "" {
		return e.Message
	}
	if len(e.Descriptions) > 0 {
		return fmt.Sprintf("cannot delete object(s): %d restricted object(s) (%s)", e.Count, strings.Join(e.Descriptions, ", "))
	}
	return fmt.Sprintf("cannot delete object(s): %d restricted object(s)", e.Count)
}

func (e *RestrictedError) Is(target error) bool {
	return target == ErrRestricted || e.IntegrityError.Is(target)
}

func (e *RestrictedError) As(target any) bool {
	if t, ok := target.(**IntegrityError); ok {
		*t = &e.IntegrityError
		return true
	}
	return e.IntegrityError.As(target)
}

// TransactionManagementError represents django.db.transaction.TransactionManagementError
// (subclass of ProgrammingError).
type TransactionManagementError struct {
	ProgrammingError
}

// NewTransactionManagementError constructs a TransactionManagementError.
func NewTransactionManagementError(msg string, err error) *TransactionManagementError {
	return &TransactionManagementError{
		ProgrammingError: ProgrammingError{DatabaseError: DatabaseError{Message: msg, Err: err}},
	}
}

func (e *TransactionManagementError) Error() string {
	return formatWrappedError("transaction management error", e.Message, e.Err)
}

func (e *TransactionManagementError) Is(target error) bool {
	return target == ErrTransactionManagement || e.ProgrammingError.Is(target)
}

func (e *TransactionManagementError) As(target any) bool {
	if t, ok := target.(**ProgrammingError); ok {
		*t = &e.ProgrammingError
		return true
	}
	return e.ProgrammingError.As(target)
}

// DoesNotExistError is a model-specific ObjectDoesNotExist error.
type DoesNotExistError struct {
	Model   string
	Message string
	Err     error
}

// NewDoesNotExistError constructs a DoesNotExistError for the given model name.
func NewDoesNotExistError(model, message string, err error) *DoesNotExistError {
	return &DoesNotExistError{
		Model:   model,
		Message: message,
		Err:     err,
	}
}

func (e *DoesNotExistError) Error() string {
	if e.Message != "" {
		return e.Message
	}
	if e.Model != "" {
		return fmt.Sprintf("%s matching query does not exist.", e.Model)
	}
	if e.Err != nil {
		return e.Err.Error()
	}
	return ErrObjectDoesNotExist.Error()
}

func (e *DoesNotExistError) Unwrap() error {
	return e.Err
}

func (e *DoesNotExistError) Is(target error) bool {
	return target == ErrObjectDoesNotExist
}

// MultipleObjectsReturnedError is a model-specific MultipleObjectsReturned error.
type MultipleObjectsReturnedError struct {
	Model   string
	Count   int
	Message string
	Err     error
}

// NewMultipleObjectsReturnedError constructs a MultipleObjectsReturnedError for the given model name.
func NewMultipleObjectsReturnedError(model string, count int, message string, err error) *MultipleObjectsReturnedError {
	return &MultipleObjectsReturnedError{
		Model:   model,
		Count:   count,
		Message: message,
		Err:     err,
	}
}

func (e *MultipleObjectsReturnedError) Error() string {
	if e.Message != "" {
		return e.Message
	}
	switch {
	case e.Model != "" && e.Count > 0:
		return fmt.Sprintf("get() returned more than one %s -- it returned %d!", e.Model, e.Count)
	case e.Model != "":
		return fmt.Sprintf("get() returned more than one %s!", e.Model)
	case e.Count > 0:
		return fmt.Sprintf("get() returned more than one object -- it returned %d!", e.Count)
	case e.Err != nil:
		return e.Err.Error()
	default:
		return ErrMultipleObjectsReturned.Error()
	}
}

func (e *MultipleObjectsReturnedError) Unwrap() error {
	return e.Err
}

func (e *MultipleObjectsReturnedError) Is(target error) bool {
	return target == ErrMultipleObjectsReturned
}

// FieldError represents django.core.exceptions.FieldError.
type FieldError struct {
	Message string
	Err     error
}

// NewFieldError constructs a FieldError.
func NewFieldError(msg string, err error) *FieldError {
	return &FieldError{Message: msg, Err: err}
}

func (e *FieldError) Error() string {
	return formatWrappedError("field error", e.Message, e.Err)
}

func (e *FieldError) Unwrap() error {
	return e.Err
}

func (e *FieldError) Is(target error) bool {
	return target == ErrFieldError
}

// FieldDoesNotExistError represents django.core.exceptions.FieldDoesNotExist.
type FieldDoesNotExistError struct {
	Model   string
	Field   string
	Message string
	Err     error
}

// NewFieldDoesNotExistError constructs a FieldDoesNotExistError.
func NewFieldDoesNotExistError(model, field, message string, err error) *FieldDoesNotExistError {
	return &FieldDoesNotExistError{
		Model:   model,
		Field:   field,
		Message: message,
		Err:     err,
	}
}

func (e *FieldDoesNotExistError) Error() string {
	if e.Message != "" {
		return e.Message
	}
	if e.Model != "" && e.Field != "" {
		return fmt.Sprintf("%s has no field %q", e.Model, e.Field)
	}
	if e.Field != "" {
		return fmt.Sprintf("field %q does not exist", e.Field)
	}
	if e.Err != nil {
		return e.Err.Error()
	}
	return ErrFieldDoesNotExist.Error()
}

func (e *FieldDoesNotExistError) Unwrap() error {
	return e.Err
}

func (e *FieldDoesNotExistError) Is(target error) bool {
	return target == ErrFieldDoesNotExist
}

// NonFieldErrors is the key used in ValidationError.ErrorDict for non-field errors.
const NonFieldErrors = "__all__"

// ValidationError represents django.core.exceptions.ValidationError.
// It may carry a single message/code/params, a list of ValidationErrors, or a
// map of field names to ValidationErrors.
type ValidationError struct {
	Message   string
	Code      string
	Params    map[string]any
	ErrorList []*ValidationError
	ErrorDict map[string][]*ValidationError
	Err       error
}

// NewValidationError constructs a single-message ValidationError.
func NewValidationError(message, code string, params map[string]any) *ValidationError {
	return &ValidationError{
		Message: message,
		Code:    code,
		Params:  params,
	}
}

// NewValidationErrorList constructs a ValidationError containing multiple errors.
func NewValidationErrorList(errs ...*ValidationError) *ValidationError {
	list := make([]*ValidationError, 0, len(errs))
	for _, item := range errs {
		if item == nil {
			continue
		}
		if len(item.ErrorList) > 0 {
			list = append(list, item.ErrorList...)
		} else if len(item.ErrorDict) > 0 {
			for _, fieldErrs := range item.ErrorDict {
				list = append(list, fieldErrs...)
			}
		} else {
			list = append(list, item)
		}
	}
	return &ValidationError{ErrorList: list}
}

// NewFieldValidationError constructs a ValidationError keyed by field name.
func NewFieldValidationError(fieldErrors map[string][]*ValidationError) *ValidationError {
	copied := make(map[string][]*ValidationError, len(fieldErrors))
	for k, v := range fieldErrors {
		copied[k] = append([]*ValidationError(nil), v...)
	}
	return &ValidationError{ErrorDict: copied}
}

// Messages returns all formatted validation messages flattened into a slice.
func (e *ValidationError) Messages() []string {
	if len(e.ErrorDict) > 0 {
		keys := make([]string, 0, len(e.ErrorDict))
		for k := range e.ErrorDict {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		var out []string
		for _, k := range keys {
			for _, item := range e.ErrorDict[k] {
				out = append(out, item.Messages()...)
			}
		}
		return out
	}
	if len(e.ErrorList) > 0 {
		var out []string
		for _, item := range e.ErrorList {
			out = append(out, item.Messages()...)
		}
		return out
	}
	if e.Message != "" {
		return []string{e.formatMessage()}
	}
	if e.Err != nil {
		return []string{e.Err.Error()}
	}
	return nil
}

// MessageDict returns field-keyed validation error messages if ErrorDict is populated.
func (e *ValidationError) MessageDict() map[string][]string {
	if len(e.ErrorDict) == 0 {
		return nil
	}
	out := make(map[string][]string, len(e.ErrorDict))
	for k, errs := range e.ErrorDict {
		msgs := make([]string, 0, len(errs))
		for _, item := range errs {
			msgs = append(msgs, item.Messages()...)
		}
		out[k] = msgs
	}
	return out
}

func (e *ValidationError) formatMessage() string {
	msg := e.Message
	if len(e.Params) == 0 {
		return msg
	}
	// Support Django-style %(key)s / %(key)d / %(key)v placeholders when present.
	for k, v := range e.Params {
		valStr := fmt.Sprint(v)
		msg = strings.ReplaceAll(msg, fmt.Sprintf("%%(%s)s", k), valStr)
		msg = strings.ReplaceAll(msg, fmt.Sprintf("%%(%s)d", k), valStr)
		msg = strings.ReplaceAll(msg, fmt.Sprintf("%%(%s)v", k), valStr)
	}
	return msg
}

func (e *ValidationError) Error() string {
	if len(e.ErrorDict) > 0 {
		keys := make([]string, 0, len(e.ErrorDict))
		for k := range e.ErrorDict {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		parts := make([]string, 0, len(keys))
		for _, k := range keys {
			var fieldMsgs []string
			for _, item := range e.ErrorDict[k] {
				fieldMsgs = append(fieldMsgs, item.Messages()...)
			}
			parts = append(parts, fmt.Sprintf("%s: [%s]", k, strings.Join(fieldMsgs, "; ")))
		}
		return strings.Join(parts, "; ")
	}
	if msgs := e.Messages(); len(msgs) > 0 {
		return strings.Join(msgs, "; ")
	}
	return ErrValidation.Error()
}

func (e *ValidationError) Unwrap() error {
	return e.Err
}

func (e *ValidationError) Is(target error) bool {
	return target == ErrValidation
}

// ImproperlyConfiguredError represents django.core.exceptions.ImproperlyConfigured.
type ImproperlyConfiguredError struct {
	Message string
	Err     error
}

// NewImproperlyConfiguredError constructs an ImproperlyConfiguredError.
func NewImproperlyConfiguredError(msg string, err error) *ImproperlyConfiguredError {
	return &ImproperlyConfiguredError{Message: msg, Err: err}
}

func (e *ImproperlyConfiguredError) Error() string {
	if e.Message != "" {
		return e.Message
	}
	if e.Err != nil {
		return e.Err.Error()
	}
	return ErrImproperlyConfigured.Error()
}

func (e *ImproperlyConfiguredError) Unwrap() error {
	return e.Err
}

func (e *ImproperlyConfiguredError) Is(target error) bool {
	return target == ErrImproperlyConfigured
}

// ConnectionDoesNotExistError represents django.utils.connection.ConnectionDoesNotExist.
type ConnectionDoesNotExistError struct {
	Message string
	Err     error
}

// NewConnectionDoesNotExistError constructs a ConnectionDoesNotExistError.
func NewConnectionDoesNotExistError(msg string, err error) *ConnectionDoesNotExistError {
	return &ConnectionDoesNotExistError{Message: msg, Err: err}
}

func (e *ConnectionDoesNotExistError) Error() string {
	if e.Message != "" {
		return e.Message
	}
	if e.Err != nil {
		return e.Err.Error()
	}
	return ErrConnectionDoesNotExist.Error()
}

func (e *ConnectionDoesNotExistError) Unwrap() error {
	return e.Err
}

func (e *ConnectionDoesNotExistError) Is(target error) bool {
	return target == ErrConnectionDoesNotExist
}

// DeserializationError represents django.core.serializers.base.DeserializationError.
type DeserializationError struct {
	Message string
	Err     error
}

// NewDeserializationError constructs a DeserializationError.
func NewDeserializationError(msg string, err error) *DeserializationError {
	return &DeserializationError{Message: msg, Err: err}
}

func (e *DeserializationError) Error() string {
	return formatWrappedError(ErrDeserialization.Error(), e.Message, e.Err)
}

func (e *DeserializationError) Unwrap() error {
	return e.Err
}

func (e *DeserializationError) Is(target error) bool {
	return target == ErrDeserialization
}

// SerializerDoesNotExistError represents django.core.serializers.base.SerializerDoesNotExist.
type SerializerDoesNotExistError struct {
	Message string
	Err     error
}

// NewSerializerDoesNotExistError constructs a SerializerDoesNotExistError.
func NewSerializerDoesNotExistError(msg string, err error) *SerializerDoesNotExistError {
	return &SerializerDoesNotExistError{Message: msg, Err: err}
}

func (e *SerializerDoesNotExistError) Error() string {
	return formatWrappedError(ErrSerializerDoesNotExist.Error(), e.Message, e.Err)
}

func (e *SerializerDoesNotExistError) Unwrap() error {
	return e.Err
}

func (e *SerializerDoesNotExistError) Is(target error) bool {
	return target == ErrSerializerDoesNotExist
}
