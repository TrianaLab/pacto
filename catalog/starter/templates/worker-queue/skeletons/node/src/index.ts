// The worker: replace handle with what each message does. Pacto wires the
// queue the queue offering provisions for the configuration jobs into
// JOBS_NATS_URL, JOBS_NATS_STREAM and JOBS_NATS_SUBJECTS. The worker reads
// the stream through its durable consumer worker and acknowledges each
// message handle returns for; one it fails is delivered again, so handle
// must be idempotent.
import { AckPolicy, connect, type JsMsg } from "nats";

export async function handle(msg: JsMsg): Promise<void> {
  console.log(`handled ${msg.subject}: ${msg.string()}`);
}

const nc = await connect({ servers: process.env.JOBS_NATS_URL, maxReconnectAttempts: -1 });
const stream = process.env.JOBS_NATS_STREAM!;
const jsm = await nc.jetstreamManager();
await jsm.consumers.add(stream, {
  durable_name: "worker",
  ack_policy: AckPolicy.Explicit,
  filter_subject: process.env.JOBS_NATS_SUBJECTS,
});
const consumer = await nc.jetstream().consumers.get(stream, "worker");
console.log(`consuming ${stream}`);
for await (const msg of await consumer.consume()) {
  try {
    await handle(msg);
    msg.ack();
  } catch (e) {
    console.error(`${msg.subject}: ${e}`);
    msg.nak();
  }
}
