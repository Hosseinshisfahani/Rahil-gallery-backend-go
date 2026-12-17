package service

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/rahil-gallery/rahil-gallery-server/internal/model"
)

const (
	baseURL       = "https://api.kavenegar.com/v1"
	maxSendPerReq = 200 // Kavenegar send limit per call
)

type Client struct {
	apiKey string
	http   *http.Client
}

func NewKavenegar(apiKey string) *Client {
	return &Client{
		apiKey: strings.TrimSpace(apiKey),
		http:   &http.Client{Timeout: 30 * time.Second},
	}
}

var _ model.Provider = (*Client)(nil)

type apiResponse struct {
	Return struct {
		Status  int    `json:"status"`
		Message string `json:"message"`
	} `json:"return"`
	Entries json.RawMessage `json:"entries"`
}

type sendEntry struct {
	MessageID int64  `json:"messageid"`
	Status    int    `json:"status"`
	Receptor  string `json:"receptor"`
}

// SendBulk uses sms/send.json (same message, many receptors).
// Caller should chunk; this method also refuses >200.
func (c *Client) SendBulk(ctx context.Context, sender string, receptors []string, message string) (model.BulkResult, error) {
	if len(receptors) == 0 {
		return model.BulkResult{}, nil
	}
	if len(receptors) > maxSendPerReq {
		return model.BulkResult{}, fmt.Errorf("%w: max %d receptors per request", model.ErrInvalidReceptor, maxSendPerReq)
	}
	form := url.Values{}
	form.Set("receptor", strings.Join(receptors, ","))
	form.Set("sender", sender)
	form.Set("message", message)
	body, err := c.postForm(ctx, "sms/send.json", form)
	if err != nil {
		return model.BulkResult{}, err
	}
	var entries []sendEntry
	_ = json.Unmarshal(body.Entries, &entries)
	ids := make([]string, 0, len(entries))
	for _, e := range entries {
		ids = append(ids, fmt.Sprintf("%d", e.MessageID))
	}
	return model.BulkResult{
		Accepted:   len(entries),
		MessageIDs: ids,
		RawStatus:  fmt.Sprintf("%d:%s", body.Return.Status, body.Return.Message),
	}, nil
}

// SendDirect submits a single personalized SMS and checks its individual status.
func (c *Client) SendDirect(ctx context.Context, sender, receptor, message string) (model.DirectSMSResult, error) {
	form := url.Values{"sender": {sender}, "receptor": {receptor}, "message": {message}}
	body, err := c.postForm(ctx, "sms/send.json", form)
	if err != nil {
		return model.DirectSMSResult{}, err
	}
	var entries []sendEntry
	if err := json.Unmarshal(body.Entries, &entries); err != nil || len(entries) != 1 || entries[0].MessageID <= 0 {
		return model.DirectSMSResult{}, fmt.Errorf("%w: unexpected send response", model.ErrProviderFailed)
	}
	entry := entries[0]
	result := model.DirectSMSResult{MessageID: fmt.Sprintf("%d", entry.MessageID), Status: entry.Status}
	switch entry.Status {
	case 1, 2, 4, 5, 10:
		return result, nil
	default:
		return result, fmt.Errorf("%w: message status=%d", model.ErrProviderFailed, entry.Status)
	}
}

// SendLookup uses verify/lookup.json (birthday templates).
// Pass tokens["token"] and/or tokens["token10"] depending on your template.
func (c *Client) SendLookup(ctx context.Context, receptor, template string, tokens map[string]string) error {
	form := url.Values{}
	form.Set("receptor", receptor)
	form.Set("template", template)
	if v := strings.TrimSpace(tokens["token"]); v != "" {
		form.Set("token", v)
	}
	if v := strings.TrimSpace(tokens["token10"]); v != "" {
		form.Set("token10", v)
	}
	// Kavenegar requires at least token; if only token10 is set, also set token to a safe fallback.
	if form.Get("token") == "" {
		if t10 := form.Get("token10"); t10 != "" {
			// token cannot contain spaces — strip for the required field
			form.Set("token", strings.ReplaceAll(t10, " ", ""))
		} else {
			form.Set("token", LookupFallbackToken)
		}
	}
	_, err := c.postForm(ctx, "verify/lookup.json", form)
	return err
}

func (c *Client) postForm(ctx context.Context, methodPath string, form url.Values) (*apiResponse, error) {
	endpoint := fmt.Sprintf("%s/%s/%s", baseURL, c.apiKey, methodPath)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, fmt.Errorf("%w: invalid provider request", model.ErrProviderFailed)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: provider transport failed", model.ErrProviderFailed)
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(res.Body)
	if err != nil {
		return nil, fmt.Errorf("%w: read body: %v", model.ErrProviderFailed, err)
	}
	var parsed apiResponse
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, fmt.Errorf("%w: decode: %v", model.ErrProviderFailed, err)
	}
	if parsed.Return.Status != 200 {
		message := parsed.Return.Message
		if c.apiKey != "" {
			message = strings.ReplaceAll(message, c.apiKey, "[redacted]")
		}
		return nil, fmt.Errorf("%w: status=%d message=%s", model.ErrProviderFailed, parsed.Return.Status, message)
	}
	return &parsed, nil
}
