// Command sd-report-mqtt is an sd-report-collector plugin that publishes a
// saved systemd-report's key health indicators (hostname, system state,
// sign status, metric count, distribution, uptime, load average and report
// time) as a small JSON document to an MQTT broker. sd-report-collector
// invokes it as "sd-report-mqtt <sign-status> <full-path-to-saved-report>"
// after every report it stores. sign-status is one of "unsigned", "trusted",
// "known", or "first-seen"; see internal/verify.Origin.
package main

import (
	"log/slog"
	"os"

	"sd-report-collector/internal/config"
	"sd-report-collector/internal/mqtt"
	"sd-report-collector/internal/version"
)

func main() {
	if len(os.Args) == 2 && os.Args[1] == "--version" {
		version.Print("sd-report-mqtt")
		return
	}
	if len(os.Args) != 3 {
		slog.Error("Usage: sd-report-mqtt <sign-status> <path-to-saved-report>")
		os.Exit(2)
	}
	signStatus := os.Args[1]
	reportPath := os.Args[2]

	cfg, err := config.LoadMQTT()
	if err != nil {
		slog.Error("Failed to load configuration", "error", err)
		os.Exit(1)
	}

	level, err := config.ParseLogLevel(cfg.LogLevel)
	if err != nil {
		slog.Error("Invalid LogLevel", "value", cfg.LogLevel, "error", err)
		os.Exit(1)
	}
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: level})))

	slog.Debug("sd-report-mqtt", "report", reportPath, "sign_status", signStatus)

	hostname, topic, err := mqtt.Generate(cfg, signStatus, reportPath)
	if err != nil {
		slog.Error("Failed to publish report to MQTT", "report", reportPath, "error", err)
		os.Exit(1)
	}

	slog.Info("Published report to MQTT", "hostname", hostname, "topic", topic)
}
