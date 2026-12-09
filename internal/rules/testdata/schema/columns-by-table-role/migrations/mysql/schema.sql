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
CREATE TABLE `shipment` ( -- want "aggregate table shipment lacks version and updated_at.*-- Role: projection"
  `id` varchar(36) NOT NULL COMMENT 'ID',
  `created_at` bigint NOT NULL COMMENT 'Created',
  PRIMARY KEY (`id`)
) ENGINE=InnoDB COMMENT='Shipments';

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
