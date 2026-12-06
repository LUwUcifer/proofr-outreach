from fastapi.testclient import TestClient

from app.main import app

client = TestClient(app)


def test_health():
    r = client.get("/health")
    assert r.status_code == 200
    assert r.json() == {"status": "ok", "checks": {}}


def test_parse_txt():
    cv = b"Aditi Rao\nIIT Bombay, B.Tech, 2020\nSkills: Go, Python"
    r = client.post(
        "/parse",
        files={"file": ("cv.txt", cv, "text/plain")},
    )
    assert r.status_code == 200
    body = r.json()
    assert body["facts"]["name"] == "Aditi Rao"
    assert "Go" in body["facts"]["skills"]


def test_parse_rejects_unknown_type():
    r = client.post("/parse", files={"file": ("cv.xyz", b"...", "application/octet-stream")})
    assert r.status_code == 415


def test_embed_endpoint():
    r = client.post("/embed", json={"text": "hello world"})
    assert r.status_code == 200
    body = r.json()
    assert len(body["embedding"]) == 384
    assert body["backend"] in {"fallback", "bge-small"}