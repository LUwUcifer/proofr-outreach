"""Ollama rewrite for email drafts.

Optional. When ENABLE_OLLAMA is false, or Ollama is unreachable, or the
response is unusable, this module raises and the Go API keeps the template.
"""
from __future__ import annotations

import logging
import os
from typing import Any

import httpx

log = logging.getLogger("proofr-ml")

OLLAMA_MODEL = os.getenv("OLLAMA_MODEL", "llama3.2:3b")
OLLAMA_TIMEOUT = float(os.getenv("OLLAMA_TIMEOUT", "15.0"))
OLLAMA_URL = os.getenv("OLLAMA_URL", "http://localhost:11434").rstrip("/")


class RewriteError(RuntimeError):
    """Ollama could not produce a usable rewrite."""


async def rewrite(
        template: str,
        subject: str,
        hooks: list[dict[str, Any]],
        profile: dict[str, Any],
        founder: dict[str, Any],
        startup: dict[str, Any],
) -> dict[str, str]:
    """Return {'body': str, 'model': str}. Raises RewriteError on failure."""
    if not os.getenv("ENABLE_OLLAMA", "false").lower() == "true":
        raise RewriteError("ENABLE_OLLAMA is not true")

    prompt = _build_prompt(template, subject, hooks, profile, founder, startup)
    body = {
        "model": OLLAMA_MODEL,
        "prompt": prompt,
        "stream": False,
        "options": {"temperature": 0.4, "num_predict": 400},
    }
    try:
        async with httpx.AsyncClient(timeout=OLLAMA_TIMEOUT) as client:
            r = await client.post(f"{OLLAMA_URL}/api/generate", json=body)
            r.raise_for_status()
            data = r.json()
    except httpx.HTTPError as e:
        raise RewriteError(f"ollama http error: {e}") from e
    except Exception as e:
        raise RewriteError(f"ollama unexpected error: {e}") from e

    text = (data.get("response") or "").strip()
    if not text:
        raise RewriteError("ollama returned an empty response")
    return {"body": text, "model": OLLAMA_MODEL}


def _build_prompt(
        template: str,
        subject: str,
        hooks: list[dict[str, Any]],
        profile: dict[str, Any],
        founder: dict[str, Any],
        startup: dict[str, Any],
) -> str:
    facts = [
        f"Founder: {founder.get('name', '')} ({founder.get('role', '')}) at {startup.get('name', '')}",
        f"Profile: {profile.get('name', '')}",
    ]
    if profile.get("college"):
        facts.append(f"Profile studied at {profile['college']}")
    if startup.get("one_liner"):
        facts.append(f"Startup: {startup['one_liner']}")
    for h in hooks:
        if h.get("label"):
            facts.append(h["label"])

    return (
            "You are a careful email editor. Rewrite the draft below so it reads "
            "naturally and warmly.\n\n"
            "RULES:\n"
            "- Do not invent names, colleges, companies, technologies or specific claims.\n"
            "- Use only facts from the FACTS list and the DRAFT.\n"
            "- Do not add biographical details you do not see in the FACTS.\n"
            "- Keep it under 110 words.\n"
            "- Return only the email body. No subject line, no explanation, no quotes.\n\n"
            f"SUBJECT: {subject}\n\n"
            f"DRAFT:\n{template}\n\n"
            "FACTS:\n" + "\n".join(f"- {f}" for f in facts) + "\n\n"
                                                              "Rewritten email body:"
    )