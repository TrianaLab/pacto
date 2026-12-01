// The worker: replace Handle with what each message does. QUEUE_URL names
// the queue the queue offering provisions; Handle must be idempotent, since
// a message may be delivered again.
if (Environment.GetEnvironmentVariable("QUEUE_URL") is null)
{
    throw new InvalidOperationException("QUEUE_URL is not set");
}
// Subscribe to QUEUE_URL with your NATS client and call Handle.

static void Handle(byte[] msg) => Console.WriteLine($"handled {msg.Length} bytes");
