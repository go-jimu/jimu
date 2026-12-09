package domain

// Money is a value object with a factory.
type Money struct {
	Cents int64
}

// NewMoney creates money.
func NewMoney(cents int64) Money { return Money{Cents: cents} }
