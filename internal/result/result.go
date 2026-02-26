// Package result defines the response info type and helpers for filtering
// and formatting fuzzing results.
package result

import "fmt"

// RespInfo holds the collected state for a single HTTP/2 stream response.
type RespInfo struct {
	StreamID    uint32
	Word        string
	Status      int
	Size        int
	HeadersDone bool // HEADERS frame received
	Done        bool // stream fully ended
}

// ShouldShow returns true when ri should be printed, given the active
// match-code and filter-size lists.
//
//   - If matchCodes is non-empty, ri.Status must appear in the list.
//   - If ri.Size appears in filterSizes the result is suppressed.
func ShouldShow(ri *RespInfo, matchCodes []int, filterSizes []int) bool {
	if len(matchCodes) > 0 {
		found := false
		for _, c := range matchCodes {
			if ri.Status == c {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	for _, s := range filterSizes {
		if ri.Size == s {
			return false
		}
	}
	return true
}

// Format returns a fixed-width string representation of a result row.
func Format(ri *RespInfo) string {
	return fmt.Sprintf("%-30s %-7d %-7d", ri.Word, ri.Status, ri.Size)
}

// FormatUnprocessed returns a result row for a stream that was never
// processed by the server (e.g. after a GOAWAY frame).
func FormatUnprocessed(ri *RespInfo) string {
	return fmt.Sprintf("%-30s %-7s %-7s [NOT PROCESSED]", ri.Word, "-", "-")
}
