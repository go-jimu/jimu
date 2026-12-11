// Package identity holds who acts.
package identity

// Actor is who acts on the service.
type Actor struct { // global `^internal/pkg/identity declares Actor, a name the domain of order, users declares too\. The name belongs to a context's ubiquitous language.*Move the concept into the context that owns it`
	UserID string
}

// Session is how long a login lasts.
type Session struct { // allowed: a name every domain leaves free
	Minutes int
}

type actor struct{} // allowed: an unexported type
