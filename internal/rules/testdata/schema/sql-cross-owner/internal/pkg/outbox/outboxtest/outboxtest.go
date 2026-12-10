// Package outboxtest holds what the outbox tests share.
package outboxtest

const truncateOrders = "DELETE FROM `order`" // allowed: a test support package builds the state its test needs
