import hashlib
import time

import orjson
from fastapi import FastAPI, Query
from fastapi.responses import ORJSONResponse

app = FastAPI(default_response_class=ORJSONResponse)


@app.get("/health")
def health() -> dict:
    return {"status": "ok", "runtime": "python"}


@app.get("/workloads/sort")
def sort_workload(size: int = Query(default=100, ge=100, le=100000)) -> dict:
    started = time.perf_counter_ns()
    values = generate(size, 42)
    values.sort()
    checksum = format(values[0] ^ values[-1], "x")
    return result("sort", size, checksum, started)


@app.get("/workloads/hash")
def hash_workload(size: int = Query(default=100, ge=100, le=100000)) -> dict:
    started = time.perf_counter_ns()
    value = b"polyglot-benchmark"
    for _ in range(size):
        value = hashlib.sha256(value).digest()
    return result("hash", size, value[:8].hex(), started)


@app.get("/workloads/json")
def json_workload(size: int = Query(default=100, ge=100, le=20000)) -> dict:
    started = time.perf_counter_ns()
    items = [
        {
            "id": index,
            "name": f"record-{index}",
            "score": ((index * 7919) % 10000) / 100,
            "active": index % 3 != 0,
            "tags": ["benchmark", "polyglot", "json"],
        }
        for index in range(size)
    ]
    checksum = hashlib.sha256(orjson.dumps(items)).digest()[:8].hex()
    return result("json", size, checksum, started)


def generate(size: int, seed: int) -> list[int]:
    values = []
    value = seed
    word_mask = (1 << 64) - 1
    positive_mask = (1 << 63) - 1
    for _ in range(size):
        value = (value ^ (value << 13)) & word_mask
        value ^= value >> 7
        value = (value ^ (value << 17)) & word_mask
        value &= positive_mask
        values.append(value)
    return values


def result(workload: str, size: int, checksum: str, started: int) -> dict:
    return {
        "runtime": "python",
        "workload": workload,
        "size": size,
        "checksum": checksum,
        "duration_us": (time.perf_counter_ns() - started) // 1000,
    }
