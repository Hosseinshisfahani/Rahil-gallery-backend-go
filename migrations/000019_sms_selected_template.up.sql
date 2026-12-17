BEGIN;
ALTER TABLE sms_templates
    ADD CONSTRAINT sms_templates_automation_template_unique UNIQUE (automation_id, id);
ALTER TABLE sms_automations
    ADD COLUMN selected_template_id UUID,
    ADD CONSTRAINT sms_automations_selected_template_fk
        FOREIGN KEY (id, selected_template_id)
        REFERENCES sms_templates (automation_id, id)
        ON DELETE SET NULL (selected_template_id);
-- Select automatically only when exactly one enabled birthday template exists.
UPDATE sms_automations AS a
SET selected_template_id = (
    SELECT t.id FROM sms_templates AS t WHERE t.automation_id = a.id AND t.enabled LIMIT 1
)
WHERE a.event_type = 'birthday'
  AND (SELECT COUNT(*) FROM sms_templates AS t WHERE t.automation_id = a.id AND t.enabled) = 1;
ALTER TABLE sms_birthday_log ADD COLUMN provider_message_id VARCHAR(40);
COMMIT;
