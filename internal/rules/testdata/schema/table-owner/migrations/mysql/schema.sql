-- The complete current schema.

-- Owner: order
-- The Order Aggregate.
CREATE TABLE `order` ( -- allowed
  `id` varchar(36) NOT NULL COMMENT 'ID',
  PRIMARY KEY (`id`)
) ENGINE=InnoDB COMMENT='Orders';

-- Owner: outbox
CREATE TABLE `outbox_records` ( -- allowed
  `id` varchar(64) NOT NULL
) ENGINE=InnoDB;

-- The Invoice Aggregate.
CREATE TABLE `invoice` ( -- want "table invoice in migrations/mysql/schema.sql has no -- Owner: line"
  `id` varchar(36) NOT NULL COMMENT 'ID'
) ENGINE=InnoDB COMMENT='Invoices';

-- Owner: billing
CREATE TABLE `payment` ( -- want "table payment names owner billing, which is neither a bounded context nor an internal/pkg/runtime package"
  `id` varchar(36) NOT NULL COMMENT 'ID'
) ENGINE=InnoDB COMMENT='Payments';

-- Owner:
CREATE TABLE `refund` ( -- want "table refund has an empty -- Owner: line"
  `id` varchar(36) NOT NULL COMMENT 'ID'
) ENGINE=InnoDB COMMENT='Refunds';
