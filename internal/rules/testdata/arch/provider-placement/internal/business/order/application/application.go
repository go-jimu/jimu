package application

import (
	_ "connectrpc.com/connect/v2" // want "Serve the contract from a handler in transport, or call it"
	_ "go.uber.org/fx"            // want "Keep the constructor a plain function"
)
