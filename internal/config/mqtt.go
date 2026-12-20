package config

import "errors"

// MQTTConfig configures the sd-report-mqtt plugin.
type MQTTConfig struct {
	// Broker is the MQTT broker's hostname or IP.
	Broker string
	// Port is the MQTT broker's port. If empty, BrokerPort falls back to
	// the IANA-registered default for the selected transport: 1883 for
	// plain TCP, 8883 for TLS.
	Port string
	// TLS connects via TLS ("ssl://") instead of plain TCP ("tcp://").
	TLS bool
	// ClientID identifies this plugin's connection to the broker. The
	// process ID is appended automatically so that plugin invocations
	// running concurrently for different hosts never collide on it (an MQTT
	// broker drops the older connection when a client ID is reused).
	ClientID string
	// TopicPrefix is prepended to "/<hostname>" to build the topic each
	// report is published to.
	TopicPrefix string
	// Username and Password authenticate against the broker, if set.
	// Password can also be set via the MQTT_PASSWORD environment variable,
	// which takes precedence and avoids storing credentials in this file.
	Username string
	Password string
	// QoS is the MQTT quality-of-service level (0, 1, or 2) used to publish.
	QoS int64
	// Retain marks published messages as retained, so a client that
	// subscribes later still immediately gets each host's last known state.
	Retain bool
	// LogLevel controls slog's minimum level: debug, info, warn, or error.
	LogLevel string
}

// Default MQTT broker ports, as registered with IANA.
const (
	DefaultMQTTPort    = "1883"
	DefaultMQTTTLSPort = "8883"
)

// DefaultMQTTPortFor returns the default broker port for plain TCP or TLS.
func DefaultMQTTPortFor(tls bool) string {
	if tls {
		return DefaultMQTTTLSPort
	}
	return DefaultMQTTPort
}

// BrokerPort returns the configured Port, or, if none is configured, the
// default port matching the TLS setting.
func (c *MQTTConfig) BrokerPort() string {
	if c.Port != "" {
		return c.Port
	}
	return DefaultMQTTPortFor(c.TLS)
}

func mqttDefaults() MQTTConfig {
	return MQTTConfig{
		Broker:      "localhost",
		ClientID:    "sd-report-collector",
		TopicPrefix: "sd-report-collector",
		QoS:         0,
		Retain:      true,
		LogLevel:    "info",
	}
}

// LoadMQTT reads the merged sd-report-collector configuration's [MQTT]
// section from the standard UAPI.6 search path.
func LoadMQTT() (*MQTTConfig, error) {
	kf, err := readConfig(projectName, usrSubdir, configName, configSuffix)
	if errors.Is(err, ErrNoConfigFile) {
		cfg := mqttDefaults()
		return &cfg, nil
	}
	if err != nil {
		return nil, err
	}
	cfg := mqttDefaults()

	if cfg.Broker, err = kf.getString("MQTT", "Broker", cfg.Broker); err != nil {
		return nil, err
	}
	if cfg.Port, err = kf.getString("MQTT", "Port", cfg.Port); err != nil {
		return nil, err
	}
	if cfg.TLS, err = kf.getBool("MQTT", "TLS", cfg.TLS); err != nil {
		return nil, err
	}
	if cfg.ClientID, err = kf.getString("MQTT", "ClientID", cfg.ClientID); err != nil {
		return nil, err
	}
	if cfg.TopicPrefix, err = kf.getString("MQTT", "TopicPrefix", cfg.TopicPrefix); err != nil {
		return nil, err
	}
	if cfg.Username, err = kf.getString("MQTT", "Username", cfg.Username); err != nil {
		return nil, err
	}
	if cfg.Password, err = kf.getString("MQTT", "Password", cfg.Password); err != nil {
		return nil, err
	}
	if cfg.QoS, err = kf.getInt("MQTT", "QoS", cfg.QoS); err != nil {
		return nil, err
	}
	if cfg.Retain, err = kf.getBool("MQTT", "Retain", cfg.Retain); err != nil {
		return nil, err
	}
	if cfg.LogLevel, err = kf.getStringFallback([]string{"Global", "MQTT"}, "LogLevel", cfg.LogLevel); err != nil {
		return nil, err
	}

	return &cfg, nil
}
