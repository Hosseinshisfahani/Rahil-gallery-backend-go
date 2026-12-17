package service

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/rahil-gallery/rahil-gallery-server/internal/model"
)

// SMSAutomationStore is the persistence contract used by SMS automation management.
type SMSAutomationStore interface {
	Get(context.Context, string) (*model.SMSAutomation, error)
	Update(context.Context, string, model.SMSAutomationSettings, model.ID) (*model.SMSAutomation, error)
	CreateTemplate(context.Context, string, model.SMSTemplateInput, model.ID) (*model.SMSTemplate, error)
	UpdateTemplate(context.Context, string, model.ID, model.SMSTemplateInput, model.ID) (*model.SMSTemplate, error)
	DeleteTemplate(context.Context, string, model.ID) error
}

type SMSAutomationService struct {
	store SMSAutomationStore
	direct model.DirectSMSProvider
}

func NewSMSAutomationService(store SMSAutomationStore, direct model.DirectSMSProvider) *SMSAutomationService {
	return &SMSAutomationService{store: store, direct: direct}
}

var smsSenderPattern = regexp.MustCompile(`^[0-9]{1,20}$`)

func (s *SMSAutomationService) Get(ctx context.Context, event string) (*model.SMSAutomation, error) {
	return s.store.Get(ctx, event)
}

func (s *SMSAutomationService) Update(ctx context.Context, event string, input model.SMSAutomationSettings, actor model.ID) (*model.SMSAutomation, error) {
	input.Sender = strings.TrimSpace(input.Sender)
	input.SendTime = strings.TrimSpace(input.SendTime)
	if !smsSenderPattern.MatchString(input.Sender) {
		return nil, fmt.Errorf("%w: sender must contain 1 to 20 digits", model.ErrInvalidInput)
	}
	sendTime, err := time.Parse("15:04", input.SendTime)
	if err != nil || sendTime.Format("15:04") != input.SendTime {
		return nil, fmt.Errorf("%w: sendTime must be a valid HH:MM time", model.ErrInvalidInput)
	}
	return s.store.Update(ctx, event, input, actor)
}

func (s *SMSAutomationService) CreateTemplate(ctx context.Context, event string, input model.SMSTemplateInput, actor model.ID) (*model.SMSTemplate, error) {
	input, err := validateSMSTemplate(input)
	if err != nil {
		return nil, err
	}
	return s.store.CreateTemplate(ctx, event, input, actor)
}

func (s *SMSAutomationService) UpdateTemplate(ctx context.Context, event string, id model.ID, input model.SMSTemplateInput, actor model.ID) (*model.SMSTemplate, error) {
	input, err := validateSMSTemplate(input)
	if err != nil {
		return nil, err
	}
	return s.store.UpdateTemplate(ctx, event, id, input, actor)
}

func (s *SMSAutomationService) DeleteTemplate(ctx context.Context, event string, id model.ID) error {
	return s.store.DeleteTemplate(ctx, event, id)
}

func validateSMSTemplate(input model.SMSTemplateInput) (model.SMSTemplateInput, error) {
	input.Message = strings.TrimSpace(input.Message)
	if !utf8.ValidString(input.Message) || strings.ContainsRune(input.Message, '\x00') ||
		input.Message == "" || utf8.RuneCountInString(input.Message) > MaxBulkMessageRunes {
		return input, fmt.Errorf("%w: message must contain 1 to %d valid characters", model.ErrInvalidInput, MaxBulkMessageRunes)
	}
	return input, nil
}

func (s *SMSAutomationService) SendBirthdayTest(ctx context.Context, phone, name string) (model.DirectSMSResult, error) {
	a, err := s.Get(ctx, model.SMSBirthdayEvent)
	if err != nil {
		return model.DirectSMSResult{}, err
	}
	template, err := selectedBirthdayTemplate(a)
	if err != nil {
		return model.DirectSMSResult{}, err
	}
	return sendBirthdayMessage(ctx, s.direct, a.Sender, template.Message, phone, name)
}

func selectedBirthdayTemplate(a *model.SMSAutomation) (*model.SMSTemplate, error) {
	if a.SelectedTemplateID != nil {
		for _, t := range a.Templates {
			if t.ID == *a.SelectedTemplateID && t.AutomationID == a.ID && t.Enabled {
				return &t, nil
			}
		}
	}
	return nil, fmt.Errorf("%w: select an enabled birthday template", model.ErrInvalidInput)
}

func sendBirthdayMessage(ctx context.Context, sms model.DirectSMSProvider, sender, template, phone, name string) (model.DirectSMSResult, error) {
	if sms == nil {
		return model.DirectSMSResult{}, model.ErrSMSDisabled
	}
	receptor, err := model.NormalizeReceptor(phone)
	if err != nil {
		return model.DirectSMSResult{}, err
	}
	name = strings.TrimSpace(name)
	if name == "" {
		name = LookupFallbackToken
	}
	message := strings.ReplaceAll(template, "{name}", name)
	valid, err := validateSMSTemplate(model.SMSTemplateInput{Message: message})
	if err != nil {
		return model.DirectSMSResult{}, err
	}
	if !smsSenderPattern.MatchString(sender) {
		return model.DirectSMSResult{}, fmt.Errorf("%w: invalid sender", model.ErrInvalidInput)
	}
	return sms.SendDirect(ctx, sender, receptor, valid.Message)
}
