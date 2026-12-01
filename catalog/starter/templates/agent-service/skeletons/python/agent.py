"""The agent: replace answer() with its own work.

MODEL_ENDPOINT and MODEL_NAME come from the model offering's status; the
service account token mounted at MODEL_TOKEN_FILE is the bearer token.
"""
import json
import os
import urllib.request


def answer(question: str) -> str:
    token = open(os.environ["MODEL_TOKEN_FILE"]).read().strip()
    body = json.dumps({"model": os.environ["MODEL_NAME"], "messages": [{"role": "user", "content": question}]}).encode()
    req = urllib.request.Request(os.environ["MODEL_ENDPOINT"] + "/chat/completions", body,
                                 {"Authorization": "Bearer " + token, "Content-Type": "application/json"})
    with urllib.request.urlopen(req) as resp:
        return json.load(resp)["choices"][0]["message"]["content"]
