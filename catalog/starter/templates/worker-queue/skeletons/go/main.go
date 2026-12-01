// The worker: replace handle with what each message does. QUEUE_URL names
// the queue the queue offering provisions; handle must be idempotent, since
// a message may be delivered again.
package main

import (
	"log"
	"os"
)

func handle(msg []byte) error {
	log.Printf("handled %d bytes", len(msg))
	return nil
}

func main() {
	if os.Getenv("QUEUE_URL") == "" {
		log.Fatal("QUEUE_URL is not set")
	}
	_ = handle // subscribe to QUEUE_URL with your NATS client and call handle
}
