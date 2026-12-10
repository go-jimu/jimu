-- Intent: a type for refund states.
-- Compatibility: additive.
-- Reversal: drop the type.
CREATE TYPE refund_state AS ENUM ('open', 'paid'); -- want "patches/0001_refund_state.sql has CREATE TYPE"
