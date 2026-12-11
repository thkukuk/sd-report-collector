package config

import (
	"errors"
	"path/filepath"
)

const (
	projectName  = "sd-report-collector"
	usrSubdir    = "/usr/share"
	configName   = "sd-report-collector"
	configSuffix = "conf"
)

// pluginDir is where a [Plugins] entry that isn't an absolute path is
// looked up. Set via -ldflags at build time from meson's configured
// libexecdir; this default matches meson_options.txt's own default.
var pluginDir = "/usr/libexec/sd-report-collector"

// Plugin is a named external program invoked with the full path of a saved
// report after it has been written to disk.
type Plugin struct {
	Name string
	Path string
}

// Config holds sd-report-collector's runtime configuration, as read from
// sd-report-collector.conf (and its drop-ins) following the UAPI.6 spec.
type Config struct {
	ListenAddress         string
	ListenPath            string
	BaseDirectory         string
	QuarantineDirectory   string
	ServerCertificateFile string
	ServerKeyFile         string
	ClientCAFile          string
	TrustedKeysDirectory  string
	KnownKeysDirectory    string
	MaxReportSizeBytes    int64
	MaxReportsPerHost     int64
	PluginTimeoutSec      int64
	LogLevel              string
	Plugins               []Plugin
}

func defaults() Config {
	return Config{
		ListenAddress:         "0.0.0.0:8443",
		ListenPath:            "/report",
		BaseDirectory:         "/var/lib/sd-report-collector/reports",
		QuarantineDirectory:   "/var/lib/sd-report-collector/quarantine",
		ServerCertificateFile: "/etc/ssl/certs/sd-report-collector.pem",
		ServerKeyFile:         "/etc/ssl/private/sd-report-collector.pem",
		ClientCAFile:          "/etc/ssl/sd-report-collector/ca.pem",
		TrustedKeysDirectory:  "/etc/sd-report-collector/clients.sign",
		KnownKeysDirectory:    "/var/lib/sd-report-collector/clients.sign",
		MaxReportSizeBytes:    10 * 1024 * 1024,
		MaxReportsPerHost:     2016, // 7 days at one report every 5 minutes
		PluginTimeoutSec:      30,
		LogLevel:              "info",
	}
}

// Load reads the merged sd-report-collector configuration from the standard
// UAPI.6 search path (/usr/share, /run, /etc, with .d drop-ins).
func Load() (*Config, error) {
	kf, err := readConfig(projectName, usrSubdir, configName, configSuffix)
	if errors.Is(err, ErrNoConfigFile) {
		cfg := defaults()
		return &cfg, nil
	}
	if err != nil {
		return nil, err
	}
	cfg := defaults()

	if cfg.ListenAddress, err = kf.getString("Server", "ListenAddress", cfg.ListenAddress); err != nil {
		return nil, err
	}
	if cfg.ListenPath, err = kf.getString("Server", "ListenPath", cfg.ListenPath); err != nil {
		return nil, err
	}
	if cfg.BaseDirectory, err = kf.getString("Server", "BaseDirectory", cfg.BaseDirectory); err != nil {
		return nil, err
	}
	if cfg.QuarantineDirectory, err = kf.getString("Server", "QuarantineDirectory", cfg.QuarantineDirectory); err != nil {
		return nil, err
	}
	if cfg.ServerCertificateFile, err = kf.getString("Server", "ServerCertificateFile", cfg.ServerCertificateFile); err != nil {
		return nil, err
	}
	if cfg.ServerKeyFile, err = kf.getString("Server", "ServerKeyFile", cfg.ServerKeyFile); err != nil {
		return nil, err
	}
	if cfg.ClientCAFile, err = kf.getString("Server", "ClientCAFile", cfg.ClientCAFile); err != nil {
		return nil, err
	}
	if cfg.TrustedKeysDirectory, err = kf.getString("Server", "TrustedKeysDirectory", cfg.TrustedKeysDirectory); err != nil {
		return nil, err
	}
	if cfg.KnownKeysDirectory, err = kf.getString("Server", "KnownKeysDirectory", cfg.KnownKeysDirectory); err != nil {
		return nil, err
	}
	if cfg.MaxReportSizeBytes, err = kf.getInt("Server", "MaxReportSizeBytes", cfg.MaxReportSizeBytes); err != nil {
		return nil, err
	}
	if cfg.MaxReportsPerHost, err = kf.getInt("Server", "MaxReportsPerHost", cfg.MaxReportsPerHost); err != nil {
		return nil, err
	}
	if cfg.PluginTimeoutSec, err = kf.getInt("Server", "PluginTimeoutSec", cfg.PluginTimeoutSec); err != nil {
		return nil, err
	}
	if cfg.LogLevel, err = kf.getStringFallback([]string{"Global", "Server"}, "LogLevel", cfg.LogLevel); err != nil {
		return nil, err
	}

	names, err := kf.getKeys("Plugins")
	if err != nil {
		return nil, err
	}
	for _, name := range names {
		path, err := kf.getString("Plugins", name, "")
		if err != nil {
			return nil, err
		}
		if path == "" {
			continue
		}
		cfg.Plugins = append(cfg.Plugins, Plugin{Name: name, Path: resolvePluginPath(path)})
	}

	return &cfg, nil
}

// resolvePluginPath returns path unchanged if it is absolute, otherwise
// resolves it against the standard plugin directory.
func resolvePluginPath(path string) string {
	if filepath.IsAbs(path) {
		return path
	}
	return filepath.Join(pluginDir, path)
}
