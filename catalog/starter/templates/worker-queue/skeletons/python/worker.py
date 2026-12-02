"""The worker: replace handle with what each message does.

QUEUE_URL names the queue the queue offering provisions; handle must be
idempotent, since a message may be delivered again.
"""
import os
import sys


def handle(msg: bytes) -> None:
    print(f"handled {len(msg)} bytes")


if __name__ == "__main__":
    if not os.environ.get("QUEUE_URL"):
        sys.exit("QUEUE_URL is not set")
    # Subscribe to QUEUE_URL with your NATS client and call handle.
