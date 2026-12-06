from app.extract import extract_text


def test_pdf_text_roundtrip(sample_pdf):
    text = extract_text("cv.pdf", sample_pdf)
    assert "Aditi Rao" in text
    assert "IIT Bombay" in text
    assert "Stripe" in text


def test_docx_text_roundtrip(sample_docx):
    text = extract_text("cv.docx", sample_docx)
    assert "Aditi Rao" in text
    assert "IIT Bombay" in text
    assert "Stripe" in text


def test_txt_passthrough():
    text = extract_text("cv.txt", b"hello\nworld")
    assert text == "hello\nworld"


def test_unknown_extension_raises():
    import pytest

    with pytest.raises(ValueError, match="unsupported"):
        extract_text("cv.pages", b"...")


def test_malformed_pdf_raises():
    import pytest

    with pytest.raises(Exception):
        extract_text("cv.pdf", b"not a pdf")