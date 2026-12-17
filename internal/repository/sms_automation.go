package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/rahil-gallery/rahil-gallery-server/internal/model"
)

type SMSAutomationRepository struct {
	pool *pgxpool.Pool
}

func NewSMSAutomationRepository(pool *pgxpool.Pool) *SMSAutomationRepository {
	return &SMSAutomationRepository{pool: pool}
}

func (r *SMSAutomationRepository) Get(ctx context.Context, event string) (*model.SMSAutomation, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	result, err := getSMSAutomation(ctx, tx, event)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return result, nil
}

func (r *SMSAutomationRepository) Update(ctx context.Context, event string, input model.SMSAutomationSettings, actor model.ID) (*model.SMSAutomation, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	const q = `
UPDATE sms_automations
SET enabled = $2, sender = $3, send_time = $4::text::time,
    selected_template_id = COALESCE($6::uuid, selected_template_id),
    updated_at = NOW(), updated_by = $5
WHERE event_type = $1
  AND ($6::uuid IS NULL OR EXISTS (
      SELECT 1 FROM sms_templates WHERE automation_id = sms_automations.id
      AND id = $6 AND enabled
  ))`
	tag, err := tx.Exec(ctx, q, event, input.Enabled, input.Sender, input.SendTime, actor, input.SelectedTemplateID)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM sms_automations WHERE event_type = $1)`, event).Scan(&exists); err != nil {
			return nil, err
		}
		if !exists {
			return nil, model.ErrNotFound
		}
		return nil, fmt.Errorf("%w: select an enabled template belonging to this automation", model.ErrInvalidInput)
	}
	result, err := getSMSAutomation(ctx, tx, event)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return result, nil
}

func getSMSAutomation(ctx context.Context, tx pgx.Tx, event string) (*model.SMSAutomation, error) {
	const q = `
SELECT id, event_type, enabled, sender, LEFT(send_time::text, 5),
       created_at, updated_at, updated_by, selected_template_id
FROM sms_automations
WHERE event_type = $1`
	a := &model.SMSAutomation{Templates: make([]model.SMSTemplate, 0)}
	err := tx.QueryRow(ctx, q, event).Scan(
		&a.ID, &a.EventType, &a.Enabled, &a.Sender, &a.SendTime,
		&a.CreatedAt, &a.UpdatedAt, &a.UpdatedBy, &a.SelectedTemplateID,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, model.ErrNotFound
	}
	if err != nil {
		return nil, err
	}

	rows, err := tx.Query(ctx, `
SELECT id, automation_id, message, enabled, created_at, updated_at, updated_by
FROM sms_templates
WHERE automation_id = $1
ORDER BY created_at, id`, a.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		template, err := scanSMSTemplate(rows)
		if err != nil {
			return nil, err
		}
		a.Templates = append(a.Templates, *template)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return a, nil
}

func (r *SMSAutomationRepository) CreateTemplate(ctx context.Context, event string, input model.SMSTemplateInput, actor model.ID) (*model.SMSTemplate, error) {
	const q = `
INSERT INTO sms_templates (automation_id, message, enabled, updated_by)
SELECT id, $2::text, $3::boolean, $4::uuid
FROM sms_automations
WHERE event_type = $1
RETURNING id, automation_id, message, enabled, created_at, updated_at, updated_by`
	return scanSMSTemplate(r.pool.QueryRow(ctx, q, event, input.Message, input.Enabled, actor))
}

func (r *SMSAutomationRepository) UpdateTemplate(ctx context.Context, event string, id model.ID, input model.SMSTemplateInput, actor model.ID) (*model.SMSTemplate, error) {
	const q = `
UPDATE sms_templates
SET message = $3, enabled = $4, updated_at = NOW(), updated_by = $5
WHERE id = $2 AND automation_id = (SELECT id FROM sms_automations WHERE event_type = $1)
RETURNING id, automation_id, message, enabled, created_at, updated_at, updated_by`
	return scanSMSTemplate(r.pool.QueryRow(ctx, q, event, id, input.Message, input.Enabled, actor))
}

func (r *SMSAutomationRepository) DeleteTemplate(ctx context.Context, event string, id model.ID) error {
	const q = `
DELETE FROM sms_templates
WHERE id = $2 AND automation_id = (SELECT id FROM sms_automations WHERE event_type = $1)`
	tag, err := r.pool.Exec(ctx, q, event, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return model.ErrNotFound
	}
	return nil
}

func scanSMSTemplate(row interface{ Scan(...any) error }) (*model.SMSTemplate, error) {
	var t model.SMSTemplate
	err := row.Scan(&t.ID, &t.AutomationID, &t.Message, &t.Enabled, &t.CreatedAt, &t.UpdatedAt, &t.UpdatedBy)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, model.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &t, nil
}
