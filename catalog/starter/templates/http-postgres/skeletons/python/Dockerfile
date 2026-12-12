# The service's image: the app and its requirements on Python 3.12, run as
# a non-root user. docker build -t service . from the service root.
FROM python:3.12-slim
WORKDIR /app
COPY requirements.txt .
RUN pip install --no-cache-dir -r requirements.txt
COPY app.py .
USER 65532
EXPOSE 8080
CMD ["python", "app.py"]
