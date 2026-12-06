package composite_pk

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/db/dberr"
	"github.com/jlmorton/gjango/db/types"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

func newCompositeSuite(t *testing.T) *ormtest.Suite {
	t.Helper()
	reg := orm.NewRegistry()
	assertNoErr(t, reg.Register(orm.ContentTypeMeta))
	assertNoErr(t, RegisterModels(reg))
	return ormtest.NewSuite(t, ormtest.Config{Registry: reg})
}

// CachedUser returns the cached User for the ForeignObject relation "user", or nil.
func (m *Comment) CachedUser() *User {
	if cached, ok := m.State().GetCachedField("user"); ok {
		if typed, ok := cached.(*User); ok {
			return typed
		}
	}
	return nil
}

// SetUser assigns the ForeignObject relation "user" on Comment (updating tenant_id and user_id).
func (m *Comment) SetUser(u *User) {
	if u == nil {
		m.UserID = types.None[int64]()
		m.State().SetCachedField("user", nil)
		return
	}
	m.TenantID = u.TenantID
	m.UserID = types.Some(u.ID)
	m.State().SetCachedField("user", u)
}

// GetUser retrieves the related User via the composite ForeignObject (tenant_id, user_id).
func (m *Comment) GetUser(ctx context.Context, db *conn.DB) (*User, error) {
	if cached, ok := m.State().GetCachedField("user"); ok {
		if cached == nil {
			return nil, nil
		}
		if typed, ok := cached.(*User); ok {
			return typed, nil
		}
	}
	if !m.UserID.Valid {
		m.State().SetCachedField("user", nil)
		return nil, nil
	}
	if db == nil {
		return nil, dberr.NewInterfaceError("database connection must not be nil", nil)
	}
	u, err := UserObjects(db).GetQuerySetForInstance(m).Get(ctx, orm.KV{
		"tenant_id": m.TenantID,
		"id":        m.UserID.V,
	})
	if err != nil {
		return nil, err
	}
	m.State().SetCachedField("user", u)
	return u, nil
}

// Comments returns the reverse RelatedManager for User.comments (Comment.user ForeignObject).
func (m *User) Comments(db *conn.DB) (*orm.RelatedManager, error) {
	return orm.NewRelatedManagerByName(db, m, "comments")
}

// String formatting helpers matching Django's __str__ for error assertions.
func (m *User) String() string {
	tStr := "None"
	if m.TenantID != 0 {
		tStr = fmt.Sprint(m.TenantID)
	}
	idStr := "None"
	if m.ID != 0 {
		idStr = fmt.Sprint(m.ID)
	}
	return fmt.Sprintf("User object ((%s, %s))", tStr, idStr)
}

func assertNoErr(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func assertErrContains(t *testing.T, err error, substr string) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected error containing %q, got nil", substr)
	}
	if substr != "" && !strings.Contains(err.Error(), substr) {
		t.Fatalf("expected error containing %q, got %q", substr, err.Error())
	}
}

func assertPKsEqual[T orm.Model](t *testing.T, got []T, want ...any) {
	t.Helper()
	if len(got) != len(want) {
		gotPKs := make([]any, len(got))
		for i, g := range got {
			gotPKs[i] = g.PK()
		}
		t.Fatalf("got %d items (%v), want %d (%v)", len(got), gotPKs, len(want), want)
	}
	for i := range got {
		if wantM, ok := want[i].(orm.Model); ok && orm.Equal(got[i], wantM) {
			continue
		}
		if !pkValuesEqual(got[i].PK(), want[i]) {
			gotPKs := make([]any, len(got))
			for j, g := range got {
				gotPKs[j] = g.PK()
			}
			t.Fatalf("item[%d] = %v, want %v (all got=%v)", i, got[i].PK(), want[i], gotPKs)
		}
	}
}

func pkValuesEqual(a, b any) bool {
	if sa, okA := orm.ToTupleAnySlice(a); okA {
		if sb, okB := orm.ToTupleAnySlice(b); okB {
			if len(sa) != len(sb) {
				return false
			}
			for i := range sa {
				if !pkValuesEqual(sa[i], sb[i]) {
					return false
				}
			}
			return true
		}
	}
	if ma, ok := a.(orm.Model); ok {
		a = ma.PK()
	}
	if mb, ok := b.(orm.Model); ok {
		b = mb.PK()
	}
	return fmt.Sprint(a) == fmt.Sprint(b)
}

