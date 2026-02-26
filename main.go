package main

import (
	"fmt"
	"log"
	"net/url"
	"strings"
	"sync"

	"racefuzz/internal/config"
	"racefuzz/internal/http2client"
	"racefuzz/internal/wordlist"
)

func main() {
	cfg := config.ParseFlags()

	words, err := wordlist.Load(cfg.WordlistPath)
	if err != nil {
		log.Fatal("Failed to load wordlist:", err)
	}

	host, addr, path, scheme := resolveTarget(cfg.TargetURL)

	printBanner(cfg, words)

	resultCh := make(chan string, 200)
	donePrinting := startPrinter(resultCh)

	var wg sync.WaitGroup
	sem := make(chan struct{}, cfg.Concurrency)

	for i := 0; i < len(words); i += cfg.BatchSize {
		end := i + cfg.BatchSize
		if end > len(words) {
			end = len(words)
		}
		batch := words[i:end]

		sem <- struct{}{}
		wg.Add(1)

		go func(b []string) {
			defer func() { <-sem }()
			http2client.SendBatch(http2client.BatchConfig{
				Host:         host,
				Addr:         addr,
				Method:       cfg.Method,
				Path:         path,
				Scheme:       scheme,
				ExtraHeaders: []string(cfg.Headers),
				BodyTemplate: cfg.Body,
				MatchCodes:   []int(cfg.MatchCodes),
				FilterSizes:  []int(cfg.FilterSizes),
			}, b, &wg, resultCh)
		}(batch)
	}

	wg.Wait()
	close(resultCh)
	<-donePrinting

	fmt.Println("\n[*] Done")
}

// resolveTarget parses targetURL and returns the host, dial address,
// request-URI path, and scheme.
func resolveTarget(targetURL string) (host, addr, path, scheme string) {
	u, err := url.Parse(targetURL)
	if err != nil {
		log.Fatal(err)
	}
	host = u.Host
	path = u.RequestURI()
	scheme = u.Scheme

	addr = host
	if !strings.Contains(host, ":") {
		if scheme == "https" {
			addr = host + ":443"
		} else {
			addr = host + ":80"
		}
	}
	return
}

// startPrinter launches a goroutine that prints every line sent to ch.
// It returns a channel that is closed once all lines have been printed.
func startPrinter(ch <-chan string) <-chan struct{} {
	done := make(chan struct{})
	go func() {
		for line := range ch {
			fmt.Println(line)
		}
		close(done)
	}()
	return done
}

// printBanner prints the run configuration header.
func printBanner(cfg *config.Config, words []string) {
	fmt.Printf("[*] Target     : %s\n", cfg.TargetURL)
	fmt.Printf("[*] Wordlist   : %s (%d words)\n", cfg.WordlistPath, len(words))
	fmt.Printf("[*] Batch size : %d requests/connection\n", cfg.BatchSize)
	fmt.Printf("[*] Concurrency: %d connections\n", cfg.Concurrency)
	if len(cfg.MatchCodes) == 0 {
		fmt.Printf("[*] Match codes: all\n\n")
	} else {
		fmt.Printf("[*] Match codes: %v\n\n", []int(cfg.MatchCodes))
	}

	fmt.Printf("%-30s %-7s %-7s\n", "WORD", "STATUS", "SIZE")
	fmt.Println(strings.Repeat("-", 46))
}
