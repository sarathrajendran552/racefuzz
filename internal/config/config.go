// Package config defines the CLI flag types and the Config struct that is
// populated by ParseFlags and passed to the rest of the program.
package config

import (
	"flag"
	"fmt"
	"log"
	"strconv"
	"strings"
)

// HeaderList is a repeatable -H flag value.
type HeaderList []string

func (h *HeaderList) String() string      { return fmt.Sprint(*h) }
func (h *HeaderList) Set(v string) error  { *h = append(*h, v); return nil }

// IntList is a comma-separated integer flag value (used for -mc and -fs).
type IntList []int

func (l *IntList) String() string { return fmt.Sprint(*l) }
func (l *IntList) Set(value string) error {
	for _, s := range strings.Split(value, ",") {
		n, err := strconv.Atoi(strings.TrimSpace(s))
		if err != nil {
			return err
		}
		*l = append(*l, n)
	}
	return nil
}

// Config holds all resolved runtime configuration.
type Config struct {
	// Network / request
	TargetURL string
	Method    string
	Body      string
	Headers   HeaderList

	// Fuzzing
	WordlistPath string
	BatchSize    int
	Concurrency  int

	// Output filtering
	MatchCodes  IntList
	FilterSizes IntList
}

// ParseFlags parses os.Args and returns a populated Config.
// It calls log.Fatal on missing required flags.
func ParseFlags() *Config {
	cfg := &Config{}

	flag.StringVar(&cfg.TargetURL, "u", "", "Target URL (use FUZZ as placeholder)")
	flag.StringVar(&cfg.Method, "X", "GET", "HTTP method")
	flag.StringVar(&cfg.Body, "d", "", "Request body (use FUZZ as placeholder)")
	flag.Var(&cfg.Headers, "H", "Header (repeatable, FUZZ supported)")
	flag.StringVar(&cfg.WordlistPath, "w", "", "Wordlist file path")
	flag.IntVar(&cfg.BatchSize, "n", 10, "Requests per TCP connection (sent in one packet)")
	flag.IntVar(&cfg.Concurrency, "c", 1, "Concurrent TCP connections")
	flag.Var(&cfg.MatchCodes, "mc", "Match HTTP status codes (comma-separated, e.g. 200,302)")
	flag.Var(&cfg.FilterSizes, "fs", "Filter response sizes (comma-separated)")
	flag.Parse()

	if cfg.TargetURL == "" {
		log.Fatal("Target URL required (-u)")
	}
	if cfg.WordlistPath == "" {
		log.Fatal("Wordlist required (-w)")
	}

	return cfg
}
