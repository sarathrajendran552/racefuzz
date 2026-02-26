package http2client

import (
	"bytes"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/http2"
	"golang.org/x/net/http2/hpack"

	"racefuzz/internal/result"
)

const (
	// connectionWindowSize is the HTTP/2 connection-level flow-control window
	// sent via a WINDOW_UPDATE on stream 0.  Setting this large prevents the
	// server hitting the default 65 535-byte limit and sending GOAWAY
	// FLOW_CONTROL_ERROR mid-batch.
	connectionWindowSize = 1 << 30 // 1 GiB

	// streamWindowSize is advertised in the client SETTINGS frame and applies
	// per-stream.
	streamWindowSize = 1 << 30 // 1 GiB

	// readTimeout is the per-frame deadline reset on every successful read.
	readTimeout = 10 * time.Second
)

// BatchConfig carries all the parameters needed to fuzz a single batch of words
// over one TCP connection.
type BatchConfig struct {
	Host         string
	Addr         string
	Method       string
	Path         string
	Scheme       string
	ExtraHeaders []string
	BodyTemplate string
	MatchCodes   []int
	FilterSizes  []int
}

// SendBatch dials a fresh TLS/HTTP2 connection, fires one request per word in
// the batch (all pipelined into a single TCP write), reads all responses, and
// sends printable result lines to resultCh.
//
// wg.Done() is called before the function returns.
func SendBatch(cfg BatchConfig, words []string, wg *sync.WaitGroup, resultCh chan<- string) {
	defer wg.Done()

	tlsConn, err := DialTLS(cfg.Host, cfg.Addr)
	if err != nil {
		fmt.Fprintf(os.Stderr, "[!] Connection error: %v\n", err)
		return
	}
	defer tlsConn.Close()

	outBuf, streamWords := buildRequestBuffer(cfg, words)

	if _, err := tlsConn.Write(outBuf); err != nil {
		fmt.Fprintf(os.Stderr, "[!] Write error: %v\n", err)
		return
	}

	readResponses(tlsConn, streamWords, len(words), cfg.MatchCodes, cfg.FilterSizes, resultCh)
}

// buildRequestBuffer writes the HTTP/2 client preface, SETTINGS, connection
// WINDOW_UPDATE, and one HEADERS (+optional DATA) frame per word into a single
// buffer.  It also returns the stream-ID → word mapping needed for result
// attribution.
func buildRequestBuffer(cfg BatchConfig, words []string) ([]byte, map[uint32]string) {
	var buf bytes.Buffer
	framer := http2.NewFramer(&buf, nil)

	buf.WriteString(http2.ClientPreface)

	framer.WriteSettings(http2.Setting{
		ID:  http2.SettingInitialWindowSize,
		Val: streamWindowSize,
	})
	framer.WriteWindowUpdate(0, connectionWindowSize)

	streamWords := make(map[uint32]string, len(words))
	streamID := uint32(1)

	for _, word := range words {
		body := []byte(strings.ReplaceAll(cfg.BodyTemplate, "FUZZ", word))
		hdrBytes := EncodeHeaders(cfg.Method, cfg.Path, cfg.Scheme, cfg.Host, cfg.ExtraHeaders, len(body), word)

		framer.WriteHeaders(http2.HeadersFrameParam{
			StreamID:      streamID,
			BlockFragment: hdrBytes,
			EndHeaders:    true,
			EndStream:     len(body) == 0,
		})
		if len(body) > 0 {
			framer.WriteData(streamID, true, body)
		}

		streamWords[streamID] = word
		streamID += 2
	}

	return buf.Bytes(), streamWords
}

