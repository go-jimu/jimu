# Style conventions

House conventions that sit outside the design principles, kept where agents
drift from them. Each section states the convention and its reason; the
generated service follows every one.

## err/oops-at-origin

An error becomes an `oops` error once, where it starts: where the module
creates it, or where it first takes it over from a library. From there it
passes up unchanged, so it carries one stack trace and one set of context.
A method that delegates to the method of the same name on what it wraps,
such as a `Read` over an `io.Reader`, returns that method's error as it is,
so callers still compare sentinels such as `io.EOF`; a function of the same
name takes the error over and wraps it.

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
end, so it logs them. A path that logs a tolerated error and returns nil
handles it there; a path that logs an error and then returns it logs twice.

## wiring/no-init

State is built in constructors that fx provides, so setup runs in the order
the entry composes, its errors stop startup, and tests replace it; an
`init()` runs before all of that.

## fsm/state-label-format

A state label reads `<aggregate>.<state>` in lowercase snake_case, such as
`order.paid`, so a stored state or a log line names the aggregate it
belongs to.

## schema/patch-header

Each patch segment opens with `Intent`, `Compatibility` and `Reversal`
lines, as `jimu add context` writes them, so a reviewer sees which expand or
contract step it takes and how to undo it (see `expand-contract`).

## schema/prohibited-types-and-ddl

MySQL columns use exact types: `decimal` or `bigint` minor units for money,
`tinyint` or `varchar` for states, `bigint` epoch milliseconds or `date`
for time. PostgreSQL columns use `NUMERIC` or integers, `SMALLINT` or
`TEXT` for states, `TIMESTAMPTZ` or `DATE` for time, `UUID` for a UUID such
as an Aggregate's ID, `TEXT` with a `CHECK` on `char_length` for text and
identity columns for generated keys. Tables refer to each other by ID columns whose integrity the
owning context keeps in code, so a context can take its tables with it, and
behaviour such as triggers or views becomes use cases or projection tables.

## hygiene/readme-pointers

A comment citing `"<Heading>" in README.md` names a heading of the root
README word for word, so the pointer survives a reorganisation.
