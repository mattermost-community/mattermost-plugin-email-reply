package extractors

import "net/mail"

// IExtractor is interface which needs to be implemented by all email extractoris in fhis directory
type IExtractor interface {
	// ExtractMessage returns the text the sender wrote. header holds the message headers, which
	// describe how body is structured and encoded.
	ExtractMessage(header mail.Header, body string) string
}
