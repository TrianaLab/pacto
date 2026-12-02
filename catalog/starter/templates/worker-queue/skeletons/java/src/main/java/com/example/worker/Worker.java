// The worker: replace handle with what each message does. QUEUE_URL names
// the queue the queue offering provisions; handle must be idempotent, since
// a message may be delivered again.
package com.example.worker;

import org.springframework.boot.SpringApplication;
import org.springframework.boot.autoconfigure.SpringBootApplication;

@SpringBootApplication
public class Worker {
    static void handle(byte[] msg) {
        System.out.println("handled " + msg.length + " bytes");
    }

    public static void main(String[] args) {
        if (System.getenv("QUEUE_URL") == null) {
            throw new IllegalStateException("QUEUE_URL is not set");
        }
        SpringApplication.run(Worker.class, args);
        // Subscribe to QUEUE_URL with your NATS client and call handle.
    }
}
