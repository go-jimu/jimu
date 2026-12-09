# Runtime, errors and observability

These rules keep the runtime observable and safe to operate. They guard
engineering conventions, so each section states the target and its reason.

## err/oops-no-double-wrap

An error becomes an `oops` error once, where the module creates it or first
takes it over from a library, and passes up unchanged, so it carries one
stack trace and one set of context.

## log/no-pii-in-logs-or-oops

Keys in `slog` calls and `oops.With` name identifiers and outcomes
(`user_id`, `status`). Logs and error context are shared widely, so an
operator follows a record through its ID while secrets and personal data
stay in the systems that own them.

## log/use-ctx-and-logging-error

With a `ctx` in scope a log call uses the `*Context` form or `LogAttrs`, so
the trace and request attributes reach the record. Errors go through
`logging.Error(err)`, one attribute with the message and the oops context;
keys are snake_case, the form dashboards query.

## log/no-log-and-return-or-silent-drop

The code that handles an error logs it once, usually the transport adapter
or the runtime at the top; a best-effort event handler is where its errors
end, so it logs them.

## runtime/connect-server-hardening

`internal/pkg/connectrpc` keeps the shape `jimu new` generates: server
timeouts and `MaxHeaderBytes`, and `otelconnect` first among the
interceptors so access logs carry the span's IDs.

## runtime/no-log-full-option

The entry logs chosen `Option` fields one by one, as `jimu new` generates
it, because `Option` also holds DSNs and passwords.

## config/capability-and-topics-sync

`Option` in `cmd/<entry>`, the capability modules the entry runs and
`configs/<entry>/defaults.yml` agree field for section, and each
configuration type has a value-receiver `Validate() error`, as in the entry
`jimu new` generated. `kafka.topics` lists every kind bound with
`message.Bind`, because the consumer subscribes to exactly those topics.

## config/timeout-budgets

The shipped defaults keep three budgets: `kafka.max-poll-records ×
kafka.handler-timeout < 60s`, so a batch ends within the rebalance timeout;
`idempotency.retention >= lease`, so a finished request replays as long as
a running one holds its lease; `outbox.max-backoff >= min-backoff`.

## arch/forbidden-deps

A retired module gives way to the successor the diagnostic names (such as
`samber/oops` for `pkg/errors`), so the service has one way to do each
thing.

## test/no-prod-import-test-pkgs

`*test` packages (`mysqltest`, `outboxtest`, ...) serve `_test.go` files and
other test support packages, so containers and fakes stay in the test
graph.

## hygiene/readme-pointers

A comment citing `"<Heading>" in README.md` names a heading of the root
README word for word, so the pointer survives a reorganisation.

## health/retracted-deps

A full run asks the module proxy about the go-jimu modules in `go.mod`. A
retraction whose rationale starts with `[critical]` fails every run, so its fix ships first; other
retractions fail changes to `go.mod` and warn elsewhere; a deprecation
warns. `GOPROXY=off` skips the check, and an unreachable proxy fails only
with `CI=true`.
