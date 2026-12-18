package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime/debug"
	"time"

	sdk "github.com/nginxui/plugin-sdk-go"
	"github.com/nginxui/plugin-sdk-go/protocol"

	"github.com/peerless2012/plugin-goaccess/internal/config"
	"github.com/peerless2012/plugin-goaccess/internal/httpapi"
	"github.com/peerless2012/plugin-goaccess/internal/logs"
	"github.com/peerless2012/plugin-goaccess/internal/report"
)

// hostLogs delegates to the host client, which only exists after
// plugin.initialized.
type hostLogs struct{}

func (hostLogs) LogsList(ctx context.Context) ([]protocol.HostLogFile, error) {
	h := sdk.CurrentHost()
	if h == nil {
		return nil, sdk.ErrHostNotReady
	}
	return h.LogsList(ctx)
}

const collectInterval = 30 * time.Minute

// collect brings the stored days of every log up to date, first shortly after
// start and then every collectInterval.
func collect(ctx context.Context, res *logs.Resolver, gen *report.Generator, cfg func() config.Config) {
	timer := time.NewTimer(30 * time.Second)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
		c := cfg()
		entries, err := res.List(ctx)
		if err != nil {
			sdk.Errorf("goaccess: background sync: cannot list logs: %v", err)
		}
		for _, e := range entries {
			// Days 0 syncs the whole retention period.
			err := gen.Sync(ctx, report.Request{Entry: e, Config: c})
			var re *report.Error
			if errors.As(err, &re) && re.Code != "empty_log" && re.Code != "goaccess_missing" {
				sdk.Errorf("goaccess: background sync of %s failed: %s", e.Name, re.Code)
			}
		}
		timer.Reset(collectInterval)
	}
}

func main() {
	debug.SetMemoryLimit(64 << 20)

	dataDir := os.Getenv(sdk.EnvPluginDataDir)
	if dataDir == "" {
		sdk.Errorf("goaccess: %s is not set, refusing to start", sdk.EnvPluginDataDir)
		os.Exit(1)
	}

	baseCtx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// The cache directory of older versions only held reports that are rebuilt.
	_ = os.RemoveAll(filepath.Join(dataDir, "cache"))
	gen, err := report.NewGenerator(baseCtx, filepath.Join(dataDir, "history"))
	if err != nil {
		sdk.Errorf("goaccess: cannot create the cache directory: %v", err)
		os.Exit(1)
	}

	holder := config.NewHolder(func() map[string]any {
		if h := sdk.CurrentHost(); h != nil {
			return h.Settings()
		}
		return nil
	})

	resolver := logs.NewResolver(hostLogs{})
	api := &httpapi.Server{
		Logs:   resolver,
		Report: gen,
		Config: holder.Get,
	}

	// Stores the daily statistics even when nobody opens the page, so they
	// outlive the rotation of the nginx logs.
	go collect(baseCtx, resolver, gen, holder.Get)

	sdk.Serve(sdk.Plugin{
		HTTP: api.Handler(),
		Configure: func(_ context.Context, settings map[string]any) error {
			cfg, err := config.Parse(settings)
			if err != nil {
				var fe *config.FieldError
				if errors.As(err, &fe) {
					return sdk.InvalidConfig(fe.Field, fe.Msg)
				}
				return err
			}
			holder.Set(cfg)
			gen.Prune(cfg.RetentionDays)
			return nil
		},
		Shutdown: func(context.Context) error {
			// Cancels a running goaccess; Run kills the child process.
			cancel()
			return nil
		},
	})
}
