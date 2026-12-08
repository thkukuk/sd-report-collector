package mqtt

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/klauspost/compress/zstd"
)

func writeCompressedReport(t *testing.T, dir, hostname string, body []byte) string {
	t.Helper()

	enc, err := zstd.NewWriter(nil)
	if err != nil {
		t.Fatalf("creating zstd writer: %v", err)
	}
	defer enc.Close()
	compressed := enc.EncodeAll(body, nil)

	hostDir := filepath.Join(dir, hostname)
	if err := os.MkdirAll(hostDir, 0o755); err != nil {
		t.Fatalf("creating host dir: %v", err)
	}
	path := filepath.Join(hostDir, hostname+"-20261005T072328Z.json.zst")
	if err := os.WriteFile(path, compressed, 0o644); err != nil {
		t.Fatalf("writing fixture report: %v", err)
	}
	return path
}

func writeUncompressedReport(t *testing.T, dir, hostname string, body []byte) string {
	t.Helper()

	hostDir := filepath.Join(dir, hostname)
	if err := os.MkdirAll(hostDir, 0o755); err != nil {
		t.Fatalf("creating host dir: %v", err)
	}
	path := filepath.Join(hostDir, hostname+"-20261005T072328Z.json")
	if err := os.WriteFile(path, body, 0o644); err != nil {
		t.Fatalf("writing fixture report: %v", err)
	}
	return path
}

func TestBuildPayloadFromFixtureReport(t *testing.T) {
	body, err := os.ReadFile("../../test-data/report.json")
	if err != nil {
		t.Fatalf("reading fixture report: %v", err)
	}

	reportsDir := t.TempDir()
	reportPath := writeCompressedReport(t, reportsDir, "f28", body)

	hostname, payload, err := buildPayload(reportPath, "trusted")
	if err != nil {
		t.Fatalf("buildPayload: %v", err)
	}
	if hostname != "f28" {
		t.Errorf("hostname = %q, want %q", hostname, "f28")
	}
	if payload.Hostname != "f28" {
		t.Errorf("payload.Hostname = %q, want %q", payload.Hostname, "f28")
	}
	if payload.SignStatus != "trusted" {
		t.Errorf("payload.SignStatus = %q, want %q", payload.SignStatus, "trusted")
	}
	if payload.SystemState != "running" {
		t.Errorf("payload.SystemState = %q, want %q", payload.SystemState, "running")
	}
	if payload.Metrics != 5383 {
		t.Errorf("payload.Metrics = %d, want 5383", payload.Metrics)
	}
	if payload.Distribution != "openSUSE MicroOS" {
		t.Errorf("payload.Distribution = %q, want %q", payload.Distribution, "openSUSE MicroOS")
	}
	if payload.DistroVersion != "20261206" {
		t.Errorf("payload.DistroVersion = %q, want %q", payload.DistroVersion, "20261206")
	}
	if payload.ReportTime != "2026-12-08T14:52:38Z" {
		t.Errorf("payload.ReportTime = %q, want %q", payload.ReportTime, "2026-12-08T14:52:38Z")
	}
	// FinishTimestamp.Realtime is 1796741494904119us, the report's own
	// timestamp (2026-12-08T14:52:38Z) is 1796741558... confirming uptime
	// comes out positive and roughly matches the gap between them.
	if payload.UptimeSeconds <= 0 {
		t.Errorf("payload.UptimeSeconds = %v, want > 0", payload.UptimeSeconds)
	}
	if payload.LoadAverage1 != 0.13818359375 {
		t.Errorf("payload.LoadAverage1 = %v, want %v", payload.LoadAverage1, 0.13818359375)
	}
}

func TestBuildPayloadFromSignedReport(t *testing.T) {
	reportObj := `{"timestamp":"Mon 2026-10-05 07:23:28 UTC","metrics":[{"name":"io.systemd.Manager.SystemState","value":"running"}]}`
	signature := `{"mechanism":"plain","sha256":"deadbeef","data":{"signature":"","key":""}}`
	body := []byte("\x1e" + reportObj + "\n\x1e" + signature + "\n")

	reportsDir := t.TempDir()
	reportPath := writeCompressedReport(t, reportsDir, "signedhost", body)

	hostname, payload, err := buildPayload(reportPath, "first-seen")
	if err != nil {
		t.Fatalf("buildPayload: %v", err)
	}
	if hostname != "signedhost" {
		t.Errorf("hostname = %q, want %q", hostname, "signedhost")
	}
	if payload.SystemState != "running" {
		t.Errorf("payload.SystemState = %q, want %q", payload.SystemState, "running")
	}
	if payload.SignStatus != "first-seen" {
		t.Errorf("payload.SignStatus = %q, want %q", payload.SignStatus, "first-seen")
	}
	if payload.Metrics != 1 {
		t.Errorf("payload.Metrics = %d, want 1", payload.Metrics)
	}
}

func TestBuildPayloadMissingFieldsOmitted(t *testing.T) {
	body := []byte(`{"metrics": [{"name": "some.other.metric", "value": 1}]}`)

	reportsDir := t.TempDir()
	reportPath := writeUncompressedReport(t, reportsDir, "barehost", body)

	hostname, payload, err := buildPayload(reportPath, "unsigned")
	if err != nil {
		t.Fatalf("buildPayload: %v", err)
	}
	if hostname != "barehost" {
		t.Errorf("hostname = %q, want %q", hostname, "barehost")
	}
	if payload.SystemState != "" {
		t.Errorf("payload.SystemState = %q, want empty", payload.SystemState)
	}
	if payload.Distribution != "" {
		t.Errorf("payload.Distribution = %q, want empty", payload.Distribution)
	}
	if payload.ReportTime != "" {
		t.Errorf("payload.ReportTime = %q, want empty", payload.ReportTime)
	}
	if payload.UptimeSeconds != 0 {
		t.Errorf("payload.UptimeSeconds = %v, want 0", payload.UptimeSeconds)
	}
	if payload.Metrics != 1 {
		t.Errorf("payload.Metrics = %d, want 1", payload.Metrics)
	}
}
