package sse_test

import (
	"context"
	"testing"
	"time"

	"github.com/gurch101/goweb/internal/assert"
	"github.com/gurch101/goweb/internal/platform/sse"
)

func TestBrokerBroadcastsToAllClients(t *testing.T) {
	t.Parallel()

	broker := startBroker(t)
	alice, ok := broker.Subscribe(context.Background(), "alice")
	assert.True(t, ok)
	bob, ok := broker.Subscribe(context.Background(), "bob")
	assert.True(t, ok)

	message, err := sse.NewMessage("order_updated", map[string]any{"id": 123})
	assert.Nil(t, err)
	assert.True(t, broker.Publish(context.Background(), message))

	assert.Equal(t, string(receive(t, alice.Messages)), "event: order_updated\ndata: {\"id\":123}\n\n")
	assert.Equal(t, string(receive(t, bob.Messages)), "event: order_updated\ndata: {\"id\":123}\n\n")
}

func TestBrokerTargetsSpecificUsers(t *testing.T) {
	t.Parallel()

	broker := startBroker(t)
	alice, ok := broker.Subscribe(context.Background(), "alice")
	assert.True(t, ok)
	bob, ok := broker.Subscribe(context.Background(), "bob")
	assert.True(t, ok)

	message, err := sse.NewMessage("billing_failed", map[string]string{"invoice": "inv_123"}, "alice")
	assert.Nil(t, err)
	assert.True(t, broker.Publish(context.Background(), message))

	assert.Equal(t, string(receive(t, alice.Messages)), "event: billing_failed\ndata: {\"invoice\":\"inv_123\"}\n\n")
	assertNoMessage(t, bob.Messages)
}

func TestBrokerUnsubscribeClosesAndRemovesClient(t *testing.T) {
	t.Parallel()

	broker := startBroker(t)
	client, ok := broker.Subscribe(context.Background(), "alice")
	assert.True(t, ok)
	assertEventuallyCount(t, broker, 1)

	broker.Unsubscribe(client)

	_, open := <-client.Messages
	assert.False(t, open)
	assertEventuallyCount(t, broker, 0)
}

func TestFormatEventRejectsEmptyEventAndSanitizesNewlines(t *testing.T) {
	t.Parallel()

	got, err := sse.FormatEvent("order\nupdated", map[string]int{"id": 1})
	assert.Nil(t, err)
	assert.Equal(t, string(got), "event: orderupdated\ndata: {\"id\":1}\n\n")

	_, err = sse.FormatEvent("\n", map[string]int{"id": 1})
	assert.NotNil(t, err)
}

func startBroker(t *testing.T) *sse.Broker {
	t.Helper()

	broker := sse.NewBroker()
	go broker.Run()
	t.Cleanup(broker.Close)

	return broker
}

func receive(t *testing.T, ch <-chan []byte) []byte {
	t.Helper()

	select {
	case got := <-ch:
		return got
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for SSE message")
	}

	return nil
}

func assertNoMessage(t *testing.T, ch <-chan []byte) {
	t.Helper()

	select {
	case got := <-ch:
		t.Fatalf("got unexpected message %q", string(got))
	case <-time.After(20 * time.Millisecond):
	}
}

func assertEventuallyCount(t *testing.T, broker *sse.Broker, want int) {
	t.Helper()

	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		got, ok := broker.ActiveCount(context.Background())
		if ok && got == want {
			return
		}
		time.Sleep(time.Millisecond)
	}

	t.Fatalf("broker active count did not reach %d", want)
}
