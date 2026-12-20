// Command sd-report-mqtt-client is a sample subscriber for the sd-report-mqtt
// plugin's payload: it connects to an MQTT broker, subscribes to every
// host's topic, and prints each report's hostname, system state, sign
// status, metric count, distribution, uptime, load average and report time
// as they arrive. It is meant as a starting point for a real consumer
// (alerting, a status board, ...), not as a production tool itself.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	mqttlib "github.com/eclipse/paho.mqtt.golang"

	"sd-report-collector/internal/config"
	"sd-report-collector/internal/version"
)

// payload mirrors internal/mqtt.Payload: the JSON document sd-report-mqtt
// publishes for each processed report. Kept as a separate copy, rather than
// importing that package, since this binary models what any third-party MQTT
// subscriber would do: decode the documented wire format, not reuse the
// publisher's internal type.
type payload struct {
	Hostname      string  `json:"hostname"`
	SystemState   string  `json:"systemState"`
	SignStatus    string  `json:"signStatus"`
	Metrics       int     `json:"metrics"`
	Distribution  string  `json:"distribution"`
	DistroVersion string  `json:"distributionVersion"`
	UptimeSeconds float64 `json:"uptimeSeconds"`
	LoadAverage1  float64 `json:"loadAverage1Min"`
	LoadAverage5  float64 `json:"loadAverage5Min"`
	LoadAverage15 float64 `json:"loadAverage15Min"`
	ReportTime    string  `json:"reportTime"`
}

func main() {
	if len(os.Args) == 2 && os.Args[1] == "--version" {
		version.Print("sd-report-mqtt-client")
		return
	}

	cfg, err := config.LoadMQTT()
	if err != nil {
		slog.Error("Failed to load configuration", "error", err)
		os.Exit(1)
	}

	broker := flag.String("broker", cfg.Broker, "MQTT broker hostname or IP")
	port := flag.String("port", cfg.Port, "MQTT broker port (default 1883, or 8883 with TLS)")
	tlsEnabled := flag.Bool("tls", cfg.TLS, "connect via TLS")
	topic := flag.String("topic", cfg.TopicPrefix+"/#", "topic filter to subscribe to")
	username := flag.String("username", cfg.Username, "MQTT username")
	// The flag's default is deliberately empty rather than cfg.Password:
	// the flag package prints non-empty defaults in -help output, which
	// would reveal the configured password to anyone watching the screen.
	password := flag.String("password", "", "MQTT password (default from config file; MQTT_PASSWORD overrides)")
	flag.Parse()

	if envPassword := os.Getenv("MQTT_PASSWORD"); envPassword != "" {
		*password = envPassword
	} else if *password == "" {
		*password = cfg.Password
	}

	if *port == "" {
		*port = config.DefaultMQTTPortFor(*tlsEnabled)
	}

	protocol := "tcp"
	if *tlsEnabled {
		protocol = "ssl"
	}
	brokerURL := fmt.Sprintf("%s://%s:%s", protocol, *broker, *port)

	opts := mqttlib.NewClientOptions().
		AddBroker(brokerURL).
		SetClientID(fmt.Sprintf("sd-report-mqtt-client-%d", os.Getpid())).
		SetConnectTimeout(10 * time.Second)
	if *username != "" {
		opts.SetUsername(*username)
		opts.SetPassword(*password)
	}

	client := mqttlib.NewClient(opts)
	if token := client.Connect(); token.Wait() && token.Error() != nil {
		slog.Error("Failed to connect to MQTT broker", "broker", brokerURL, "error", token.Error())
		os.Exit(1)
	}
	defer client.Disconnect(250)

	if token := client.Subscribe(*topic, 0, handleMessage); token.Wait() && token.Error() != nil {
		slog.Error("Failed to subscribe", "topic", *topic, "error", token.Error())
		os.Exit(1)
	}

	fmt.Printf("Listening on %s, topic %q. Press Ctrl+C to quit.\n", brokerURL, *topic)

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	<-sigCh
}

func handleMessage(_ mqttlib.Client, msg mqttlib.Message) {
	var p payload
	if err := json.Unmarshal(msg.Payload(), &p); err != nil {
		slog.Error("Failed to parse message", "topic", msg.Topic(), "error", err)
		return
	}
	printReport(p)
}

// ANSI SGR sequences used to highlight the system state.
const (
	ansiReset  = "\033[0m"
	ansiRed    = "\033[1;31m"
	ansiGreen  = "\033[32m"
	ansiYellow = "\033[33m"
)

// useColor reports whether output should be colorized: only when stdout is
// a terminal (not when piped or redirected to a file) and the user has not
// opted out via the NO_COLOR convention (https://no-color.org/).
var useColor = func() bool {
	if os.Getenv("NO_COLOR") != "" {
		return false
	}
	fi, err := os.Stdout.Stat()
	return err == nil && fi.Mode()&os.ModeCharDevice != 0
}()

// colorize pads value to width and, if enabled and color is non-empty,
// wraps it in color. Padding happens before coloring, as the escape
// sequences would otherwise count towards the field width and break the
// column alignment.
func colorize(value string, width int, color string) string {
	padded := fmt.Sprintf("%-*s", width, value)
	if !useColor || color == "" {
		return padded
	}
	return color + value + ansiReset + padded[len(value):]
}

// formatState colors the system state with the same severity as the HTML
// dashboard: "running" is good (green), "degraded" is critical (red),
// anything else is a warning (yellow).
func formatState(state string) string {
	color := ansiYellow
	switch state {
	case "running":
		color = ansiGreen
	case "degraded":
		color = ansiRed
	}
	return colorize(state, 10, color)
}

// formatSignStatus colors the sign-status like the HTML dashboard's badge
// (see internal/verify.Origin): "trusted" is good (green), "known" is a
// warning (yellow), "first-seen" is red (the dashboard's "serious" orange
// has no standard terminal equivalent), and "unsigned" or anything
// unexpected is left uncolored.
func formatSignStatus(status string) string {
	color := ""
	switch status {
	case "trusted":
		color = ansiGreen
	case "known":
		color = ansiYellow
	case "first-seen":
		color = ansiRed
	}
	return colorize(status, 10, color)
}

func printReport(p payload) {
	fmt.Printf(
		"%-20s state=%s sign=%s metrics=%-5d distro=%s %s uptime=%s load=%.2f/%.2f/%.2f report=%s\n",
		p.Hostname, formatState(p.SystemState), formatSignStatus(p.SignStatus), p.Metrics,
		p.Distribution, p.DistroVersion, formatUptime(p.UptimeSeconds),
		p.LoadAverage1, p.LoadAverage5, p.LoadAverage15, p.ReportTime,
	)
}

func formatUptime(seconds float64) string {
	if seconds <= 0 {
		return "?"
	}
	return time.Duration(seconds * float64(time.Second)).Round(time.Second).String()
}
