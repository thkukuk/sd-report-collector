package config

import (
	"strings"
	"testing"
)

func TestWriteDumpRedactsSecrets(t *testing.T) {
	cfg := defaults()
	cfg.Plugins = []Plugin{{Name: "dashboard", Path: "/usr/libexec/sd-report-collector/sd-report-dashboard"}}
	dashboard := dashboardDefaults()
	mqtt := mqttDefaults()
	mqtt.Password = "s3cret"
	influxdb := influxDBDefaults()
	influxdb.Token = "topsecret"

	var sb strings.Builder
	writeDump(&sb, &cfg, &dashboard, &mqtt, &influxdb)
	out := sb.String()

	for _, want := range []string{
		"[Server]",
		"ListenAddress=" + cfg.ListenAddress,
		"[Plugins]",
		"dashboard=/usr/libexec/sd-report-collector/sd-report-dashboard",
		"[Dashboard]",
		"[MQTT]",
		"[InfluxDB]",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("dump missing %q; got:\n%s", want, out)
		}
	}

	if strings.Contains(out, "s3cret") {
		t.Errorf("dump leaked MQTT password; got:\n%s", out)
	}
	if strings.Contains(out, "topsecret") {
		t.Errorf("dump leaked InfluxDB token; got:\n%s", out)
	}
	if !strings.Contains(out, "Password=<redacted>") {
		t.Errorf("dump did not redact non-empty MQTT password; got:\n%s", out)
	}
	if !strings.Contains(out, "Token=<redacted>") {
		t.Errorf("dump did not redact non-empty InfluxDB token; got:\n%s", out)
	}
}

func TestWriteDumpEmptySecretsNotRedacted(t *testing.T) {
	cfg := defaults()
	dashboard := dashboardDefaults()
	mqtt := mqttDefaults()
	influxdb := influxDBDefaults()

	var sb strings.Builder
	writeDump(&sb, &cfg, &dashboard, &mqtt, &influxdb)
	out := sb.String()

	if !strings.Contains(out, "Password=\n") {
		t.Errorf("empty MQTT password should be left blank, not redacted; got:\n%s", out)
	}
	if !strings.Contains(out, "Token=\n") {
		t.Errorf("empty InfluxDB token should be left blank, not redacted; got:\n%s", out)
	}
}
