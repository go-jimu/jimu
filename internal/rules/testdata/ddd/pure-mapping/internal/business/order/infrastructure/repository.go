package infrastructure

import "context"

type repository struct{}

func (r *repository) load(ctx context.Context, id string) (*orderDO, error) {
	return &orderDO{ID: id}, nil
}

type orderRepository struct{}
