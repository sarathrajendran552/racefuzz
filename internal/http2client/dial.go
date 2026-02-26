// Package http2client handles raw HTTP/2 connections: TLS dialing, header
// encoding, and sending batches of pipelined requests on a single connection.
package http2client

import (
	"crypto/tls"
	"fmt"
	"net"
	"strings"
)

// DialTLS opens a TCP connection to addr, performs a TLS handshake with the
// given host SNI, and negotiates HTTP/2 (h2) via ALPN.
// Returns an error if the server does not support HTTP/2.
func DialTLS(host, addr string) (*tls.Conn, error) {
	tcpConn, err := net.Dial("tcp", addr)
	if err != nil {
		return nil, err
	}
	tcpConn.(*net.TCPConn).SetNoDelay(true)

	tlsConn := tls.Client(tcpConn, &tls.Config{
		ServerName: strings.Split(host, ":")[0],
		NextProtos: []string{"h2"},
	})
	if err := tlsConn.Handshake(); err != nil {
		tlsConn.Close()
		return nil, err
	}
	if tlsConn.ConnectionState().NegotiatedProtocol != "h2" {
		tlsConn.Close()
		return nil, fmt.Errorf("HTTP/2 not negotiated")
	}
	return tlsConn, nil
}
