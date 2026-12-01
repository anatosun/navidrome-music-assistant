package main

import (
	"encoding/json"
	"fmt"

	"github.com/navidrome/navidrome/plugins/pdk/go/host"
)

const (
	subsonicProviderDomain = "opensubsonic"
	maRequestTimeoutMs     = 30_000
)

type musicAssistant struct {
	url   string
	token string
}

type maError struct {
	Code    int    `json:"error_code"`
	Details string `json:"details"`
}

func (m musicAssistant) call(command string, args map[string]any, out any) error {
	msg := map[string]any{"message_id": "navidrome", "command": command}
	if args != nil {
		msg["args"] = args
	}
	body, err := json.Marshal(msg)
	if err != nil {
		return err
	}
	resp, err := host.HTTPSend(host.HTTPRequest{
		Method: "POST",
		URL:    m.url + "/api",
		Headers: map[string]string{
			"Content-Type":  "application/json",
			"Authorization": "Bearer " + m.token,
		},
		Body:      body,
		TimeoutMs: maRequestTimeoutMs,
	})
	if err != nil {
		return fmt.Errorf("music assistant %s: %w", command, err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var e maError
		if json.Unmarshal(resp.Body, &e) == nil && e.Details != "" {
			return fmt.Errorf("music assistant %s: HTTP %d: %s (code %d)", command, resp.StatusCode, e.Details, e.Code)
		}
		return fmt.Errorf("music assistant %s: HTTP %d: %s", command, resp.StatusCode, truncate(string(resp.Body), 200))
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(resp.Body, out); err != nil {
		return fmt.Errorf("music assistant %s: decoding response: %w", command, err)
	}
	return nil
}

// subsonicProviders lists the enabled OpenSubsonic providers. Music Assistant does not expose
// the username a provider logs in as, so User is left empty.
func (m musicAssistant) subsonicProviders() ([]mapping, error) {
	var configs []struct {
		InstanceID string `json:"instance_id"`
		Enabled    bool   `json:"enabled"`
	}
	args := map[string]any{"provider_domain": subsonicProviderDomain}
	if err := m.call("config/providers", args, &configs); err != nil {
		return nil, err
	}
	var providers []mapping
	for _, c := range configs {
		if c.Enabled {
			providers = append(providers, mapping{ProviderID: c.InstanceID})
		}
	}
	if len(providers) == 0 {
		return nil, fmt.Errorf("no enabled %s provider found in Music Assistant", subsonicProviderDomain)
	}
	return providers, nil
}

func (m musicAssistant) addAlbum(providerID, albumID string) error {
	uri := providerID + "://album/" + albumID
	return m.call("music/library/add_item", map[string]any{"item": uri}, nil)
}

func (m musicAssistant) syncProviders(providerIDs ...string) error {
	return m.call("music/sync", map[string]any{
		"providers":   providerIDs,
		"media_types": []string{"artist", "album", "track"},
	}, nil)
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
