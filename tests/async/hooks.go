package async

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"sync"

	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/db/dberr"
	"github.com/jlmorton/gjango/orm"
)

func newAsyncRegistry() *orm.Registry {
	reg := orm.NewRegistry()
	_ = RegisterModels(reg)
	_ = reg.Register(AuthUserMeta, AuthSessionMeta)
	_ = reg.Finalize()
	return reg
}

// --- AuthUser & AuthSession for AsyncAuthTest ---

// AuthUser represents django.contrib.auth.models.User for AsyncAuthTest.
type AuthUser struct {
	orm.BaseModel
	ID       int64
	Username string
	Email    string
	Password string
	IsActive bool
}

func (u *AuthUser) ModelMeta() *orm.ModelMeta { return AuthUserMeta }
func (u *AuthUser) PK() any                  { return u.ID }
func (u *AuthUser) SetPK(val any) error      { return u.SetFieldValue("id", val) }

func (u *AuthUser) GetFieldValue(attname string) (any, error) {
	switch attname {
	case "id":
		return u.ID, nil
	case "username":
		return u.Username, nil
	case "email":
		return u.Email, nil
	case "password":
		return u.Password, nil
	case "is_active":
		return u.IsActive, nil
	}
	return nil, dberr.NewFieldDoesNotExistError("User", attname, "", nil)
}

func (u *AuthUser) SetFieldValue(attname string, val any) error {
	switch attname {
	case "id":
		if val == nil {
			u.ID = 0
			return nil
		}
		v, err := _dgoToInt64(val)
		if err != nil {
			return err
		}
		u.ID = v
		return nil
	case "username":
		if val == nil {
			u.Username = ""
			return nil
		}
		u.Username = fmt.Sprint(val)
		return nil
	case "email":
		if val == nil {
			u.Email = ""
			return nil
		}
		u.Email = fmt.Sprint(val)
		return nil
	case "password":
		if val == nil {
			u.Password = ""
			return nil
		}
		u.Password = fmt.Sprint(val)
		return nil
	case "is_active":
		if val == nil {
			u.IsActive = false
			return nil
		}
		switch v := val.(type) {
		case bool:
			u.IsActive = v
		case int64:
			u.IsActive = v != 0
		case int:
			u.IsActive = v != 0
		case string:
			b, err := strconv.ParseBool(strings.TrimSpace(v))
			if err != nil {
				return err
			}
			u.IsActive = b
		default:
			n, err := _dgoToInt64(val)
			if err != nil {
				return err
			}
			u.IsActive = n != 0
		}
		return nil
	}
	return dberr.NewFieldDoesNotExistError("User", attname, "", nil)
}

func (u *AuthUser) SetPassword(raw string) {
	u.Password = "hashed:" + raw
}

func (u *AuthUser) CheckPassword(raw string) bool {
	return u.Password == "hashed:"+raw
}

func (u *AuthUser) GetSessionAuthHash() string {
	return "hash:" + u.Password
}

func (u *AuthUser) Save(ctx context.Context, db *conn.DB, opts ...orm.SaveOption) error {
	return orm.Save(ctx, db, u, opts...)
}

var AuthUserMeta = &orm.ModelMeta{
	AppLabel:   "auth",
	ModelName:  "user",
	ObjectName: "User",
	DBTable:    "async_auth_user",
	Managed:    true,
	ManagedSet: true,
	LocalFields: []orm.Field{
		orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated()),
		orm.NewCharField("username", orm.WithMaxLength(150), orm.WithUnique()),
		orm.NewCharField("email", orm.WithMaxLength(254), orm.WithBlank()),
		orm.NewCharField("password", orm.WithMaxLength(128)),
		orm.NewBooleanField("is_active", orm.WithDefault(true)),
	},
	New: func() orm.Model {
		u := &AuthUser{IsActive: true}
		u.State().Adding = true
		return u
	},
}

func AuthUserObjects(db *conn.DB) *orm.Manager[*AuthUser] {
	return orm.NewManager[*AuthUser](db, AuthUserMeta)
}

func acreateUser(ctx context.Context, db *conn.DB, username, email, password string) orm.AsyncResult[*AuthUser] {
	return AuthUserObjects(db).ACreate(ctx, orm.KV{
		"username":  username,
		"email":     email,
		"password":  "hashed:" + password,
		"is_active": true,
	})
}

// AuthSession represents a persistent session row for AsyncAuthTest.
type AuthSession struct {
	orm.BaseModel
	SessionKey  string
	UserID      int64
	AuthHash    string
	BackendName string
}

func (s *AuthSession) ModelMeta() *orm.ModelMeta { return AuthSessionMeta }
func (s *AuthSession) PK() any                  { return s.SessionKey }
func (s *AuthSession) SetPK(val any) error      { return s.SetFieldValue("session_key", val) }

func (s *AuthSession) GetFieldValue(attname string) (any, error) {
	switch attname {
	case "session_key":
		return s.SessionKey, nil
	case "user_id":
		return s.UserID, nil
	case "auth_hash":
		return s.AuthHash, nil
	case "backend_name":
		return s.BackendName, nil
	}
	return nil, dberr.NewFieldDoesNotExistError("AuthSession", attname, "", nil)
}

