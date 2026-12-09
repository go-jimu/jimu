# Test support packages serve tests

Packages whose name ends in `test` (`mysqltest`, `outboxtest`, `inboxtest`,
`idempotencytest`, `transactiontest`, `httptest`, `fxtest`, ...) provide
fakes, containers and recorders for tests. They are imported from `_test.go`
files, and from other test support packages. Production binaries then hold
production code alone, and test dependencies stay in the test graph.

## Example

```go
// internal/business/order/application/application_test.go
package application_test

import (
	"github.com/go-jimu/components/transaction"
	"github.com/go-jimu/components/transaction/transactiontest"
)

func TestPlace(t *testing.T) {
	driver := new(transactiontest.Driver)
	manager, err := transaction.NewManager(driver)
	if err != nil {
		t.Fatal(err)
	}
	app := application.New(manager, newFakeOrders())
	if err := app.Place(t.Context(), application.PlaceCommand{Amount: 100}); err != nil {
		t.Fatal(err)
	}
	if driver.Last().State() != transactiontest.Committed {
		t.Error("Place commits its transaction")
	}
}
```

## Moving existing code

- A fake wired in production code: move it into a `_test.go` file, or into
  a test support package of your own named `<thing>test`.
- A helper that production code needs too: copy the part production needs
  into the production package; the test support package keeps the rest.
