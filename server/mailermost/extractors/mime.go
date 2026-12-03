package extractors

import (
	"bytes"
	"encoding/base64"
	"html"
	"io"
	"io/ioutil"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/mail"
	"net/textproto"
	"regexp"
	"strings"
	"unicode/utf8"
)

// maxMIMEDepth bounds multipart nesting so a hostile message cannot recurse without limit.
const maxMIMEDepth = 10

type leaf struct {
	mediaType string
	text      string
}

func collectLeaves(header mail.Header, body string) []leaf {
	var out []leaf
	walk(textproto.MIMEHeader(header), strings.NewReader(body), 0, &out)
	return out
}

func walk(h textproto.MIMEHeader, r io.Reader, depth int, out *[]leaf) {
	if depth > maxMIMEDepth {
		return
	}

	mediaType, params := "text/plain", map[string]string{}
	if ct := h.Get("Content-Type"); ct != "" {
		if mt, p, err := mime.ParseMediaType(ct); err == nil {
			mediaType, params = mt, p
		}
	}

	if strings.HasPrefix(mediaType, "multipart/") {
		boundary := params["boundary"]
		if boundary == "" {
			return
		}
		mr := multipart.NewReader(r, boundary)
		for {
			// NextPart decodes a quoted-printable part and hides its Content-Transfer-Encoding
			// header, so the part is not decoded a second time below.
			part, err := mr.NextPart()
			if err != nil {
				return
			}
			walk(part.Header, part, depth+1, out)
		}
	}

	if mediaType != "text/plain" && mediaType != "text/html" {
		return
	}
	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(h.Get("Content-Disposition"))), "attachment") {
		return
	}

	raw, _ := ioutil.ReadAll(r)
	*out = append(*out, leaf{
		mediaType: mediaType,
		text:      toUTF8(decodeTransfer(raw, h.Get("Content-Transfer-Encoding")), params["charset"]),
	})
}

func decodeTransfer(raw []byte, encoding string) []byte {
	switch strings.ToLower(strings.TrimSpace(encoding)) {
	case "base64":
		clean := bytes.Map(func(r rune) rune {
			if r == '\r' || r == '\n' || r == ' ' || r == '\t' {
				return -1
			}
			return r
		}, raw)
		if dec, err := base64.StdEncoding.DecodeString(string(clean)); err == nil {
			return dec
		}
		if dec, err := base64.RawStdEncoding.DecodeString(strings.TrimRight(string(clean), "=")); err == nil {
			return dec
		}
		return raw
	case "quoted-printable":
		dec, _ := ioutil.ReadAll(quotedprintable.NewReader(bytes.NewReader(raw)))
		return dec
	default:
		return raw
	}
}

// windows1252 maps the 0x80-0x9f range, where it differs from ISO-8859-1.
var windows1252 = map[byte]rune{
	0x80: '€', 0x82: '‚', 0x83: 'ƒ', 0x84: '„', 0x85: '…', 0x86: '†', 0x87: '‡', 0x88: 'ˆ',
	0x89: '‰', 0x8a: 'Š', 0x8b: '‹', 0x8c: 'Œ', 0x8e: 'Ž', 0x91: '‘', 0x92: '’', 0x93: '“',
	0x94: '”', 0x95: '•', 0x96: '–', 0x97: '\u2014', 0x98: '˜', 0x99: '™', 0x9a: 'š', 0x9b: '›',
	0x9c: 'œ', 0x9e: 'ž', 0x9f: 'Ÿ',
}

func toUTF8(b []byte, charset string) string {
	switch strings.ToLower(strings.TrimSpace(charset)) {
	case "iso-8859-1", "iso8859-1", "latin1", "l1":
		return latin1(b, false)
	case "windows-1252", "cp1252":
		return latin1(b, true)
	default: // utf-8, us-ascii, absent, or unknown: keep what is valid, replace what is not
		return validUTF8(string(b))
	}
}

func latin1(b []byte, cp1252 bool) string {
	var sb strings.Builder
	for _, c := range b {
		if cp1252 {
			if r, ok := windows1252[c]; ok {
				sb.WriteRune(r)
				continue
			}
		}
		sb.WriteRune(rune(c))
	}
	return sb.String()
}

// validUTF8 replaces each invalid byte with U+FFFD.
func validUTF8(s string) string {
	if utf8.ValidString(s) {
		return s
	}
	var sb strings.Builder
	for len(s) > 0 {
		r, size := utf8.DecodeRuneInString(s)
		sb.WriteRune(r) // an invalid byte decodes to utf8.RuneError, which is U+FFFD
		s = s[size:]
	}
	return sb.String()
}

var (
	reOriginalMessage = regexp.MustCompile(`(?i)^-{2,}\s*original message\s*-{2,}$`)
	reOutlookRule     = regexp.MustCompile(`^_{5,}$`)
	reFromHeader      = regexp.MustCompile(`(?i)^from:\s`)
	reSentHeader      = regexp.MustCompile(`(?i)^(sent|date):\s`)
)

// stripQuoted removes the earlier message a client appends below the reply. Quoted lines the
// sender wrote on purpose inside their reply are kept; only a trailing quote block is dropped.
func stripQuoted(text string) string {
	text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
	lines := strings.Split(text, "\n")

	cut := len(lines)
	for i, line := range lines {
		t := strings.TrimSpace(line)
		next := func(n int) string {
			if i+n < len(lines) {
				return strings.TrimSpace(lines[i+n])
			}
			return ""
		}
		switch {
		case strings.HasPrefix(t, "On ") && (strings.HasSuffix(t, "wrote:") || next(1) == "wrote:"):
			cut = i
		case reOriginalMessage.MatchString(t):
			cut = i
		case reOutlookRule.MatchString(t) && reFromHeader.MatchString(next(1)):
			cut = i
		case reFromHeader.MatchString(t) && (reSentHeader.MatchString(next(1)) || reSentHeader.MatchString(next(2))):
			cut = i
		}
		if cut != len(lines) {
			break
		}
	}
	lines = lines[:cut]

	for len(lines) > 0 {
		t := strings.TrimSpace(lines[len(lines)-1])
		if t != "" && !strings.HasPrefix(t, ">") {
			break
		}
		lines = lines[:len(lines)-1]
	}

	return strings.TrimSpace(strings.Join(lines, "\n"))
}

var (
	reDropBlocks  = regexp.MustCompile(`(?is)<(style|script)[^>]*>.*?</(style|script)>`)
	reLineBreaks  = regexp.MustCompile(`(?i)<(br|/p|/div|/li|/tr|/h[1-6])[^>]*>`)
	reTags        = regexp.MustCompile(`<[^>]*>`)
	reBlankRuns   = regexp.MustCompile(`\n{3,}`)
	reTrailingWSp = regexp.MustCompile(`[ \t]+\n`)
)

func htmlToText(s string) string {
	s = reDropBlocks.ReplaceAllString(s, "")
	s = reLineBreaks.ReplaceAllString(s, "\n")
	s = reTags.ReplaceAllString(s, "")
	s = html.UnescapeString(s)
	s = strings.ReplaceAll(s, "\u00a0", " ")
	s = reTrailingWSp.ReplaceAllString(s, "\n")
	s = reBlankRuns.ReplaceAllString(s, "\n\n")
	return strings.TrimSpace(s)
}
