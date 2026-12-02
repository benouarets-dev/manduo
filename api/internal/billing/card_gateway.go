package billing

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
)

var (
	ErrCardProvider           = errors.New("card payment provider could not complete the request")
	ErrCardPending            = errors.New("card setup not confirmed")
	ErrCardReplacementChanged = errors.New("card replacement must be confirmed for the current card")
)

var providerID = regexp.MustCompile(`^[a-z]+_[a-zA-Z0-9_]{1,180}$`)
var cardLastFour = regexp.MustCompile(`^[0-9]{4}$`)

type cardProvider struct {
	name, account, key string
	revision           uuid.UUID
}

type cardGateway struct {
	client *http.Client
}

var hostedCards = cardGateway{client: &http.Client{
	Timeout:       10 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}}

type gatewayResponseError struct{ status int }

func (e gatewayResponseError) Error() string {
	return fmt.Sprintf("payment provider returned HTTP %d", e.status)
}

func (g cardGateway) request(ctx context.Context, p cardProvider, method, path, key string, form url.Values, payload any, out any) error {
	base := "https://api.stripe.com/v1"
	contentType := "application/x-www-form-urlencoded"
	var body io.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	}
	if p.name == "mollie" {
		base = "https://api.mollie.com/v2"
		contentType = "application/json"
		if payload != nil {
			raw, err := json.Marshal(payload)
			if err != nil {
				return err
			}
			body = strings.NewReader(string(raw))
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, base+path, body)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+p.key)
	if body != nil {
		req.Header.Set("Content-Type", contentType)
	}
	if p.name == "stripe" && p.account != "" {
		req.Header.Set("Stripe-Account", p.account)
	}
	if key != "" {
		req.Header.Set("Idempotency-Key", key)
	}
	resp, err := g.client.Do(req)
	if err != nil {
		return ErrCardProvider
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return gatewayResponseError{resp.StatusCode}
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 256<<10)).Decode(out); err != nil {
		return ErrCardProvider
	}
	return nil
}

type cardSetup struct {
	customer, id, checkout string
}

func (g cardGateway) beginSetup(ctx context.Context, p cardProvider, setupID uuid.UUID, name, callback string) (cardSetup, error) {
	key := "manduo-card-" + setupID.String()
	var customer struct{ ID string }
	err := g.request(ctx, p, http.MethodPost, "/customers", key+"-customer",
		url.Values{"name": {name}}, map[string]string{"name": name}, &customer)
	if err != nil {
		return cardSetup{}, err
	}
	if !providerID.MatchString(customer.ID) {
		return cardSetup{}, ErrCardProvider
	}

	var session struct {
		ID    string
		URL   string
		Links struct{ Checkout struct{ Href string } } `json:"_links"`
	}
	base := strings.Split(callback, "?")[0]
	form := url.Values{
		"mode": {"setup"}, "customer": {customer.ID}, "currency": {"eur"},
		"payment_method_types[0]": {"card"}, "success_url": {callback}, "cancel_url": {base},
	}
	payload := map[string]any{
		"amount": mollieAmount{Currency: "EUR", Value: "0.00"}, "customerId": customer.ID,
		"sequenceType": "first", "method": "creditcard", "redirectUrl": callback,
		"description": "Karteneinrichtung für wiederkehrende Manduo-Zahlungen",
	}
	if strings.HasPrefix(p.account, "pfl_") && !strings.HasPrefix(p.key, "live_") && !strings.HasPrefix(p.key, "test_") {
		payload["profileId"] = p.account
	}
	path := "/checkout/sessions"
	if p.name == "mollie" {
		path = "/payments"
	}
	if err := g.request(ctx, p, http.MethodPost, path, key+"-setup", form, payload, &session); err != nil {
		return cardSetup{}, err
	}
	checkout := session.URL
	if p.name == "mollie" {
		checkout = session.Links.Checkout.Href
	}
	if !providerID.MatchString(session.ID) || !validHostedCardURL(p.name, checkout) {
		return cardSetup{}, ErrCardProvider
	}
	return cardSetup{customer: customer.ID, id: session.ID, checkout: checkout}, nil
}

func validHostedCardURL(provider, raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" {
		return false
	}
	host := u.Hostname()
	if provider == "stripe" {
		return host == "checkout.stripe.com"
	}
	return host == "mollie.com" || strings.HasSuffix(host, ".mollie.com")
}

type cardMethod struct {
	id, brand, lastFour string
}

