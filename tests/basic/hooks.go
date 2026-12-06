package basic

import (
	"context"
	"fmt"

	"github.com/go-django-orm/go-django-orm/db/conn"
	"github.com/go-django-orm/go-django-orm/orm"
)

// String implements fmt.Stringer matching Django's Article.__str__.
func (m *Article) String() string {
	return m.Headline
}

// StringViaDB implements Django's SelfRef.__str__ behavior (ticket #20278),
// which intentionally queries SelfRef.objects.get(selfref=self).pk.
func (m *SelfRef) StringViaDB(ctx context.Context, db *conn.DB) (string, error) {
	sr, err := SelfRefObjects(db).Get(ctx, orm.KV{"selfref": m})
	if err != nil {
		return "", err
	}
	return fmt.Sprint(sr.PK()), nil
}
