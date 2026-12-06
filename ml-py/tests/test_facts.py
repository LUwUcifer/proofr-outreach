from pathlib import Path

from app.facts import extract_facts

CV = Path(__file__).parent / "fixtures" / "sample_cv.txt"

CV2 = Path(__file__).parent / "fixtures" / "sample_cv_2.txt"

def test_uppercase_headers_are_recognized():
    facts, _ = extract_facts(CV2.read_text())
    assert facts["name"] == "BOB SMITH" or facts["name"] == "Bob Smith"
    assert "BITS Pilani" in facts["college"]
    assert "Pune" == facts["city"]
    for skill in ("JavaScript", "TypeScript", "Node", "Postgres", "React"):
        assert skill in facts["skills"]
    assert any("Acme" in c for c in facts["companies"])
    assert any("WebSocket" in p["name"] for p in facts["projects"])

def test_education_header_is_not_mistaken_for_college():
    # "education" contains "du"; the header must not be returned as the college.
    facts, _ = extract_facts("Bob\n\nEducation\nIIT Delhi, 2021\n")
    assert facts["college"] == "IIT Delhi, 2021"


def test_word_boundary_on_short_keywords():
    # "graduated" and "individual" contain "du" as a substring;
    # neither should trigger the college detector.
    facts, _ = extract_facts("Alice\nGraduated with distinction in 2021. Individual contributor.\n")
    assert facts["college"] == ""

def test_extracts_expected_facts():
    facts, warnings = extract_facts(CV.read_text())
    assert facts["name"] == "Aditi Rao"
    assert "IIT Bombay" in facts["college"]
    assert facts["degree"].lower().startswith("b.tech")
    assert facts["grad_year"] in (2018, 2019, 2020)  # first year regex hit
    assert facts["city"] == "Bengaluru"
    for skill in ("Go", "Python", "Postgres", "Kafka"):
        assert skill in facts["skills"]
    assert "Stripe" in facts["companies"] or "Google" in facts["companies"]
    assert any("Distributed rate limiter" in p["name"] for p in facts["projects"])
    assert "distributed systems" in facts["interests"]


def test_missing_college_warns():
    facts, warnings = extract_facts("Alice\nNothing else here")
    assert facts["college"] == ""
    assert any("college" in w for w in warnings)