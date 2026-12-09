package infrastructure

import (
	"net"
	"net/http"
	"os"

	"example.com/svc/internal/business/order/domain"
)

func orderFromAudit(data *orderDO) *domain.Order {
	status := http.StatusText(http.StatusOK) // allowed: a value helper of net/http
	if ip := net.ParseIP(data.Status); ip != nil {
		status = ip.String() // allowed: a value method of net.IP
	}
	if _, err := os.Stat(data.ID); err != nil { // want `orderFromAudit calls os.Stat`
		status = "missing"
	}
	if host, err := os.Hostname(); err == nil { // want `orderFromAudit calls os.Hostname`
		status = host
	}
	return &domain.Order{ID: data.ID, Status: status}
}
