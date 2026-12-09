-- want "the service uses inboxxorm.Store and no schema.sql creates inbox_records"
-- Owner: order
CREATE TABLE `order` ( -- allowed
  `id` varchar(36) NOT NULL COMMENT 'ID',
  `total_cents` bigint NOT NULL COMMENT 'Total',
  `version` int NOT NULL COMMENT 'Version'
) COMMENT='Orders';

-- Owner: outbox
CREATE TABLE `outbox_records` ( -- allowed
  id              VARCHAR(64)  NOT NULL,
  handler         VARCHAR(191) NOT NULL,
  events          LONGTEXT     NOT NULL,
  event_count     INT          NOT NULL,
  progress        INT          NOT NULL,
  status          TINYINT      NOT NULL,
  attempts        INT          NOT NULL,
  lease_owner     VARCHAR(191) NOT NULL,
  lease_until     BIGINT       NOT NULL,
  next_attempt_at BIGINT       NOT NULL,
  last_error      MEDIUMTEXT   NOT NULL,
  trace           TEXT         NOT NULL,
  created_at      BIGINT       NOT NULL,
  updated_at      BIGINT       NOT NULL,
  PRIMARY KEY (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;

-- Owner: idempotency
CREATE TABLE `idempotency_records` ( -- want "table idempotency_records differs from idempotencyxorm.Store: missing expires_at, extra expire_at"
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
  expire_at   BIGINT       NOT NULL,
  PRIMARY KEY (scope, idem_key)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;
