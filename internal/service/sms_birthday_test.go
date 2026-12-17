package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/rahil-gallery/rahil-gallery-server/internal/model"
)

type birthdayTestReader struct {
	settings *model.SMSAutomation
}

func (r birthdayTestReader) Get(context.Context, string) (*model.SMSAutomation, error) {
	return r.settings, nil
}

type birthdayTestStore struct {
	recipients []model.BirthdayRecipient
	claims     map[string]bool
	statuses   map[model.ID]string
	ids        map[model.ID]string
}

func (r *birthdayTestStore) ListBirthdayToday(context.Context, time.Time) ([]model.BirthdayRecipient, error) {
	return r.recipients, nil
}
func (r *birthdayTestStore) ClaimBirthday(_ context.Context, id model.ID, day time.Time) (bool, error) {
	key := id.String() + day.Format("2006-01-02")
	if r.claims[key] {
		return false, nil
	}
	r.claims[key] = true
	return true, nil
}
func (r *birthdayTestStore) FinishBirthday(_ context.Context, id model.ID, _ time.Time, status, _, providerID string) error {
	r.statuses[id] = status
	r.ids[id] = providerID
	return nil
}

type birthdayTestProvider struct {
	calls                   int
	sender, phone, message  string
	fail                    bool
}

func (p *birthdayTestProvider) SendDirect(_ context.Context, sender, phone, message string) (model.DirectSMSResult, error) {
	p.calls++
	p.sender, p.phone, p.message = sender, phone, message
	if p.fail {
		return model.DirectSMSResult{}, model.ErrProviderFailed
	}
	return model.DirectSMSResult{MessageID: "12345", Status: 1}, nil
}

func TestBirthdayRunner(t *testing.T) {
	ctx := context.Background()
	automationID, selectedID := uuid.New(), uuid.New()
	settings := &model.SMSAutomation{
		ID: automationID, Sender: "1000009540", SendTime: "09:00",
		SelectedTemplateID: &selectedID,
		Templates: []model.SMSTemplate{
			{ID: uuid.New(), AutomationID: automationID, Enabled: true, Message: "wrong template"},
			{ID: selectedID, AutomationID: automationID, Enabled: true, Message: "{name} عزیز، تولد مبارک"},
		},
	}
	valid, invalid := uuid.New(), uuid.New()
	store := &birthdayTestStore{
		recipients: []model.BirthdayRecipient{{ID: valid, FirstName: "مریم", Phone: "09123456789"}, {ID: invalid, Phone: "bad"}},
		claims: make(map[string]bool), statuses: make(map[model.ID]string), ids: make(map[model.ID]string),
	}
	provider := &birthdayTestProvider{}
	runner := &BirthdayRunner{Customers: store, Settings: birthdayTestReader{settings}, SMS: provider}
	now := time.Date(2026, 12, 17, 9, 1, 0, 0, time.FixedZone("Tehran", 12600))
	if err := runner.Run(ctx, now); err != nil {
		t.Fatal(err)
	}
	settings.Enabled = true
	if err := runner.Run(ctx, now.Add(-2*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if len(store.claims) != 0 {
		t.Fatal("disabled or early run made a claim")
	}
	if err := runner.Run(ctx, now); err != nil {
		t.Fatal(err)
	}
	if provider.calls != 1 || provider.sender != "1000009540" || provider.phone != "989123456789" || provider.message != "مریم عزیز، تولد مبارک" {
		t.Fatalf("wrong submission: %+v", provider)
	}
	if store.statuses[valid] != BirthdayStatusSent || store.ids[valid] != "12345" || store.statuses[invalid] != BirthdayStatusSkippedInvalidPhone {
		t.Fatalf("wrong log: %v", store.statuses)
	}
	// A new runner (restart or another replica) shares the durable claims.
	restarted := &BirthdayRunner{Customers: store, Settings: birthdayTestReader{settings}, SMS: provider}
	if err := restarted.Run(ctx, now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if provider.calls != 1 {
		t.Fatal("duplicate send after restart")
	}
	// A run with a disabled selected template never falls back to another one.
	settings.Templates[1].Enabled = false
	if err := restarted.Run(ctx, now.AddDate(0, 0, 1)); !errors.Is(err, model.ErrInvalidInput) {
		t.Fatalf("expected selection error, got %v", err)
	}
	if provider.calls != 1 {
		t.Fatal("sent with a disabled selected template")
	}
	settings.Templates[1].Enabled = true
	dry := &BirthdayRunner{Customers: store, Settings: birthdayTestReader{settings}, SMS: NewNoop()}
	if err := dry.Run(ctx, now.AddDate(0, 0, 1)); err != nil {
		t.Fatal(err)
	}
	if len(store.claims) != 2 {
		t.Fatal("noop runner created claims")
	}
	provider.fail = true
	if err := restarted.Run(ctx, now.AddDate(0, 0, 1)); err != nil {
		t.Fatal(err)
	}
	if store.statuses[valid] != BirthdayStatusFailed {
		t.Fatal("provider failure not recorded")
	}
	if err := restarted.Run(ctx, now.AddDate(0, 0, 1).Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if provider.calls != 2 {
		t.Fatal("unconfirmed or failed attempts were retried")
	}
}

func TestBirthdayDirectRendering(t *testing.T) {
	ctx := context.Background()
	p := &birthdayTestProvider{}
	_, err := sendBirthdayMessage(ctx, p, "1000009540", "{name} عزیز", "09123456789", "")
	if err != nil || p.message != "مشتری عزیز" || p.calls != 1 {
		t.Fatalf("fallback name failed: %v, %+v", err, p)
	}
	if _, err := sendBirthdayMessage(ctx, NewNoop(), "1000009540", "test", "09123456789", ""); !errors.Is(err, model.ErrSMSDisabled) {
		t.Fatalf("noop must report disabled, got %v", err)
	}
}
