-- Owner: order
-- The Order Aggregate.
CREATE TABLE `order` ( -- allowed
  `id` varchar(36) NOT NULL COMMENT 'ID',
  `version` int unsigned NOT NULL DEFAULT '1' COMMENT 'Version',
  `created_at` bigint NOT NULL COMMENT 'Created',
  `updated_at` bigint NOT NULL COMMENT 'Updated',
  `deleted_at` bigint NOT NULL DEFAULT '0' COMMENT 'Deleted',
  PRIMARY KEY (`id`)
) ENGINE=InnoDB COMMENT='Orders';

-- Owner: order
-- Role: aggregate
-- Invoices, written out like the default role.
CREATE TABLE `invoice` ( -- allowed
  `id` varchar(36) NOT NULL COMMENT 'ID',
  `version` int unsigned NOT NULL DEFAULT '1' COMMENT 'Version',
  `created_at` bigint NOT NULL COMMENT 'Created',
  `updated_at` bigint NOT NULL COMMENT 'Updated',
  PRIMARY KEY (`id`)
) ENGINE=InnoDB COMMENT='Invoices';

-- Owner: order
-- Role: aggregate
CREATE TABLE `refund` ( -- want "aggregate table refund lacks version"
  `id` varchar(36) NOT NULL COMMENT 'ID',
  `created_at` bigint NOT NULL COMMENT 'Created',
  `updated_at` bigint NOT NULL COMMENT 'Updated',
  PRIMARY KEY (`id`)
) ENGINE=InnoDB COMMENT='Refunds';

-- Owner: order
CREATE TABLE `shipment` ( -- want "aggregate table shipment lacks version and updated_at.*-- Role: projection"
  `id` varchar(36) NOT NULL COMMENT 'ID',
  `created_at` bigint NOT NULL COMMENT 'Created',
  PRIMARY KEY (`id`)
) ENGINE=InnoDB COMMENT='Shipments';

-- Owner: order
CREATE TABLE `patrol` ( -- want "aggregate table patrol lacks id\\..*Rename the primary key column project_id of patrol to id, in expand-contract steps when it stores an aggregate"
  `project_id` varchar(36) NOT NULL COMMENT 'Project',
  `version` int unsigned NOT NULL DEFAULT '1' COMMENT 'Version',
  `created_at` bigint NOT NULL COMMENT 'Created',
  `updated_at` bigint NOT NULL COMMENT 'Updated',
  PRIMARY KEY (`project_id`)
) ENGINE=InnoDB COMMENT='Patrols';

-- Owner: order
CREATE TABLE `directory` ( -- want "aggregate table directory lacks id and updated_at\\..*Make id the primary key of directory and keep owner_key and name as a unique key, and add updated_at"
  `owner_key` varchar(36) NOT NULL COMMENT 'Owner',
  `name` varchar(64) NOT NULL COMMENT 'Name',
  `version` int unsigned NOT NULL DEFAULT '1' COMMENT 'Version',
  `created_at` bigint NOT NULL COMMENT 'Created',
  PRIMARY KEY (`owner_key`, `name`)
) ENGINE=InnoDB COMMENT='Directories';

-- Owner: order
-- Role: child
-- Order lines, saved with their Order.
CREATE TABLE `order_items` ( -- allowed
  `order_id` varchar(36) NOT NULL COMMENT 'Order',
  `sku` varchar(64) NOT NULL COMMENT 'SKU',
  `quantity` int unsigned NOT NULL COMMENT 'Quantity',
  PRIMARY KEY (`order_id`, `sku`)
) ENGINE=InnoDB COMMENT='Order lines';

-- Owner: order
-- Role: append-only
-- Every status an Order passed through.
CREATE TABLE `order_audit` ( -- allowed
  `id` varchar(36) NOT NULL COMMENT 'ID',
  `order_id` varchar(36) NOT NULL COMMENT 'Order',
  `status` tinyint NOT NULL COMMENT 'Status',
  `created_at` bigint NOT NULL COMMENT 'Recorded',
  PRIMARY KEY (`id`)
) ENGINE=InnoDB COMMENT='Order audit log';

-- Owner: order
-- Role: append-only
CREATE TABLE `order_events` ( -- want "append-only table order_events lacks created_at.*-- Role: child"
  `id` varchar(36) NOT NULL COMMENT 'ID',
  `payload` json NOT NULL COMMENT 'Payload',
  PRIMARY KEY (`id`)
) ENGINE=InnoDB COMMENT='Order events';

-- Owner: order
-- Role: lookup
CREATE TABLE `order_codes` ( -- want "table order_codes declares -- Role: lookup"
  `code` varchar(16) NOT NULL COMMENT 'Code',
  PRIMARY KEY (`code`)
) ENGINE=InnoDB COMMENT='Order codes';

-- Owner: order
-- Role: projection
-- Daily orders, projected from OrderPlaced.
CREATE TABLE `order_daily` ( -- allowed
  `day` date NOT NULL COMMENT 'Day',
  `orders` bigint NOT NULL COMMENT 'Orders',
  PRIMARY KEY (`day`)
) ENGINE=InnoDB COMMENT='Daily orders';

-- Owner: order
CREATE TABLE `idempotency_records` ( -- allowed
  scope       VARCHAR(191) NOT NULL,
  idem_key    VARCHAR(191) NOT NULL,
  fingerprint VARCHAR(128) NOT NULL,
  status      TINYINT      NOT NULL,
  response    LONGBLOB,
  owner       VARCHAR(191) NOT NULL,
  attempt     INT          NOT NULL,
  lease_until BIGINT       NOT NULL,
  created_at  BIGINT       NOT NULL,
  updated_at  BIGINT       NOT NULL,
  expires_at  BIGINT       NOT NULL,
  PRIMARY KEY (scope, idem_key),
  KEY idx_expires_at (expires_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;
