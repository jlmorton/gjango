package from_db_value

import (
	"context"

	"github.com/jlmorton/gjango/db/backend"
	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/db/types"
	"github.com/jlmorton/gjango/orm"
)

// Cash represents Django's Cash(decimal.Decimal) custom wrapper.
type Cash struct {
	types.Decimal
	Currency string
	Vendor   string
}

// AsDecimal returns the underlying types.Decimal for model assignment.
func (c Cash) AsDecimal() types.Decimal {
	return c.Decimal
}

// CashField mirrors Django's CashField(models.DecimalField) with FromDBValue.
type CashField struct {
	*orm.DecimalField
}

// FromDBValue converts the raw database decimal value into Cash and records connection vendor.
func (f *CashField) FromDBValue(val any, expr orm.Expression, b backend.Backend) (any, error) {
	if val == nil {
		return nil, nil
	}
	base, err := f.DecimalField.FromDBValue(val, expr, b)
	if err != nil {
		return nil, err
	}
	dec, ok := base.(types.Decimal)
	if !ok {
		return base, nil
	}
	vendor := ""
	if b != nil {
		vendor = b.Vendor()
	}
	return Cash{
		Decimal:  dec,
		Currency: "USD",
		Vendor:   vendor,
	}, nil
}

// Clone returns a copy of CashField.
func (f *CashField) Clone() orm.Field {
	return &CashField{DecimalField: f.DecimalField.Clone().(*orm.DecimalField)}
}

// GetCol returns a Col referencing this CashField as target and output field.
func (f *CashField) GetCol(alias string) *orm.Col {
	return orm.NewCol(alias, f, f)
}

func init() {
	for i, f := range CashModelMeta.LocalFields {
		if df, ok := f.(*orm.DecimalField); ok && df.Name() == "cash" {
			CashModelMeta.LocalFields[i] = &CashField{DecimalField: df}
			break
		}
	}
}

// GetCash returns the Cash value for CashModel, refreshing from db if deferred.
func (m *CashModel) GetCash(ctx context.Context, db *conn.DB) (Cash, error) {
	if m.State().IsDeferred("cash") {
		if err := m.RefreshFromDB(ctx, db, orm.WithRefreshFields("cash")); err != nil {
			return Cash{}, err
		}
	}
	if v, ok := m.State().GetFromDBValue("cash"); ok {
		if c, ok := v.(Cash); ok {
			return c, nil
		}
	}
	return Cash{Decimal: m.Cash, Currency: "USD"}, nil
}
