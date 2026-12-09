// Package application holds the order use cases.
package application

import "example.com/svc/internal/business/order/domain"

// Place creates orders.
func Place(id string) (*domain.Order, *domain.Order, error) {
	created, err := domain.NewOrder(id) // allowed
	if err != nil {
		return nil, nil, err
	}
	return created, &domain.Order{ID: id}, nil // want `domain.Order is built outside domain without its factory`
}
