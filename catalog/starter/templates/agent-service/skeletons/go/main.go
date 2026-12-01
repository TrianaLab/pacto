// The agent: replace answer with its own work. MODEL_ENDPOINT and
// MODEL_NAME come from the model offering's status; the service account
// token at MODEL_TOKEN_FILE is the bearer token.
package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"os"
	"strings"
)

func answer(question string) (string, error) {
	token, err := os.ReadFile(os.Getenv("MODEL_TOKEN_FILE"))
	if err != nil {
		return "", err
	}
	body, _ := json.Marshal(map[string]any{"model": os.Getenv("MODEL_NAME"), "messages": []map[string]string{{"role": "user", "content": question}}})
	req, _ := http.NewRequest(http.MethodPost, os.Getenv("MODEL_ENDPOINT")+"/chat/completions", bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(string(token)))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	var out struct {
		Choices []struct{ Message struct{ Content string } }
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil || len(out.Choices) == 0 {
		return "", err
	}
	return out.Choices[0].Message.Content, nil
}

func main() {}
