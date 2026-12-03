package extractors

import (
	"io/ioutil"
	"net/mail"
	"strings"
	"testing"
)

func crlf(s string) string { return strings.ReplaceAll(s, "\n", "\r\n") }

const permalink = "https://mm.example.com/t1/pl/yyosqbjkt3rgik636oru74xmfc"

const gmailQuote = `On Wed, Dec 2, 2026 at 3:29 PM Mattermost Notification <notifications@example.com> wrote:

> alex mentioned you in a post
> ` + permalink + `
`

func parse(t *testing.T, raw string) (mail.Header, string) {
	t.Helper()
	m, err := mail.ReadMessage(strings.NewReader(crlf(raw)))
	if err != nil {
		t.Fatalf("test fixture does not parse: %v", err)
	}
	body, err := ioutil.ReadAll(m.Body)
	if err != nil {
		t.Fatal(err)
	}
	return m.Header, string(body)
}

func TestExtractText(t *testing.T) {
	cases := []struct {
		name string
		raw  string
		want string
	}{
		{
			name: "flat multipart/alternative, quoted-printable",
			raw: `From: Sender <sender@example.com>
Content-Type: multipart/alternative; boundary="b1"

--b1
Content-Type: text/plain; charset="UTF-8"
Content-Transfer-Encoding: quoted-printable

Got it, thanks.

` + gmailQuote + `
--b1
Content-Type: text/html; charset="UTF-8"
Content-Transfer-Encoding: quoted-printable

<div>Got it, thanks.</div>
--b1--
`,
			want: "Got it, thanks.",
		},
		{
			// The reported failure: the post contained the MIME headers and none of the text.
			name: "nested multipart/mixed wrapping multipart/alternative",
			raw: `From: Sender <sender@example.com>
Content-Type: multipart/mixed; boundary="outerOUTER"

--outerOUTER
Content-Type: multipart/alternative; boundary="00000000000054d3010661af125f"

--00000000000054d3010661af125f
Content-Type: text/plain; charset="UTF-8"
Content-Transfer-Encoding: quoted-printable

Got it, thanks.

` + gmailQuote + `
--00000000000054d3010661af125f--
--outerOUTER--
`,
			want: "Got it, thanks.",
		},
		{
			name: "several paragraphs are all kept",
			raw: `From: Sender <sender@example.com>
Content-Type: multipart/alternative; boundary="b2"

--b2
Content-Type: text/plain; charset="UTF-8"
Content-Transfer-Encoding: quoted-printable

First paragraph.

Second paragraph that matters.

Third.

` + gmailQuote + `
--b2--
`,
			want: "First paragraph.\n\nSecond paragraph that matters.\n\nThird.",
		},
		{
			name: "base64 text part",
			raw: `From: Sender <sender@example.com>
Content-Type: multipart/alternative; boundary="b3"

--b3
Content-Type: text/plain; charset="UTF-8"
Content-Transfer-Encoding: base64

R290IGl0LCB0aGFua3Mu

--b3--
`,
			want: "Got it, thanks.",
		},
		{
			name: "single-part plain text, no multipart at all",
			raw: `From: Sender <sender@example.com>
Content-Type: text/plain; charset=UTF-8

Plain and simple.

` + gmailQuote,
			want: "Plain and simple.",
		},
		{
			name: "no Content-Type header at all",
			raw: `From: Sender <sender@example.com>

Old client reply.

On Wed, Dec 2, 2026 at 3:29 PM Someone wrote:
> earlier text
`,
			want: "Old client reply.",
		},
		{
			name: "attribution line wrapped onto two lines",
			raw: `From: Sender <sender@example.com>
Content-Type: text/plain; charset=UTF-8

Wrapped attribution.

On Wed, Dec 2, 2026 at 3:29 PM Mattermost Notification <notifications@example.com>
wrote:
> earlier text
`,
			want: "Wrapped attribution.",
		},
		{
			name: "Outlook style: separator then From/Sent block",
			raw: `From: Sender <sender@example.com>
Content-Type: text/plain; charset=UTF-8

Outlook reply.

________________________________
From: Mattermost Notification <notifications@example.com>
Sent: Wednesday, December 2, 2026 3:29 PM
Subject: notification
`,
			want: "Outlook reply.",
		},
		{
			name: "interleaved quoting inside the reply is kept, trailing quote block is dropped",
			raw: `From: Sender <sender@example.com>
Content-Type: text/plain; charset=UTF-8

> are you free at 3?
Yes.

> and 4?
No.

> alex wrote this earlier
> and this
`,
			want: "> are you free at 3?\nYes.\n\n> and 4?\nNo.",
		},
		{
			name: "html only, tags and entities removed",
			raw: `From: Sender <sender@example.com>
Content-Type: text/html; charset=UTF-8

<div>Only <b>HTML</b> here &amp; there.</div><div>Second line</div>
`,
			want: "Only HTML here & there.\nSecond line",
		},
		{
			name: "latin-1 charset is converted",
			raw: `From: Sender <sender@example.com>
Content-Type: text/plain; charset=ISO-8859-1
Content-Transfer-Encoding: quoted-printable

caf=E9 ok
`,
			want: "café ok",
		},
		{
			name: "attachment parts are never used as the reply",
			raw: `From: Sender <sender@example.com>
Content-Type: multipart/mixed; boundary="m"

--m
Content-Type: text/plain; charset=UTF-8

The real reply.
--m
Content-Type: text/plain; name="notes.txt"
Content-Disposition: attachment; filename="notes.txt"

ATTACHED FILE CONTENT
--m--
`,
			want: "The real reply.",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			h, body := parse(t, c.raw)
			got := DefaultExtractor{}.ExtractMessage(h, body)
			if got != c.want {
				t.Fatalf("\n got: %q\nwant: %q", got, c.want)
			}
		})
	}
}

