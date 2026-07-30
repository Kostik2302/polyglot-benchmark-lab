from fastapi.testclient import TestClient

from app import app, generate

client = TestClient(app)


def test_generator_is_deterministic() -> None:
    assert generate(100, 42) == generate(100, 42)
    values = sorted(generate(100, 42))
    assert format(values[0] ^ values[-1], "x") == "7da786f753679821"


def test_workloads() -> None:
    for workload in ("sort", "hash", "json"):
        response = client.get(f"/workloads/{workload}?size=100")
        assert response.status_code == 200
        body = response.json()
        assert body["runtime"] == "python"
        assert body["workload"] == workload
        assert body["duration_us"] >= 0
