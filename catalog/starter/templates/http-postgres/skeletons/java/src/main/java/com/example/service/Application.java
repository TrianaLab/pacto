// The service's HTTP API: replace the handlers with its own. DATABASE_URL
// names the database the postgresql offering provisions.
package com.example.service;

import org.springframework.boot.SpringApplication;
import org.springframework.boot.autoconfigure.SpringBootApplication;
import org.springframework.http.ResponseEntity;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RestController;

@SpringBootApplication
@RestController
public class Application {
    @GetMapping("/healthz")
    public ResponseEntity<Void> health() {
        return System.getenv("DATABASE_URL") == null ? ResponseEntity.status(503).build() : ResponseEntity.ok().build();
    }

    public static void main(String[] args) {
        SpringApplication.run(Application.class, args);
    }
}
