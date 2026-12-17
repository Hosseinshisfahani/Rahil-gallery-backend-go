package service

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/rahil-gallery/rahil-gallery-server/internal/model"
)

type birthdayRoundTripper func(*http.Request) (*http.Response, error)
func (fn birthdayRoundTripper) RoundTrip(r *http.Request) (*http.Response, error) { return fn(r) }

func TestKavenegarDirect(t *testing.T) {
	for _, status := range []int{1, 2, 4, 5, 10, 6, 11, 13, 14, 100} {
		client := NewKavenegar("fake-test-key")
		client.http.Transport = birthdayRoundTripper(func(req *http.Request) (*http.Response, error) {
			if req.Method != "POST" || !strings.HasSuffix(req.URL.Path, "/sms/send.json") {
				t.Fatalf("unexpected call: %s %s", req.Method, req.URL.Path)
			}
			if err := req.ParseForm(); err != nil {
				t.Fatal(err)
			}
			if req.Form.Get("sender") != "1000009540" || req.Form.Get("receptor") != "989123456789" || req.Form.Get("message") != "تولد مبارک" {
				t.Fatalf("unexpected form: %v", req.Form)
			}
			body := fmt.Sprintf(`{"return":{"status":200},"entries":[{"messageid":123,"status":%d}]}`, status)
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
		})
		result, err := client.SendDirect(context.Background(), "1000009540", "989123456789", "تولد مبارک")
		accepted := status == 1 || status == 2 || status == 4 || status == 5 || status == 10
		if (err == nil) != accepted || result.MessageID != "123" || result.Status != status {
			t.Fatalf("status %d: result %+v error %v", status, result, err)
		}
	}
	client := NewKavenegar("fake-test-key")
	client.http.Transport = birthdayRoundTripper(func(req *http.Request) (*http.Response, error) {
		return nil, fmt.Errorf("transport failed at %s", req.URL.String())
	})
	_, err := client.SendDirect(context.Background(), "1000009540", "989123456789", "test")
	if !errors.Is(err, model.ErrProviderFailed) || strings.Contains(err.Error(), "fake-test-key") {
		t.Fatalf("unsafe provider error: %v", err)
	}
}
