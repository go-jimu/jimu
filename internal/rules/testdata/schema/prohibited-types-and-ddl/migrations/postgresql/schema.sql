-- Owner: order
CREATE TABLE refund (
  id TEXT COLLATE "C" NOT NULL PRIMARY KEY CHECK (char_length(id) <= 36), -- allowed
  account_id TEXT NOT NULL REFERENCES account (id), -- want "table refund declares a foreign key"
  amount REAL NOT NULL, -- want "column refund.amount is REAL.*NUMERIC"
  total DOUBLE PRECISION NOT NULL, -- want "column refund.total is DOUBLE"
  rate FLOAT8 NOT NULL, -- want "column refund.rate is DOUBLE"
  fee MONEY NOT NULL, -- want "column refund.fee is MONEY"
  cents NUMERIC(12,2) NOT NULL, -- allowed
  code CHAR(3) NOT NULL, -- want "column refund.code is CHAR.*TEXT with a CHECK"
  label VARCHAR(64) NOT NULL, -- want "column refund.label is VARCHAR"
  note CHARACTER VARYING(64) NOT NULL, -- want "column refund.note is VARCHAR"
  seq BIGSERIAL NOT NULL, -- want "column refund.seq is BIGSERIAL.*GENERATED ALWAYS AS IDENTITY"
  number BIGINT GENERATED ALWAYS AS IDENTITY, -- allowed
  seen_at TIMESTAMP NOT NULL, -- want "column refund.seen_at is TIMESTAMP.*TIMESTAMPTZ"
  local_at TIMESTAMP(3) WITHOUT TIME ZONE NOT NULL, -- want "column refund.local_at is TIMESTAMP"
  open_at TIME WITH TIME ZONE NOT NULL, -- want "column refund.open_at is TIMETZ"
  paid_at TIMESTAMPTZ NOT NULL, -- allowed
  made_at TIMESTAMP WITH TIME ZONE NOT NULL, -- allowed
  day DATE NOT NULL, -- allowed
  "timestamp" BIGINT NOT NULL, -- allowed: a column named like a type
  state SMALLINT NOT NULL, -- allowed
  payload JSONB -- allowed
);
CREATE INDEX refund_day_idx ON refund (day) WHERE state = 1; -- allowed

CREATE TYPE refund_state AS ENUM ('open', 'paid'); -- want "migrations/postgresql/schema.sql has CREATE TYPE. Columns use the database's own types"

CREATE MATERIALIZED VIEW refund_total AS SELECT 1; -- want "has CREATE VIEW"

CREATE OR REPLACE FUNCTION one() RETURNS int LANGUAGE sql AS 'SELECT 1'; -- want "has CREATE FUNCTION"
