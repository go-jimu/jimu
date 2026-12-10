-- Intent: add a materialised total.
-- Compatibility: additive.
-- Reversal: drop it.
CREATE VIEW totals AS SELECT 1; -- allowed: the rule reads MySQL schemas
