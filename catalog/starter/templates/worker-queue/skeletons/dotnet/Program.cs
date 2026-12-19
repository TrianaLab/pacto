// The worker: replace Handle with what each message does. Pacto wires the
// queue the queue offering provisions for the configuration jobs into
// JOBS_NATS_URL, JOBS_NATS_STREAM and JOBS_NATS_SUBJECTS. The worker reads
// the stream through its durable consumer worker and acknowledges each
// message Handle returns for; one it fails is delivered again, so Handle
// must be idempotent.
using NATS.Client.JetStream;
using NATS.Client.JetStream.Models;
using NATS.Net;

static void Handle(INatsJSMsg<string> msg) => Console.WriteLine($"handled {msg.Subject}: {msg.Data}");

var stream = Environment.GetEnvironmentVariable("JOBS_NATS_STREAM")!;
await using var nats = new NatsClient(Environment.GetEnvironmentVariable("JOBS_NATS_URL")!);
var js = nats.CreateJetStreamContext();
// ConsumerConfig("worker") is the durable consumer worker; its acks are explicit.
var consumer = await js.CreateOrUpdateConsumerAsync(stream, new ConsumerConfig("worker")
{
    FilterSubject = Environment.GetEnvironmentVariable("JOBS_NATS_SUBJECTS"),
});
Console.WriteLine($"consuming {stream}");
await foreach (var msg in consumer.ConsumeAsync<string>())
{
    try
    {
        Handle(msg);
        await msg.AckAsync();
    }
    catch (Exception e)
    {
        Console.Error.WriteLine($"{msg.Subject}: {e.Message}");
        await msg.NakAsync();
    }
}
