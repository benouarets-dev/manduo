package webhooks

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"time"

	"github.com/google/uuid"
)

const sendTimeout = 5 * time.Second

type Sender struct {
	client      *http.Client
	development bool
}

func NewSender(development bool) *Sender {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	if !development {
		transport.DialContext = dialPublic
	}
	return &Sender{
		client: &http.Client{
			Timeout: sendTimeout, Transport: transport,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
		development: development,
	}
}

var blockedAddresses = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("2001::/23"),
	netip.MustParsePrefix("2002::/16"),
}

var globalIPv6 = netip.MustParsePrefix("2000::/3")

func publicAddress(ip netip.Addr) bool {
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

func dialPublic(ctx context.Context, network, target string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(target)
	if err != nil {
		return nil, err
	}
	addresses, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	if err != nil {
		return nil, err
	}
	dialer := net.Dialer{Timeout: sendTimeout}
	for _, ip := range addresses {
		if publicAddress(ip) {
			conn, err := dialer.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
			if err == nil {
				return conn, nil
			}
		}
	}
	return nil, errors.New("webhook destination unavailable")
}

func (s *Sender) validURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.User != nil || u.Fragment != "" {
		return false
	}
	if s.development {
		return u.Scheme == "http" || u.Scheme == "https"
	}
	if ip, err := netip.ParseAddr(u.Hostname()); err == nil && !publicAddress(ip) {
		return false
	}
	return u.Scheme == "https"
}

type sendResult struct {
	code    *int
	message *string
}

func failedSend(message string) sendResult { return sendResult{message: &message} }

func (s *Sender) send(ctx context.Context, target, event, secret string, id uuid.UUID, body []byte) sendResult {
	if !s.validURL(target) {
		return failedSend("Ungültige oder nicht erlaubte Webhook-Zieladresse.")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target, bytes.NewReader(body))
	if err != nil {
		return failedSend("Ungültige Webhook-Zieladresse.")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Manduo-Event", event)
	req.Header.Set("X-Manduo-Delivery", id.String())
	req.Header.Set("X-Manduo-Signature", Sign(secret, time.Now().Unix(), body))
	resp, err := s.client.Do(req)
	if err != nil {
		return failedSend("Webhook-Ziel konnte nicht erreicht werden.")
	}
	_ = resp.Body.Close()
	code := resp.StatusCode
	if code >= 200 && code < 300 {
		return sendResult{code: &code}
	}
	message := fmt.Sprintf("HTTP %d", code)
	return sendResult{code: &code, message: &message}
}

// HTTPClient liefert den abgesicherten Client: keine Weiterleitungen, im Betrieb nur
// öffentliche Ziele.
func (s *Sender) HTTPClient() *http.Client { return s.client }

// CheckURL prüft ein Ziel nach denselben Regeln wie Webhook-Adressen.
func (s *Sender) CheckURL(u *url.URL) error {
	if !s.validURL(u.String()) {
		return errors.New("Ungültige oder nicht erlaubte Zieladresse. Erlaubt sind öffentliche HTTPS-Adressen.")
	}
	return nil
}