func (s *AuthSession) SetFieldValue(attname string, val any) error {
	switch attname {
	case "session_key":
		if val == nil {
			s.SessionKey = ""
			return nil
		}
		s.SessionKey = fmt.Sprint(val)
		return nil
	case "user_id":
		if val == nil {
			s.UserID = 0
			return nil
		}
		v, err := _dgoToInt64(val)
		if err != nil {
			return err
		}
		s.UserID = v
		return nil
	case "auth_hash":
		if val == nil {
			s.AuthHash = ""
			return nil
		}
		s.AuthHash = fmt.Sprint(val)
		return nil
	case "backend_name":
		if val == nil {
			s.BackendName = ""
			return nil
		}
		s.BackendName = fmt.Sprint(val)
		return nil
	}
	return dberr.NewFieldDoesNotExistError("AuthSession", attname, "", nil)
}

var AuthSessionMeta = &orm.ModelMeta{
	AppLabel:   "sessions",
	ModelName:  "session",
	ObjectName: "AuthSession",
	DBTable:    "async_auth_session",
	Managed:    true,
	ManagedSet: true,
	LocalFields: []orm.Field{
		orm.NewCharField("session_key", orm.WithMaxLength(64), orm.WithPrimaryKey()),
		orm.NewBigIntegerField("user_id", orm.WithDefault(int64(0))),
		orm.NewCharField("auth_hash", orm.WithMaxLength(256), orm.WithBlank()),
		orm.NewCharField("backend_name", orm.WithMaxLength(256), orm.WithBlank()),
	},
	New: func() orm.Model {
		s := &AuthSession{}
		s.State().Adding = true
		return s
	},
}

func AuthSessionObjects(db *conn.DB) *orm.Manager[*AuthSession] {
	return orm.NewManager[*AuthSession](db, AuthSessionMeta)
}

func randomSessionKey() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

type authRequest struct {
	Session *AuthSession
	User    *AuthUser
	AUser   func(context.Context) (*AuthUser, error)
}

type asyncAuthClient struct {
	db      *conn.DB
	session *AuthSession
}

func newAsyncAuthClient(db *conn.DB) *asyncAuthClient {
	return &asyncAuthClient{db: db}
}

func (c *asyncAuthClient) asession(ctx context.Context) (*AuthSession, error) {
	if c.session == nil {
		s := &AuthSession{SessionKey: randomSessionKey()}
		s.State().Adding = true
		if err := orm.ASave(ctx, c.db, s).Await(ctx); err != nil {
			return nil, err
		}
		c.session = s
	} else if c.session.SessionKey != "" {
		fresh, err := AuthSessionObjects(c.db).AGet(ctx, orm.KV{"session_key": c.session.SessionKey}).Await(ctx)
		if err == nil {
			c.session = fresh
		}
	}
	return c.session, nil
}

func (c *asyncAuthClient) alogin(ctx context.Context, username, password string) (bool, error) {
	user, err := aauthenticate(ctx, c.db, username, password)
	if err != nil || user == nil {
		return false, err
	}
	sess, err := c.asession(ctx)
	if err != nil {
		return false, err
	}
	req := &authRequest{Session: sess}
	if _, err := alogin(ctx, c.db, req, user); err != nil {
		return false, err
	}
	c.session = req.Session
	return true, nil
}

func (c *asyncAuthClient) aforceLogin(ctx context.Context, user *AuthUser, backendName ...string) error {
	sess, err := c.asession(ctx)
	if err != nil {
		return err
	}
	req := &authRequest{Session: sess}
	bn := "ModelBackend"
	if len(backendName) > 0 && backendName[0] != "" {
		bn = backendName[0]
	}
	sess.UserID = user.ID
	sess.AuthHash = user.GetSessionAuthHash()
	sess.BackendName = bn
	if err := orm.ASave(ctx, c.db, sess).Await(ctx); err != nil {
		return err
	}
	c.session = req.Session
	return nil
}

func (c *asyncAuthClient) alogout(ctx context.Context) error {
	sess, err := c.asession(ctx)
	if err != nil {
		return err
	}
	req := &authRequest{Session: sess}
	return alogout(ctx, c.db, req)
}

func aauthenticate(ctx context.Context, db *conn.DB, username, password string) (*AuthUser, error) {
	user, err := AuthUserObjects(db).AGet(ctx, orm.KV{"username": username}).Await(ctx)
	if err != nil {
		if errors.Is(err, dberr.ErrObjectDoesNotExist) {
			return nil, nil
		}
		return nil, err
	}
	if !user.IsActive || !user.CheckPassword(password) {
		return nil, nil
	}
	return user, nil
}

var errFallbackRequestAUserWarning = errors.New("Fallback to request.auser() when user is None will be removed.")

