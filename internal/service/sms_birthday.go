package service

import (
	"context"
	"errors"
	"log"
	"sync"
	"time"

	"github.com/rahil-gallery/rahil-gallery-server/internal/model"
)

type BirthdayStore interface {
	ListBirthdayToday(context.Context, time.Time) ([]model.BirthdayRecipient, error)
	ClaimBirthday(context.Context, model.ID, time.Time) (bool, error)
	FinishBirthday(context.Context, model.ID, time.Time, string, string, string) error
}

type BirthdaySettingsReader interface {
	Get(context.Context, string) (*model.SMSAutomation, error)
}

type BirthdayRunner struct {
	Customers BirthdayStore
	Settings  BirthdaySettingsReader
	SMS       model.DirectSMSProvider

	mu               sync.Mutex
	lastCompletedDay string
}

func (r *BirthdayRunner) Run(ctx context.Context, now time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.SMS == nil {
		return nil
	}
	if _, noop := r.SMS.(*NoopProvider); noop {
		return nil
	}

	// Settings are reread on every tick, including after a completed run.
	a, err := r.Settings.Get(ctx, model.SMSBirthdayEvent)
	if err != nil {
		return err
	}
	if !a.Enabled || now.Format("15:04") < a.SendTime {
		return nil
	}
	dayKey := now.Format("2006-01-02")
	if r.lastCompletedDay == dayKey {
		return nil
	}
	template, err := selectedBirthdayTemplate(a)
	if err != nil {
		return err
	}
	day := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	recipients, err := r.Customers.ListBirthdayToday(ctx, day)
	if err != nil {
		return err
	}
	var sent, skippedInvalid, skippedDuplicate, failed int
	for _, rec := range recipients {
		if err := ctx.Err(); err != nil {
			return err
		}
		claimed, err := r.Customers.ClaimBirthday(ctx, rec.ID, day)
		if err != nil {
			return err
		}
		if !claimed {
			skippedDuplicate++
			continue
		}
		result, err := sendBirthdayMessage(ctx, r.SMS, a.Sender, template.Message, rec.Phone, rec.FirstName)
		status, detail := BirthdayStatusSent, ""
		switch {
		case errors.Is(err, model.ErrInvalidReceptor):
			status, detail = BirthdayStatusSkippedInvalidPhone, "invalid phone"
			skippedInvalid++
		case err != nil:
			status, detail = BirthdayStatusFailed, err.Error()
			failed++
		default:
			sent++
		}
		// Record the outcome even if the run deadline expired during submission.
		recordCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		recordErr := r.Customers.FinishBirthday(recordCtx, rec.ID, day, status, detail, result.MessageID)
		cancel()
		if recordErr != nil {
			return recordErr
		}
	}
	r.lastCompletedDay = dayKey
	log.Printf("birthday_sms_run candidates=%d sent=%d skipped_invalid=%d skipped_dup=%d failed=%d",
		len(recipients), sent, skippedInvalid, skippedDuplicate, failed)
	return nil
}
