package model

import "time"

const SMSBirthdayEvent = "birthday"

type SMSAutomation struct {
	ID        ID            `json:"id"`
	EventType string        `json:"eventType"`
	Enabled   bool          `json:"enabled"`
	Sender    string        `json:"sender"`
	SendTime  string        `json:"sendTime"`
	CreatedAt time.Time     `json:"createdAt"`
	UpdatedAt time.Time     `json:"updatedAt"`
	UpdatedBy *ID           `json:"updatedBy"`
	Templates []SMSTemplate `json:"templates"`
}

type SMSTemplate struct {
	ID           ID        `json:"id"`
	AutomationID ID        `json:"automationId"`
	Message      string    `json:"message"`
	Enabled      bool      `json:"enabled"`
	CreatedAt    time.Time `json:"createdAt"`
	UpdatedAt    time.Time `json:"updatedAt"`
	UpdatedBy    *ID       `json:"updatedBy"`
}

type SMSAutomationSettings struct {
	Enabled  bool
	Sender   string
	SendTime string
}

type SMSTemplateInput struct {
	Message string
	Enabled bool
}
