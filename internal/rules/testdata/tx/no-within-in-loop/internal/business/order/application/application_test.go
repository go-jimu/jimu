package application

import (
	"context"
	"testing"
)

func TestSaveOnceForEachOrder(t *testing.T) {
	a := &Application{}
	for _, id := range []string{"a", "b"} {
		if err := a.saveOnce(context.Background(), id); err != nil {
			t.Fatal(err)
		}
	}
}