func (g cardGateway) confirmSetup(ctx context.Context, p cardProvider, setup cardSetup) (cardMethod, error) {
	if p.name == "mollie" {
		return g.confirmMollieSetup(ctx, p, setup)
	}
	var session struct {
		Status, Mode, Customer string
		Intent                 string `json:"setup_intent"`
	}
	if err := g.request(ctx, p, http.MethodGet, "/checkout/sessions/"+url.PathEscape(setup.id), "", nil, nil, &session); err != nil {
		return cardMethod{}, err
	}
	if session.Status != "complete" || session.Mode != "setup" || session.Customer != setup.customer || !providerID.MatchString(session.Intent) {
		return cardMethod{}, ErrCardPending
	}
	var intent struct {
		Status, Customer, Usage string
		Method                  struct {
			ID, Type, Customer string
			Card               struct{ Brand, Last4 string }
		} `json:"payment_method"`
	}
	if err := g.request(ctx, p, http.MethodGet, "/setup_intents/"+url.PathEscape(session.Intent)+"?expand%5B%5D=payment_method", "", nil, nil, &intent); err != nil {
		return cardMethod{}, err
	}
	method := intent.Method
	if intent.Status != "succeeded" || intent.Usage != "off_session" || intent.Customer != setup.customer ||
		method.Type != "card" || method.Customer != setup.customer || !providerID.MatchString(method.ID) {
		return cardMethod{}, ErrCardPending
	}
	last := ""
	if cardLastFour.MatchString(method.Card.Last4) {
		last = method.Card.Last4
	}
	return cardMethod{id: method.ID, brand: method.Card.Brand, lastFour: last}, nil
}

type mollieCardDetails struct {
	CardLabel       string
	CardNumber      string
	CardNumberLast4 string
}

type mollieCardMandate struct {
	ID, Status, Method string
	Details            mollieCardDetails
}

func mollieCardMethod(id string, details ...mollieCardDetails) cardMethod {
	method := cardMethod{id: id}
	for _, d := range details {
		if method.brand == "" {
			method.brand = strings.TrimSpace(d.CardLabel)
		}
		if method.lastFour == "" {
			for _, value := range []string{d.CardNumberLast4, d.CardNumber} {
				if cardLastFour.MatchString(value) {
					method.lastFour = value
					break
				}
			}
		}
	}
	return method
}

func (g cardGateway) getMollieCardMandate(ctx context.Context, p cardProvider, customer, id string) (mollieCardMandate, error) {
	var m mollieCardMandate
	path := "/customers/" + url.PathEscape(customer) + "/mandates/" + url.PathEscape(id)
	err := g.request(ctx, p, http.MethodGet, path, "", nil, nil, &m)
	if err == nil && (m.ID != id || m.Status != "valid" || m.Method != "creditcard") {
		err = ErrCardPending
	}
	return m, err
}

// Mollie reports Mastercard for all sandbox payments. These labels apply only
// to the documented sandbox fixtures, never to live cards.
func mollieTestCardBrand(lastFour string) string {
	switch lastFour {
	case "0005":
		return "American Express-Testkarte"
	case "9399":
		return "Mastercard-Testkarte"
	case "9996":
		return "Visa-Testkarte"
	default:
		return "Testkarte"
	}
}

func (g cardGateway) confirmMollieSetup(ctx context.Context, p cardProvider, setup cardSetup) (cardMethod, error) {
	var payment struct {
		Status, CustomerID, SequenceType, Method, MandateID, Mode string
		Amount                                                    mollieAmount
		Details                                                   mollieCardDetails
	}
	if err := g.request(ctx, p, http.MethodGet, "/payments/"+url.PathEscape(setup.id), "", nil, nil, &payment); err != nil {
		return cardMethod{}, err
	}
	if (payment.Status != "paid" && payment.Status != "authorized") || payment.CustomerID != setup.customer ||
		payment.SequenceType != "first" || payment.Method != "creditcard" ||
		payment.Amount != (mollieAmount{Currency: "EUR", Value: "0.00"}) {
		return cardMethod{}, ErrCardPending
	}
	details := func(m mollieCardMandate) cardMethod {
		method := mollieCardMethod(m.ID, payment.Details, m.Details)
		if payment.Mode == "test" || strings.HasPrefix(p.key, "test_") {
			method.brand = mollieTestCardBrand(method.lastFour)
		}
		return method
	}
	if providerID.MatchString(payment.MandateID) {
		m, err := g.getMollieCardMandate(ctx, p, setup.customer, payment.MandateID)
		if err != nil {
			return cardMethod{}, err
		}
		return details(m), nil
	}
	// Each setup uses its own Mollie customer, so only its verified card can appear here.
	var list struct {
		Embedded struct{ Mandates []mollieCardMandate } `json:"_embedded"`
	}
	if err := g.request(ctx, p, http.MethodGet, "/customers/"+url.PathEscape(setup.customer)+"/mandates", "", nil, nil, &list); err != nil {
		return cardMethod{}, err
	}
	for _, m := range list.Embedded.Mandates {
		if m.Status == "valid" && m.Method == "creditcard" && providerID.MatchString(m.ID) {
			return details(m), nil
		}
	}
	return cardMethod{}, ErrCardPending
}

