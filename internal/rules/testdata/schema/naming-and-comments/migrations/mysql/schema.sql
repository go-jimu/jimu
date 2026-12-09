-- Owner: order
CREATE TABLE `order_line` ( -- allowed
  `id` varchar(36) NOT NULL COMMENT 'ID; it''s a UUIDv7',
  `sku` varchar(32) NOT NULL COMMENT 'SKU',
  `note` varchar(32) NOT NULL DEFAULT '', -- want "column order_line.note has no COMMENT"
  PRIMARY KEY (`id`),
  UNIQUE KEY `uniq_sku` (`sku`(8) DESC),
  KEY `idx_note` (`note`),
  KEY `by_sku` (`sku`), -- want "index by_sku on order_line is named without the idx_ prefix"
  UNIQUE KEY `idx_note_sku` (`note`, `sku`), -- want "index idx_note_sku on order_line is named without the uniq_ prefix"
  INDEX (`note`) -- want "an index on order_line has no name"
) ENGINE=InnoDB COMMENT='Order lines';

-- Owner: order
CREATE TABLE `OrderNote` ( -- want "table OrderNote is not lower snake_case.*Rename it to order_note"
  `id` varchar(36) NOT NULL COMMENT 'ID'
) ENGINE=InnoDB COMMENT='Notes';

-- Owner: order
CREATE TABLE `order_items` ( -- want "table order_items reads as plural.*Rename it to order_item"
  `id` varchar(36) NOT NULL COMMENT 'ID'
) ENGINE=InnoDB COMMENT='Items';

-- Owner: order
CREATE TABLE `order_status` ( -- want "table order_status has no COMMENT"
  `id` varchar(36) NOT NULL COMMENT 'ID'
) ENGINE=InnoDB;

-- Owner: order
-- The contrib inbox store's table is checked against the store only.
CREATE TABLE `inbox_records` ( -- allowed
  consumer     VARCHAR(191) NOT NULL,
  message_id   VARCHAR(191) NOT NULL,
  processed_at BIGINT       NOT NULL,
  PRIMARY KEY (consumer, message_id),
  KEY idx_processed_at (processed_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;
