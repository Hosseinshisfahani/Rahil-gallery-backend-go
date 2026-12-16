-- Shared automatic SMS rules and their editable message templates.
BEGIN;

CREATE TABLE sms_automations (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    event_type   VARCHAR(40) NOT NULL UNIQUE,
    enabled      BOOLEAN NOT NULL DEFAULT FALSE,
    sender       VARCHAR(20) NOT NULL CHECK (btrim(sender) <> ''),
    send_time    TIME WITHOUT TIME ZONE NOT NULL DEFAULT '09:00',
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_by   UUID REFERENCES users (id) ON DELETE SET NULL,
    CHECK (btrim(event_type) <> ''),
    CHECK (send_time < TIME '24:00')
);

CREATE TABLE sms_templates (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    automation_id   UUID NOT NULL REFERENCES sms_automations (id) ON DELETE CASCADE,
    message         TEXT NOT NULL CHECK (char_length(btrim(message)) BETWEEN 1 AND 900),
    enabled         BOOLEAN NOT NULL DEFAULT TRUE,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_by      UUID REFERENCES users (id) ON DELETE SET NULL
);

CREATE INDEX idx_sms_templates_automation_id ON sms_templates (automation_id);

-- Store the initial settings without activating any SMS sending.
INSERT INTO sms_automations (event_type, sender, send_time, enabled)
VALUES ('birthday', '1000009540', '09:00', FALSE);

INSERT INTO sms_templates (automation_id, message, enabled)
SELECT id, '{name} عزیز، تولدتان مبارک! برایتان سالی پر از شادی و درخشش آرزو می‌کنیم. گالری راحیل', TRUE
FROM sms_automations
WHERE event_type = 'birthday';

COMMIT;
