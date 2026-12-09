# Fingerprints leave secrets out

`idempotency.Fingerprint` digests the request fields a retry repeats, and
the digest is stored in `idempotency_records`. The fingerprinted value is a
dedicated struct holding the non-secret fields; passwords, tokens and
credentials stay out of it, since an unsalted digest of a secret is open to
guessing.

## Example

```go
type createUserFingerprint struct {
	Name  string `json:"name"`
	Email string `json:"email"`
}

fingerprint, err := idempotency.Fingerprint(createUserFingerprint{Name: user.Name, Email: user.Email})
```

## Moving existing code

- Declare a fingerprint struct with the identifying, non-secret fields of
  the command, and fingerprint that instead of the command itself.
