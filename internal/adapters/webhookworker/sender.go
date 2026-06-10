package webhookworker

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"

	"github.com/sunzinet/edigo/internal/domain/webhook"
)

const maxResponseRead = 4 << 10 // W8: receivers can't flood us

// HTTPSender implements app/webhook.Sender.
type HTTPSender struct {
	client    *http.Client
	allowHTTP bool
}

func NewHTTPSender(client *http.Client, allowHTTP bool) *HTTPSender {
	return &HTTPSender{client: client, allowHTTP: allowHTTP}
}

func (s *HTTPSender) Send(ctx context.Context, target, secret string, d webhook.Delivery) (int, error) {
	// W14: scheme re-checked at send time — a flipped flag affects stored URLs.
	u, err := url.Parse(target)
	if err != nil || (u.Scheme != "https" && !(u.Scheme == "http" && s.allowHTTP)) {
		return 0, fmt.Errorf("url scheme not permitted")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target, bytes.NewReader(d.Payload))
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "edigo-webhook")
	req.Header.Set("X-Edigo-Event", d.EventType)
	req.Header.Set("X-Edigo-Delivery", d.ID)
	req.Header.Set("X-Edigo-Signature", webhook.Sign(secret, d.Payload))

	resp, err := s.client.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxResponseRead))
	return resp.StatusCode, nil
}
