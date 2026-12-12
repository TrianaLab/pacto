# The worker's image: the worker and its requirements on Python 3.12, run
# as a non-root user. docker build -t worker . from the service root.
FROM python:3.12-slim
WORKDIR /app
COPY requirements.txt .
RUN pip install --no-cache-dir -r requirements.txt
COPY worker.py .
USER 65532
CMD ["python", "worker.py"]
