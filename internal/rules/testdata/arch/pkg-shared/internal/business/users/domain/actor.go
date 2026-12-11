// Package domain is the users model.
package domain

// Actor is who acts on a User.
type Actor struct {
	UserID           string
	PlatformOperator bool
}
