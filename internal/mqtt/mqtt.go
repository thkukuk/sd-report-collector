// Package mqtt renders a saved systemd-report's key health indicators into a
// small JSON payload and publishes it to an MQTT broker, for use as an
// sd-report-collector plugin feeding dashboards or alerting that watch MQTT
// rather than polling the HTML dashboard or InfluxDB.
package mqtt

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	mqttlib "github.com/eclipse/paho.mqtt.golang"
	"github.com/klauspost/compress/zstd"

	"sd-report-collector/internal/config"
	"sd-report-collector/internal/report"
)

// Payload is the JSON document published for each processed report.
type Payload struct {
	Hostname      string  `json:"hostname"`
	SystemState   string  `json:"systemState,omitempty"`
	SignStatus    string  `json:"signStatus,omitempty"`
	Metrics       int     `json:"metrics"`
	Distribution  string  `json:"distribution,omitempty"`
	DistroVersion string  `json:"distributionVersion,omitempty"`
	UptimeSeconds float64 `json:"uptimeSeconds,omitempty"`
	LoadAverage1  float64 `json:"loadAverage1Min,omitempty"`
	LoadAverage5  float64 `json:"loadAverage5Min,omitempty"`
	LoadAverage15 float64 `json:"loadAverage15Min,omitempty"`
	ReportTime    string  `json:"reportTime,omitempty"`
}

// reportMetric is the subset of one "metrics" array entry needed to look up
// the handful of families Payload cares about, without decoding the rest.
type reportMetric struct {
	Name  string          `json:"name"`
	Value json.RawMessage `json:"value"`
}

type reportDoc struct {
	Metrics []reportMetric `json:"metrics"`
}

// Generate renders reportPath (the full path to a saved systemd-report, as
// passed to every sd-report-collector plugin, zstd-compressed or not) into a
// Payload and publishes it as JSON to cfg's broker, under
// "<cfg.TopicPrefix>/<hostname>" (hostname taken from reportPath's parent
// directory, matching how internal/store lays out saved reports).
// signStatus is the sign-status sd-report-collector passed as this plugin's
// first argument ("unsigned", "trusted", "known", or "first-seen"; see
// internal/verify.Origin). It returns the hostname and the topic published
// to.
func Generate(cfg *config.MQTTConfig, signStatus, reportPath string) (string, string, error) {
	hostname, payload, err := buildPayload(reportPath, signStatus)
	if err != nil {
		return "", "", err
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return "", "", fmt.Errorf("marshaling payload: %w", err)
	}

	topic := cfg.TopicPrefix + "/" + hostname
	if err := publish(cfg, topic, body); err != nil {
		return "", "", err
	}
	return hostname, topic, nil
}

// buildPayload decompresses and parses reportPath into a Payload, without
// touching the network, so it can be tested on its own.
func buildPayload(reportPath, signStatus string) (string, Payload, error) {
	compressed, err := os.ReadFile(reportPath)
	if err != nil {
		return "", Payload{}, fmt.Errorf("reading %s: %w", reportPath, err)
	}

	reportJSON, err := decompress(compressed)
	if err != nil {
		return "", Payload{}, fmt.Errorf("decompressing %s: %w", reportPath, err)
	}
	reportJSON = report.FirstRecord(reportJSON)

	var doc reportDoc
	if err := json.Unmarshal(reportJSON, &doc); err != nil {
		return "", Payload{}, fmt.Errorf("parsing report JSON: %w", err)
	}

	hostname := filepath.Base(filepath.Dir(reportPath))
	if hostname == "." || hostname == string(filepath.Separator) || hostname == "" {
		hostname = "unknown"
	}

	values := make(map[string]json.RawMessage, len(doc.Metrics))
	for _, m := range doc.Metrics {
		if m.Name == "" {
			continue
		}
		if _, exists := values[m.Name]; !exists {
			values[m.Name] = m.Value
		}
	}

	meta := report.ExtractMeta(reportJSON)

	payload := Payload{
		Hostname:      hostname,
		SystemState:   stringValue(values["io.systemd.Manager.SystemState"]),
		SignStatus:    signStatus,
		Metrics:       len(doc.Metrics),
		Distribution:  stringValue(values["io.systemd.Basic.OSRelease.NAME"]),
		DistroVersion: distroVersion(values),
		LoadAverage1:  floatValue(values["io.systemd.Basic.LoadAverage1Min"]),
		LoadAverage5:  floatValue(values["io.systemd.Basic.LoadAverage5Min"]),
		LoadAverage15: floatValue(values["io.systemd.Basic.LoadAverage15Min"]),
	}

	if !meta.Timestamp.IsZero() {
		payload.ReportTime = meta.Timestamp.UTC().Format(time.RFC3339)
		payload.UptimeSeconds = uptimeSeconds(values, meta.Timestamp)
	}

	return hostname, payload, nil
}

