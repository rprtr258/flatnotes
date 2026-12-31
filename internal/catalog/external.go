package catalog

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"time"
)

// IsGlobalUnicast includes private addresses and several special-purpose
// networks. Only route public IPv4 or current global IPv6 allocations.
var reserved = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"), netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"), netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("192.88.99.0/24"), netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("198.51.100.0/24"), netip.MustParsePrefix("203.0.113.0/24"),
	netip.MustParsePrefix("240.0.0.0/4"), netip.MustParsePrefix("2001::/23"),
	netip.MustParsePrefix("2001:db8::/32"), netip.MustParsePrefix("2002::/16"),
	netip.MustParsePrefix("3fff::/20"),
}

func public(ip netip.Addr) bool {
	ip = ip.Unmap()
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.Zone() != "" {
		return false
	}
	if ip.Is6() && !netip.MustParsePrefix("2000::/3").Contains(ip) {
		return false
	}
	for _, prefix := range reserved {
		if prefix.Contains(ip) {
			return false
		}
	}
	return true
}

var errBlocked = errors.New("URL is not a public HTTP(S) destination")

// Pin the actual connection to the checked address, including on redirects.
func dialPublic(ctx context.Context, network, addr string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, err
	}
	ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	if err != nil {
		return nil, err
	}
	for _, ip := range ips {
		if public(ip) {
			d := net.Dialer{Timeout: 3 * time.Second}
			return d.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
		}
	}
	return nil, errBlocked
}

func allowed(u *url.URL) bool {
	return u.User == nil && u.Hostname() != "" && (u.Scheme == "http" || u.Scheme == "https") && (u.Port() == "" || u.Port() == "80" || u.Port() == "443")
}

// CheckExternal is deliberately separate from Scan and Doctor. Probe each
// unique URL at most once per run and never forward credentials or referrers.
func (s *Snapshot) CheckExternal(ctx context.Context) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	transport := &http.Transport{DialContext: dialPublic, MaxResponseHeaderBytes: 32768}
	defer transport.CloseIdleConnections()
	client := &http.Client{Timeout: 4 * time.Second, Transport: transport, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) > 4 || !allowed(req.URL) {
			return errBlocked
		}
		req.Header.Del("Referer")
		return nil
	}}
	statuses := map[string]int{}
	for _, r := range s.Tables["links"] {
		if r["kind"] != "external" {
			continue
		}
		target := r["target"].(string)
		req, err := http.NewRequestWithContext(ctx, http.MethodHead, target, nil)
		if err != nil || !allowed(req.URL) {
			continue
		}
		status, known := statuses[target]
		if !known {
			if resp, err := client.Do(req); err == nil {
				status = resp.StatusCode
				resp.Body.Close()
			}
			statuses[target] = status
		}
		switch {
		case status >= 200 && status < 400:
			r["broken"] = false
		case status == 404 || status == 410:
			r["broken"] = true
			s.AddDiagnostic("warning", "external-link", r["note"].(string)+".md", r["line"].(int), 1, fmt.Sprintf("HTTP %d", status), target)
		default:
			s.AddDiagnostic("info", "external-link", r["note"].(string)+".md", r["line"].(int), 1, "Could not verify URL", target)
		}
	}
}
