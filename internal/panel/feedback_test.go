package panel

import (
	"encoding/json"
	"html"
	"net/http/httptest"
	"net/url"
	"regexp"
	"runtime"
	"strings"
	"testing"

	"github.com/BrOrlandi/whatsapp-mcp-local/internal/brand"
	"github.com/BrOrlandi/whatsapp-mcp-local/internal/i18n"
	"github.com/BrOrlandi/whatsapp-mcp-local/internal/localasr"
	"github.com/BrOrlandi/whatsapp-mcp-local/internal/mcp"
)

// renderSettings renders Configurações with only the layout filled in.
func renderSettings(t *testing.T, l layout) string {
	t.Helper()
	var b strings.Builder
	if err := parseTemplates().ExecuteTemplate(&b, "configuracoes", struct {
		layout
		Setup       setup
		Port        int
		PortChanged bool
		Local       localasr.Status
		ASR         transcriptionView
		Total       int
		Corrected   int
		Access      accessCard
	}{layout: l}); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

var gmailHref = regexp.MustCompile(`<div class="snippet snippet--mail"><pre class="plain" data-copy><code><a href="([^"]*)" target="_blank" rel="noopener" data-feedback-gmail>([^<]*)</a>`)

var feedbackHref = regexp.MustCompile(`href="(mailto:[^"]*)" data-(feedback|feedback-feature)>`)

// The feedback card, on the computer and on a server, has two links that
// open an e-mail to the project's address, with a subject and a body that
// say the version, the system and the mode, encoded so a mail program shows
// them as written; without an address there is no card.
func TestFeedbackCard(t *testing.T) {
	defer func(v string) { mcp.Version = v }(mcp.Version)
	mcp.Version = "v1.10.0"
	defer i18n.Set(i18n.Source)
	i18n.Set(i18n.Source)

	for _, server := range []bool{false, true} {
		page := renderSettings(t, layout{Title: "Configurações", Active: "configuracoes", App: !server, ServerMode: server, FeedbackEmail: brand.FeedbackEmail})
		for _, want := range []string{
			`<section class="card" id="feedback">`,
			`Feedback e sugestões</h2>`,
			`>Enviar feedback</a>`,
			`class="btn btn--quiet btn--small"`,
			brand.FeedbackEmail,
		} {
			if !strings.Contains(page, want) {
				t.Errorf("server=%v: the feedback card lacks %q", server, want)
			}
		}
		// The address, shown to copy, opens Gmail's compose filled in like
		// the feedback button's e-mail.
		g := gmailHref.FindStringSubmatch(page)
		if g == nil {
			t.Fatalf("server=%v: the card does not show the address linked to Gmail", server)
		}
		if g[2] != brand.FeedbackEmail {
			t.Errorf("the address shown is %q", g[2])
		}
		gu, err := url.Parse(html.UnescapeString(g[1]))
		if err != nil {
			t.Fatal(err)
		}
		if gu.Scheme != "https" || gu.Host != "mail.google.com" || gu.Path != "/mail/" || strings.Contains(gu.RawQuery, "+") {
			t.Errorf("Gmail link = %s", g[1])
		}
		gq := gu.Query()
		wantSubject, wantBody := feedbackText("feedback", server)
		if gq.Get("view") != "cm" || gq.Get("to") != brand.FeedbackEmail || gq.Get("su") != wantSubject || gq.Get("body") != wantBody {
			t.Errorf("Gmail link query = %v", gq)
		}
		if !gmailComposeAllowed(gu) {
			t.Errorf("the desktop app would refuse to open %s", gu)
		}
		links := feedbackHref.FindAllStringSubmatch(page, -1)
		if len(links) != 2 {
			t.Fatalf("server=%v: want 2 feedback links, got %d", server, len(links))
		}
		mode := "Modo: computador"
		if server {
			mode = "Modo: servidor"
		}
		for _, m := range links {
			raw := html.UnescapeString(m[1])
			if strings.Contains(raw, "+") {
				t.Errorf("%s: a space or a break became a +: %s", m[2], raw)
			}
			u, err := url.Parse(raw)
			if err != nil {
				t.Fatal(err)
			}
			if to := strings.SplitN(u.Opaque, "?", 2)[0]; to != brand.FeedbackEmail {
				t.Errorf("%s goes to %q, want %q", m[2], to, brand.FeedbackEmail)
			}
			if !mailAllowed(u, nil) {
				t.Errorf("%s: the desktop app would refuse to open %s", m[2], raw)
			}
			q, err := url.ParseQuery(u.RawQuery)
			if err != nil {
				t.Fatal(err)
			}
			subject, body := q.Get("subject"), q.Get("body")
			wantSubject := "WhatsApp MCP 1.10.0: feedback"
			if m[2] == "feedback-feature" {
				wantSubject = "WhatsApp MCP 1.10.0: pedido de funcionalidade"
			}
			if subject != wantSubject {
				t.Errorf("%s subject = %q, want %q", m[2], subject, wantSubject)
			}
			for _, want := range []string{"\r\n", "Versão: 1.10.0", "Sistema: ", "(" + runtime.GOARCH + ")", mode} {
				if !strings.Contains(body, want) {
					t.Errorf("%s body lacks %q:\n%s", m[2], want, body)
				}
			}
		}
	}

	page := renderSettings(t, layout{Title: "Configurações", Active: "configuracoes"})
	if strings.Contains(page, `id="feedback"`) {
		t.Error("without an address, the feedback card is shown")
	}
}

// The texts of the link follow the language: subject and body in English.
func TestFeedbackMailInEnglish(t *testing.T) {
	defer func(v string) { mcp.Version = v }(mcp.Version)
	mcp.Version = "dev"
	defer i18n.Set(i18n.Source)
	i18n.Set("en")
	u, err := url.Parse(string(feedbackMail(brand.FeedbackEmail, "feature", true)))
	if err != nil {
		t.Fatal(err)
	}
	q, _ := url.ParseQuery(u.RawQuery)
	if got := q.Get("subject"); got != "WhatsApp MCP dev: feature request" {
		t.Errorf("subject = %q", got)
	}
	if body := q.Get("body"); !strings.Contains(body, "Version: dev") || !strings.Contains(body, "Mode: server") {
		t.Errorf("body = %q", body)
	}
}

// openHost is a desktop app that records what it was asked to open.
type openHost struct {
	fakeHost
	opened *[]string
}

func (h openHost) OpenURL(u string) error { *h.opened = append(*h.opened, u); return nil }

// The desktop app's window opens no mail program by itself: /api/abrir hands
// the feedback and logs addresses to the system, subject and body intact, as
// a mailto: or Gmail's compose page, and refuses either to any other address.
func TestOpenLetsOnlyTheProjectAddressesThrough(t *testing.T) {
	var opened []string
	p := &Panel{Host: openHost{opened: &opened}}
	open := func(link string) error {
		r := httptest.NewRequest("POST", "/api/abrir", strings.NewReader(`{"url":`+jsonString(link)+`}`))
		_, err := p.apiOpen(r)
		return err
	}
	feedback := string(feedbackMail(brand.FeedbackEmail, "feedback", false))
	gmail := string(gmailCompose(brand.FeedbackEmail, false))
	for _, ok := range []string{feedback, gmail, "https://mail.google.com/mail/?view=cm&fs=1&to=" + brand.SupportEmail, "https://mail.google.com/mail/u/0/#inbox", "mailto:" + brand.SupportEmail + "?subject=logs", "https://whatsappmcp.com.br/changelog"} {
		if err := open(ok); err != nil {
			t.Errorf("%s refused: %v", ok, err)
		}
	}
	if len(opened) < 2 || opened[0] != feedback || opened[1] != gmail {
		t.Errorf("the feedback links reached the system as %q, want %q and %q", opened, feedback, gmail)
	}
	for _, bad := range []string{
		"https://mail.google.com/mail/?view=cm&fs=1&to=someone@example.com&su=hi",
		"https://mail.google.com/mail/?view=cm&to=" + brand.FeedbackEmail + "&to=someone@example.com",
		"https://mail.google.com/mail/?view=cm&to=" + brand.FeedbackEmail + "&bcc=someone@example.com",
		"https://mail.google.com/mail/?to=someone@example.com",
		"http://mail.google.com/mail/?view=cm&to=" + brand.FeedbackEmail,
		"https://mail.google.com/mail/u/1/?view=cm&to=someone@example.com",
		"mailto:someone@example.com?subject=hi", "mailto:" + brand.FeedbackEmail + ".evil.com", "file:///etc/passwd", "javascript:alert(1)"} {
		if err := open(bad); err == nil {
			t.Errorf("%s was let through", bad)
		}
	}
}

func jsonString(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}
