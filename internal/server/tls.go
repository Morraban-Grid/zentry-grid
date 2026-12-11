package server

import "crypto/tls"

// TLSConfig is used when TLS is enabled.
func TLSConfig() *tls.Config { return &tls.Config{MinVersion: tls.VersionTLS13} }
