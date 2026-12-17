package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/rahil-gallery/rahil-gallery-server/internal/config"
	"github.com/rahil-gallery/rahil-gallery-server/internal/model"
	"github.com/rahil-gallery/rahil-gallery-server/internal/service"
)

const automationTestPath = "/api/v1/admin/sms/automations/birthday"

type automationTestStore struct {
	automation model.SMSAutomation
	actor      model.ID
	event      string
	calls      int
}

func (s *automationTestStore) Get(_ context.Context, event string) (*model.SMSAutomation, error) {
	s.calls++
	s.event = event
	result := s.automation
	return &result, nil
}

func (s *automationTestStore) Update(_ context.Context, event string, input model.SMSAutomationSettings, actor model.ID) (*model.SMSAutomation, error) {
	s.calls++
	s.event = event
	s.actor = actor
	s.automation.Enabled = input.Enabled
	s.automation.Sender = input.Sender
	s.automation.SendTime = input.SendTime
	if input.SelectedTemplateID != nil {
		found := false
		for _, t := range s.automation.Templates {
			if t.ID == *input.SelectedTemplateID && t.Enabled {
				found = true
			}
		}
		if !found {
			return nil, model.ErrInvalidInput
		}
		s.automation.SelectedTemplateID = input.SelectedTemplateID
	}
	s.automation.UpdatedBy = &actor
	result := s.automation
	return &result, nil
}

func (s *automationTestStore) CreateTemplate(_ context.Context, event string, input model.SMSTemplateInput, actor model.ID) (*model.SMSTemplate, error) {
	s.calls++
	s.event = event
	s.actor = actor
	template := model.SMSTemplate{
		ID: uuid.New(), AutomationID: s.automation.ID, Message: input.Message,
		Enabled: input.Enabled, UpdatedBy: &actor,
	}
	s.automation.Templates = append(s.automation.Templates, template)
	return &template, nil
}

func (s *automationTestStore) UpdateTemplate(_ context.Context, event string, id model.ID, input model.SMSTemplateInput, actor model.ID) (*model.SMSTemplate, error) {
	s.calls++
	s.event = event
	s.actor = actor
	for i, template := range s.automation.Templates {
		if template.ID == id {
			template.Message = input.Message
			template.Enabled = input.Enabled
			template.UpdatedBy = &actor
			s.automation.Templates[i] = template
			return &template, nil
		}
	}
	return nil, model.ErrNotFound
}

func (s *automationTestStore) DeleteTemplate(_ context.Context, event string, id model.ID) error {
	s.calls++
	s.event = event
	for i, template := range s.automation.Templates {
		if template.ID == id {
			s.automation.Templates = append(s.automation.Templates[:i], s.automation.Templates[i+1:]...)
			if s.automation.SelectedTemplateID != nil && *s.automation.SelectedTemplateID == id {
				s.automation.SelectedTemplateID = nil
			}
			return nil
		}
	}
	return model.ErrNotFound
}

func setupAutomationTest(providers ...model.DirectSMSProvider) (*fiber.App, service.JWTProvider, *automationTestStore) {
	var provider model.DirectSMSProvider = service.NewNoop()
	if len(providers) > 0 {
		provider = providers[0]
	}
	store := &automationTestStore{automation: model.SMSAutomation{
		ID: uuid.New(), EventType: model.SMSBirthdayEvent, Sender: "1000009540",
		SendTime: "09:00", Templates: make([]model.SMSTemplate, 0),
	}}
	tokens := service.NewJWTProvider(config.Config{
		JWTAccessSecret: "sms-automation-test-secret",
		JWTAccessTTL:    time.Hour,
	})
	app := fiber.New()
	api := app.Group("/api/v1")
	RegisterAdminSMSRoutes(api, tokens, nil)
	RegisterAdminSMSAutomationRoutes(api, tokens, service.NewSMSAutomationService(store, provider))
	return app, tokens, store
}

func automationTestToken(t *testing.T, tokens service.JWTProvider, user model.ID, role string) string {
	t.Helper()
	token, _, err := tokens.IssueAccess(service.AccessClaims{UserID: user, Role: role})
	if err != nil {
		t.Fatal(err)
	}
	return token
}

func automationTestRequest(t *testing.T, app *fiber.App, method, path, token, body string, status int) json.RawMessage {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := app.Test(req, -1)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var envelope struct {
		Success bool            `json:"success"`
		Data    json.RawMessage `json:"data"`
		Error   *ErrorBody      `json:"error"`
	}
	if err := json.NewDecoder(res.Body).Decode(&envelope); err != nil {
		t.Fatalf("%s %s: invalid JSON response: %v", method, path, err)
	}
	if res.StatusCode != status || envelope.Success != (status < 400) {
		t.Fatalf("%s %s: got status=%d success=%v error=%+v, want status=%d", method, path, res.StatusCode, envelope.Success, envelope.Error, status)
	}
	return envelope.Data
}

