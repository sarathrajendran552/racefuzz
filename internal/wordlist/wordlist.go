// Package wordlist provides utilities for loading fuzzing wordlists from disk.
package wordlist

import (
	"bufio"
	"os"
	"strings"
)

// Load reads the file at path and returns one entry per non-empty line.
func Load(path string) ([]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var words []string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line != "" {
			words = append(words, line)
		}
	}
	return words, sc.Err()
}
