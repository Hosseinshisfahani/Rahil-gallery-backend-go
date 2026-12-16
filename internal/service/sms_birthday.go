package service

import (
	"context"
	"log"
	"strings"
	"time"
	"unicode"

	"github.com/rahil-gallery/rahil-gallery-server/internal/model"
	"github.com/rahil-gallery/rahil-gallery-server/internal/repository"
)

type BirthdayRunner struct {
	Customers *repository.Repository
	SMS       model.Provider
	Sender    string
	Message   string
}

func (r *BirthdayRunner) Run(ctx context.Context, now time.Time) error {
	if _, noop := r.SMS.(*NoopProvider); noop {
		return nil
	}
	day := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	recs, err := r.Customers.ListBirthdayToday(ctx, day)
	if err != nil {
		return err
	}

	var sent, skippedInvalid, skippedDup, failed int
	for _, rec := range recs {
		claimed, err := r.Customers.ClaimBirthday(ctx, rec.ID, day, BirthdayStatusFailed)
		if err != nil {
			return err
		}
		if !claimed {
			skippedDup++
			continue
		}

		receptor, err := model.NormalizeReceptor(rec.Phone)
		if err != nil {
			skippedInvalid++
			if err := r.Customers.FinishBirthday(ctx, rec.ID, day, BirthdayStatusSkippedInvalidPhone, "Invalid phone"); err != nil {
				return err
			}
			continue
		}

		message := strings.ReplaceAll(r.Message, "{name}", lookupToken(rec.FirstName))
		result, err := r.SMS.SendBulk(ctx, r.Sender, []string{receptor}, message)
		status, detail := BirthdayStatusSent, ""
		if err != nil || result.Accepted != 1 || len(result.MessageIDs) != 1 || result.MessageIDs[0] == "0" || result.MessageIDs[0] == "" {
			failed++
			// Transport errors may contain the API key in the URL.
			status, detail = BirthdayStatusFailed, "Acceptance unconfirmed; check Kavenegar"
		} else {
			sent++
		}
		if err := r.Customers.FinishBirthday(ctx, rec.ID, day, status, detail); err != nil {
			return err
		}
	}

	log.Printf("birthday_sms_run candidates=%d sent=%d skipped_invalid=%d skipped_dup=%d failed=%d",
		len(recs), sent, skippedInvalid, skippedDup, failed)
	return nil
}

// Use the first given name in the greeting.
func lookupToken(firstName string) string {
	name := strings.TrimSpace(firstName)
	if name == "" {
		return LookupFallbackToken
	}
	// take first whitespace-separated word, strip remaining spaces just in case
	fields := strings.Fields(name)
	token := fields[0]
	var b strings.Builder
	for _, r := range token {
		if !unicode.IsSpace(r) {
			b.WriteRune(r)
		}
	}
	out := b.String()
	if out == "" {
		return LookupFallbackToken
	}
	return out
}
