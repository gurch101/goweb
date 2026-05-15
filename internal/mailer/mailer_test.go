package mailer

import (
	"context"
	"errors"
	"testing"
	"testing/fstest"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ses"

	"github.com/gurch101/goweb/internal/assert"
)

func TestRendererRendersTemplate(t *testing.T) {
	t.Parallel()

	renderer, err := NewRenderer(fstest.MapFS{
		"html/emails/welcome.tmpl": {Data: []byte("hello {{.Name}}")},
	})
	assert.Nil(t, err)

	body, err := renderer.Render("welcome.tmpl", map[string]string{"Name": "Pat"})
	assert.Nil(t, err)
	assert.Equal(t, body, "hello Pat")
}

func TestRendererMissingAndInvalidTemplates(t *testing.T) {
	t.Parallel()

	renderer, err := NewRenderer(fstest.MapFS{
		"html/emails/welcome.tmpl": {Data: []byte("hello")},
	})
	assert.Nil(t, err)

	_, err = renderer.Render("missing.tmpl", nil)
	assert.NotNil(t, err)

	_, err = NewRenderer(fstest.MapFS{
		"html/emails/broken.tmpl": {Data: []byte("{{")},
	})
	assert.NotNil(t, err)
}

func TestLogSenderSend(t *testing.T) {
	t.Parallel()

	err := LogSender{}.Send(context.Background(), Message{To: "pat@example.com"})
	assert.Nil(t, err)
}

func TestSESSenderSend(t *testing.T) {
	t.Parallel()

	client := &fakeSESClient{}
	sender := SESSender{Client: client, From: "noreply@example.com"}

	err := sender.Send(context.Background(), Message{
		To:      "pat@example.com",
		Subject: "Welcome",
		HTML:    "<p>Hello</p>",
		Text:    "Hello",
	})

	assert.Nil(t, err)
	assert.Equal(t, aws.ToString(client.input.Source), "noreply@example.com")
	assert.Equal(t, client.input.Destination.ToAddresses[0], "pat@example.com")
	assert.Equal(t, aws.ToString(client.input.Message.Subject.Data), "Welcome")
	assert.Equal(t, aws.ToString(client.input.Message.Body.Html.Data), "<p>Hello</p>")
	assert.Equal(t, aws.ToString(client.input.Message.Body.Text.Data), "Hello")
}

func TestSESSenderPropagatesError(t *testing.T) {
	t.Parallel()

	want := errors.New("ses failed")
	err := (SESSender{Client: &fakeSESClient{err: want}}).Send(context.Background(), Message{})
	assert.ErrorIs(t, err, want)
}

type fakeSESClient struct {
	input *ses.SendEmailInput
	err   error
}

func (c *fakeSESClient) SendEmail(_ context.Context, input *ses.SendEmailInput, _ ...func(*ses.Options)) (*ses.SendEmailOutput, error) {
	c.input = input
	return &ses.SendEmailOutput{}, c.err
}
