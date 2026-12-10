-- Intent: add a day index and a total view.
-- Compatibility: additive.
-- Reversal: drop them.
CREATE INDEX `idx_day` ON `payment` (`day`); -- allowed

CREATE OR REPLACE VIEW `payment_total` AS SELECT 1; -- want "migrations/mysql/patches/0001_payment_total.sql has CREATE VIEW"

CREATE TRIGGER `payment_touch` BEFORE INSERT ON `payment` FOR EACH ROW SET NEW.amount = 1; -- want "has CREATE TRIGGER"
