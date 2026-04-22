-- +goose Up
-- +goose StatementBegin

CREATE TABLE IF NOT EXISTS `account_sync_sources` (
    `id`            BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    `name`          VARCHAR(128)    NOT NULL,
    `base_url`      VARCHAR(255)    NOT NULL,
    `sync_key_enc`  TEXT            NOT NULL,
    `enabled`       TINYINT(1)      NOT NULL DEFAULT 1,
    `notes`         VARCHAR(500)    NOT NULL DEFAULT '',
    `created_at`    DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP,
    `updated_at`    DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    `deleted_at`    DATETIME        NULL,
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_name` (`name`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='上游账号同步来源';

ALTER TABLE `oai_accounts`
    ADD COLUMN `source_kind`             VARCHAR(32)  NOT NULL DEFAULT 'manual' AFTER `status`,
    ADD COLUMN `sync_source_id`          BIGINT UNSIGNED NULL                    AFTER `source_kind`,
    ADD COLUMN `sync_source_account_id`  BIGINT UNSIGNED NULL                    AFTER `sync_source_id`,
    ADD COLUMN `auto_sync_enabled`       TINYINT(1)   NOT NULL DEFAULT 0         AFTER `sync_source_account_id`,
    ADD COLUMN `last_source_sync_at`     DATETIME     NULL                       AFTER `auto_sync_enabled`,
    ADD COLUMN `last_source_sync_error`  VARCHAR(500) NOT NULL DEFAULT ''        AFTER `last_source_sync_at`;

ALTER TABLE `oai_accounts`
    DROP INDEX `uk_email`,
    ADD INDEX `idx_email` (`email`),
    ADD UNIQUE KEY `uk_sync_source_account` (`sync_source_id`, `sync_source_account_id`);

INSERT INTO `system_settings` (`k`, `v`, `description`) VALUES
    ('account.sync_api_enabled', 'false', '是否开启机器对机器账号同步 API'),
    ('account.sync_api_key', '', '账号同步 API 的共享密钥')
ON DUPLICATE KEY UPDATE `k` = VALUES(`k`);

-- +goose StatementEnd


-- +goose Down
-- +goose StatementBegin

DELETE FROM `system_settings` WHERE `k` IN (
    'account.sync_api_enabled',
    'account.sync_api_key'
);

ALTER TABLE `oai_accounts`
    DROP INDEX `uk_sync_source_account`,
    DROP INDEX `idx_email`,
    ADD UNIQUE KEY `uk_email` (`email`),
    DROP COLUMN `last_source_sync_error`,
    DROP COLUMN `last_source_sync_at`,
    DROP COLUMN `auto_sync_enabled`,
    DROP COLUMN `sync_source_account_id`,
    DROP COLUMN `sync_source_id`,
    DROP COLUMN `source_kind`;

DROP TABLE IF EXISTS `account_sync_sources`;

-- +goose StatementEnd
