package domain

import (
	_ "github.com/pkg/errors"  // want "internal/business/order/domain imports github.com/pkg/errors, a retired module. The service builds on github.com/samber/oops, the maintained successor. Replace the import with github.com/samber/oops"
	_ "github.com/samber/oops" // allowed
)
