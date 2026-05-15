package sse

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

type Client struct {
	UserID   string
	Messages chan []byte
}

type Message struct {
	Data    []byte
	Targets map[string]struct{}
}

type Broker struct {
	newClients     chan *Client
	closingClients chan *Client
	messages       chan Message
	countRequests  chan chan int
	done           chan struct{}
}

func NewBroker() *Broker {
	return &Broker{
		newClients:     make(chan *Client),
		closingClients: make(chan *Client),
		messages:       make(chan Message),
		countRequests:  make(chan chan int),
		done:           make(chan struct{}),
	}
}

func (b *Broker) Run() {
	clients := make(map[*Client]struct{})

	for {
		select {
		case client := <-b.newClients:
			clients[client] = struct{}{}
		case client := <-b.closingClients:
			if _, ok := clients[client]; ok {
				delete(clients, client)
				close(client.Messages)
			}
		case message := <-b.messages:
			for client := range clients {
				if !message.shouldDeliverTo(client.UserID) {
					continue
				}
				select {
				case client.Messages <- message.Data:
				default:
				}
			}
		case response := <-b.countRequests:
			response <- len(clients)
		case <-b.done:
			for client := range clients {
				delete(clients, client)
				close(client.Messages)
			}
			return
		}
	}
}

func (b *Broker) Close() {
	select {
	case <-b.done:
	default:
		close(b.done)
	}
}

func (b *Broker) Subscribe(ctx context.Context, userID string) (*Client, bool) {
	client := &Client{
		UserID:   userID,
		Messages: make(chan []byte, 16),
	}

	select {
	case b.newClients <- client:
		return client, true
	case <-ctx.Done():
		return nil, false
	case <-b.done:
		return nil, false
	}
}

func (b *Broker) Unsubscribe(client *Client) {
	select {
	case b.closingClients <- client:
	case <-b.done:
	}
}

func (b *Broker) Publish(ctx context.Context, message Message) bool {
	select {
	case b.messages <- message:
		return true
	case <-ctx.Done():
		return false
	case <-b.done:
		return false
	}
}

func (b *Broker) ActiveCount(ctx context.Context) (int, bool) {
	response := make(chan int, 1)
	select {
	case b.countRequests <- response:
	case <-ctx.Done():
		return 0, false
	case <-b.done:
		return 0, false
	}

	select {
	case count := <-response:
		return count, true
	case <-ctx.Done():
		return 0, false
	case <-b.done:
		return 0, false
	}
}

func NewMessage(event string, data any, userIDs ...string) (Message, error) {
	payload, err := FormatEvent(event, data)
	if err != nil {
		return Message{}, err
	}

	targets := make(map[string]struct{}, len(userIDs))
	for _, userID := range userIDs {
		if userID == "" {
			continue
		}
		targets[userID] = struct{}{}
	}

	return Message{Data: payload, Targets: targets}, nil
}

func FormatEvent(event string, data any) ([]byte, error) {
	body, err := json.Marshal(data)
	if err != nil {
		return nil, err
	}

	event = sanitizeField(event)
	if event == "" {
		return nil, fmt.Errorf("sse event name is required")
	}

	return []byte(fmt.Sprintf("event: %s\ndata: %s\n\n", event, body)), nil
}

func Heartbeat() []byte {
	return []byte(":keepalive\n\n")
}

func (m Message) shouldDeliverTo(userID string) bool {
	if len(m.Targets) == 0 {
		return true
	}

	_, ok := m.Targets[userID]
	return ok
}

func sanitizeField(value string) string {
	value = strings.ReplaceAll(value, "\r", "")
	value = strings.ReplaceAll(value, "\n", "")
	return strings.TrimSpace(value)
}
