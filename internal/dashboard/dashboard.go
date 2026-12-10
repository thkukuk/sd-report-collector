// Package dashboard renders a saved systemd-report as a static, self
// contained HTML dashboard, for use as an sd-report-collector plugin.
package dashboard

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/klauspost/compress/zstd"

	"sd-report-collector/internal/config"
	"sd-report-collector/internal/report"
)

//go:embed dashboard_template.html
var defaultTemplate []byte

// reportMeta is the subset of a report's fields needed to report how many
// metrics it contained.
type reportMeta struct {
	Metrics []json.RawMessage `json:"metrics"`
}

// Generate renders reportPath (the full path to a saved systemd-report, as
// passed to every sd-report-collector plugin, zstd-compressed or not) into
// an HTML dashboard under cfg.OutputDirectory, named after the report's
// hostname (taken from reportPath's parent directory, matching how
// internal/store lays out saved reports). signStatus is the sign-status
// sd-report-collector passed as this plugin's first argument ("unsigned",
// "trusted", "known", or "first-seen"; see internal/verify.Origin) and is
// shown in the dashboard header. It returns the path written and the number
// of metrics the report contained.
func Generate(cfg *config.DashboardConfig, signStatus, reportPath string) (string, int, error) {
	compressed, err := os.ReadFile(reportPath)
	if err != nil {
		return "", 0, fmt.Errorf("reading %s: %w", reportPath, err)
	}

	reportJSON, err := decompress(compressed)
	if err != nil {
		return "", 0, fmt.Errorf("decompressing %s: %w", reportPath, err)
	}
	reportJSON = report.FirstRecord(reportJSON)

	var meta reportMeta
	if err := json.Unmarshal(reportJSON, &meta); err != nil {
		return "", 0, fmt.Errorf("parsing report JSON: %w", err)
	}

	describe := map[string]DescribeEntry{}
	if cfg.DescribeFile != "" {
		describe, err = ParseDescribe(cfg.DescribeFile)
		if err != nil {
			return "", 0, fmt.Errorf("reading describe file %s: %w", cfg.DescribeFile, err)
		}
	}

	tmpl, err := loadTemplate(cfg.TemplateFile)
	if err != nil {
		return "", 0, err
	}

	hostname := filepath.Base(filepath.Dir(reportPath))
	if hostname == "." || hostname == string(filepath.Separator) || hostname == "" {
		hostname = "unknown"
	}

	hosts, err := hostList(cfg, hostname)
	if err != nil {
		return "", 0, err
	}

	html, err := render(tmpl, reportJSON, describe, hosts, hostname, signStatus)
	if err != nil {
		return "", 0, err
	}

	if err := os.MkdirAll(cfg.OutputDirectory, 0o750); err != nil {
		return "", 0, fmt.Errorf("creating %s: %w", cfg.OutputDirectory, err)
	}
	outPath := filepath.Join(cfg.OutputDirectory, hostname+".html")
	if err := writeAtomic(outPath, html); err != nil {
		return "", 0, err
	}

	reportTime := report.ExtractMeta(reportJSON).Timestamp
	if err := updateIndex(cfg, hostname, signStatus, reportJSON, reportTime); err != nil {
		slog.Error("Failed to update dashboard index", "host", hostname, "error", err)
	}

	return outPath, len(meta.Metrics), nil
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

func loadTemplate(path string) ([]byte, error) {
	if path == "" {
		return defaultTemplate, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading template %s: %w", path, err)
	}
	return data, nil
}

// hostList returns the hosts to offer in the dashboard's host switcher: the
// configured hosts if any are set, otherwise every host with a dashboard
// already on disk, discovered via discoverHosts. Either way, current (the
// host being rendered right now) is included even if its dashboard file
// doesn't exist yet, and "index" is prepended so the switcher can always
// get back to the overview page.
func hostList(cfg *config.DashboardConfig, current string) ([]string, error) {
	configured := cfg.Hosts
	if len(configured) == 0 {
		var err error
		configured, err = discoverHosts(cfg.OutputDirectory)
		if err != nil {
			return nil, err
		}
	}

	set := map[string]struct{}{current: {}}
	for _, h := range configured {
		set[h] = struct{}{}
	}
	hosts := make([]string, 0, len(set))
	for h := range set {
		hosts = append(hosts, h)
	}
	sort.Strings(hosts)
	return append([]string{"index"}, hosts...), nil
}

// discoverHosts lists the hostnames with a dashboard already written to dir,
// by stripping ".html" off every "*.html" file except "index.html". It
// returns an empty list, not an error, if dir doesn't exist yet (e.g. on the
// very first report this plugin ever renders).
func discoverHosts(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", dir, err)
	}
	var hosts []string
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || filepath.Ext(name) != ".html" || name == "index.html" {
			continue
		}
		hosts = append(hosts, strings.TrimSuffix(name, ".html"))
	}
	return hosts, nil
}