func TestSMSAutomationPermissions(t *testing.T) {
	app, tokens, store := setupAutomationTest()
	templatePath := automationTestPath + "/templates/" + uuid.NewString()
	for _, role := range []string{"", model.RoleStaff, model.RoleCustomer} {
		token, status := "", http.StatusUnauthorized
		if role != "" {
			token = automationTestToken(t, tokens, uuid.New(), role)
			status = http.StatusForbidden
		}
		for _, route := range []struct{ method, path string }{
			{http.MethodGet, automationTestPath},
			{http.MethodPut, automationTestPath},
			{http.MethodPost, automationTestPath + "/templates"},
			{http.MethodPost, automationTestPath + "/test"},
			{http.MethodPut, templatePath},
			{http.MethodDelete, templatePath},
		} {
			automationTestRequest(t, app, route.method, route.path, token, "{}", status)
		}
	}
	if store.calls != 0 {
		t.Fatal("unauthorized requests reached storage")
	}
}

func TestSMSAutomationLifecycle(t *testing.T) {
	app, tokens, store := setupAutomationTest()
	actor := uuid.New()
	token := automationTestToken(t, tokens, actor, model.RoleAdmin)

	data := automationTestRequest(t, app, http.MethodGet, automationTestPath, token, "", http.StatusOK)
	var initial model.SMSAutomation
	if err := json.Unmarshal(data, &initial); err != nil {
		t.Fatal(err)
	}
	if initial.Enabled || initial.Sender != "1000009540" || initial.SendTime != "09:00" || initial.Templates == nil {
		t.Fatalf("unexpected initial response: %+v", initial)
	}

	data = automationTestRequest(t, app, http.MethodPut, automationTestPath, token,
		`{"enabled":true,"sender":"1000009540","sendTime":"10:05"}`, http.StatusOK)
	var settings model.SMSAutomation
	if err := json.Unmarshal(data, &settings); err != nil {
		t.Fatal(err)
	}
	if !settings.Enabled || settings.SendTime != "10:05" || store.actor != actor || store.event != model.SMSBirthdayEvent {
		t.Fatalf("settings or editor not persisted: %+v", settings)
	}

	var created model.SMSTemplate
	data = automationTestRequest(t, app, http.MethodPost, automationTestPath+"/templates", token,
		`{"message":"  {name} عزیز، تولدتان مبارک!  "}`, http.StatusCreated)
	if err := json.Unmarshal(data, &created); err != nil {
		t.Fatal(err)
	}
	if !created.Enabled || created.Message != "{name} عزیز، تولدتان مبارک!" || created.UpdatedBy == nil || *created.UpdatedBy != actor {
		t.Fatalf("unexpected created template: %+v", created)
	}
	automationTestRequest(t, app, http.MethodPost, automationTestPath+"/templates", token,
		`{"message":"سال خوبی داشته باشید","enabled":true}`, http.StatusCreated)

	templatePath := automationTestPath + "/templates/" + created.ID.String()
	data = automationTestRequest(t, app, http.MethodPut, templatePath, token,
		`{"message":"متن ویرایش‌شده","enabled":false}`, http.StatusOK)
	var edited model.SMSTemplate
	if err := json.Unmarshal(data, &edited); err != nil {
		t.Fatal(err)
	}
	if edited.Enabled || edited.Message != "متن ویرایش‌شده" || edited.ID != created.ID {
		t.Fatalf("unexpected edited template: %+v", edited)
	}

	automationTestRequest(t, app, http.MethodDelete, templatePath, token, "", http.StatusOK)
	automationTestRequest(t, app, http.MethodDelete, templatePath, token, "", http.StatusNotFound)
	data = automationTestRequest(t, app, http.MethodGet, automationTestPath, token, "", http.StatusOK)
	var final model.SMSAutomation
	if err := json.Unmarshal(data, &final); err != nil {
		t.Fatal(err)
	}
	if len(final.Templates) != 1 || final.Templates[0].ID == created.ID {
		t.Fatalf("unexpected template list: %+v", final.Templates)
	}
	automationTestRequest(t, app, http.MethodPut, automationTestPath, token,
		`{"enabled":false,"sender":"1000009540","sendTime":"10:05"}`, http.StatusOK)
	if store.automation.Enabled {
		t.Fatal("enabled=false was not persisted")
	}
}

