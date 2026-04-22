-- +goose Up
-- +goose StatementBegin

ALTER TABLE `account_sync_sources`
    ADD COLUMN `protocol` VARCHAR(32) NOT NULL DEFAULT 'sub2api_admin' AFTER `name`,
    ADD COLUMN `base_path` VARCHAR(64) NOT NULL DEFAULT '/api/v1' AFTER `base_url`,
    ADD COLUMN `admin_key_enc` TEXT NULL AFTER `base_path`;

UPDATE `account_sync_sources`
SET `protocol` = 'sub2api_admin',
    `base_path` = '/api/v1',
    `admin_key_enc` = CASE
        WHEN `admin_key_enc` IS NULL OR `admin_key_enc` = '' THEN `sync_key_enc`
        ELSE `admin_key_enc`
    END
WHERE `deleted_at` IS NULL;

DELETE FROM `system_settings`
WHERE `k` IN ('account.sync_api_enabled', 'account.sync_api_key');

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin

ALTER TABLE `account_sync_sources`
    DROP COLUMN `admin_key_enc`,
    DROP COLUMN `base_path`,
    DROP COLUMN `protocol`;

INSERT INTO `system_settings` (`k`, `v`, `description`) VALUES
    ('account.sync_api_enabled', 'false', '账号同步 API 总开关'),
    ('account.sync_api_key', '', '账号同步 API 共享密钥')
ON DUPLICATE KEY UPDATE `v` = VALUES(`v`);

-- +goose StatementEnd
