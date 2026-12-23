package cli

import (
	"context"
	"flag"

	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry"
)

func init() {
	register(telemetryExportCommand, telemetryStatusCommand)
}

var telemetryExportCommand = Command{
	Path:    []string{"telemetry", "export"},
	Usage:   "telemetry export [--final] [--factory <folder>]",
	Help:    "Export pending telemetry records to the configured OTLP collector.",
	Roles:   []string{assistant},
	Example: "factory telemetry export",
	Flags: func(fs *flag.FlagSet) {
		fs.Bool("final", false, "emit trace root spans and complete finalization")
	},
	Args: [2]int{0, 0},
	Run:  runTelemetryExport,
}

var telemetryStatusCommand = Command{
	Path:    []string{"telemetry", "status"},
	Usage:   "telemetry status [--factory <folder>]",
	Help:    "Print the telemetry configuration and export state without writing files.",
	Roles:   []string{assistant},
	Example: "factory telemetry status",
	Args:    [2]int{0, 0},
	Run:     runTelemetryStatus,
}

func runTelemetryExport(c *Context) error {
	opts := telemetry.Options{
		Now:  c.Env.Now,
		Zone: c.Env.Zone,
	}
	settings, refusal := telemetry.SendSettings(c.Factory, opts, telemetry.SendCommand)
	if refusal != nil {
		return Refuse("%s", refusal.Error())
	}
	opts.Resolved = &settings
	if err := telemetry.ExportPass(context.Background(), c.Factory, flagBoolVal(c.Flags, "final"), opts); err != nil {
		return Refuse("telemetry: %s", err.Error())
	}
	return nil
}

func runTelemetryStatus(c *Context) error {
	opts := telemetry.Options{
		Now:  c.Env.Now,
		Zone: c.Env.Zone,
	}
	if err := telemetry.FormatStatus(c.Env.Stdout, c.Factory, opts); err != nil {
		return Refuse("telemetry: %s", err.Error())
	}
	return nil
}
