package agent

import (
	"net"
	"net/url"
	"strings"
)

// IsLocalEndpoint reports whether this profile talks to a self-hosted or
// LAN model server rather than a public hosted API. Used to decide when an
// unset context_window_k is unsafe: hosted defaults of 200K are wrong for a
// local server whose served window is 128K or less.
func (c Config) IsLocalEndpoint() bool {
	if c.Format == FormatOllama {
		return true
	}
	raw := strings.TrimSpace(c.BaseURL)
	if raw == "" {
		return false
	}
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	host := u.Hostname()
	if host == "" {
		return false
	}
	if strings.EqualFold(host, "localhost") || strings.EqualFold(host, "host.docker.internal") {
		return true
	}
	ip := net.ParseIP(host)
	if ip == nil {
		return false
	}
	return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast()
}

// ConservativeLocalWindowTokens is the compaction window used for a local
// profile whose context_window_k is unset and whose served window could not
// be probed. 96K sits below the common 128K llama-server window so
// compaction starts before the server rejects the request.
const ConservativeLocalWindowTokens = 96_000

// SafeCompactionWindowTokens leaves a margin under a probed served window so
// compaction starts before the server overflows. 90% of 131072 is about 118K,
// matching the documented advice to set context_window_k a little below 128K.
func SafeCompactionWindowTokens(served int) int {
	if served <= 0 {
		return ConservativeLocalWindowTokens
	}
	safe := served * 9 / 10
	floor := minWindowK * 1000
	if safe < floor {
		if served < floor {
			return served
		}
		return floor
	}
	return safe
}
