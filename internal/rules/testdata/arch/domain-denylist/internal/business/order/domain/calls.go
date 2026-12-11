package domain

import (
	"log/slog" // want `internal/business/order/domain imports log/slog and uses slog.Info\. Domain reports through a logger`
	"net/http" // want `internal/business/order/domain imports net/http \(net/http\) and uses http.Client\. The domain model describes how a capability is reached`
)

// Fetch calls another system from the model.
func Fetch(c *http.Client, url string) {
	slog.Info("fetching")
	_, _ = c.Get(url)
}
