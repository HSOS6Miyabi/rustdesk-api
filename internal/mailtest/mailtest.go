// Package mailtest provides assertions for synthetic messages captured on loopback.
package mailtest

import (
	"io"
	"mime"
	"mime/multipart"
	"net/mail"
	"strings"
	"testing"
)

type Captured struct {
	Header               mail.Header
	Subject, Plain, HTML string
}

func Read(t testing.TB, raw string) Captured {
	t.Helper()
	message, err := mail.ReadMessage(strings.NewReader(raw))
	if err != nil {
		t.Fatalf("invalid captured message: %v", err)
	}
	kind, params, err := mime.ParseMediaType(message.Header.Get("Content-Type"))
	if err != nil || kind != "multipart/alternative" || params["boundary"] == "" {
		t.Fatalf("expected multipart/alternative, got %q (%v)", kind, err)
	}
	v := Captured{Header: message.Header}
	v.Subject, err = new(mime.WordDecoder).DecodeHeader(v.Header.Get("Subject"))
	if err != nil {
		t.Fatalf("bad subject encoding: %v", err)
	}
	parts := multipart.NewReader(message.Body, params["boundary"])
	for i, want := range []string{"text/plain", "text/html"} {
		part, err := parts.NextPart()
		if err != nil {
			t.Fatalf("missing %s: %v", want, err)
		}
		kind, args, err := mime.ParseMediaType(part.Header.Get("Content-Type"))
		if err != nil || kind != want || !strings.EqualFold(args["charset"], "UTF-8") {
			t.Fatalf("bad alternative %d: %s; %v (%v)", i, kind, args, err)
		}
		out, err := io.ReadAll(part)
		if err != nil {
			t.Fatalf("read %s: %v", want, err)
		}
		if i == 0 {
			v.Plain = string(out)
		} else {
			v.HTML = string(out)
		}
	}
	if _, err = parts.NextPart(); err != io.EOF {
		t.Fatalf("unexpected additional MIME part: %v", err)
	}
	return v
}
