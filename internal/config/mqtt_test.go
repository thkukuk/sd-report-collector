package config

import "testing"

func TestMQTTBrokerPort(t *testing.T) {
	tests := []struct {
		name string
		port string
		tls  bool
		want string
	}{
		{"default plain", "", false, "1883"},
		{"default TLS", "", true, "8883"},
		{"explicit plain", "1884", false, "1884"},
		{"explicit TLS", "1883", true, "1883"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := mqttDefaults()
			cfg.Port = tt.port
			cfg.TLS = tt.tls
			if got := cfg.BrokerPort(); got != tt.want {
				t.Errorf("BrokerPort() = %q, want %q", got, tt.want)
			}
		})
	}
}
