// Package netguard baut HTTP-Clients für Integrationen, deren Adresse ein Mandant selbst einträgt
// (DocuSeal, Stalwart). Sie verbinden sich nur mit öffentlichen Adressen – geprüft nach der
// DNS-Auflösung, also auch gegen DNS-Rebinding und Weiterleitungen –, damit über diese Adressen
// keine internen Dienste (Metadaten, Datenbank, Metrics) erreichbar sind.
//
// Ausnahmen: MANDUO_ENV=development erlaubt alles (lokale Entwicklung), und
// MANDUO_PRIVATE_INTEGRATION_HOSTS (kommagetrennte Hostnamen) erlaubt einzelne interne Hosts,
// z. B. einen selbst betriebenen Stalwart im internen Netz.
package netguard

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"os"
	"strings"
	"sync/atomic"
	"time"
)

// ErrBlocked: Die Zieladresse ist nicht öffentlich und nicht freigegeben.
var ErrBlocked = errors.New("integration destination not allowed")

var (
	allowAll     atomic.Bool
	allowedHosts = map[string]bool{}
)

func init() {
	allowAll.Store(os.Getenv("MANDUO_ENV") == "development")
	for _, h := range strings.Split(os.Getenv("MANDUO_PRIVATE_INTEGRATION_HOSTS"), ",") {
		if h = strings.ToLower(strings.TrimSpace(h)); h != "" {
			allowedHosts[h] = true
		}
	}
}

// AllowPrivate schaltet die Prüfung ab (Tests mit httptest-Servern auf 127.0.0.1) und gibt eine
// Funktion zurück, die den vorherigen Zustand wiederherstellt.
func AllowPrivate() (restore func()) { return set(true) }

// Enforce schaltet die Prüfung (wieder) ein, z. B. in Tests, die die Sperre selbst prüfen.
func Enforce() (restore func()) { return set(false) }

func set(v bool) func() {
	before := allowAll.Swap(v)
	return func() { allowAll.Store(before) }
}

var blockedAddresses = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("64:ff9b::/96"),
	netip.MustParsePrefix("2001::/23"),
	netip.MustParsePrefix("2002::/16"),
}

var globalIPv6 = netip.MustParsePrefix("2000::/3")

// PublicAddress meldet, ob eine IP öffentlich routbar ist (kein Loopback, privat, link-local,
// CGNAT, Metadaten, Dokumentations- oder Übergangsnetz).
func PublicAddress(ip netip.Addr) bool {
	ip = ip.Unmap()
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.Is6() && !globalIPv6.Contains(ip) {
		return false
	}
	for _, prefix := range blockedAddresses {
		if prefix.Contains(ip) {
			return false
		}
	}
	return true
}

func dial(timeout time.Duration) func(ctx context.Context, network, target string) (net.Conn, error) {
	dialer := net.Dialer{Timeout: timeout}
	return func(ctx context.Context, network, target string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(target)
		if err != nil {
			return nil, err
		}
		if allowAll.Load() || allowedHosts[strings.ToLower(host)] {
			return dialer.DialContext(ctx, network, target)
		}
		addresses, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
		if err != nil {
			return nil, err
		}
		for _, ip := range addresses {
			if PublicAddress(ip) {
				conn, err := dialer.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
				if err == nil {
					return conn, nil
				}
			}
		}
		return nil, ErrBlocked
	}
}

// Client liefert einen HTTP-Client ohne Proxy, der nur öffentliche Ziele erreicht und höchstens
// drei Weiterleitungen auf denselben Host folgt (nie von HTTPS auf HTTP).
func Client(timeout time.Duration) *http.Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	transport.DialContext = dial(timeout)
	return &http.Client{
		Timeout:   timeout,
		Transport: transport,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			first := via[0].URL
			if len(via) > 3 || !strings.EqualFold(req.URL.Host, first.Host) ||
				first.Scheme == "https" && req.URL.Scheme != "https" {
				return http.ErrUseLastResponse
			}
			return nil
		},
	}
}
