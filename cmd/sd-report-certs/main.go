// Command sd-report-certs manages the self-signed CA, server certificate,
// and client certificates used for sd-report-collector's mTLS, storing them
// below /etc/sd-report-collector.
package main

import (
	"flag"
	"fmt"
	"os"
	"strings"

	"sd-report-collector/internal/certgen"
	"sd-report-collector/internal/version"
)

// stringList collects repeated occurrences of a flag into a slice.
type stringList []string

func (l *stringList) String() string { return strings.Join(*l, ",") }

func (l *stringList) Set(value string) error {
	*l = append(*l, value)
	return nil
}

// parseArgs parses args with fs, allowing flags and positional arguments to
// be interleaved in any order. The flag package otherwise stops parsing at
// the first non-flag argument, so e.g. "client myhost --force" would
// otherwise leave "--force" as an unwanted second positional argument.
func parseArgs(fs *flag.FlagSet, args []string) ([]string, error) {
	var positional []string
	for {
		if err := fs.Parse(args); err != nil {
			return nil, err
		}
		remaining := fs.Args()
		if len(remaining) == 0 {
			break
		}
		positional = append(positional, remaining[0])
		args = remaining[1:]
	}
	return positional, nil
}

func usage() {
	fmt.Fprintf(os.Stderr, `Usage:
  sd-report-certs init [--force] [--san=<name-or-ip>]...
      Generate the CA and server certificate/key, and a config drop-in
      pointing sd-report-collector at them. The server certificate's SAN
      list always includes the machine's hostname and "localhost"; pass
      --san (repeatable) to add further hostnames or IP addresses clients
      may use to reach the server, e.g. --san=192.168.3.16.

  sd-report-certs server [--force] [--san=<name-or-ip>]...
      Regenerate the server certificate/key, signed by the existing CA,
      without touching the CA or any client certificates. The SAN list
      always includes the machine's hostname and "localhost"; pass --san
      (repeatable) for every other hostname or IP address clients may use to
      reach the server, e.g. --san=192.168.3.16. --san flags replace the
      previous extra SAN list rather than adding to it, so list all of them
      each time, not just the new one.

  sd-report-certs client <name> [--force]
      Generate a certificate/key for client <name>, signed by the CA.

Certificates are stored below %s.
`, certgen.DefaultBaseDir)
	os.Exit(2)
}

func main() {
	if len(os.Args) < 2 {
		usage()
	}

	switch os.Args[1] {
	case "--version":
		version.Print("sd-report-certs")

	case "init":
		fs := flag.NewFlagSet("init", flag.ExitOnError)
		force := fs.Bool("force", false, "regenerate an existing CA/server certificate")
		var sans stringList
		fs.Var(&sans, "san", "additional hostname or IP address for the server certificate (repeatable)")
		positional, err := parseArgs(fs, os.Args[2:])
		if err != nil {
			os.Exit(2)
		}
		if len(positional) != 0 {
			usage()
		}
		if err := certgen.Init(certgen.DefaultBaseDir, sans, *force); err != nil {
			fmt.Fprintln(os.Stderr, "sd-report-certs:", err)
			os.Exit(1)
		}

	case "server":
		fs := flag.NewFlagSet("server", flag.ExitOnError)
		force := fs.Bool("force", false, "regenerate an existing server certificate")
		var sans stringList
		fs.Var(&sans, "san", "additional hostname or IP address for the server certificate (repeatable)")
		positional, err := parseArgs(fs, os.Args[2:])
		if err != nil {
			os.Exit(2)
		}
		if len(positional) != 0 {
			usage()
		}
		if err := certgen.Server(certgen.DefaultBaseDir, sans, *force); err != nil {
			fmt.Fprintln(os.Stderr, "sd-report-certs:", err)
			os.Exit(1)
		}

	case "client":
		fs := flag.NewFlagSet("client", flag.ExitOnError)
		force := fs.Bool("force", false, "overwrite an existing client certificate")
		positional, err := parseArgs(fs, os.Args[2:])
		if err != nil {
			os.Exit(2)
		}
		if len(positional) != 1 {
			usage()
		}
		if err := certgen.Client(certgen.DefaultBaseDir, positional[0], *force); err != nil {
			fmt.Fprintln(os.Stderr, "sd-report-certs:", err)
			os.Exit(1)
		}

	default:
		usage()
	}
}
