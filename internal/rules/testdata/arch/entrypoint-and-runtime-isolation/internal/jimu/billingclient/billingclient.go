// Package billingclient calls another service's billing API from the shared runtime.
package billingclient

import (
	_ "example.com/billingidl/billing/public/v1/billingv1connect" // want "an RPC contract from another module.*a Port it declares"
)
