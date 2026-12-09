-- The complete current schema.

-- Owner: order
-- The Order Aggregate.
CREATE TABLE `order` (
  `id` varchar(36) NOT NULL COMMENT 'ID',
  `a` int NOT NULL DEFAULT 0 COMMENT 'A',
  `b` int NOT NULL DEFAULT 0 COMMENT 'B',
  `c` int NOT NULL DEFAULT 0 COMMENT 'C',
  PRIMARY KEY (`id`)
) ENGINE=InnoDB COMMENT='Orders';
