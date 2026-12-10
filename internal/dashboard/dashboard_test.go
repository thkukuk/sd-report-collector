package dashboard

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/klauspost/compress/zstd"

	"sd-report-collector/internal/config"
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

func TestGenerateWritesDashboardNamedAfterHostname(t *testing.T) {
	body, err := os.ReadFile("../../test-data/report.json")
	if err != nil {
		t.Fatalf("reading fixture report: %v", err)
	}

	reportsDir := t.TempDir()
	reportPath := writeCompressedReport(t, reportsDir, "myhost", body)

	outDir := t.TempDir()
	cfg := &config.DashboardConfig{
		OutputDirectory: outDir,
		DescribeFile:    "../../test-data/report.describe",
	}

	outPath, metrics, err := Generate(cfg, "trusted", reportPath)
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}

	wantPath := filepath.Join(outDir, "myhost.html")
	if outPath != wantPath {
		t.Errorf("outPath = %q, want %q", outPath, wantPath)
	}
	if metrics != 5383 {
		t.Errorf("metrics = %d, want 5383", metrics)
	}

	html, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("reading generated dashboard: %v", err)
	}
	content := string(html)

	if strings.Contains(content, "__REPORT_JSON__") ||
		strings.Contains(content, "__DESCRIBE_JSON__") ||
		strings.Contains(content, "__ERRNO_JSON__") ||
		strings.Contains(content, "__SIGN_STATUS_JSON__") {
		t.Errorf("placeholder left unsubstituted in output")
	}
	if !strings.Contains(content, `id="sign-status-data" type="application/json">"trusted"`) {
		t.Errorf("expected sign status %q embedded in output", "trusted")
	}
	if !strings.Contains(content, `"org.openSUSE.rebootmgr.RebootStatus"`) {
		t.Errorf("expected report metric name in output")
	}
	if !strings.Contains(content, "Overall system state") {
		t.Errorf("expected describe-file description in output")
	}
	if !strings.Contains(content, `"EPERM"`) {
		t.Errorf("expected errno table in output")
	}
}

func TestGenerateWithoutDescribeFile(t *testing.T) {
	body, err := os.ReadFile("../../test-data/report.json")
	if err != nil {
		t.Fatalf("reading fixture report: %v", err)
	}

	reportsDir := t.TempDir()
	reportPath := writeCompressedReport(t, reportsDir, "otherhost", body)

	outDir := t.TempDir()
	cfg := &config.DashboardConfig{OutputDirectory: outDir}

	outPath, _, err := Generate(cfg, "unsigned", reportPath)
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if outPath != filepath.Join(outDir, "otherhost.html") {
		t.Errorf("outPath = %q", outPath)
	}
}

func TestGenerateWithUncompressedReport(t *testing.T) {
	body, err := os.ReadFile("../../test-data/report.json")
	if err != nil {
		t.Fatalf("reading fixture report: %v", err)
	}

	reportsDir := t.TempDir()
	reportPath := writeUncompressedReport(t, reportsDir, "plainhost", body)

	outDir := t.TempDir()
	cfg := &config.DashboardConfig{OutputDirectory: outDir}

	outPath, metrics, err := Generate(cfg, "unsigned", reportPath)
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if outPath != filepath.Join(outDir, "plainhost.html") {
		t.Errorf("outPath = %q", outPath)
	}
	if metrics != 5383 {
		t.Errorf("metrics = %d, want 5383", metrics)
	}
}

func TestGenerateWithCustomTemplate(t *testing.T) {
	body := []byte(`{"metrics":[{"name":"x","value":1}]}`)

	reportsDir := t.TempDir()
	reportPath := writeCompressedReport(t, reportsDir, "tmplhost", body)

	tmplPath := filepath.Join(t.TempDir(), "custom.html")
	custom := "<html>__REPORT_JSON__|__DESCRIBE_JSON__|__ERRNO_JSON__</html>"
	if err := os.WriteFile(tmplPath, []byte(custom), 0o644); err != nil {
		t.Fatalf("writing custom template: %v", err)
	}

	outDir := t.TempDir()
	cfg := &config.DashboardConfig{OutputDirectory: outDir, TemplateFile: tmplPath}

	outPath, metrics, err := Generate(cfg, "first-seen", reportPath)
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if metrics != 1 {
		t.Errorf("metrics = %d, want 1", metrics)
	}

	html, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("reading generated dashboard: %v", err)
	}
	if !strings.Contains(string(html), `{"metrics":[{"name":"x","value":1}]}`) {
		t.Errorf("custom template not used, got: %s", html)
	}
}

func TestGenerateWithSignedReport(t *testing.T) {
	report := `{"metrics":[{"name":"x","value":1}]}`
	signature := `{"mechanism":"plain","sha256":"deadbeef","data":{"signature":"","key":""}}`
	body := []byte("\x1e" + report + "\n\x1e" + signature + "\n")

	reportsDir := t.TempDir()
	reportPath := writeCompressedReport(t, reportsDir, "signedhost", body)

	outDir := t.TempDir()
	cfg := &config.DashboardConfig{OutputDirectory: outDir}

	outPath, metrics, err := Generate(cfg, "known", reportPath)
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if metrics != 1 {
		t.Errorf("metrics = %d, want 1", metrics)
	}

	html, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("reading generated dashboard: %v", err)
	}
	if !strings.Contains(string(html), `"name":"x"`) {
		t.Errorf("expected report metric in output, got: %s", html)
	}
	if strings.Contains(string(html), "mechanism") {
		t.Errorf("signature record leaked into output: %s", html)
	}
}

func TestHostListUsesConfiguredHosts(t *testing.T) {
	cfg := &config.DashboardConfig{OutputDirectory: t.TempDir(), Hosts: []string{"beta", "alpha"}}

	got, err := hostList(cfg, "gamma")
	if err != nil {
		t.Fatalf("hostList: %v", err)
	}
	want := []string{"index", "alpha", "beta", "gamma"}
	if !slicesEqual(got, want) {
		t.Errorf("hostList = %v, want %v", got, want)
	}
}

func TestHostListDiscoversFromDiskWhenUnconfigured(t *testing.T) {
	outDir := t.TempDir()
	for _, name := range []string{"alpha.html", "beta.html", "index.html", "notes.txt"} {
		if err := os.WriteFile(filepath.Join(outDir, name), []byte("x"), 0o644); err != nil {
			t.Fatalf("writing %s: %v", name, err)
		}
	}
	cfg := &config.DashboardConfig{OutputDirectory: outDir}

	got, err := hostList(cfg, "gamma")
	if err != nil {
		t.Fatalf("hostList: %v", err)
	}
	want := []string{"index", "alpha", "beta", "gamma"}
	if !slicesEqual(got, want) {
		t.Errorf("hostList = %v, want %v", got, want)
	}
}

func TestHostListDiscoveryMissingOutputDirectory(t *testing.T) {
	cfg := &config.DashboardConfig{OutputDirectory: filepath.Join(t.TempDir(), "does-not-exist")}

	got, err := hostList(cfg, "solo")
	if err != nil {
		t.Fatalf("hostList: %v", err)
	}
	want := []string{"index", "solo"}
	if !slicesEqual(got, want) {
		t.Errorf("hostList = %v, want %v", got, want)
	}
}

func slicesEqual(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
