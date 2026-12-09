package infrastructure

import "github.com/go-jimu/components/message"

type billingACL struct {
	publisher message.Publisher // allowed: an ACL may send commands to another service
}
