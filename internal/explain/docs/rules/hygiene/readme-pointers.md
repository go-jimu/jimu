# Comments cite README headings that exist

A comment that sends the reader to `"<Heading>" in README.md` names a
heading of the module root's `README.md` word for word, so the pointer
leads somewhere after the README is reorganised.

Comments in every Go file of the module are checked, tests included, with
line breaks inside a comment read as spaces. Headings count outside fenced
code blocks only.

## Example

```go
// Stop drains in-flight requests before closing the listener; see
// "Shutdown" in README.md.
func (s *Server) Stop(ctx context.Context) error {
	return s.http.Shutdown(ctx)
}
```

```markdown
## Shutdown
```

## Moving existing code

- After renaming a README section, update every comment that cites the old
  heading (`grep -rn 'in README.md'`).
- When the section is gone, either restore it or rewrite the comment to
  explain the point in place.
