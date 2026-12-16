package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime/debug"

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

func main() {
	debug.SetMemoryLimit(64 << 20)

	dataDir := os.Getenv(sdk.EnvPluginDataDir)
	if dataDir == "" {
		dataDir = "."
	}

	baseCtx, cancel := context.WithCancel(context.Background())
	defer cancel()

	gen, err := report.NewGenerator(baseCtx, filepath.Join(dataDir, "cache"))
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

	api := &httpapi.Server{
		Logs:   logs.NewResolver(hostLogs{}),
		Report: gen,
		Config: holder.Get,
	}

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
			if cfg.Hash() != holder.Get().Hash() {
				gen.Purge()
			}
			holder.Set(cfg)
			return nil
		},
		Shutdown: func(context.Context) error {
			// Cancels a running goaccess; Run kills the child process.
			cancel()
			return nil
		},
	})
}
