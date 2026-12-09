-- Owner: order
-- ClickHouse types are outside the MySQL precheck.
CREATE TABLE `visit` (`at` DateTime COMMENT 'At') ENGINE = MergeTree ORDER BY at; -- allowed