// uptimeSeconds computes how long the system had been up as of reportTime,
// from the manager's finish timestamp (falling back to the earlier userspace
// timestamp if the manager never finished starting up), mirroring the
// dashboard template's header uptime calculation.
func uptimeSeconds(values map[string]json.RawMessage, reportTime time.Time) float64 {
	finishUs := microsValue(values["io.systemd.Manager.FinishTimestamp.Realtime"])
	if finishUs == 0 {
		finishUs = microsValue(values["io.systemd.Manager.UserspaceTimestamp.Realtime"])
	}
	if finishUs == 0 {
		return 0
	}
	return reportTime.Sub(time.UnixMicro(finishUs)).Seconds()
}

// distroVersion prefers OSRelease.VERSION (the full human-readable version
// string) and falls back to VERSION_ID, which is all a rolling-release
// distribution like openSUSE MicroOS sets.
func distroVersion(values map[string]json.RawMessage) string {
	if v := stringValue(values["io.systemd.Basic.OSRelease.VERSION"]); v != "" {
		return v
	}
	return stringValue(values["io.systemd.Basic.OSRelease.VERSION_ID"])
}

func stringValue(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return ""
	}
	return s
}

func floatValue(raw json.RawMessage) float64 {
	if len(raw) == 0 {
		return 0
	}
	var f float64
	if err := json.Unmarshal(raw, &f); err != nil {
		return 0
	}
	return f
}

func microsValue(raw json.RawMessage) int64 {
	if len(raw) == 0 {
		return 0
	}
	var i int64
	if err := json.Unmarshal(raw, &i); err != nil {
		return 0
	}
	return i
}

// zstdMagic is the 4-byte magic number at the start of every zstd frame
// (RFC 8878), used to tell a compressed report apart from one passed in
// uncompressed, e.g. when this plugin is invoked manually on a raw report.
var zstdMagic = []byte{0x28, 0xB5, 0x2F, 0xFD}

func decompress(data []byte) ([]byte, error) {
	if !bytes.HasPrefix(data, zstdMagic) {
		return data, nil
	}
	dec, err := zstd.NewReader(nil)
	if err != nil {
		return nil, err
	}
	defer dec.Close()
	return dec.DecodeAll(data, nil)
}

// publish opens a short-lived connection to cfg's broker, publishes body to
// topic, and disconnects. Each invocation of this plugin is a separate,
// short-lived process, so there is no long-lived connection to amortize the
// handshake over.
func publish(cfg *config.MQTTConfig, topic string, body []byte) error {
	password := cfg.Password
	if envPassword := os.Getenv("MQTT_PASSWORD"); envPassword != "" {
		password = envPassword
	}

	protocol := "tcp"
	if cfg.TLS {
		protocol = "ssl"
	}
	broker := fmt.Sprintf("%s://%s:%s", protocol, cfg.Broker, cfg.BrokerPort())

	opts := mqttlib.NewClientOptions().
		AddBroker(broker).
		SetClientID(fmt.Sprintf("%s-%d", cfg.ClientID, os.Getpid())).
		SetConnectTimeout(10 * time.Second)
	if cfg.Username != "" {
		opts.SetUsername(cfg.Username)
		opts.SetPassword(password)
	}

	client := mqttlib.NewClient(opts)
	if token := client.Connect(); token.Wait() && token.Error() != nil {
		return fmt.Errorf("connecting to MQTT broker at %s: %w", broker, token.Error())
	}
	defer client.Disconnect(250)

	pubToken := client.Publish(topic, byte(cfg.QoS), cfg.Retain, body)
	if pubToken.Wait() && pubToken.Error() != nil {
		return fmt.Errorf("publishing to %s: %w", topic, pubToken.Error())
	}
	return nil
}
