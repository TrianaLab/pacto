package com.example.agent;

import java.net.URI;
import java.net.http.HttpClient;
import java.net.http.HttpRequest;
import java.net.http.HttpResponse;
import java.nio.file.Files;
import java.nio.file.Path;

/** The agent: replace answer with its own work. MODEL_ENDPOINT and MODEL_NAME
 * come from the model offering's status; the service account token at
 * MODEL_TOKEN_FILE is the bearer token. */
public final class Agent {
  public static String answer(String json) throws Exception {
    String token = Files.readString(Path.of(System.getenv("MODEL_TOKEN_FILE"))).strip();
    HttpRequest req = HttpRequest.newBuilder(URI.create(System.getenv("MODEL_ENDPOINT") + "/chat/completions"))
        .header("Authorization", "Bearer " + token).header("Content-Type", "application/json")
        .POST(HttpRequest.BodyPublishers.ofString(json)).build();
    return HttpClient.newHttpClient().send(req, HttpResponse.BodyHandlers.ofString()).body();
  }
}
