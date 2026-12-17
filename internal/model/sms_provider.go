package model

import "context"

type BulkResult struct {
	Accepted   int
	MessageIDs []string
	RawStatus  string
}

type Provider interface {
	SendBulk(ctx context.Context, sender string, receptors []string, message string) (BulkResult, error)
	SendLookup(ctx context.Context, receptor, template string, tokens map[string]string) error
}

type DirectSMSResult struct {
	MessageID string `json:"messageId"`
	Status    int    `json:"providerStatus"`
}

type DirectSMSProvider interface {
	SendDirect(ctx context.Context, sender, receptor, message string) (DirectSMSResult, error)
}

type SMSProvider interface {
	Provider
	DirectSMSProvider
}
