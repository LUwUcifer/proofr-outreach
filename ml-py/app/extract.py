"""PDF and DOCX to plain text."""
from __future__ import annotations

import io

from docx import Document
from pypdf import PdfReader

MAX_PAGES = 30  # a CV is short; cap work on pathological uploads


class UnsupportedFileType(ValueError):
    """The file extension is not one we can read (maps to HTTP 415)."""


def extract_text(filename: str, data: bytes) -> str:
    """Dispatch on extension. Raises UnsupportedFileType for other types."""
    name = filename.lower()
    if name.endswith(".pdf"):
        return _pdf_text(data)
    if name.endswith(".docx"):
        return _docx_text(data)
    if name.endswith((".txt", ".md")):
        return data.decode("utf-8", errors="replace")
    raise UnsupportedFileType(f"unsupported file type: {filename}")

def _pdf_text(data: bytes) -> str:
    reader = PdfReader(io.BytesIO(data))
    pages = reader.pages[:MAX_PAGES]
    return "\n".join(page.extract_text() or "" for page in pages).strip()


def _docx_text(data: bytes) -> str:
    doc = Document(io.BytesIO(data))
    parts: list[str] = []
    for p in doc.paragraphs:
        if p.text:
            parts.append(p.text)
    for table in doc.tables:
        for row in table.rows:
            parts.append(" | ".join(c.text for c in row.cells))
    return "\n".join(parts).strip()