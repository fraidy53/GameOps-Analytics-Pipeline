FROM python:3.12-slim

WORKDIR /app
COPY requirements.txt .
RUN pip install --no-cache-dir -r requirements.txt
COPY consumer.py schema.sql ./

RUN useradd --system --uid 10001 appuser && chown -R appuser:appuser /app
USER appuser

CMD ["python", "consumer.py"]