// render substitutes the template's JSON placeholders. reportJSON is
// compacted in place (not re-marshaled) so large integer timestamps survive
// byte-for-byte; describe, the errno table and the host list are small and
// built by us, so marshaling them fresh is fine.
func render(tmpl []byte, reportJSON []byte, describe map[string]DescribeEntry, hosts []string, currentHost, signStatus string) ([]byte, error) {
	var compactReport bytes.Buffer
	if err := json.Compact(&compactReport, reportJSON); err != nil {
		return nil, fmt.Errorf("compacting report JSON: %w", err)
	}

	descJSON, err := json.Marshal(describe)
	if err != nil {
		return nil, fmt.Errorf("marshaling describe data: %w", err)
	}
	errnoJSON, err := json.Marshal(linuxErrnoNames)
	if err != nil {
		return nil, fmt.Errorf("marshaling errno table: %w", err)
	}
	hostsJSON, err := json.Marshal(hosts)
	if err != nil {
		return nil, fmt.Errorf("marshaling host list: %w", err)
	}
	currentHostJSON, err := json.Marshal(currentHost)
	if err != nil {
		return nil, fmt.Errorf("marshaling current host: %w", err)
	}
	signStatusJSON, err := json.Marshal(signStatus)
	if err != nil {
		return nil, fmt.Errorf("marshaling sign status: %w", err)
	}

	html := string(tmpl)
	html = strings.Replace(html, "__REPORT_JSON__", escapeScript(compactReport.Bytes()), 1)
	html = strings.Replace(html, "__DESCRIBE_JSON__", escapeScript(descJSON), 1)
	html = strings.Replace(html, "__ERRNO_JSON__", escapeScript(errnoJSON), 1)
	html = strings.Replace(html, "__HOSTS_JSON__", escapeScript(hostsJSON), 1)
	html = strings.Replace(html, "__CURRENT_HOST_JSON__", escapeScript(currentHostJSON), 1)
	html = strings.Replace(html, "__SIGN_STATUS_JSON__", escapeScript(signStatusJSON), 1)
	return []byte(html), nil
}

// escapeScript prevents a literal "</script>" inside embedded JSON from
// closing the surrounding <script> tag early.
func escapeScript(data []byte) string {
	return strings.ReplaceAll(string(data), "</", "<\\/")
}

// writeAtomic writes data to a temp file alongside path and renames it into
// place, so a concurrent reader never observes a partially written
// dashboard.
func writeAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return fmt.Errorf("creating temp file in %s: %w", dir, err)
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath) // no-op once successfully renamed

	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return fmt.Errorf("writing %s: %w", tmpPath, err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return fmt.Errorf("syncing %s: %w", tmpPath, err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("closing %s: %w", tmpPath, err)
	}
	if err := os.Chmod(tmpPath, 0o644); err != nil {
		return fmt.Errorf("chmod %s: %w", tmpPath, err)
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return fmt.Errorf("renaming %s to %s: %w", tmpPath, path, err)
	}
	return nil
}
