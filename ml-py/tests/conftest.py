"""Shared fixtures: PDF and DOCX rendered from the same canonical CV text."""
from __future__ import annotations

import pytest

CV_LINES = [
    "Aditi Rao",
    "IIT Bombay, B.Tech Computer Science, 2020",
    "Software Engineer at Stripe, 2020-2022",
    "Skills: Go, Python, Postgres, Kafka",
]


@pytest.fixture
def sample_pdf(tmp_path) -> bytes:
    """Minimal one-page PDF with text drawn as separate lines."""
    from reportlab.lib.pagesizes import LETTER
    from reportlab.pdfgen import canvas

    path = tmp_path / "cv.pdf"
    c = canvas.Canvas(str(path), pagesize=LETTER)
    y = 750
    for line in CV_LINES:
        c.drawString(100, y, line)
        y -= 20
    c.save()
    return path.read_bytes()


@pytest.fixture
def sample_docx(tmp_path) -> bytes:
    """Minimal DOCX with one paragraph per line."""
    from docx import Document

    doc = Document()
    for line in CV_LINES:
        doc.add_paragraph(line)
    path = tmp_path / "cv.docx"
    doc.save(str(path))
    return path.read_bytes()