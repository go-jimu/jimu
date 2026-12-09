# Logs and error context carry identifiers

Keys in `slog` calls, logger methods and `oops.With` name identifiers and
outcomes, such as `user_id`, `order_id` and `status`. Log records and error
context are stored and shared widely, so secrets and personal data
(passwords, tokens, DSNs, authorization headers, email addresses, phone
numbers) stay out of them, and an operator follows a record through its ID.

## Example

```go
logger.InfoContext(ctx, "user registered", slog.String("user_id", user.ID))
return oops.With("user_id", cmd.UserID).Wrap(err)
```

## Moving existing code

- Replace the sensitive key and value with the record's ID.
- A value needed for debugging: log a redacted form under a neutral key,
  such as the email's domain under `email_domain`.