// readResponses reads HTTP/2 frames from conn until all expected streams have
// ended (or an unrecoverable error occurs) and emits formatted result lines.
//
// A single HPACK decoder is shared across all frames on the connection; this is
// required because the server's dynamic table is built up incrementally and a
// fresh decoder per frame would be unable to decode later responses.
func readResponses(
	conn interface {
		Read([]byte) (int, error)
		Write([]byte) (int, error)
		SetReadDeadline(time.Time) error
	},
	streamWords map[uint32]string,
	total int,
	matchCodes []int,
	filterSizes []int,
	resultCh chan<- string,
) {
	framer := http2.NewFramer(conn, conn)
	decoder := hpack.NewDecoder(65536, nil)
	responses := make(map[uint32]*result.RespInfo, total)
	received := 0

	for received < total {
		conn.SetReadDeadline(time.Now().Add(readTimeout))

		f, err := framer.ReadFrame()
		if err != nil {
			fmt.Fprintf(os.Stderr, "[!] Read stopped after %d/%d: %v\n", received, total, err)
			break
		}

		switch fr := f.(type) {

		case *http2.SettingsFrame:
			handleSettings(conn, fr)

		case *http2.HeadersFrame:
			ri := getOrCreate(responses, fr.StreamID, streamWords)
			decodeStatusHeader(decoder, fr.HeaderBlockFragment(), ri)
			ri.HeadersDone = true

			if fr.StreamEnded() {
				received += markDone(ri, matchCodes, filterSizes, resultCh, "")
			}

		case *http2.DataFrame:
			ri := getOrCreate(responses, fr.StreamID, streamWords)
			ri.Size += len(fr.Data())

			if fr.StreamEnded() {
				received += markDone(ri, matchCodes, filterSizes, resultCh, "")
			}

		case *http2.RSTStreamFrame:
			ri := getOrCreate(responses, fr.StreamID, streamWords)
			suffix := fmt.Sprintf(" [RST:%d]", fr.ErrCode)
			received += markDone(ri, matchCodes, filterSizes, resultCh, suffix)

		case *http2.GoAwayFrame:
			fmt.Fprintf(os.Stderr, "[!] GOAWAY received: lastStream=%d err=%v\n",
				fr.LastStreamID, fr.ErrCode)
			for sid, ri := range responses {
				if !ri.Done && sid > fr.LastStreamID {
					ri.Done = true
					received++
					resultCh <- result.FormatUnprocessed(ri)
				}
			}
			return
		}
	}
}

// handleSettings ACKs a server SETTINGS frame.  Without the ACK the server
// may stall and refuse to send responses.
func handleSettings(conn interface{ Write([]byte) (int, error) }, _ *http2.SettingsFrame) {
	var ackBuf bytes.Buffer
	http2.NewFramer(&ackBuf, nil).WriteSettingsAck()
	conn.Write(ackBuf.Bytes())
}

// getOrCreate returns the existing RespInfo for streamID or creates and
// registers a new one.
func getOrCreate(responses map[uint32]*result.RespInfo, streamID uint32, streamWords map[uint32]string) *result.RespInfo {
	ri, ok := responses[streamID]
	if !ok {
		ri = &result.RespInfo{StreamID: streamID, Word: streamWords[streamID]}
		responses[streamID] = ri
	}
	return ri
}

// decodeStatusHeader extracts the :status pseudo-header from an HPACK block
// and stores the integer value in ri.Status.
func decodeStatusHeader(dec *hpack.Decoder, block []byte, ri *result.RespInfo) {
	hdrs, err := dec.DecodeFull(block)
	if err != nil {
		return
	}
	for _, h := range hdrs {
		if h.Name == ":status" {
			fmt.Sscanf(h.Value, "%d", &ri.Status)
		}
	}
}

// markDone transitions ri to Done and, if appropriate, emits a result line.
// It returns 1 if this was the first time ri was marked done, else 0.
func markDone(ri *result.RespInfo, matchCodes, filterSizes []int, resultCh chan<- string, suffix string) int {
	if ri.Done {
		return 0
	}
	ri.Done = true
	if result.ShouldShow(ri, matchCodes, filterSizes) {
		resultCh <- result.Format(ri) + suffix
	}
	return 1
}