type mollieAmount struct {
	Currency string `json:"currency"`
	Value    string `json:"value"`
}

type cardChargeResult struct {
	id, state string
}

func (task cardChargeTask) idempotencyKey() string {
	key := "manduo-invoice-card-" + task.invoiceID.String()
	if task.attempt > 0 {
		key += "-" + strconv.Itoa(task.attempt)
	}
	return key
}

func (g cardGateway) charge(ctx context.Context, task cardChargeTask) (cardChargeResult, error) {
	p := task.provider
	if p.name == "mollie" {
		return g.chargeMollie(ctx, task)
	}
	path, verb := "/payment_intents", http.MethodPost
	key := task.idempotencyKey()
	form := url.Values{
		"amount": {strconv.FormatInt(task.amount, 10)}, "currency": {strings.ToLower(task.currency)},
		"customer": {task.customer}, "payment_method": {task.method}, "payment_method_types[0]": {"card"},
		"off_session": {"true"}, "confirm": {"true"}, "metadata[manduo_invoice]": {task.invoiceID.String()},
	}
	if task.externalID != "" {
		path, verb = path+"/"+url.PathEscape(task.externalID), http.MethodGet
		form, key = nil, ""
	}
	var pmt struct {
		ID, Status, Customer, Currency string
		Amount                         int64
		Received                       int64 `json:"amount_received"`
		Metadata                       struct {
			Invoice string `json:"manduo_invoice"`
		}
	}
	err := g.request(ctx, p, verb, path, key, form, nil, &pmt)
	var providerErr gatewayResponseError
	if errors.As(err, &providerErr) && verb == http.MethodPost && providerErr.status == http.StatusPaymentRequired {
		return cardChargeResult{state: "failed"}, nil
	}
	if err != nil {
		return cardChargeResult{}, err
	}
	if !providerID.MatchString(pmt.ID) || (task.externalID != "" && pmt.ID != task.externalID) ||
		pmt.Customer != task.customer || pmt.Amount != task.amount || !strings.EqualFold(pmt.Currency, task.currency) ||
		pmt.Metadata.Invoice != task.invoiceID.String() {
		return cardChargeResult{state: "review"}, nil
	}
	result := cardChargeResult{id: pmt.ID, state: "pending"}
	switch pmt.Status {
	case "succeeded":
		if pmt.Received == task.amount {
			result.state = "paid"
		} else {
			result.state = "review"
		}
	case "canceled", "requires_action", "requires_payment_method":
		result.state = "failed"
	}
	return result, nil
}

func (g cardGateway) chargeMollie(ctx context.Context, task cardChargeTask) (cardChargeResult, error) {
	p := task.provider
	path, verb := "/payments", http.MethodPost
	key := task.idempotencyKey()
	amount := mollieAmount{Currency: task.currency, Value: fmt.Sprintf("%d.%02d", task.amount/100, task.amount%100)}
	payload := map[string]any{
		"amount": amount, "customerId": task.customer, "mandateId": task.method, "sequenceType": "recurring",
		"description": "Manduo-Abonnementrechnung " + task.number,
		"metadata":    map[string]string{"manduo_invoice": task.invoiceID.String()},
	}
	if task.externalID != "" {
		path, verb = path+"/"+url.PathEscape(task.externalID), http.MethodGet
		payload, key = nil, ""
	} else if strings.HasPrefix(p.account, "pfl_") && !strings.HasPrefix(p.key, "live_") && !strings.HasPrefix(p.key, "test_") {
		payload["profileId"] = p.account
	}
	var payment struct {
		ID, Status, CustomerID, MandateID, SequenceType string
		Amount                                          mollieAmount
		Metadata                                        struct {
			Invoice string `json:"manduo_invoice"`
		}
	}
	if err := g.request(ctx, p, verb, path, key, nil, payload, &payment); err != nil {
		var providerErr gatewayResponseError
		if errors.As(err, &providerErr) && verb == http.MethodPost && providerErr.status == http.StatusUnprocessableEntity {
			return cardChargeResult{state: "failed"}, nil
		}
		return cardChargeResult{}, err
	}
	if !providerID.MatchString(payment.ID) || (task.externalID != "" && payment.ID != task.externalID) ||
		payment.Amount != amount || payment.CustomerID != task.customer ||
		payment.SequenceType != "recurring" || payment.Metadata.Invoice != task.invoiceID.String() {
		return cardChargeResult{state: "review"}, nil
	}
	result := cardChargeResult{id: payment.ID, state: "pending"}
	switch payment.Status {
	case "paid":
		result.state = "paid"
	case "failed", "expired", "canceled":
		result.state = "failed"
	}
	return result, nil
}
