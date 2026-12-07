import os

import pytest
from fastapi.testclient import TestClient

from app.main import app

client = TestClient(app)


def test_draft_returns_503_when_ollama_disabled(monkeypatch):
    monkeypatch.setenv("ENABLE_OLLAMA", "false")
    r = client.post("/draft", json={
        "template": "Hi X,\n\nTest.\n\nBest,\nY",
        "subject": "Test",
        "hooks": [],
        "profile": {"name": "Y"},
        "founder": {"name": "X"},
        "startup": {"name": "Acme"},
    })
    assert r.status_code == 503


def test_draft_rejects_empty_template():
    r = client.post("/draft", json={"template": "  ", "subject": "x"})
    assert r.status_code == 400