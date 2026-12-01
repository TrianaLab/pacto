// The worker: replace handle with what each message does. QUEUE_URL names
// the queue the queue offering provisions; handle must be idempotent, since
// a message may be delivered again.
export function handle(msg: Uint8Array): void {
  console.log(`handled ${msg.length} bytes`);
}

if (!process.env.QUEUE_URL) {
  throw new Error("QUEUE_URL is not set");
}
// Subscribe to QUEUE_URL with your NATS client and call handle.
