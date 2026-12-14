package mutate

import "example.com/svc/internal/business/order/domain"

// RenameOrder updates an order's name.
func RenameOrder(order *domain.Order) {
	order.Rename()
}
