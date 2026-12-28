package link

import (
	"context"
	"crypto/rand"
	"fmt"
	"strings"
	"sync"

	"github.com/evcorehq/ocppqueue"
)

// replyPrefix starts the queue destination of the replies to one core
// instance.
const replyPrefix = "core-reply/"

// replySeparator stands between the destination and the key of a reply
// address.
const replySeparator = "#"

// oneReply is the number of replies that a caller waits for.
const oneReply = 1

// Replies brings the result of work back to the core instance that waits for
// it. Another instance can do the work, because the queue gives each message to
// one of them. Use [NewReplies]. It is safe for concurrent use.
type Replies struct {
	queue       ocppqueue.Queue
	waiting     map[string]chan []byte
	destination string
	mu          sync.Mutex
}

// NewReplies returns the Replies of one core instance. Call [Replies.Run] to
// take them from target.
func NewReplies(target ocppqueue.Queue) *Replies {
	return &Replies{
		queue:       target,
		waiting:     map[string]chan []byte{},
		destination: replyPrefix + rand.Text(),
		mu:          sync.Mutex{},
	}
}

// Expect returns a new address for one reply, the channel that gets it, and a
// function to call when nobody waits any more.
func (r *Replies) Expect() (string, <-chan []byte, func()) {
	key := rand.Text()
	channel := make(chan []byte, oneReply)

	r.mu.Lock()
	defer r.mu.Unlock()

	r.waiting[key] = channel

	return r.destination + replySeparator + key, channel, func() {
		r.mu.Lock()
		defer r.mu.Unlock()

		delete(r.waiting, key)
	}
}

// Reply sends body to an address that [Replies.Expect] of any instance gave.
// Nobody gets it when the instance is gone, or when its caller no longer waits.
func (r *Replies) Reply(
	ctx context.Context,
	address string,
	body []byte,
) error {
	destination, key, _ := strings.Cut(address, replySeparator)

	err := r.queue.Publish(ctx, destination, ocppqueue.Message{
		Key: key, Body: body,
	})
	if err != nil {
		return fmt.Errorf("link: reply: %w", err)
	}

	return nil
}

// Run takes the replies from the queue and gives each one to its caller, until
// ctx ends or the queue fails. It returns that error.
func (r *Replies) Run(ctx context.Context) error {
	for {
		delivery, err := r.queue.Receive(ctx, r.destination)
		if err != nil {
			return fmt.Errorf("link: receive a reply: %w", err)
		}

		r.deliver(delivery.Message())

		// A reply that comes twice finds no caller the second time.
		_ = delivery.Ack(ctx)
	}
}

// deliver hands the reply to the caller that waits for it, if any.
func (r *Replies) deliver(reply ocppqueue.Message) {
	r.mu.Lock()
	defer r.mu.Unlock()

	channel, ok := r.waiting[reply.Key]
	if ok {
		// The channel has room: the caller gets one reply.
		delete(r.waiting, reply.Key)

		channel <- reply.Body
	}
}
