package gis

import (
	"errors"
	"fmt"
	"reflect"
)

// ErrNullPointer is the default null pointer error for CPointerBase.
var ErrNullPointer = errors.New("NULL pointer")

// CPointerBase mirrors django.contrib.gis.ptr.CPointerBase for safe pointer lifecycle management.
type CPointerBase struct {
	ptr        any
	PtrType    reflect.Type
	Destructor func(any) error
	NullErr    error
}

// NewCPointerBase constructs a CPointerBase with optional expected pointer type and destructor.
func NewCPointerBase(ptrType reflect.Type, destructor func(any) error, nullErr error) *CPointerBase {
	if nullErr == nil {
		nullErr = ErrNullPointer
	}
	return &CPointerBase{
		PtrType:    ptrType,
		Destructor: destructor,
		NullErr:    nullErr,
	}
}

// Ptr returns the underlying pointer or NullErr if nil.
func (c *CPointerBase) Ptr() (any, error) {
	if c == nil || isNilPtr(c.ptr) {
		if c != nil && c.NullErr != nil {
			return nil, c.NullErr
		}
		return nil, ErrNullPointer
	}
	return c.ptr, nil
}

// SetPtr sets the underlying pointer, validating compatibility with PtrType (or nil).
func (c *CPointerBase) SetPtr(p any) error {
	if p == nil || isNilPtr(p) {
		c.ptr = nil
		return nil
	}
	if c.PtrType != nil && reflect.TypeOf(p) != c.PtrType {
		return fmt.Errorf("TypeError: Incompatible pointer type: %T (expected %v)", p, c.PtrType)
	}
	c.ptr = p
	return nil
}

// Close releases the underlying pointer using Destructor if non-nil, ignoring ImportError-style errors.
func (c *CPointerBase) Close() {
	if c == nil || isNilPtr(c.ptr) {
		return
	}
	p := c.ptr
	c.ptr = nil
	if c.Destructor != nil {
		_ = c.Destructor(p)
	}
}

func isNilPtr(v any) bool {
	if v == nil {
		return true
	}
	rv := reflect.ValueOf(v)
	switch rv.Kind() {
	case reflect.Ptr, reflect.UnsafePointer, reflect.Interface, reflect.Slice, reflect.Map, reflect.Func:
		return rv.IsNil()
	}
	return false
}
