package mailermost

import (
	"io/ioutil"
	"net/mail"
	"strings"
	"testing"

	"github.com/pkg/errors"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	testPostID = "yyosqbjkt3rgik636oru74xmfc"
	testLink   = "https://mm.example.com/t1/pl/" + testPostID
)

func parseEmail(t *testing.T, raw string) (mail.Header, string) {
	t.Helper()
	m, err := mail.ReadMessage(strings.NewReader(strings.ReplaceAll(raw, "\n", "\r\n")))
	require.NoError(t, err)
	body, err := ioutil.ReadAll(m.Body)
	require.NoError(t, err)
	return m.Header, string(body)
}

func TestPostIDFromEmail(t *testing.T) {
	p := &Poller{}

	t.Run("link in the raw message", func(t *testing.T) {
		h, body := parseEmail(t, "From: a@b.c\nContent-Type: text/plain\n\nthanks\n\n> "+testLink+"\n")
		id, err := p.postIDFromEmail(h, body)
		require.NoError(t, err)
		assert.Equal(t, testPostID, id)
	})

	t.Run("link only visible once a base64 part is decoded", func(t *testing.T) {
		// base64 of: see https://mm.example.com/t1/pl/yyosqbjkt3rgik636oru74xmfc
		h, body := parseEmail(t, `From: a@b.c
Content-Type: text/plain; charset=UTF-8
Content-Transfer-Encoding: base64

c2VlIGh0dHBzOi8vbW0uZXhhbXBsZS5jb20vdDEvcGwveXlvc3Fiamt0M3JnaWs2MzZvcnU3NHhtZmM=
`)
		require.NotContains(t, body, "/pl/")

		// the raw search alone cannot find it
		_, rawErr := p.postIDFromEmailBody(body)
		var notFound *postIDNotFoundError
		require.True(t, errors.As(rawErr, &notFound))

		id, err := p.postIDFromEmail(h, body)
		require.NoError(t, err)
		assert.Equal(t, testPostID, id)
	})

	t.Run("no link anywhere keeps the original not-found error and message", func(t *testing.T) {
		h, body := parseEmail(t, "From: a@b.c\nContent-Type: text/plain\n\nno link here\n")
		_, err := p.postIDFromEmail(h, body)
		var notFound *postIDNotFoundError
		require.True(t, errors.As(err, &notFound))
		assert.Contains(t, err.Error(), "failed to find postID in email body: ")
		assert.Contains(t, err.Error(), "no link here")
	})

	t.Run("a reply to a batched notification is still refused", func(t *testing.T) {
		link := func(id string) string { return "https://mm.example.com/t1/pl/" + id + "\n" }
		h, body := parseEmail(t, "From: a@b.c\nContent-Type: text/plain\n\n"+
			link("aaaaaaaaaaaaaaaaaaaaaaaaaa")+link("bbbbbbbbbbbbbbbbbbbbbbbbbb")+link("cccccccccccccccccccccccccc"))
		_, err := p.postIDFromEmail(h, body)
		var batch *replyToBatchError
		require.True(t, errors.As(err, &batch))
	})
}
