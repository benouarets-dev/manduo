// Package identity beschreibt, wer eine Anfrage stellt.
package identity

import (
	"errors"
	"net/http"

	"github.com/google/uuid"
)

var ErrUnauthenticated = errors.New("unauthenticated")

// Principal ist eine authentifizierte Identität, noch ohne fachliche Rechte.
type Principal struct {
	Issuer       string
	Subject      string
	Organization uuid.UUID
	// Sandbox: die Anfrage gilt dem Testbereich des Mandanten.
	Sandbox bool `json:",omitempty"`
}

// Authenticator prüft die Identität vor fachlichen Berechtigungen.
type Authenticator interface {
	Authenticate(*http.Request) (Principal, error)
}

type Role string

const (
	Owner      Role = "owner"
	Admin      Role = "admin"
	Accounting Role = "accounting"
	Sales      Role = "sales"
	Support    Role = "support"
	ReadOnly   Role = "readonly"
)

func (r Role) CanWriteCustomers() bool {
	switch r {
	case Owner, Admin, Accounting, Sales:
		return true
	}
	return false
}

func (r Role) CanWriteSales() bool {
	return r == Owner || r == Admin || r == Sales
}

func (r Role) CanManage() bool { return r == Owner || r == Admin }

func (r Role) CanSeeInvoices() bool {
	return r == Owner || r == Admin || r == Accounting || r == Sales
}

// CanBill: wer Rechnungsentwürfe anlegt.
func (r Role) CanBill() bool { return r == Owner || r == Admin || r == Accounting }

// CanTrack: wer Zeiten und Aufgaben erfasst.
func (r Role) CanTrack() bool { return r != ReadOnly && r != "" }

// ContactRole ist die Rolle eines Ansprechpartners im Kundenportal.
type ContactRole string

const (
	ContactAdmin      ContactRole = "admin"
	ContactEmployee   ContactRole = "employee"
	ContactAccounting ContactRole = "accounting"
	ContactReadOnly   ContactRole = "readonly"
)

func (r ContactRole) Valid() bool {
	switch r {
	case ContactAdmin, ContactEmployee, ContactAccounting, ContactReadOnly:
		return true
	}
	return false
}
