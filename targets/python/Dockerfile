FROM python:3.12-slim-bookworm
ENV PYTHONDONTWRITEBYTECODE=1 PYTHONUNBUFFERED=1
WORKDIR /app
RUN pip install --no-cache-dir fastapi==0.115.14 orjson==3.10.18 uvicorn==0.34.3
COPY app.py .
RUN useradd --system --uid 10001 benchmark && chown -R benchmark:benchmark /app
USER benchmark
EXPOSE 8080
CMD ["uvicorn", "app:app", "--host", "0.0.0.0", "--port", "8080", "--no-access-log"]
