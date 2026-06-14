// Package mojang is the library behind the mojang command line:
// the HTTP client, request shaping, and the typed data models for the
// Mojang API (https://api.mojang.com).
//
// The Client here is the spine every command shares. It sets a real
// User-Agent, paces requests so a busy session stays polite, and retries
// transient failures (429 and 5xx). All public Mojang endpoints are
// unauthenticated: no API key is required.
package mojang

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// DefaultUserAgent identifies the client to Mojang.
const DefaultUserAgent = "mojang-cli/0.1 (tamnd87@gmail.com)"

// Host is the primary API hostname used for URI routing.
const Host = "api.mojang.com"

// BaseURL is the root for player UUID lookups.
const BaseURL = "https://api.mojang.com"

// SessionURL is the root for full profile (skin/cape) lookups.
const SessionURL = "https://sessionserver.mojang.com"

// Profile is the data model for a Minecraft player profile. It is returned by
// both the profile and uuid operations. SkinURL is populated only by the profile
// op (which makes a second call to the session server); the uuid op leaves it empty.
type Profile struct {
	ID      string `json:"id"       kit:"id"  table:"id"`
	Name    string `json:"name"               table:"name"`
	SkinURL string `json:"skin_url,omitempty" table:"skin_url"`
}

// Client talks to the Mojang API over HTTP.
type Client struct {
	HTTP       *http.Client
	UserAgent  string
	BaseURL    string
	SessionURL string
	// Rate is the minimum gap between requests. Zero means no pacing.
	Rate    time.Duration
	Retries int

	last time.Time
}

// NewClient returns a Client with sensible defaults: a 15s timeout, a 500ms
// minimum gap between requests (Mojang rate-limits aggressively), and 3 retries.
func NewClient() *Client {
	return &Client{
		HTTP:       &http.Client{Timeout: 15 * time.Second},
		UserAgent:  DefaultUserAgent,
		BaseURL:    BaseURL,
		SessionURL: SessionURL,
		Rate:       500 * time.Millisecond,
		Retries:    3,
	}
}

// GetProfile fetches the full player profile for username: first resolves the
// UUID, then fetches skin/cape data from the session server. If the session call
// fails, the UUID result is still returned with SkinURL empty.
func (c *Client) GetProfile(ctx context.Context, username string) (*Profile, error) {
	p, err := c.GetUUID(ctx, username)
	if err != nil {
		return nil, err
	}
	// Second call: session server for skin data.
	url := c.SessionURL + "/session/minecraft/profile/" + p.ID
	body, err := c.Get(ctx, url)
	if err != nil {
		// Non-fatal: return what we have.
		return p, nil
	}
	var raw struct {
		Properties []struct {
			Name  string `json:"name"`
			Value string `json:"value"`
		} `json:"properties"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return p, nil
	}
	for _, prop := range raw.Properties {
		if prop.Name == "textures" {
			p.SkinURL = decodeTextureURL(prop.Value)
			break
		}
	}
	return p, nil
}

// GetUUID resolves a Minecraft username to its UUID (single API call).
// SkinURL is always empty on the returned Profile.
func (c *Client) GetUUID(ctx context.Context, username string) (*Profile, error) {
	url := c.BaseURL + "/users/profiles/minecraft/" + username
	body, err := c.Get(ctx, url)
	if err != nil {
		return nil, err
	}
	var p Profile
	if err := json.Unmarshal(body, &p); err != nil {
		return nil, fmt.Errorf("decode uuid response: %w", err)
	}
	if p.ID == "" {
		return nil, fmt.Errorf("player not found: %s", username)
	}
	return &p, nil
}

// decodeTextureURL base64-decodes the texture property value and extracts the
// skin URL from the embedded JSON.
func decodeTextureURL(encoded string) string {
	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return ""
	}
	var tex struct {
		Textures struct {
			Skin struct {
				URL string `json:"url"`
			} `json:"SKIN"`
		} `json:"textures"`
	}
	if err := json.Unmarshal(data, &tex); err != nil {
		return ""
	}
	return tex.Textures.Skin.URL
}

// Get fetches rawURL and returns the response body. It paces and retries
// according to the client's settings. The caller owns the returned slice.
func (c *Client) Get(ctx context.Context, rawURL string) ([]byte, error) {
	var lastErr error
	for attempt := 0; attempt <= c.Retries; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(backoff(attempt)):
			}
		}
		body, retry, err := c.do(ctx, rawURL)
		if err == nil {
			return body, nil
		}
		lastErr = err
		if !retry {
			return nil, err
		}
	}
	return nil, fmt.Errorf("get %s: %w", rawURL, lastErr)
}

func (c *Client) do(ctx context.Context, rawURL string) (body []byte, retry bool, err error) {
	c.pace()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, false, err
	}
	req.Header.Set("User-Agent", c.UserAgent)
	req.Header.Set("Accept", "application/json")

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, true, err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
		return nil, true, fmt.Errorf("http %d", resp.StatusCode)
	}
	if resp.StatusCode == http.StatusNoContent || resp.StatusCode == http.StatusNotFound {
		return nil, false, fmt.Errorf("http %d", resp.StatusCode)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, false, fmt.Errorf("http %d", resp.StatusCode)
	}

	b, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, true, err
	}
	return b, false, nil
}

// pace blocks until at least Rate has passed since the previous request.
func (c *Client) pace() {
	if c.Rate <= 0 {
		return
	}
	if wait := c.Rate - time.Since(c.last); wait > 0 {
		time.Sleep(wait)
	}
	c.last = time.Now()
}

func backoff(attempt int) time.Duration {
	d := time.Duration(attempt) * 500 * time.Millisecond
	if d > 5*time.Second {
		d = 5 * time.Second
	}
	return d
}

// isUUID reports whether s looks like a Minecraft UUID (32 hex chars, optionally
// with dashes in the standard 8-4-4-4-12 pattern).
func isUUID(s string) bool {
	s = strings.ReplaceAll(s, "-", "")
	if len(s) != 32 {
		return false
	}
	for _, r := range s {
		if !((r >= '0' && r <= '9') || (r >= 'a' && r <= 'f') || (r >= 'A' && r <= 'F')) {
			return false
		}
	}
	return true
}
