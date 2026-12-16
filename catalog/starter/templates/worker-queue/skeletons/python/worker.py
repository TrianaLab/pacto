"""The worker: replace handle with what each message does.

Pacto wires the queue the queue offering provisions for the configuration
jobs into JOBS_NATS_URL, JOBS_NATS_STREAM and JOBS_NATS_SUBJECTS. The worker
reads the stream through its durable consumer worker and acknowledges each
message handle returns for; one it fails is delivered again, so handle must
be idempotent.
"""
import asyncio
import os

import nats
from nats.errors import TimeoutError


async def handle(msg) -> None:
    print(f"handled {msg.subject}: {msg.data.decode(errors='replace')}", flush=True)


async def main() -> None:
    nc = await nats.connect(os.environ["JOBS_NATS_URL"], max_reconnect_attempts=-1)
    js = nc.jetstream()
    stream = os.environ["JOBS_NATS_STREAM"]
    sub = await js.pull_subscribe(os.environ["JOBS_NATS_SUBJECTS"], durable="worker", stream=stream)
    print(f"consuming {stream}", flush=True)
    while True:
        try:
            msgs = await sub.fetch(10, timeout=5)
        except TimeoutError:
            continue
        for msg in msgs:
            try:
                await handle(msg)
            except Exception as e:  # a failed message is delivered again
                print(f"{msg.subject}: {e}", flush=True)
                await msg.nak()
                continue
            await msg.ack()


if __name__ == "__main__":
    asyncio.run(main())
