// Navidrome plugin that pushes newly scanned albums to Music Assistant.
package main

import (
	"fmt"

	"github.com/navidrome/navidrome/plugins/pdk/go/host"
	"github.com/navidrome/navidrome/plugins/pdk/go/lifecycle"
	"github.com/navidrome/navidrome/plugins/pdk/go/pdk"
	"github.com/navidrome/navidrome/plugins/pdk/go/scheduler"
)

const (
	pollScheduleID     = "ma-poll"
	fullSyncScheduleID = "ma-full-sync"
)

type plugin struct{}

func init() {
	lifecycle.Register(&plugin{})
	scheduler.Register(&plugin{})
}

var (
	_ lifecycle.InitProvider     = (*plugin)(nil)
	_ scheduler.CallbackProvider = (*plugin)(nil)
)

func (p *plugin) OnInit() error {
	cfg, err := loadConfig()
	if err != nil {
		pdk.Log(pdk.LogError, "Music Assistant sync: "+err.Error())
		return err
	}
	if err := schedule(fmt.Sprintf("@every %ds", cfg.PollInterval), pollScheduleID); err != nil {
		return err
	}
	if cfg.FullSyncSchedule != "" {
		if err := schedule(cfg.FullSyncSchedule, fullSyncScheduleID); err != nil {
			return err
		}
	}
	pdk.Log(pdk.LogInfo, fmt.Sprintf("Music Assistant sync: watching for scans every %ds", cfg.PollInterval))
	return nil
}

// schedule replaces any schedule left over from a previous init, since IDs must be unique.
func schedule(cron, id string) error {
	_ = host.SchedulerCancelSchedule(id)
	if _, err := host.SchedulerScheduleRecurring(cron, "", id); err != nil {
		return fmt.Errorf("scheduling %s (%q): %w", id, cron, err)
	}
	return nil
}

func (p *plugin) OnCallback(req scheduler.SchedulerCallbackRequest) error {
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	s := newSyncer(cfg)
	switch req.ScheduleID {
	case pollScheduleID:
		err = s.poll()
	case fullSyncScheduleID:
		err = s.fullSync()
	default:
		return nil
	}
	if err != nil {
		pdk.Log(pdk.LogError, "Music Assistant sync: "+err.Error())
	}
	return err
}

func main() {}
