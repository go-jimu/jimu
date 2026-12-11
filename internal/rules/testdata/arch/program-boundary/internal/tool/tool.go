// Package tool repairs orders from the command line.
package tool

import _ "example.com/svc/internal/business/order" // global `^internal/tool, which cmd/tool runs, imports internal/business/order\. A program beside the service depends on the service.s contexts or runtime`