func alogin(ctx context.Context, db *conn.DB, req *authRequest, user *AuthUser) (warning error, err error) {
	if user == nil {
		warning = errFallbackRequestAUserWarning
		if req.AUser == nil {
			return warning, errors.New("'HttpRequest' object has no attribute 'auser'")
		}
		u, uerr := req.AUser(ctx)
		if uerr != nil {
			return warning, uerr
		}
		if u == nil {
			return warning, errors.New("'AnonymousUser' object has no attribute '_meta'")
		}
		user = u
	}
	if req.Session == nil {
		req.Session = &AuthSession{SessionKey: randomSessionKey()}
		req.Session.State().Adding = true
	}
	req.Session.UserID = user.ID
	req.Session.AuthHash = user.GetSessionAuthHash()
	req.Session.BackendName = "ModelBackend"
	req.User = user
	return warning, orm.ASave(ctx, db, req.Session).Await(ctx)
}

func alogout(ctx context.Context, db *conn.DB, req *authRequest) error {
	if req.Session != nil && req.Session.SessionKey != "" {
		_, _ = AuthSessionObjects(db).Filter(orm.KV{"session_key": req.Session.SessionKey}).ADelete(ctx).Await(ctx)
		req.Session.SessionKey = ""
		req.Session.UserID = 0
		req.Session.AuthHash = ""
	}
	req.User = nil
	return nil
}

func agetUser(ctx context.Context, db *conn.DB, req *authRequest) (*AuthUser, bool, error) {
	if req.Session == nil || req.Session.SessionKey == "" {
		return nil, true, nil
	}
	sess, err := AuthSessionObjects(db).AGet(ctx, orm.KV{"session_key": req.Session.SessionKey}).Await(ctx)
	if err != nil {
		if errors.Is(err, dberr.ErrObjectDoesNotExist) {
			req.Session.SessionKey = ""
			return nil, true, nil
		}
		return nil, true, err
	}
	if sess.UserID == 0 {
		return nil, true, nil
	}
	user, err := AuthUserObjects(db).AGet(ctx, orm.KV{"id": sess.UserID}).Await(ctx)
	if err != nil {
		if errors.Is(err, dberr.ErrObjectDoesNotExist) {
			return nil, true, nil
		}
		return nil, true, err
	}
	if sess.AuthHash != user.GetSessionAuthHash() {
		// Session invalidated by password change: flush session.
		_, _ = AuthSessionObjects(db).Filter(orm.KV{"session_key": sess.SessionKey}).ADelete(ctx).Await(ctx)
		req.Session.SessionKey = ""
		req.Session.UserID = 0
		req.Session.AuthHash = ""
		return nil, true, nil
	}
	return user, false, nil
}

func aupdateSessionAuthHash(ctx context.Context, db *conn.DB, req *authRequest, user *AuthUser) error {
	if req.Session == nil || user == nil {
		return nil
	}
	req.Session.AuthHash = user.GetSessionAuthHash()
	return orm.ASave(ctx, db, req.Session).Await(ctx)
}

// --- Async/View/Cache test helpers for async/tests.py ---

type asyncCacheStore struct {
	mu    sync.Mutex
	items map[string]any
}

func newAsyncCacheStore() *asyncCacheStore {
	return &asyncCacheStore{items: make(map[string]any)}
}

type asyncUnsafeContextKey struct{}

var errSynchronousOnlyOperation = errors.New("You cannot call this from an async context - use a thread or sync_to_async.")

func withAsyncContext(ctx context.Context) context.Context {
	return context.WithValue(ctx, asyncUnsafeContextKey{}, true)
}

func isAsyncContext(ctx context.Context) bool {
	v, _ := ctx.Value(asyncUnsafeContextKey{}).(bool)
	return v
}

func checkAsyncUnsafe(ctx context.Context) error {
	if isAsyncContext(ctx) && os.Getenv("DJANGO_ALLOW_ASYNC_UNSAFE") != "true" {
		return errSynchronousOnlyOperation
	}
	return nil
}

type viewHandler interface {
	ViewIsAsync() bool
}

type syncTestView struct{}

func (v *syncTestView) ViewIsAsync() bool { return false }
func (v *syncTestView) Get() string       { return "Hello (sync) world!" }
func (v *syncTestView) Options() (string, bool) {
	return "HTTP/1.1 200 OK", false
}
func (v *syncTestView) MethodNotAllowed() (int, bool) {
	return 405, false
}

type asyncTestView struct{}

func (v *asyncTestView) ViewIsAsync() bool { return true }
func (v *asyncTestView) GetAsync(ctx context.Context) orm.AsyncResult[string] {
	return orm.GoAsync(ctx, func(context.Context) (string, error) {
		return "Hello (async) world!", nil
	})
}
func (v *asyncTestView) Options(ctx context.Context) (orm.AsyncResult[string], bool) {
	return orm.GoAsync(ctx, func(context.Context) (string, error) {
		return "HTTP/1.1 200 OK", nil
	}), true
}
func (v *asyncTestView) MethodNotAllowed(ctx context.Context) (orm.AsyncResult[int], bool) {
	return orm.GoAsync(ctx, func(context.Context) (int, error) {
		return 405, nil
	}), true
}
