from pathlib import Path

from app.facts import extract_facts

FIX = Path(__file__).parent / "fixtures"

CV_TEXT = """Aditi Rao
aditi@example.com | Bengaluru, India

Education
IIT Bombay, B.Tech Computer Science, 2016 - 2020

Work Experience
Software Engineer at Stripe, 2020-2022
- Built a rate-limiter handling ongoing traffic at scale using Go and Kafka
- Migrated services to Kubernetes

Projects
Distributed rate limiter
- Token bucket in Go, Redis backed
Spring semester course scheduler

Skills: Go, Python, Postgres, Kafka

Achievements
Won Smart India Hackathon 2019, among 10,000 teams

Interests
distributed systems, chess
"""


# ---- fixture-based tests (your sample CVs) ----

def test_uppercase_headers_are_recognized():
    facts, _ = extract_facts((FIX / "sample_cv_2.txt").read_text())
    assert facts["name"] in ("BOB SMITH", "Bob Smith")
    assert "BITS Pilani" in facts["college"]
    assert facts["city"] == "Pune"
    for skill in ("JavaScript", "TypeScript", "Node", "Postgres", "React"):
        assert skill in facts["skills"]
    assert any("Acme" in c for c in facts["companies"])
    assert any("WebSocket" in p["name"] for p in facts["projects"])


def test_extracts_expected_facts():
    facts, _ = extract_facts((FIX / "sample_cv.txt").read_text())
    assert facts["name"] == "Aditi Rao"
    assert "IIT Bombay" in facts["college"]
    assert facts["degree"].lower().startswith("b.tech")
    assert facts["city"] == "Bengaluru"
    for skill in ("Go", "Python", "Postgres", "Kafka"):
        assert skill in facts["skills"]
    assert any("Distributed rate limiter" in p["name"] for p in facts["projects"])
    assert "distributed systems" in facts["interests"]


# ---- regressions for bugs found in review ----

def test_college_is_the_institution_only():
    # The whole line used to be returned, so "same college" never matched.
    facts, _ = extract_facts(CV_TEXT)
    assert facts["college"] == "IIT Bombay"


def test_education_header_is_not_mistaken_for_college():
    facts, _ = extract_facts("Bob\n\nEducation\nIIT Delhi, 2021\n")
    assert facts["college"] == "IIT Delhi"


def test_word_boundary_on_short_keywords():
    facts, _ = extract_facts("Alice\nGraduated with distinction in 2021. Individual contributor.\n")
    assert facts["college"] == ""


def test_grad_year_is_end_of_range():
    facts, _ = extract_facts(CV_TEXT)
    assert facts["grad_year"] == 2020  # was 2016, the first year in the file


def test_grad_year_ignores_years_outside_education():
    facts, warnings = extract_facts("Alice Rao\nEducation\nIIT Bombay\nExperience\nDev at X 2019\n")
    assert facts["grad_year"] == 0
    assert any("graduation" in w for w in warnings)


def test_degree_needs_a_real_degree_not_the_word_be():
    facts, _ = extract_facts("Priya Nair\nEducation\nIIT Madras\nI want to be a founder\n")
    assert facts["degree"] == ""


def test_degree_variants():
    for line, want in [("BITS Pilani, B.E. CSE, 2019", "B.E."), ("NIT Trichy, MBA 2021", "MBA"),
                       ("IIM Indore, Master of Business Administration", "Master of Business")]:
        facts, _ = extract_facts(f"Priya Nair\nEducation\n{line}\n")
        assert facts["degree"].startswith(want), (line, facts["degree"])


def test_skills_do_not_match_inside_other_words():
    text = ("Maya Iyer\nGoogle, algorithms, trust, digital, forest, ongoing.\n"
            "Interests\nrest and relaxation\nSpring 2020 semester\nEngaged with JavaScript users\n")
    facts, _ = extract_facts(text)
    assert facts["skills"] == ["JavaScript"]  # not Go, Rust, Java, Git, REST or Spring


def test_ambiguous_skills_count_in_a_skills_section_or_with_a_real_skill():
    facts, _ = extract_facts("Maya Iyer\nSkills: Go, Rust\n")
    assert facts["skills"] == ["Go", "Rust"]
    facts, _ = extract_facts("Maya Iyer\nWrote a service in Go with Kafka\n")
    assert "Go" in facts["skills"]


def test_skill_aliases_are_canonical():
    facts, _ = extract_facts("Maya Iyer\nSkills: PostgreSQL, Node.js, golang, k8s\n")
    assert set(facts["skills"]) == {"Postgres", "Node", "Go", "Kubernetes"}


def test_inline_skills_line_is_not_a_project():
    facts, _ = extract_facts(CV_TEXT)

