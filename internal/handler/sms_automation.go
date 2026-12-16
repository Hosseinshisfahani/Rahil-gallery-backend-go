package handler

import (
	"errors"
	"log"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/rahil-gallery/rahil-gallery-server/internal/model"
	"github.com/rahil-gallery/rahil-gallery-server/internal/service"
)

type AdminSMSAutomationHandler struct {
	service *service.SMSAutomationService
}

func RegisterAdminSMSAutomationRoutes(router fiber.Router, tokens service.JWTProvider, svc *service.SMSAutomationService) {
	h := &AdminSMSAutomationHandler{service: svc}
	admin := router.Group("/admin/sms/automations/birthday", JWTAuth(tokens), RequireRoles(model.RoleAdmin))
	admin.Get("/", h.Get)
	admin.Put("/", h.Update)
	admin.Post("/templates", h.CreateTemplate)
	admin.Put("/templates/:id", h.UpdateTemplate)
	admin.Delete("/templates/:id", h.DeleteTemplate)
}

type updateSMSAutomationBody struct {
	Enabled  *bool   `json:"enabled"`
	Sender   *string `json:"sender"`
	SendTime *string `json:"sendTime"`
}

type smsTemplateBody struct {
	Message *string `json:"message"`
	Enabled *bool   `json:"enabled"`
}

func (h *AdminSMSAutomationHandler) Get(c *fiber.Ctx) error {
	result, err := h.service.Get(c.Context(), model.SMSBirthdayEvent)
	if err != nil {
		return smsAutomationError(c, err)
	}
	return c.JSON(OK(result))
}

func (h *AdminSMSAutomationHandler) Update(c *fiber.Ctx) error {
	actor, err := userIDFromLocals(c)
	if err != nil {
		return smsAutomationError(c, err)
	}
	var body updateSMSAutomationBody
	if err := c.BodyParser(&body); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(Fail("INVALID_JSON", "invalid request body"))
	}
	if body.Enabled == nil || body.Sender == nil || body.SendTime == nil {
		return c.Status(fiber.StatusBadRequest).JSON(Fail("VALIDATION_ERROR", "enabled, sender and sendTime are required"))
	}
	result, err := h.service.Update(c.Context(), model.SMSBirthdayEvent, model.SMSAutomationSettings{
		Enabled: *body.Enabled, Sender: *body.Sender, SendTime: *body.SendTime,
	}, actor)
	if err != nil {
		return smsAutomationError(c, err)
	}
	return c.JSON(OK(result))
}

func (h *AdminSMSAutomationHandler) CreateTemplate(c *fiber.Ctx) error {
	actor, err := userIDFromLocals(c)
	if err != nil {
		return smsAutomationError(c, err)
	}
	var body smsTemplateBody
	if err := c.BodyParser(&body); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(Fail("INVALID_JSON", "invalid request body"))
	}
	if body.Message == nil {
		return c.Status(fiber.StatusBadRequest).JSON(Fail("VALIDATION_ERROR", "message is required"))
	}
	enabled := true
	if body.Enabled != nil {
		enabled = *body.Enabled
	}
	result, err := h.service.CreateTemplate(c.Context(), model.SMSBirthdayEvent, model.SMSTemplateInput{
		Message: *body.Message, Enabled: enabled,
	}, actor)
	if err != nil {
		return smsAutomationError(c, err)
	}
	return c.Status(fiber.StatusCreated).JSON(OK(result))
}

func (h *AdminSMSAutomationHandler) UpdateTemplate(c *fiber.Ctx) error {
	actor, err := userIDFromLocals(c)
	if err != nil {
		return smsAutomationError(c, err)
	}
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(Fail("VALIDATION_ERROR", "invalid template id"))
	}
	var body smsTemplateBody
	if err := c.BodyParser(&body); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(Fail("INVALID_JSON", "invalid request body"))
	}
	if body.Message == nil || body.Enabled == nil {
		return c.Status(fiber.StatusBadRequest).JSON(Fail("VALIDATION_ERROR", "message and enabled are required"))
	}
	result, err := h.service.UpdateTemplate(c.Context(), model.SMSBirthdayEvent, id, model.SMSTemplateInput{
		Message: *body.Message, Enabled: *body.Enabled,
	}, actor)
	if err != nil {
		return smsAutomationError(c, err)
	}
	return c.JSON(OK(result))
}

func (h *AdminSMSAutomationHandler) DeleteTemplate(c *fiber.Ctx) error {
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(Fail("VALIDATION_ERROR", "invalid template id"))
	}
	if err := h.service.DeleteTemplate(c.Context(), model.SMSBirthdayEvent, id); err != nil {
		return smsAutomationError(c, err)
	}
	return c.JSON(OK(fiber.Map{"id": id}))
}

func smsAutomationError(c *fiber.Ctx, err error) error {
	switch {
	case errors.Is(err, model.ErrInvalidInput):
		return c.Status(fiber.StatusBadRequest).JSON(Fail("VALIDATION_ERROR", err.Error()))
	case errors.Is(err, model.ErrUnauthorized):
		return c.Status(fiber.StatusUnauthorized).JSON(Fail("unauthorized", "authentication required"))
	case errors.Is(err, model.ErrNotFound):
		return c.Status(fiber.StatusNotFound).JSON(Fail("not_found", "SMS automation or template not found"))
	default:
		log.Printf("SMS automation: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(Fail("internal", "could not manage SMS automation"))
	}
}
