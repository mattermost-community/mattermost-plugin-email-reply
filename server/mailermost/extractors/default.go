package extractors

import (
	"net/mail"
	"strings"
)

// DefaultExtractor is used for extracting emails all email clients which don't have custom implementation
type DefaultExtractor struct {
}

// ExtractMessage is implementation of IExtractor interface with method for extracting emails
// from all email clients which are not custom implemented - other clients.
//
// It reads the message through its MIME structure, so nested multipart messages, quoted-printable
// and base64 bodies, and non-UTF-8 charsets all come out as text, and the quoted earlier message
// that clients append below the reply is removed.
func (e DefaultExtractor) ExtractMessage(header mail.Header, body string) string {
	leaves := collectLeaves(header, body)

	for _, l := range leaves {
		if l.mediaType == "text/plain" && strings.TrimSpace(l.text) != "" {
			return stripQuoted(l.text)
		}
	}
	for _, l := range leaves {
		if l.mediaType == "text/html" && strings.TrimSpace(l.text) != "" {
			return stripQuoted(htmlToText(l.text))
		}
	}
	return ""
}

// DecodedText returns the decoded text of every text part of the message, undisturbed. A link
// inside a base64 part cannot be found by searching the raw message.
func DecodedText(header mail.Header, body string) string {
	var parts []string
	for _, l := range collectLeaves(header, body) {
		parts = append(parts, l.text)
	}
	return strings.Join(parts, "\n")
}