def test_project_title_vs_wrapped_description():
    text = """Maya Iyer
Projects
GoTorrent – BitTorrent Client in Go | Personal Project
Sep 2026 – Present
and the peer wire protocol; implemented a strict bencode decoder
resume by re-hashing existing files
Concurrent Web Crawler in Go | Personal Project
Nov 2026 – Dec 2026
worker pool keeping one request per host in flight
"""
    facts, _ = extract_facts(text)
    assert len(facts["projects"]) == 2

    p1 = facts["projects"][0]
    assert p1["name"] == "GoTorrent – BitTorrent Client in Go | Personal Project"
    assert "Sep 2026 – Present" in p1["description"]
    assert "resume by re-hashing" in p1["description"]

    p2 = facts["projects"][1]
    assert p2["name"] == "Concurrent Web Crawler in Go | Personal Project"
    assert "worker pool keeping one request" in p2["description"]

def test_project_achievements_are_separated():
    text = """Maya Iyer
    Projects
    Distributed rate limiter
    - Token bucket in Go, Redis backed
    - Served 100k requests/sec at peak
    - Won Smart India Hackathon 2019
    """
    facts, _ = extract_facts(text)
    assert len(facts["projects"]) == 1
    p = facts["projects"][0]
    assert "Token bucket" in p["description"]
    assert "Won Smart India Hackathon 2019" in p["achievements"]
    assert "Served 100k requests/sec at peak" in p["achievements"]
    assert "Won Smart India Hackathon" not in p["description"]
    assert not any(p["name"].startswith("Skills") for p in facts["projects"])
    assert {"Go", "Python", "Postgres", "Kafka"} <= set(facts["skills"])


def test_work_experience_header_and_employer():
    facts, _ = extract_facts(CV_TEXT)
    assert facts["companies"] == ["Stripe"]
    assert facts["positions"] == ["Software Engineer"]


def test_bullets_and_hyphens_do_not_become_companies():
    facts, _ = extract_facts(CV_TEXT)
    assert not any("rate" in c.lower() or "built" in c.lower() for c in facts["companies"])


def test_job_line_formats():
    cases = {
        "Backend Developer, Zoho (2019 - 2021)": ("Backend Developer", "Zoho"),
        "Zoho - Backend Developer - 2019-2021": ("Backend Developer", "Zoho"),
        "Data Analyst | Swiggy | Jan 2020 - Present": ("Data Analyst", "Swiggy"),
        "SDE Intern at Razorpay, Bengaluru": ("SDE Intern", "Razorpay"),
    }
    for line, (role, company) in cases.items():
        facts, _ = extract_facts(f"Maya Iyer\nExperience\n{line}\n")
        assert facts["companies"] == [company], line
        assert facts["positions"] == [role], line


def test_unknown_section_header_ends_the_section():
    text = ("Maya Iyer\nInterests\nchess\nCERTIFICATIONS\nAWS Certified Architect\n"
            "Languages\nHindi, English\n")
    facts, _ = extract_facts(text)
    assert facts["interests"] == ["chess"]


def test_achievement_with_commas_stays_whole():
    facts, _ = extract_facts(CV_TEXT)
    assert facts["achievements"] == ["Won Smart India Hackathon 2019, among 10,000 teams"]


def test_projects_group_bullets_and_find_tech():
    facts, _ = extract_facts(CV_TEXT)
    names = [p["name"] for p in facts["projects"]]
    assert names == ["Distributed rate limiter", "Spring semester course scheduler"]
    first = facts["projects"][0]
    assert "Token bucket" in first["description"]
    assert {"Go", "Redis"} <= set(first["tech"])
    assert facts["projects"][1]["tech"] == []  # "Spring semester" is not the framework


def test_name_skips_resume_title_and_contact_lines():
    facts, _ = extract_facts("Curriculum Vitae\nPriya Nair\npriya@example.com\n")
    assert facts["name"] == "Priya Nair"


def test_name_with_particle():
    facts, _ = extract_facts("Rahul de Souza\nIIT Madras\n")
    assert facts["name"] == "Rahul de Souza"


def test_city_aliases_and_college_city_is_not_home_city():
    edu = "Education\nIIT Delhi, 2020\n"
    facts, _ = extract_facts("Maya Iyer\nBangalore | maya@example.com\n" + edu)
    assert facts["city"] == "Bengaluru"
    facts, _ = extract_facts("Maya Iyer\nmaya@example.com\n" + edu)
    assert facts["city"] == ""


def test_missing_college_warns():
    facts, warnings = extract_facts("Alice\nNothing else here")
    assert facts["college"] == ""
    assert any("college" in w for w in warnings)

def test_project_achievements_are_separated():
    text = """Maya Iyer
Projects
Distributed rate limiter
- Token bucket in Go, Redis backed
- Served 100k requests/sec at peak
- Won Smart India Hackathon 2019
"""
    facts, _ = extract_facts(text)
    assert len(facts["projects"]) == 1
    p = facts["projects"][0]
    assert "Token bucket" in p["description"]
    assert "Won Smart India Hackathon 2019" in p["achievements"]
    assert "Served 100k requests/sec at peak" in p["achievements"]
    assert "Won Smart India Hackathon" not in p["description"]