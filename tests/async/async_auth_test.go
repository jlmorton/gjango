package async

import (
	"context"
	"strings"
	"testing"

	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

func TestAsyncAuth(t *testing.T) {
	suite := ormtest.NewSuite(t, ormtest.Config{Registry: newAsyncRegistry()})

	suite.RunTestCase("AsyncAuthTest/test_aauthenticate", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		testUser, err := acreateUser(ctx, db, "testuser", "test@example.com", "testpw").Await(ctx)
		ormtest.AssertNoError(t, err)

		user, err := aauthenticate(ctx, db, "testuser", "testpw")
		ormtest.AssertNoError(t, err)
		if user == nil || user.Username != testUser.Username {
			t.Fatalf("expected user %q, got %+v", testUser.Username, user)
		}

		user.IsActive = false
		ormtest.AssertNoError(t, orm.ASave(ctx, db, user).Await(ctx))

		user, err = aauthenticate(ctx, db, "testuser", "testpw")
		ormtest.AssertNoError(t, err)
		if user != nil {
			t.Fatalf("expected nil for inactive user, got %+v", user)
		}
	})

	suite.RunTestCase("AsyncAuthTest/test_alogin", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		testUser, err := acreateUser(ctx, db, "testuser", "test@example.com", "testpw").Await(ctx)
		ormtest.AssertNoError(t, err)

		client := newAsyncAuthClient(db)
		sess, err := client.asession(ctx)
		ormtest.AssertNoError(t, err)
		req := &authRequest{Session: sess}
		warn, err := alogin(ctx, db, req, testUser)
		ormtest.AssertNoError(t, err)
		if warn != nil {
			t.Fatalf("unexpected warning: %v", warn)
		}

		user, anon, err := agetUser(ctx, db, req)
		ormtest.AssertNoError(t, err)
		if anon || user == nil || user.Username != testUser.Username {
			t.Fatalf("expected logged in user %q, got user=%+v anon=%v", testUser.Username, user, anon)
		}
	})

	suite.RunTestCase("AsyncAuthTest/test_changed_password_invalidates_aget_user", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		testUser, err := acreateUser(ctx, db, "testuser", "test@example.com", "testpw").Await(ctx)
		ormtest.AssertNoError(t, err)

		client := newAsyncAuthClient(db)
		sess, err := client.asession(ctx)
		ormtest.AssertNoError(t, err)
		req := &authRequest{Session: sess}
		_, err = alogin(ctx, db, req, testUser)
		ormtest.AssertNoError(t, err)

		testUser.SetPassword("new_password")
		ormtest.AssertNoError(t, orm.ASave(ctx, db, testUser).Await(ctx))

		user, anon, err := agetUser(ctx, db, req)
		ormtest.AssertNoError(t, err)
		if !anon || user != nil {
			t.Fatalf("expected anonymous user after password change, got user=%+v anon=%v", user, anon)
		}
		if req.Session.SessionKey != "" {
			t.Fatalf("expected session key flushed, got %q", req.Session.SessionKey)
		}
	})

	suite.RunTestCase("AsyncAuthTest/test_alogin_new_user", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		testUser, err := acreateUser(ctx, db, "testuser", "test@example.com", "testpw").Await(ctx)
		ormtest.AssertNoError(t, err)

		client := newAsyncAuthClient(db)
		sess, err := client.asession(ctx)
		ormtest.AssertNoError(t, err)
		req := &authRequest{Session: sess}
		_, err = alogin(ctx, db, req, testUser)
		ormtest.AssertNoError(t, err)

		secondUser, err := acreateUser(ctx, db, "testuser2", "test2@example.com", "testpw2").Await(ctx)
		ormtest.AssertNoError(t, err)
		_, err = alogin(ctx, db, req, secondUser)
		ormtest.AssertNoError(t, err)

		user, anon, err := agetUser(ctx, db, req)
		ormtest.AssertNoError(t, err)
		if anon || user == nil || user.Username != secondUser.Username {
			t.Fatalf("expected secondUser %q, got user=%+v anon=%v", secondUser.Username, user, anon)
		}
	})

	suite.RunTestCase("AsyncAuthTest/test_alogin_without_user_no_request_user", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := acreateUser(ctx, db, "testuser", "test@example.com", "testpw").Await(ctx)
		ormtest.AssertNoError(t, err)

		client := newAsyncAuthClient(db)
		sess, err := client.asession(ctx)
		ormtest.AssertNoError(t, err)
		req := &authRequest{Session: sess}
		warn, err := alogin(ctx, db, req, nil)
		if warn == nil || !strings.Contains(warn.Error(), "Fallback to request.auser() when user is None will be removed.") {
			t.Fatalf("expected deprecation warning, got %v", warn)
		}
		if err == nil || !strings.Contains(err.Error(), "'HttpRequest' object has no attribute 'auser'") {
			t.Fatalf("expected missing auser error, got %v", err)
		}
	})

	suite.RunTestCase("AsyncAuthTest/test_alogin_without_user_anonymous_request", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := acreateUser(ctx, db, "testuser", "test@example.com", "testpw").Await(ctx)
		ormtest.AssertNoError(t, err)

		client := newAsyncAuthClient(db)
		sess, err := client.asession(ctx)
		ormtest.AssertNoError(t, err)
		req := &authRequest{
			Session: sess,
			AUser:   func(context.Context) (*AuthUser, error) { return nil, nil },
		}
		warn, err := alogin(ctx, db, req, nil)
		if warn == nil || !strings.Contains(warn.Error(), "Fallback to request.auser() when user is None will be removed.") {
			t.Fatalf("expected deprecation warning, got %v", warn)
		}
		if err == nil || !strings.Contains(err.Error(), "'AnonymousUser' object has no attribute '_meta'") {
			t.Fatalf("expected AnonymousUser error, got %v", err)
		}
	})

	suite.RunTestCase("AsyncAuthTest/test_alogin_without_user_authenticated_request", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		testUser, err := acreateUser(ctx, db, "testuser", "test@example.com", "testpw").Await(ctx)
		ormtest.AssertNoError(t, err)

		client := newAsyncAuthClient(db)
		sess, err := client.asession(ctx)
		ormtest.AssertNoError(t, err)
		req := &authRequest{
			Session: sess,
			User:    testUser,
			AUser:   func(context.Context) (*AuthUser, error) { return testUser, nil },
		}
		warn, err := alogin(ctx, db, req, nil)
		ormtest.AssertNoError(t, err)
		if warn == nil || !strings.Contains(warn.Error(), "Fallback to request.auser() when user is None will be removed.") {
			t.Fatalf("expected deprecation warning, got %v", warn)
		}
		user, anon, err := agetUser(ctx, db, req)
		ormtest.AssertNoError(t, err)
		if anon || user == nil || user.Username != testUser.Username {
			t.Fatalf("expected %q, got user=%+v anon=%v", testUser.Username, user, anon)
		}
	})

	suite.RunTestCase("AsyncAuthTest/test_alogout", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := acreateUser(ctx, db, "testuser", "test@example.com", "testpw").Await(ctx)
		ormtest.AssertNoError(t, err)

		client := newAsyncAuthClient(db)
		ok, err := client.alogin(ctx, "testuser", "testpw")
		ormtest.AssertNoError(t, err)
		if !ok {
			t.Fatal("expected alogin=true")
		}
		sess, err := client.asession(ctx)
		ormtest.AssertNoError(t, err)
		req := &authRequest{Session: sess}
		ormtest.AssertNoError(t, alogout(ctx, db, req))
		user, anon, err := agetUser(ctx, db, req)
		ormtest.AssertNoError(t, err)
		if !anon || user != nil {
			t.Fatalf("expected anonymous user after alogout, got %+v", user)
		}
	})

	suite.RunTestCase("AsyncAuthTest/test_client_alogout", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := acreateUser(ctx, db, "testuser", "test@example.com", "testpw").Await(ctx)
		ormtest.AssertNoError(t, err)

		client := newAsyncAuthClient(db)
		ok, err := client.alogin(ctx, "testuser", "testpw")
		ormtest.AssertNoError(t, err)
		if !ok {
			t.Fatal("expected alogin=true")
		}
		sess, err := client.asession(ctx)
		ormtest.AssertNoError(t, err)
		req := &authRequest{Session: sess}
		ormtest.AssertNoError(t, client.alogout(ctx))
		user, anon, err := agetUser(ctx, db, req)
		ormtest.AssertNoError(t, err)
		if !anon || user != nil {
			t.Fatalf("expected anonymous user after client.alogout, got %+v", user)
		}
	})

	suite.RunTestCase("AsyncAuthTest/test_change_password", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		testUser, err := acreateUser(ctx, db, "testuser", "test@example.com", "testpw").Await(ctx)
		ormtest.AssertNoError(t, err)

		client := newAsyncAuthClient(db)
		ok, err := client.alogin(ctx, "testuser", "testpw")
		ormtest.AssertNoError(t, err)
		if !ok {
			t.Fatal("expected alogin=true")
		}
		sess, err := client.asession(ctx)
		ormtest.AssertNoError(t, err)
		req := &authRequest{Session: sess, User: testUser}
		ormtest.AssertNoError(t, aupdateSessionAuthHash(ctx, db, req, testUser))
		user, anon, err := agetUser(ctx, db, req)
		ormtest.AssertNoError(t, err)
		if anon || user == nil || user.Username != testUser.Username {
			t.Fatalf("expected %q, got user=%+v anon=%v", testUser.Username, user, anon)
		}
	})

	suite.RunTestCase("AsyncAuthTest/test_invalid_login", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := acreateUser(ctx, db, "testuser", "test@example.com", "testpw").Await(ctx)
		ormtest.AssertNoError(t, err)

		client := newAsyncAuthClient(db)
		ok, err := client.alogin(ctx, "testuser", "")
		ormtest.AssertNoError(t, err)
		if ok {
			t.Fatal("expected invalid login to return false")
		}
	})

	suite.RunTestCase("AsyncAuthTest/test_client_aforce_login", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		testUser, err := acreateUser(ctx, db, "testuser", "test@example.com", "testpw").Await(ctx)
		ormtest.AssertNoError(t, err)

		client := newAsyncAuthClient(db)
		ormtest.AssertNoError(t, client.aforceLogin(ctx, testUser))
		sess, err := client.asession(ctx)
		ormtest.AssertNoError(t, err)
		req := &authRequest{Session: sess}
		user, anon, err := agetUser(ctx, db, req)
		ormtest.AssertNoError(t, err)
		if anon || user == nil || user.Username != testUser.Username {
			t.Fatalf("expected %q, got user=%+v anon=%v", testUser.Username, user, anon)
		}
	})

	suite.RunTestCase("AsyncAuthTest/test_client_aforce_login_backend", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		testUser, err := acreateUser(ctx, db, "testuser", "test@example.com", "testpw").Await(ctx)
		ormtest.AssertNoError(t, err)

		testUser.IsActive = false
		ormtest.AssertNoError(t, orm.ASave(ctx, db, testUser).Await(ctx))

		client := newAsyncAuthClient(db)
		ormtest.AssertNoError(t, client.aforceLogin(ctx, testUser, "django.contrib.auth.backends.AllowAllUsersModelBackend"))
		sess, err := client.asession(ctx)
		ormtest.AssertNoError(t, err)
		if sess.BackendName != "django.contrib.auth.backends.AllowAllUsersModelBackend" {
			t.Fatalf("unexpected backend %q", sess.BackendName)
		}
		req := &authRequest{Session: sess}
		user, anon, err := agetUser(ctx, db, req)
		ormtest.AssertNoError(t, err)
		if anon || user == nil || user.Username != testUser.Username {
			t.Fatalf("expected %q, got user=%+v anon=%v", testUser.Username, user, anon)
		}
	})
}
