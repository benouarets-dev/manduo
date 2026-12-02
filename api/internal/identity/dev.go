//go:build manduodev

package identity

import "net/http"

// Dev vertraut einem Header und ist ausschließlich für die lokale Entwicklung.
// config.Load lässt ihn nur auf einer Loopback-Adresse zu.
type Dev struct{}

func (Dev) Authenticate(r *http.Request) (Principal, error) {
	subject := r.Header.Get("X-Dev-Subject")
	if subject == "" {
		return Principal{}, ErrUnauthenticated
	}
	return Principal{Issuer: "dev", Subject: subject}, nil
}
