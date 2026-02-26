package http2client

import (
	"bytes"
	"fmt"
	"strings"

	"golang.org/x/net/http2/hpack"
)

// EncodeHeaders builds an HPACK-encoded header block for a single request.
// Any occurrence of "FUZZ" in path, host, or header values is replaced with word.
// If bodyLen > 0, a content-length header is appended.
func EncodeHeaders(method, path, scheme, host string, extraHeaders []string, bodyLen int, word string) []byte {
	var hbuf bytes.Buffer
	enc := hpack.NewEncoder(&hbuf)

	replace := func(s string) string {
		return strings.ReplaceAll(s, "FUZZ", word)
	}

	fields := []hpack.HeaderField{
		{Name: ":method", Value: method},
		{Name: ":path", Value: replace(path)},
		{Name: ":scheme", Value: scheme},
		{Name: ":authority", Value: replace(host)},
	}

	for _, h := range extraHeaders {
		parts := strings.SplitN(h, ":", 2)
		if len(parts) == 2 {
			fields = append(fields, hpack.HeaderField{
				Name:  strings.ToLower(strings.TrimSpace(parts[0])),
				Value: replace(strings.TrimSpace(parts[1])),
			})
		}
	}

	if bodyLen > 0 {
		fields = append(fields, hpack.HeaderField{
			Name:  "content-length",
			Value: fmt.Sprint(bodyLen),
		})
	}

	for _, f := range fields {
		enc.WriteField(f)
	}
	return hbuf.Bytes()
}
