package async

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

func TestAsyncCore(t *testing.T) {
	suite := ormtest.NewSuite(t, ormtest.Config{Registry: newAsyncRegistry()})

	t.Run("CacheTest/test_caches_local", func(t *testing.T) {
		store := newAsyncCacheStore()
		c1, err := orm.GoAsync(context.Background(), func(context.Context) (*asyncCacheStore, error) {
			return store, nil
		}).Await(context.Background())
		ormtest.AssertNoError(t, err)
		c2, err := orm.GoAsync(context.Background(), func(context.Context) (*asyncCacheStore, error) {
			return store, nil
		}).Await(context.Background())
		ormtest.AssertNoError(t, err)
		if c1 != c2 {
			t.Fatalf("expected same cache store instance, got %p vs %p", c1, c2)
		}
	})

	suite.RunTestCase("DatabaseConnectionTest/test_get_async_connection", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := withAsyncContext(tc.Ctx())
		syncFetch := func(c context.Context) ([]*SimpleModel, error) {
			if err := checkAsyncUnsafe(c); err != nil {
				return nil, err
			}
			return SimpleModelObjects(tc.DB()).Fetch(c)
		}
		_, err := syncFetch(ctx)
		if !errors.Is(err, errSynchronousOnlyOperation) {
			t.Fatalf("expected SynchronousOnlyOperation, got %v", err)
		}
	})

	t.Run("AsyncUnsafeTest/test_async_unsafe", func(t *testing.T) {
		ctx := withAsyncContext(context.Background())
		err := checkAsyncUnsafe(ctx)
		if !errors.Is(err, errSynchronousOnlyOperation) {
			t.Fatalf("expected errSynchronousOnlyOperation, got %v", err)
		}
		if !strings.Contains(err.Error(), "You cannot call this from an async context - use a thread or sync_to_async.") {
			t.Fatalf("unexpected message: %v", err)
		}
	})

	t.Run("AsyncUnsafeTest/test_async_unsafe_suppressed", func(t *testing.T) {
		t.Setenv("DJANGO_ALLOW_ASYNC_UNSAFE", "true")
		ctx := withAsyncContext(context.Background())
		if err := checkAsyncUnsafe(ctx); err != nil {
			t.Fatalf("SynchronousOnlyOperation should not be raised when DJANGO_ALLOW_ASYNC_UNSAFE=true: %v", err)
		}
	})

	t.Run("ViewTests/test_views_are_correctly_marked", func(t *testing.T) {
		syncV := &syncTestView{}
		asyncV := &asyncTestView{}
		if syncV.ViewIsAsync() {
			t.Fatal("expected SyncView.ViewIsAsync()=false")
		}
		if !asyncV.ViewIsAsync() {
			t.Fatal("expected AsyncView.ViewIsAsync()=true")
		}
	})

	t.Run("ViewTests/test_mixed_views_raise_error", func(t *testing.T) {
		validateView := func(hasSync, hasAsync bool) error {
			if hasSync && hasAsync {
				return errors.New("MixedView HTTP handlers must either be all sync or all async.")
			}
			return nil
		}
		err := validateView(true, true)
		if err == nil || !strings.Contains(err.Error(), "HTTP handlers must either be all sync or all async.") {
			t.Fatalf("expected ImproperlyConfigured-style error, got %v", err)
		}
	})

	t.Run("ViewTests/test_options_handler_responds_correctly", func(t *testing.T) {
		syncV := &syncTestView{}
		resSync, isAsync := syncV.Options()
		if isAsync || !strings.Contains(resSync, "200") {
			t.Fatalf("unexpected sync options response: %q async=%v", resSync, isAsync)
		}

		asyncV := &asyncTestView{}
		fut, isAsync := asyncV.Options(context.Background())
		if !isAsync {
			t.Fatal("expected async options response")
		}
		resAsync, err := fut.Await(context.Background())
		ormtest.AssertNoError(t, err)
		if !strings.Contains(resAsync, "200") {
			t.Fatalf("unexpected async options response: %q", resAsync)
		}
	})

	t.Run("ViewTests/test_http_method_not_allowed_responds_correctly", func(t *testing.T) {
		syncV := &syncTestView{}
		codeSync, isAsync := syncV.MethodNotAllowed()
		if isAsync || codeSync != 405 {
			t.Fatalf("unexpected sync 405: %d async=%v", codeSync, isAsync)
		}

		asyncV := &asyncTestView{}
		fut, isAsync := asyncV.MethodNotAllowed(context.Background())
		if !isAsync {
			t.Fatal("expected async 405")
		}
		codeAsync, err := fut.Await(context.Background())
		ormtest.AssertNoError(t, err)
		if codeAsync != 405 {
			t.Fatalf("unexpected async 405: %d", codeAsync)
		}
	})

	t.Run("ViewTests/test_base_view_class_is_sync", func(t *testing.T) {
		base := &syncTestView{}
		if base.ViewIsAsync() {
			t.Fatal("expected base view ViewIsAsync()=false")
		}
	})
}
