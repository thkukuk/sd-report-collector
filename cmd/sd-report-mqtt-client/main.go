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
	port := flag.String("port", cfg.Port, "MQTT broker port")
	tlsEnabled := flag.Bool("tls", cfg.TLS, "connect via TLS")
	topic := flag.String("topic", cfg.TopicPrefix+"/#", "topic filter to subscribe to")
	username := flag.String("username", cfg.Username, "MQTT username")
	password := flag.String("password", cfg.Password, "MQTT password (or set MQTT_PASSWORD)")
	flag.Parse()

	if envPassword := os.Getenv("MQTT_PASSWORD"); envPassword != "" {
		*password = envPassword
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

func printReport(p payload) {
	fmt.Printf(
		"%-20s state=%-10s sign=%-10s metrics=%-5d distro=%s %s uptime=%s load=%.2f/%.2f/%.2f report=%s\n",
		p.Hostname, p.SystemState, p.SignStatus, p.Metrics,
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
