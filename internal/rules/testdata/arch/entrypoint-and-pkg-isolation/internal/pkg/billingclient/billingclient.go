// Package billingclient calls another service's billing API from the shared runtime.
package billingclient

import (
	_ "example.com/billingidl/billing/public/v1/billingv1connect" // want "another service's RPC contract.*Declare a Port"
)
