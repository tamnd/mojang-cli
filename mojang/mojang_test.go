package mojang

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// uuidResponse is the JSON shape the Mojang API returns for a username lookup.
type uuidResponse struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// buildTextureValue encodes skin texture JSON into the base64 format the
// session server embeds in the properties array.
func buildTextureValue(skinURL string) string {
	tex := map[string]any{
		"timestamp":   1234567890,
		"profileId":   "069a79f444e94726a5befca90e38aaf5",
		"profileName": "Notch",
		"textures": map[string]any{
			"SKIN": map[string]any{
				"url": skinURL,
			},
		},
	}
	b, _ := json.Marshal(tex)
	return base64.StdEncoding.EncodeToString(b)
}

func TestGetUUID(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") == "" {
			t.Error("request carried no User-Agent")
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(uuidResponse{ID: "069a79f444e94726a5befca90e38aaf5", Name: "Notch"})
	}))
	defer srv.Close()

	c := NewClient()
	c.Rate = 0
	c.BaseURL = srv.URL

	p, err := c.GetUUID(context.Background(), "Notch")
	if err != nil {
		t.Fatal(err)
	}
	if p.ID != "069a79f444e94726a5befca90e38aaf5" {
		t.Errorf("ID = %q, want 069a79f444e94726a5befca90e38aaf5", p.ID)
	}
	if p.Name != "Notch" {
		t.Errorf("Name = %q, want Notch", p.Name)
	}
	if p.SkinURL != "" {
		t.Errorf("SkinURL = %q, want empty (uuid op does not fetch skin)", p.SkinURL)
	}
}

func TestGetProfile_WithSkin(t *testing.T) {
	const wantSkin = "http://textures.minecraft.net/texture/abc123"

	// Session server: returns profile with texture property.
	sessionSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		resp := map[string]any{
			"id":   "069a79f444e94726a5befca90e38aaf5",
			"name": "Notch",
			"properties": []map[string]any{
				{"name": "textures", "value": buildTextureValue(wantSkin)},
			},
		}
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer sessionSrv.Close()

	// Mojang API: returns UUID.
	apiSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(uuidResponse{ID: "069a79f444e94726a5befca90e38aaf5", Name: "Notch"})
	}))
	defer apiSrv.Close()

	c := NewClient()
	c.Rate = 0
	c.BaseURL = apiSrv.URL
	c.SessionURL = sessionSrv.URL

	p, err := c.GetProfile(context.Background(), "Notch")
	if err != nil {
		t.Fatal(err)
	}
	if p.ID != "069a79f444e94726a5befca90e38aaf5" {
		t.Errorf("ID = %q", p.ID)
	}
	if p.Name != "Notch" {
		t.Errorf("Name = %q", p.Name)
	}
	if p.SkinURL != wantSkin {
		t.Errorf("SkinURL = %q, want %q", p.SkinURL, wantSkin)
	}
}

func TestGetProfile_SessionFails(t *testing.T) {
	// Session server returns 500 (transient).
	sessionSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer sessionSrv.Close()

	apiSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(uuidResponse{ID: "f84c6a790a4e45e0879bcd49ebd4c4e2", Name: "Herobrine"})
	}))
	defer apiSrv.Close()

	c := NewClient()
	c.Rate = 0
	c.Retries = 0 // do not retry in the test
	c.BaseURL = apiSrv.URL
	c.SessionURL = sessionSrv.URL

	// Should still succeed (UUID result), just no skin URL.
	p, err := c.GetProfile(context.Background(), "Herobrine")
	if err != nil {
		t.Fatal(err)
	}
	if p.ID != "f84c6a790a4e45e0879bcd49ebd4c4e2" {
		t.Errorf("ID = %q", p.ID)
	}
	if p.SkinURL != "" {
		t.Errorf("SkinURL = %q, want empty when session call fails", p.SkinURL)
	}
}

func TestDecodeTextureURL(t *testing.T) {
	const skinURL = "http://textures.minecraft.net/texture/deadbeef"
	encoded := buildTextureValue(skinURL)
	got := decodeTextureURL(encoded)
	if got != skinURL {
		t.Errorf("decodeTextureURL = %q, want %q", got, skinURL)
	}
}

func TestDecodeTextureURL_Invalid(t *testing.T) {
	// Should not panic or return an error — just an empty string.
	got := decodeTextureURL("not-base64!!!")
	if got != "" {
		t.Errorf("decodeTextureURL(invalid) = %q, want empty", got)
	}
}

func TestGetRetriesOn503(t *testing.T) {
	var hits int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		if hits < 3 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte("recovered"))
	}))
	defer srv.Close()

	c := NewClient()
	c.Rate = 0
	c.Retries = 5

	start := time.Now()
	body, err := c.Get(context.Background(), srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != "recovered" {
		t.Errorf("body = %q after retries", body)
	}
	if hits != 3 {
		t.Errorf("server saw %d hits, want 3", hits)
	}
	if time.Since(start) < 500*time.Millisecond {
		t.Error("retries did not back off")
	}
}

func TestIsUUID(t *testing.T) {
	cases := []struct {
		s    string
		want bool
	}{
		{"069a79f444e94726a5befca90e38aaf5", true},
		{"069a79f4-44e9-4726-a5be-fca90e38aaf5", true},
		{"Notch", false},
		{"", false},
		{"069a79f444e94726a5befca90e38aaf", false}, // 31 hex chars
	}
	for _, tc := range cases {
		if got := isUUID(tc.s); got != tc.want {
			t.Errorf("isUUID(%q) = %v, want %v", tc.s, got, tc.want)
		}
	}
}
