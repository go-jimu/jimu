package application

import (
	_ "connectrpc.com/connect/v2" // want "move the handler into transport/connectrpc"
	_ "go.uber.org/fx"            // want "keep the constructor a plain function"
)
