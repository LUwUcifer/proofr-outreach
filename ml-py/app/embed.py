"""Embeddings with a deterministic fallback.

Default backend is a hashed bag-of-words vector: 384 dims, L2-normalised,
no model download, useful for cosine similarity. Set EMBEDDER=model and
install fastembed for real bge-small quality.
"""
from __future__ import annotations

import hashlib
import math
import os
import re

DIM = 384
_WORD = re.compile(r"[a-z0-9]+")


def embed(text: str) -> tuple[list[float], str]:
    """Return (vector, backend_name)."""
    backend = os.getenv("EMBEDDER", "fallback").lower()
    if backend == "model":
        vec = _model_embed(text)
        if vec is not None:
            return vec, "bge-small"
    return _fallback_embed(text), "fallback"


def _fallback_embed(text: str) -> list[float]:
    words = _WORD.findall(text.lower())
    vec = [0.0] * DIM
    for w in words:
        h = int(hashlib.blake2b(w.encode(), digest_size=4).hexdigest(), 16)
        vec[h % DIM] += 1.0
    norm = math.sqrt(sum(v * v for v in vec))
    return [v / norm for v in vec] if norm else vec


_model = None


def _model_embed(text: str) -> list[float] | None:
    global _model
    if _model is None:
        try:
            from fastembed import TextEmbedding  # type: ignore
        except ImportError:
            return None
        _model = TextEmbedding(model_name="BAAI/bge-small-en-v1.5")
    return list(_model.embed([text]))[0].tolist()