func TestDecodedTextFindsPermalinkWhereRawBodyCannot(t *testing.T) {
	// A base64 part hides the link from a search of the raw body.
	link := "see " + permalink
	enc := "c2VlIGh0dHBzOi8vbW0uZXhhbXBsZS5jb20vdDEvcGwveXlvc3Fiamt0M3JnaWs2MzZvcnU3NHhtZmM="
	raw := `From: Sender <sender@example.com>
Content-Type: multipart/alternative; boundary="b4"

--b4
Content-Type: text/plain; charset="UTF-8"
Content-Transfer-Encoding: base64

` + enc + `

--b4--
`
	h, body := parse(t, raw)
	if strings.Contains(body, "/pl/") {
		t.Fatal("fixture is wrong: the raw body should not contain the link")
	}
	if got := DecodedText(h, body); !strings.Contains(got, link) {
		t.Fatalf("DecodedText did not decode the part: %q", got)
	}
}

func TestDecodedTextCoversEveryTextPart(t *testing.T) {
	raw := `From: Sender <sender@example.com>
Content-Type: multipart/alternative; boundary="b5"

--b5
Content-Type: text/plain; charset="UTF-8"

plain says hello
--b5
Content-Type: text/html; charset="UTF-8"

<p>html says <a href="` + permalink + `">link</a></p>
--b5--
`
	h, body := parse(t, raw)
	got := DecodedText(h, body)
	if !strings.Contains(got, "plain says hello") || !strings.Contains(got, permalink) {
		t.Fatalf("DecodedText missed a part: %q", got)
	}
}

func TestMalformedInputDoesNotPanic(t *testing.T) {
	for _, raw := range []string{
		"Content-Type: multipart/alternative\n\nno boundary parameter at all",
		"Content-Type: multipart/alternative; boundary=\"x\"\n\n--x\nbroken part header without blank line",
		"Content-Type: text/plain; charset=nonsense-9\nContent-Transfer-Encoding: base64\n\n!!!not base64!!!",
		"",
	} {
		h, body := parse(t, "From: a@b.c\n"+raw+"\n")
		_ = DefaultExtractor{}.ExtractMessage(h, body)
		_ = DecodedText(h, body)
	}
}
