package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/navidrome/navidrome/plugins/pdk/go/pdk"
)

const (
	defaultPollInterval      = 60
	minPollInterval          = 10
	defaultFullSyncThreshold = 50
)

// mapping ties a Music Assistant provider to the Navidrome user it logs in as.
type mapping struct {
	ProviderID string `json:"providerId"`
	User       string `json:"user"`
}

type config struct {
	URL               string
	Token             string
	Mappings          []mapping
	PollInterval      int
	FullSyncThreshold int
	FullSyncSchedule  string
}

func loadConfig() (config, error) {
	cfg := config{
		URL:               strings.TrimRight(configString("url"), "/"),
		Token:             configString("token"),
		PollInterval:      configInt("pollInterval", defaultPollInterval),
		FullSyncThreshold: configInt("fullSyncThreshold", defaultFullSyncThreshold),
		FullSyncSchedule:  configString("fullSyncSchedule"),
	}
	if cfg.URL == "" {
		return cfg, errors.New("missing required config 'url'")
	}
	if cfg.Token == "" {
		return cfg, errors.New("missing required config 'token'")
	}
	mappings, err := configMappings()
	if err != nil {
		return cfg, err
	}
	cfg.Mappings = mappings
	cfg.PollInterval = max(cfg.PollInterval, minPollInterval)
	cfg.FullSyncThreshold = max(cfg.FullSyncThreshold, 0)
	return cfg, nil
}

func configMappings() ([]mapping, error) {
	raw := configString("mappings")
	if raw == "" {
		return nil, nil
	}
	var all []mapping
	if err := json.Unmarshal([]byte(raw), &all); err != nil {
		return nil, fmt.Errorf("invalid config 'mappings': %w", err)
	}
	var mappings []mapping
	for _, m := range all {
		m.ProviderID, m.User = strings.TrimSpace(m.ProviderID), strings.TrimSpace(m.User)
		if m.ProviderID != "" {
			mappings = append(mappings, m)
		}
	}
	return mappings, nil
}

func configString(key string) string {
	v, _ := pdk.GetConfig(key)
	return strings.TrimSpace(v)
}

func configInt(key string, def int) int {
	v := configString(key)
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		pdk.Log(pdk.LogWarn, "invalid integer for config '"+key+"', using default: "+v)
		return def
	}
	return n
}
