package skeleton_test

import (
	"testing"

	"github.com/go-jimu/jimu/internal/skeleton"
)

func TestBufVersionPrefersTheServicePin(t *testing.T) {
	if got, err := skeleton.BufVersion("v9.9.9"); err != nil || got != "v9.9.9" {
		t.Errorf("BufVersion(v9.9.9) = %q, %v; want the service's pin", got, err)
	}
	if got, err := skeleton.BufVersion(""); err != nil || got != "v1.67.0" {
		t.Errorf("BufVersion(\"\") = %q, %v; want the skeleton Makefile's v1.67.0", got, err)
	}
}
