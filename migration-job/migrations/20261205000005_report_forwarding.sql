-- +goose Up
-- Reports sent to other servers, and from them (roadmap row 177 of
-- anahita-web).

-- A report from another server has no person behind it: reporter_id is 0
-- and reporter_server is the server's name. One report a server a case, as
-- one a person: the unique key takes both. A report sent on, to the
-- reported thing's own server or to Bluesky, says where and when.
ALTER TABLE abuse_reports
    ADD COLUMN `reporter_server` varchar(255) NOT NULL DEFAULT '' AFTER `reporter_id`,
    ADD COLUMN `forwarded_to` varchar(255) NOT NULL DEFAULT '' AFTER `rule_profile_id`,
    ADD COLUMN `forwarded_at` datetime DEFAULT NULL AFTER `forwarded_to`,
    DROP KEY `idx_abuse_reports_case_reporter`,
    ADD UNIQUE KEY `idx_abuse_reports_case_reporter` (`case_id`, `reporter_id`, `reporter_server`);

-- +goose Down
DELETE FROM abuse_reports WHERE reporter_server <> '';
ALTER TABLE abuse_reports
    DROP KEY `idx_abuse_reports_case_reporter`,
    ADD UNIQUE KEY `idx_abuse_reports_case_reporter` (`case_id`, `reporter_id`),
    DROP COLUMN `forwarded_at`,
    DROP COLUMN `forwarded_to`,
    DROP COLUMN `reporter_server`;
