package httpapi

import (
	"encoding/base64"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/mail"
	"strings"
	"testing"
)

// sentMIME ist eine über sendMail (MIME) versendete Nachricht, wie der Graph-Ersatz sie sieht.
type sentMIME struct {
	Token, Mailbox, Subject, HTML, MessageID, InReplyTo string
	From, FromName                                      string
	To                                                  []string
	Attachments                                         map[string][]byte
}

func readSentMIME(t *testing.T, r *http.Request) sentMIME {
	t.Helper()
	raw, _ := io.ReadAll(r.Body)
	decoded, err := base64.StdEncoding.DecodeString(string(raw))
	if err != nil || r.Header.Get("Content-Type") != "text/plain" {
		t.Fatalf("sendMail ohne MIME: %v %q", err, r.Header.Get("Content-Type"))
	}
	msg, err := mail.ReadMessage(strings.NewReader(string(decoded)))
	if err != nil {
		t.Fatal(err)
	}
	dec := new(mime.WordDecoder)
	subject, _ := dec.DecodeHeader(msg.Header.Get("Subject"))
	out := sentMIME{
		Token: strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "), Mailbox: r.PathValue("mailbox"),
		Subject: subject, MessageID: msg.Header.Get("Message-ID"), InReplyTo: msg.Header.Get("In-Reply-To"),
		Attachments: map[string][]byte{},
	}
	if from, err := mail.ParseAddress(msg.Header.Get("From")); err == nil {
		out.From, out.FromName = from.Address, from.Name
	}
	if to, err := msg.Header.AddressList("To"); err == nil {
		for _, a := range to {
			out.To = append(out.To, a.Address)
		}
	}
	_, params, _ := mime.ParseMediaType(msg.Header.Get("Content-Type"))
	parts := multipart.NewReader(msg.Body, params["boundary"])
	for {
		p, err := parts.NextPart()
		if err != nil {
			break
		}
		body, _ := io.ReadAll(p)
		if name := p.FileName(); name != "" {
			name, _ = dec.DecodeHeader(name)
			out.Attachments[name], _ = base64.StdEncoding.DecodeString(strings.ReplaceAll(string(body), "\r\n", ""))
		} else {
			out.HTML = string(body) // multipart entfernt quoted-printable bereits
		}
	}
	return out
}
