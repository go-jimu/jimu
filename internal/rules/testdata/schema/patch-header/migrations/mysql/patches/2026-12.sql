ALTER TABLE `order` ADD COLUMN `a` int NOT NULL DEFAULT 0 COMMENT 'A'; -- want "patch statements start before an Intent header"

-- Intent: orders carry b. -- allowed
-- Compatibility: b has a default.
-- Reversal: ALTER TABLE `order` DROP COLUMN `b`;
ALTER TABLE `order` ADD COLUMN `b` int NOT NULL DEFAULT 0 COMMENT 'B';

-- Intent: orders carry c. -- want "patch segment lacks Compatibility and Reversal headers"
ALTER TABLE `order` ADD COLUMN `c` int NOT NULL DEFAULT 0 COMMENT 'C';
