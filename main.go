package main

import (
	"embed"
	"fmt"
	"log/slog"
	"os"
	"strings"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
)

//go:embed all:frontend/dist
var assets embed.FS

// logLevelEnvVar is the environment variable that holds the level of the
// application log: debug, info, warn or error.
const logLevelEnvVar = "NEXUS_LOG_LEVEL"

// newLogger builds the logger of the application: a text handler on the
// standard error stream, with the level read from the environment.
//
// An unknown level is reported and the default level (info) is kept: a typo
// in the environment must not silence the log of the application.
func newLogger() *slog.Logger {
	level := slog.LevelInfo
	if raw := strings.TrimSpace(os.Getenv(logLevelEnvVar)); raw != "" {
		if err := level.UnmarshalText([]byte(raw)); err != nil {
			fmt.Fprintf(os.Stderr, "invalid %s %q, the level of the log stays INFO\n", logLevelEnvVar, raw)
		}
	}
	return slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: level}))
}

func main() {
	// One logger for the whole application: every package reports its
	// failures through it.
	slog.SetDefault(newLogger())

	// Create an instance of the app structure
	app := NewApp()

	// Create application with options
	err := wails.Run(&options.App{
		Title:  "Nexus Roms Premium",
		Width:  1024,
		Height: 768,
		AssetServer: &assetserver.Options{
			Assets: assets,
		},
		BackgroundColour: &options.RGBA{R: 27, G: 38, B: 54, A: 1},
		OnStartup:        app.startup,
		Bind: []interface{}{
			app,
		},
	})

	if err != nil {
		slog.Error("the application could not start", "error", err)
	}
}
