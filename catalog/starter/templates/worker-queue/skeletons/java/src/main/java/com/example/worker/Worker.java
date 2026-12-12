// The worker: replace handle with what each message does. Pacto wires the
// queue the queue offering provisions for the configuration jobs into
// JOBS_NATS_URL, JOBS_NATS_STREAM and JOBS_NATS_SUBJECTS. The worker reads
// the stream through its durable consumer worker and acknowledges each
// message handle returns for; one it fails is delivered again, so handle
// must be idempotent.
package com.example.worker;

import io.nats.client.Connection;
import io.nats.client.ConsumerContext;
import io.nats.client.Message;
import io.nats.client.Nats;
import io.nats.client.Options;
import io.nats.client.api.AckPolicy;
import io.nats.client.api.ConsumerConfiguration;
import java.nio.charset.StandardCharsets;
import org.springframework.boot.CommandLineRunner;
import org.springframework.boot.SpringApplication;
import org.springframework.boot.autoconfigure.SpringBootApplication;

@SpringBootApplication
public class Worker implements CommandLineRunner {
    static void handle(Message msg) {
        System.out.println("handled " + msg.getSubject() + ": " + new String(msg.getData(), StandardCharsets.UTF_8));
    }

    @Override
    public void run(String... args) throws Exception {
        String stream = System.getenv("JOBS_NATS_STREAM");
        Connection nc = Nats.connect(Options.builder().server(System.getenv("JOBS_NATS_URL")).maxReconnects(-1).build());
        nc.jetStreamManagement().addOrUpdateConsumer(stream, ConsumerConfiguration.builder()
                .durable("worker").ackPolicy(AckPolicy.Explicit).filterSubject(System.getenv("JOBS_NATS_SUBJECTS")).build());
        ConsumerContext consumer = nc.getConsumerContext(stream, "worker");
        consumer.consume(msg -> {
            try {
                handle(msg);
                msg.ack();
            } catch (RuntimeException e) {
                System.err.println(msg.getSubject() + ": " + e);
                msg.nak();
            }
        });
        System.out.println("consuming " + stream);
        Thread.currentThread().join();
    }

    public static void main(String[] args) {
        SpringApplication.run(Worker.class, args);
    }
}