func compositePK(vals ...any) []any {
	return vals
}

// serializeUserJSON serializes User slice in Django's fixture JSON format.
func serializeUsersJSON(users []*User) ([]byte, error) {
	type rec struct {
		Model  string         `json:"model"`
		PK     []any          `json:"pk"`
		Fields map[string]any `json:"fields"`
	}
	out := make([]rec, len(users))
	for i, u := range users {
		out[i] = rec{
			Model: "composite_pk.user",
			PK:    []any{u.TenantID, u.ID},
			Fields: map[string]any{
				"email":  u.Email,
				"id":     u.ID,
				"tenant": u.TenantID,
			},
		}
	}
	return json.Marshal(out)
}

// deserializeUsersJSON parses Django JSON fixture records for composite_pk.user.
func deserializeUsersJSON(data []byte) ([]*User, error) {
	type rec struct {
		Model  string         `json:"model"`
		PK     []any          `json:"pk"`
		Fields map[string]any `json:"fields"`
	}
	var recs []rec
	if err := json.Unmarshal(data, &recs); err != nil {
		return nil, err
	}
	out := make([]*User, 0, len(recs))
	for _, r := range recs {
		if len(r.PK) != 2 {
			return nil, fmt.Errorf("DeserializationError: composite pk requires 2 elements, got %d", len(r.PK))
		}
		u := NewUser()
		if err := u.SetPK(r.PK); err != nil {
			return nil, err
		}
		if e, ok := r.Fields["email"].(string); ok {
			u.Email = e
		}
		out = append(out, u)
	}
	return out, nil
}

func mustParseUUID(s string) types.UUID {
	u, err := types.ParseUUID(s)
	if err != nil {
		panic(err)
	}
	return u
}

// loadTenantFixture seeds the exact records from Django's tests/composite_pk/fixtures/tenant.json.
func loadTenantFixture(t *testing.T, ctx context.Context, db *conn.DB) {
	t.Helper()
	t1 := NewTenant()
	t1.ID = 1
	t1.Name = "Tenant 1"
	assertNoErr(t, t1.Save(ctx, db, orm.WithForceInsert()))

	t2 := NewTenant()
	t2.ID = 2
	t2.Name = "Tenant 2"
	assertNoErr(t, t2.Save(ctx, db, orm.WithForceInsert()))

	t3 := NewTenant()
	t3.ID = 3
	t3.Name = "Tenant 3"
	assertNoErr(t, t3.Save(ctx, db, orm.WithForceInsert()))

	for _, ud := range []struct {
		tenant int64
		id     int64
		email  string
	}{
		{1, 1, "user0001@example.com"},
		{1, 2, "user0002@example.com"},
		{2, 3, "user0003@example.com"},
		{2, 4, "user0004@example.com"},
	} {
		u := NewUser()
		u.TenantID = ud.tenant
		u.ID = ud.id
		u.Email = ud.email
		assertNoErr(t, u.Save(ctx, db, orm.WithForceInsert()))
	}

	p1 := NewPost()
	p1.TenantID = 2
	p1.ID = mustParseUUID("11111111-1111-1111-1111-111111111111")
	assertNoErr(t, p1.Save(ctx, db, orm.WithForceInsert()))

	p2 := NewPost()
	p2.TenantID = 2
	p2.ID = mustParseUUID("ffffffff-ffff-ffff-ffff-ffffffffffff")
	assertNoErr(t, p2.Save(ctx, db, orm.WithForceInsert()))

	ts := NewTimeStamped()
	ts.ID = 1
	ts.Created = time.Date(2022, 1, 12, 5, 55, 14, 956000000, time.UTC)
	ts.Text = ""
	assertNoErr(t, ts.Save(ctx, db, orm.WithForceInsert()))
}

// ensure slices import is used.
var _ = slices.Equal[[]int64]
