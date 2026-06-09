// Package imgproxy implements the ImageProxy port against a signed,
// network-internal imgproxy instance.
package imgproxy

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	appassetdelivery "github.com/sunzinet/edigo/internal/app/assetdelivery"
	"github.com/sunzinet/edigo/internal/domain"
)

// fit terms: edigo's public vocabulary -> imgproxy resize types.
var fitMapping = map[string]string{
	"cover":   "fill",  // crop to fill the box
	"contain": "fit",   // fit within the box, preserve ratio
	"fill":    "force", // stretch to the box
}

type Client struct {
	baseURL string
	key     []byte
	salt    []byte
	bucket  string
	http    *http.Client
}

// New builds the client. key/salt are hex (validated at config load).
func New(baseURL, hexKey, hexSalt, bucket string) (*Client, error) {
	key, err := hex.DecodeString(hexKey)
	if err != nil {
		return nil, fmt.Errorf("imgproxy: key not hex: %w", err)
	}
	salt, err := hex.DecodeString(hexSalt)
	if err != nil {
		return nil, fmt.Errorf("imgproxy: salt not hex: %w", err)
	}
	return &Client{
		baseURL: strings.TrimSuffix(baseURL, "/"),
		key:     key, salt: salt, bucket: bucket,
		http: &http.Client{Timeout: 30 * time.Second},
	}, nil
}

// signedPath builds /{signature}{path} where path encodes the processing
// options and the s3 source. The source segment is composed only of the
// bucket (config) and the storage key (server-generated UUIDs + sanitized
// filename) — no client-influenced bytes (A9).
func (c *Client) signedPath(storageKey string, tr appassetdelivery.Transform) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "/rs:%s:%d:%d", fitMapping[tr.Fit], tr.Width, tr.Height)
	if tr.Quality > 0 {
		fmt.Fprintf(&sb, "/q:%d", tr.Quality)
	}
	sb.WriteString("/plain/s3://" + c.bucket + "/" + storageKey)
	if tr.Format != "" {
		sb.WriteString("@" + tr.Format)
	}
	path := sb.String()
	mac := hmac.New(sha256.New, c.key)
	mac.Write(c.salt)
	mac.Write([]byte(path))
	return "/" + base64.RawURLEncoding.EncodeToString(mac.Sum(nil)) + path
}

// Fetch proxies the transform. Only allowlisted response fields cross the
// boundary; upstream error bodies are never exposed (A11).
func (c *Client) Fetch(ctx context.Context, storageKey string, tr appassetdelivery.Transform, acceptWebP, acceptAVIF bool) (appassetdelivery.ImageResult, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+c.signedPath(storageKey, tr), nil)
	if err != nil {
		return appassetdelivery.ImageResult{}, err
	}
	// normalized Accept: only the negotiation-relevant values, never the
	// raw client header
	var accepts []string
	if acceptAVIF {
		accepts = append(accepts, "image/avif")
	}
	if acceptWebP {
		accepts = append(accepts, "image/webp")
	}
	accepts = append(accepts, "image/*")
	req.Header.Set("Accept", strings.Join(accepts, ","))

	resp, err := c.http.Do(req)
	if err != nil {
		return appassetdelivery.ImageResult{}, fmt.Errorf("%w: %v", domain.ErrUpstream, err)
	}
	if resp.StatusCode != http.StatusOK {
		// drain+discard the upstream body: it may leak bucket/key details
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4<<10))
		_ = resp.Body.Close()
		return appassetdelivery.ImageResult{}, fmt.Errorf("%w: imgproxy status %d", domain.ErrUpstream, resp.StatusCode)
	}
	return appassetdelivery.ImageResult{
		ContentType:   resp.Header.Get("Content-Type"),
		ContentLength: resp.ContentLength,
		Body:          resp.Body,
	}, nil
}
