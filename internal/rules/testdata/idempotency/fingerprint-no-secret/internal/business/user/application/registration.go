// Package application holds the user use cases.
package application

import "github.com/go-jimu/components/idempotency"

type registration struct {
	Name  string `json:"name"`
	Email string `json:"email"`
}

type login struct {
	Name     string `json:"name"`
	Password string `json:"password"`
}

// Fingerprints digests the requests.
func Fingerprints(name, email, password string) (string, string, error) {
	safe, err := idempotency.Fingerprint(registration{Name: name, Email: email}) // allowed
	if err != nil {
		return "", "", err
	}
	unsafe, err := idempotency.Fingerprint(login{Name: name, Password: password}) // want `the idempotency fingerprint includes Password`
	return safe, unsafe, err
}
