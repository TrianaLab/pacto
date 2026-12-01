// The agent: replace answer() with its own work. MODEL_ENDPOINT and
// MODEL_NAME come from the model offering's status; the service account
// token at MODEL_TOKEN_FILE is the bearer token.
import { readFileSync } from "node:fs";

export async function answer(question: string): Promise<string> {
  const token = readFileSync(process.env.MODEL_TOKEN_FILE!, "utf8").trim();
  const res = await fetch(`${process.env.MODEL_ENDPOINT}/chat/completions`, {
    method: "POST",
    headers: { Authorization: `Bearer ${token}`, "Content-Type": "application/json" },
    body: JSON.stringify({ model: process.env.MODEL_NAME, messages: [{ role: "user", content: question }] }),
  });
  return (await res.json()).choices[0].message.content;
}
