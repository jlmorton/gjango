package custom_methods

import (
	"context"
	"fmt"
	"time"

	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/db/types"
	"github.com/jlmorton/gjango/orm"
)

func (m *Article) String() string {
	return m.Headline
}

func (m *Article) WasPublishedToday() bool {
	return m.PubDate == types.DateFromTime(time.Now())
}

func (m *Article) ArticlesFromSameDay1(db *conn.DB) *orm.QuerySet[*Article] {
	return ArticleObjects(db).Filter(orm.KV{"pub_date": m.PubDate}).Exclude(orm.KV{"id": m.ID})
}

func (m *Article) ArticlesFromSameDay2(ctx context.Context, db *conn.DB) ([]*Article, error) {
	ops := db.Backend().Operations()
	table := ops.QuoteName("custom_methods_article")
	colID := ops.QuoteName("id")
	colHeadline := ops.QuoteName("headline")
	colPubDate := ops.QuoteName("pub_date")
	q := fmt.Sprintf(
		"SELECT %s, %s, %s FROM %s WHERE %s = %s AND %s != %s",
		colID, colHeadline, colPubDate, table, colPubDate, ops.Placeholder(1), colID, ops.Placeholder(2),
	)
	rows, err := db.QueryContext(ctx, q, m.PubDate, m.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*Article
	for rows.Next() {
		var id int64
		var headline string
		var pubDateRaw any
		if err := rows.Scan(&id, &headline, &pubDateRaw); err != nil {
			return nil, err
		}
		a := NewArticle()
		a.State().Adding = false
		a.ID = id
		a.Headline = headline
		if err := a.SetFieldValue("pub_date", pubDateRaw); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}
