package config

import (
	"fmt"
	"io"
	"os"
)

// redacted replaces a non-empty secret with a placeholder, so DumpAll's
// output can be pasted into a bug report without leaking credentials.
func redacted(s string) string {
	if s == "" {
		return ""
	}
	return "<redacted>"
}

// DumpAll loads the server configuration and every bundled plugin's own
// configuration (as sd-report-dashboard, sd-report-mqtt and sd-report-influxdb
// would each load it) and writes them all to w, in the same "[Section]" /
// "Key=Value" shape as sd-report-collector.conf. This exists so an admin can
// see the fully merged configuration (base file plus every ".d" drop-in) in
// one place, without having to run each plugin separately. Secrets are
// redacted; an environment variable that would override a secret at plugin
// run time (MQTT_PASSWORD, INFLUXDB_TOKEN) is noted instead of its value.
func DumpAll(w io.Writer) error {
	cfg, err := Load()
	if err != nil {
		return fmt.Errorf("loading [Server] configuration: %w", err)
	}
	dashboard, err := LoadDashboard()
	if err != nil {
		return fmt.Errorf("loading [Dashboard] configuration: %w", err)
	}
	mqtt, err := LoadMQTT()
	if err != nil {
		return fmt.Errorf("loading [MQTT] configuration: %w", err)
	}
	influxdb, err := LoadInfluxDB()
	if err != nil {
		return fmt.Errorf("loading [InfluxDB] configuration: %w", err)
	}

	writeDump(w, cfg, dashboard, mqtt, influxdb)
	return nil
}

func writeDump(w io.Writer, cfg *Config, dashboard *DashboardConfig, mqtt *MQTTConfig, influxdb *InfluxDBConfig) {
	fmt.Fprintln(w, "[Server]")
	fmt.Fprintf(w, "ListenAddress=%s\n", cfg.ListenAddress)
	fmt.Fprintf(w, "ListenPath=%s\n", cfg.ListenPath)
	fmt.Fprintf(w, "BaseDirectory=%s\n", cfg.BaseDirectory)
	fmt.Fprintf(w, "QuarantineDirectory=%s\n", cfg.QuarantineDirectory)
	fmt.Fprintf(w, "ServerCertificateFile=%s\n", cfg.ServerCertificateFile)
	fmt.Fprintf(w, "ServerKeyFile=%s\n", cfg.ServerKeyFile)
	fmt.Fprintf(w, "ClientCAFile=%s\n", cfg.ClientCAFile)
	fmt.Fprintf(w, "TrustedKeysDirectory=%s\n", cfg.TrustedKeysDirectory)
	fmt.Fprintf(w, "KnownKeysDirectory=%s\n", cfg.KnownKeysDirectory)
	fmt.Fprintf(w, "MaxReportSizeBytes=%d\n", cfg.MaxReportSizeBytes)
	fmt.Fprintf(w, "MaxReportsPerHost=%d\n", cfg.MaxReportsPerHost)
	fmt.Fprintf(w, "PluginTimeoutSec=%d\n", cfg.PluginTimeoutSec)
	fmt.Fprintf(w, "LogLevel=%s\n", cfg.LogLevel)
	fmt.Fprintln(w)

	fmt.Fprintln(w, "[Plugins]")
	for _, p := range cfg.Plugins {
		fmt.Fprintf(w, "%s=%s\n", p.Name, p.Path)
	}
	fmt.Fprintln(w)

	fmt.Fprintln(w, "[Dashboard]")
	fmt.Fprintf(w, "OutputDirectory=%s\n", dashboard.OutputDirectory)
	fmt.Fprintf(w, "TemplateFile=%s\n", dashboard.TemplateFile)
	fmt.Fprintf(w, "DescribeFile=%s\n", dashboard.DescribeFile)
	fmt.Fprintf(w, "Hosts=%s\n", joinCSV(dashboard.Hosts))
	fmt.Fprintf(w, "StaleMinutes=%d\n", dashboard.StaleMinutes)
	fmt.Fprintf(w, "LogLevel=%s\n", dashboard.LogLevel)
	fmt.Fprintln(w)

	fmt.Fprintln(w, "[MQTT]")
	fmt.Fprintf(w, "Broker=%s\n", mqtt.Broker)
	fmt.Fprintf(w, "Port=%s\n", mqtt.BrokerPort())
	fmt.Fprintf(w, "TLS=%t\n", mqtt.TLS)
	fmt.Fprintf(w, "ClientID=%s\n", mqtt.ClientID)
	fmt.Fprintf(w, "TopicPrefix=%s\n", mqtt.TopicPrefix)
	fmt.Fprintf(w, "Username=%s\n", mqtt.Username)
	if os.Getenv("MQTT_PASSWORD") != "" {
		fmt.Fprintln(w, "Password=<redacted, overridden by MQTT_PASSWORD>")
	} else {
		fmt.Fprintf(w, "Password=%s\n", redacted(mqtt.Password))
	}
	fmt.Fprintf(w, "QoS=%d\n", mqtt.QoS)
	fmt.Fprintf(w, "Retain=%t\n", mqtt.Retain)
	fmt.Fprintf(w, "LogLevel=%s\n", mqtt.LogLevel)
	fmt.Fprintln(w)

	fmt.Fprintln(w, "[InfluxDB]")
	fmt.Fprintf(w, "Server=%s\n", influxdb.Server)
	fmt.Fprintf(w, "Port=%s\n", influxdb.Port)
	fmt.Fprintf(w, "TLS=%t\n", influxdb.TLS)
	fmt.Fprintf(w, "Bucket=%s\n", influxdb.Bucket)
	fmt.Fprintf(w, "Organization=%s\n", influxdb.Organization)
	if os.Getenv("INFLUXDB_TOKEN") != "" {
		fmt.Fprintln(w, "Token=<redacted, overridden by INFLUXDB_TOKEN>")
	} else {
		fmt.Fprintf(w, "Token=%s\n", redacted(influxdb.Token))
	}
	fmt.Fprintf(w, "ExcludeMetrics=%s\n", joinCSV(influxdb.ExcludeMetrics))
	fmt.Fprintf(w, "LogLevel=%s\n", influxdb.LogLevel)
}