func TestSMSAutomationValidation(t *testing.T) {
	app, tokens, store := setupAutomationTest()
	token := automationTestToken(t, tokens, uuid.New(), model.RoleAdmin)
	templatePath := automationTestPath + "/templates/" + uuid.NewString()
	for _, tc := range []struct{ method, path, body string }{
		{http.MethodPut, automationTestPath, `{"sender":"1000009540","sendTime":"09:00"}`},
		{http.MethodPut, automationTestPath, `{"enabled":false,"sender":"abc","sendTime":"09:00"}`},
		{http.MethodPut, automationTestPath, `{"enabled":true,"sender":"1000009540","sendTime":"24:00"}`},
		{http.MethodPut, automationTestPath, `{"enabled":true,"sender":"1000009540","sendTime":"9:00"}`},
		{http.MethodPut, automationTestPath, `{`},
		{http.MethodPost, automationTestPath + "/templates", `{"message":"   "}`},
		{http.MethodPost, automationTestPath + "/templates", `{"message":"` + strings.Repeat("آ", 901) + `"}`},
		{http.MethodPut, templatePath, `{"message":"new text"}`},
		{http.MethodPut, automationTestPath + "/templates/not-a-uuid", `{"message":"new text","enabled":true}`},
		{http.MethodDelete, automationTestPath + "/templates/not-a-uuid", ""},
	} {
		automationTestRequest(t, app, tc.method, tc.path, token, tc.body, http.StatusBadRequest)
	}
	if store.calls != 0 {
		t.Fatal("invalid requests reached storage")
	}
}

func TestSMSAutomationSelectedTemplateAndTest(t *testing.T) {
	app, tokens, store := setupAutomationTest()
	token := automationTestToken(t, tokens, uuid.New(), model.RoleAdmin)
	data := automationTestRequest(t, app, http.MethodPost, automationTestPath+"/templates", token,
		`{"message":"{name} عزیز، تولد مبارک"}`, http.StatusCreated)
	var selected model.SMSTemplate
	if err := json.Unmarshal(data, &selected); err != nil {
		t.Fatal(err)
	}
	automationTestRequest(t, app, http.MethodPut, automationTestPath, token,
		`{"enabled":false,"sender":"1000009540","sendTime":"09:00","selectedTemplateId":"`+selected.ID.String()+`"}`, http.StatusOK)
	if store.automation.SelectedTemplateID == nil || *store.automation.SelectedTemplateID != selected.ID {
		t.Fatal("selection was not saved")
	}
	automationTestRequest(t, app, http.MethodPut, automationTestPath, token,
		`{"enabled":false,"sender":"1000009540","sendTime":"09:00","selectedTemplateId":"`+uuid.NewString()+`"}`, http.StatusBadRequest)
	automationTestRequest(t, app, http.MethodPost, automationTestPath+"/test", token,
		`{"phone":"09123456789","name":"مریم"}`, http.StatusServiceUnavailable)
	automationTestRequest(t, app, http.MethodPost, automationTestPath+"/test", token,
		`{"phone":"invalid"}`, http.StatusBadRequest)
}

type automationTestDelivery struct {
	calls                 int
	sender, phone, message string
}

func (p *automationTestDelivery) SendDirect(_ context.Context, sender, phone, message string) (model.DirectSMSResult, error) {
	p.calls++
	p.sender, p.phone, p.message = sender, phone, message
	return model.DirectSMSResult{MessageID: "123", Status: 1}, nil
}

func TestSMSAutomationManualSend(t *testing.T) {
	provider := &automationTestDelivery{}
	app, tokens, store := setupAutomationTest(provider)
	admin := automationTestToken(t, tokens, uuid.New(), model.RoleAdmin)
	data := automationTestRequest(t, app, http.MethodPost, automationTestPath+"/templates", admin,
		`{"message":"{name} عزیز، تولد مبارک"}`, http.StatusCreated)
	var selected model.SMSTemplate
	if err := json.Unmarshal(data, &selected); err != nil {
		t.Fatal(err)
	}
	automationTestRequest(t, app, http.MethodPut, automationTestPath, admin,
		`{"enabled":false,"sender":"1000009540","sendTime":"09:00","selectedTemplateId":"`+selected.ID.String()+`"}`, http.StatusOK)
	data = automationTestRequest(t, app, http.MethodPost, automationTestPath+"/test", admin,
		`{"phone":"09123456789","name":"مریم"}`, http.StatusOK)
	if provider.calls != 1 || provider.sender != "1000009540" || provider.phone != "989123456789" ||
		provider.message != "مریم عزیز، تولد مبارک" || store.automation.Enabled {
		t.Fatalf("unexpected test send: %+v", provider)
	}
	var result struct {
		Accepted  bool   `json:"accepted"`
		MessageID string `json:"messageId"`
	}
	if err := json.Unmarshal(data, &result); err != nil || !result.Accepted || result.MessageID != "123" {
		t.Fatalf("unexpected test response: %+v (%v)", result, err)
	}
}
