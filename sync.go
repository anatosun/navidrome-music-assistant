package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/navidrome/navidrome/plugins/pdk/go/host"
	"github.com/navidrome/navidrome/plugins/pdk/go/pdk"
)

const (
	keyScanState        = "scan-state"
	keyCheckpointPrefix = "checkpoint:"
)

type syncer struct {
	cfg config
	ma  musicAssistant
}

func newSyncer(cfg config) syncer {
	return syncer{cfg: cfg, ma: musicAssistant{url: cfg.URL, token: cfg.Token}}
}

// poll pushes the albums added by a finished Navidrome scan to every mapped provider.
// The scan state is saved only when all providers succeed, so failed ones are retried on the next poll.
func (s syncer) poll() error {
	libs, err := host.LibraryGetAllLibraries()
	if err != nil {
		return fmt.Errorf("listing libraries: %w", err)
	}
	state := scanState(libs)
	prev, found, err := host.KVStoreGet(keyScanState)
	if err != nil {
		return fmt.Errorf("reading scan state: %w", err)
	}
	if found && string(prev) == string(state) {
		return nil
	}

	mappings, err := s.mappings()
	if err != nil {
		return err
	}
	var errs []error
	for _, m := range mappings {
		if err := s.pollProvider(m); err != nil {
			errs = append(errs, fmt.Errorf("provider %s: %w", m.ProviderID, err))
		}
	}
	if len(errs) > 0 {
		return errors.Join(errs...)
	}
	return host.KVStoreSet(keyScanState, state)
}

// pollProvider pushes the albums the provider's user can see that were added since its checkpoint.
func (s syncer) pollProvider(m mapping) error {
	user, err := resolveUser(m.User)
	if err != nil {
		return err
	}
	key := keyCheckpointPrefix + m.ProviderID
	checkpoint, found, err := loadCheckpoint(key)
	if err != nil {
		return err
	}
	if !found {
		// First run for this provider: record a baseline instead of pushing the whole library.
		latest, err := latestAlbumTime(user)
		if err != nil {
			return err
		}
		pdk.Log(pdk.LogInfo, fmt.Sprintf("Music Assistant sync: baseline recorded for %s (user %s)", m.ProviderID, user))
		return saveCheckpoint(key, latest)
	}

	albums, err := albumsAddedSince(user, checkpoint, s.cfg.FullSyncThreshold)
	if err != nil || len(albums) == 0 {
		return err
	}
	if err := s.push(m.ProviderID, albums); err != nil {
		return err
	}
	return saveCheckpoint(key, albums[0].Created)
}

func (s syncer) push(providerID string, albums []album) error {
	if len(albums) > s.cfg.FullSyncThreshold {
		pdk.Log(pdk.LogInfo, fmt.Sprintf("Music Assistant sync: more than %d new albums, starting a sync of %s", s.cfg.FullSyncThreshold, providerID))
		return s.ma.syncProviders(providerID)
	}
	for _, a := range albums {
		if err := s.ma.addAlbum(providerID, a.ID); err != nil {
			pdk.Log(pdk.LogWarn, fmt.Sprintf("Music Assistant sync: adding album %q to %s failed, falling back to a provider sync: %v", a.Name, providerID, err))
			return s.ma.syncProviders(providerID)
		}
		pdk.Log(pdk.LogInfo, fmt.Sprintf("Music Assistant sync: added album %q by %s to %s", a.Name, a.Artist, providerID))
	}
	return nil
}

func (s syncer) fullSync() error {
	mappings, err := s.mappings()
	if err != nil {
		return err
	}
	ids := make([]string, len(mappings))
	for i, m := range mappings {
		ids[i] = m.ProviderID
	}
	pdk.Log(pdk.LogInfo, fmt.Sprintf("Music Assistant sync: starting scheduled sync of %v", ids))
	return s.ma.syncProviders(ids...)
}

func (s syncer) mappings() ([]mapping, error) {
	if len(s.cfg.Mappings) > 0 {
		return s.cfg.Mappings, nil
	}
	return s.ma.subsonicProviders()
}

func scanState(libs []host.Library) []byte {
	m := make(map[int32]int64, len(libs))
	for _, l := range libs {
		m[l.ID] = l.LastScanAt
	}
	b, _ := json.Marshal(m) // map keys are sorted, so equal states encode identically
	return b
}

func loadCheckpoint(key string) (time.Time, bool, error) {
	raw, found, err := host.KVStoreGet(key)
	if err != nil || !found {
		return time.Time{}, false, err
	}
	var t time.Time
	if err := t.UnmarshalText(raw); err != nil {
		return time.Time{}, false, fmt.Errorf("reading checkpoint %s: %w", key, err)
	}
	return t, true, nil
}

func saveCheckpoint(key string, t time.Time) error {
	b, err := t.MarshalText()
	if err != nil {
		return err
	}
	return host.KVStoreSet(key, b)
}
