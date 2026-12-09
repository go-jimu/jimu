-- Owner: order
CREATE TABLE `order` (`id` varchar(36) NOT NULL COMMENT 'ID') COMMENT='Orders';

-- Owner: billing
CREATE TABLE `invoice` (`id` varchar(36) NOT NULL COMMENT 'ID') COMMENT='Invoices';

-- Owner: outbox
CREATE TABLE `outbox_records` (`id` varchar(64) NOT NULL);
