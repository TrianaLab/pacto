// The worker: replace handle with what each message does. Pacto wires the
// queue the queue offering provisions for the configuration jobs into
// JOBS_NATS_URL, JOBS_NATS_STREAM and JOBS_NATS_SUBJECTS. The worker reads
// the stream through its durable consumer worker and acknowledges each
// message handle returns no error for; one it fails is delivered again, so
// handle must be idempotent.
package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"
)

func handle(msg jetstream.Msg) error {
	log.Printf("handled %s: %s", msg.Subject(), msg.Data())
	return nil
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	nc, err := nats.Connect(os.Getenv("JOBS_NATS_URL"), nats.MaxReconnects(-1))
	if err != nil {
		log.Fatalf("JOBS_NATS_URL: %v", err)
	}
	defer func() { _ = nc.Drain() }()
	js, err := jetstream.New(nc)
	if err != nil {
		log.Fatal(err)
	}
	consumer, err := js.CreateOrUpdateConsumer(ctx, os.Getenv("JOBS_NATS_STREAM"), jetstream.ConsumerConfig{
		Durable: "worker", AckPolicy: jetstream.AckExplicitPolicy, FilterSubject: os.Getenv("JOBS_NATS_SUBJECTS"),
	})
	if err != nil {
		log.Fatalf("stream %s: %v", os.Getenv("JOBS_NATS_STREAM"), err)
	}
	sub, err := consumer.Consume(func(msg jetstream.Msg) {
		if err := handle(msg); err != nil {
			log.Printf("%s: %v", msg.Subject(), err)
			_ = msg.Nak()
			return
		}
		_ = msg.Ack()
	})
	if err != nil {
		log.Fatal(err)
	}
	defer sub.Stop()
	log.Printf("consuming %s", os.Getenv("JOBS_NATS_STREAM"))
	<-ctx.Done()
}
