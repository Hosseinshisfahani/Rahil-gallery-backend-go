BEGIN;
ALTER TABLE sms_birthday_log DROP COLUMN provider_message_id;
ALTER TABLE sms_automations DROP CONSTRAINT sms_automations_selected_template_fk;
ALTER TABLE sms_automations DROP COLUMN selected_template_id;
ALTER TABLE sms_templates DROP CONSTRAINT sms_templates_automation_template_unique;
COMMIT;
