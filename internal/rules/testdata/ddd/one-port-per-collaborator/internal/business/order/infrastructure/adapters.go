package infrastructure

import (
	"context"
	"net/http"

	"example.com/payclient"
	"github.com/go-jimu/contrib/transaction/xorm"
	"github.com/google/uuid"

	"example.com/svc/gen/billing/private/v1/billingv1connect"
	"example.com/svc/gen/stock/private/v1/stockv1connect"
	"example.com/svc/gen/stock/public/v1/stockpublicv1connect"
	"example.com/svc/internal/business/order/application"
	"example.com/svc/internal/business/order/domain"
)

type payments struct {
	client billingv1connect.BillingServiceClient
}

func (payments) Authorize(context.Context, string) error { return nil }

type refunds struct {
	client billingv1connect.BillingServiceClient
}

func (refunds) Refund(context.Context, string) error { return nil }

type invoices struct {
	client billingv1connect.BillingServiceClient
}

func (invoices) Invoice(context.Context, string) error { return nil }

type stock struct {
	client stockv1connect.StockServiceClient
	trace  uuid.UUID
}

func (stock) Reserve(context.Context, string) error { return nil }

type notifier struct{ client *http.Client }

func (notifier) Notify(context.Context, string) error { return nil }

type mailer struct{ client *http.Client }

func (mailer) Mail(context.Context, string) error { return nil }

type cards struct{ client *payclient.Client }

func (cards) Charge(context.Context, string) error { return nil }

func (cards) Debit(context.Context, string) error { return nil }

type orders struct{ db *xorm.DB }

func (orders) Save(context.Context, string) error { return nil }

type shipments struct{ db *xorm.DB }

func (shipments) SaveShipment(context.Context, string) error { return nil }

type catalog struct {
	client stockpublicv1connect.CatalogServiceClient
}

func (catalog) Describe(context.Context, string) error { return nil }

type gateway struct {
	stock   stockv1connect.StockServiceClient
	billing billingv1connect.BillingServiceClient
}

func (g gateway) Shelve(context.Context, string) error { return g.shelve(g.stock) }

func (g gateway) Audit(context.Context, string) error { return g.shelve(g.stock) }

func (g gateway) Post(context.Context, string) error { return g.shelve(g.billing) }

func (gateway) shelve(any) error { return nil }

var (
	_ domain.Catalog             = catalog{}
	_ application.ShelfAuditPort = gateway{}
	_ application.LedgerPort     = gateway{}
	_ domain.Payments            = payments{}
	_ domain.Refunds             = refunds{}
	_ application.BillingPort    = invoices{}
	_ domain.Stock               = stock{}
	_ domain.Notifier            = notifier{}
	_ domain.Mailer              = mailer{}
	_ application.CardPort       = cards{}
	_ application.WalletPort     = cards{}
	_ domain.OrderRepository     = orders{}
	_ domain.ShipmentRepository  = shipments{}
)
