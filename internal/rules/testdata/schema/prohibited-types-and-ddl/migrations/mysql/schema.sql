-- Owner: order
CREATE TABLE `payment` (
  `id` varchar(36) NOT NULL COMMENT 'ID', -- allowed
  `account_id` varchar(36) NOT NULL COMMENT 'Account' REFERENCES `account` (`id`), -- want "table payment declares a foreign key"
  `amount` float NOT NULL COMMENT 'Amount', -- want "column payment.amount is FLOAT.*decimal"
  `total` DOUBLE NOT NULL COMMENT 'Total', -- want "column payment.total is DOUBLE"
  `state` enum('open', 'paid') NOT NULL COMMENT 'State', -- want "column payment.state is ENUM.*tinyint"
  `tags` set('a', 'b') NOT NULL COMMENT 'Tags', -- want "column payment.tags is SET"
  `paid_at` datetime NOT NULL COMMENT 'Paid at', -- want "column payment.paid_at is DATETIME"
  `seen_at` timestamp NOT NULL COMMENT 'Seen at', -- want "column payment.seen_at is TIMESTAMP"
  `day` date NOT NULL COMMENT 'Settlement day; a ''date'' is fine', -- allowed
  `datetime` bigint NOT NULL COMMENT 'A column named like a type', -- allowed
  `price` decimal(12,2) GENERATED ALWAYS AS (`amount` * 1) VIRTUAL COMMENT 'Price', -- allowed
  PRIMARY KEY (`id`),
  CONSTRAINT `fk_payment_account` FOREIGN KEY (`account_id`) REFERENCES `account` (`id`) -- want "table payment declares a foreign key"
) ENGINE=InnoDB COMMENT='Payments, ENUM and FLOAT in a comment are fine'
PARTITION BY HASH (`id`) PARTITIONS 4;

CREATE TRIGGER `payment_touch` BEFORE INSERT ON `payment` FOR EACH ROW SET NEW.amount = 1; -- want "migrations/mysql/schema.sql has CREATE TRIGGER"

CREATE VIEW `payment_total` AS SELECT 1; -- want "has CREATE VIEW"

CREATE PROCEDURE `payment_purge`() DELETE FROM `payment`; -- want "has CREATE PROCEDURE"

CREATE FUNCTION `one`() RETURNS int DETERMINISTIC RETURN 1; -- want "has CREATE FUNCTION"

CREATE EVENT `payment_expire` ON SCHEDULE EVERY 1 DAY DO DELETE FROM `payment`; -- want "has CREATE EVENT"

CREATE INDEX `idx_day` ON `payment` (`day`); -- allowed
