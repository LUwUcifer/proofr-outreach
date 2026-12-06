"""Rule-based fact extraction from CV text.

Returns a dict matching ProfileFacts in api-go/internal/models/models.go.
Honest limits: section-header driven, so unusual layouts miss. The optional
LLM step (ENABLE_OLLAMA) cleans up messy CVs in a later phase.
"""
from __future__ import annotations

import re

KNOWN_SKILLS = [
    "Python", "Go", "Rust", "Java", "Kotlin", "Swift", "TypeScript", "JavaScript",
    "React", "Next.js", "Node", "Django", "Flask", "FastAPI", "Spring", "Rails",
    "Postgres", "PostgreSQL", "MySQL", "MongoDB", "Redis", "Kafka", "RabbitMQ",
    "Docker", "Kubernetes", "AWS", "GCP", "Azure", "Terraform", "Ansible",
    "TensorFlow", "PyTorch", "scikit-learn", "pandas", "NumPy", "Spark",
    "GraphQL", "gRPC", "REST", "HTML", "CSS", "Tailwind", "Git", "Linux",
]

KNOWN_CITIES = [
    "Bengaluru", "Bangalore", "Mumbai", "Delhi", "New Delhi", "Gurugram", "Gurgaon",
    "Noida", "Pune", "Hyderabad", "Chennai", "Kolkata", "Ahmedabad", "Jaipur",
    "Chandigarh", "Indore", "Kochi", "Coimbatore", "Trivandrum", "Bhubaneswar",
]

COLLEGE_KEYWORDS = [
    "university", "college", "institute", "iit", "nit", "iiit", "bits pilani",
    "vit", "srm", "manipal", "jadavpur", "iim", "iisc", "du", "dtu", "nsut",
]



DEGREE_KEYWORDS = [
    "b.tech", "btech", "b.e.", "be ", "m.tech", "mtech", "b.sc", "bsc",
    "m.sc", "msc", "bachelor", "master", "mba", "phd", "b.des", "m.des",
]

HEADERS = {
    "education": ["education", "academic", "qualification"],
    "experience": ["experience", "employment", "work history", "professional experience"],
    "projects": ["projects", "personal projects", "portfolio"],
    "skills": ["skills", "technical skills", "technologies", "tech stack"],
    "interests": ["interests", "hobbies", "outside work"],
    "achievements": ["achievements", "awards", "honours", "honors", "accomplishments"],
}


def extract_facts(text: str) -> tuple[dict, list[str]]:
    """Return (facts, warnings). Warnings explain what was skipped."""
    warnings: list[str] = []
    lines = [ln.rstrip() for ln in text.splitlines()]
    sections = _split_sections(lines)

    facts: dict = {
        "name": _name(lines, warnings),
        "college": _college(text, warnings),
        "degree": _degree(text),
        "grad_year": _grad_year(text),
        "city": _city(text),
        "skills": _skills(text),
        "companies": _companies(sections.get("experience", [])),
        "projects": _projects(sections.get("projects", [])),
        "positions": _positions(sections.get("experience", [])),
        "interests": _split_list(sections.get("interests", [])),
        "achievements": _split_list(sections.get("achievements", [])),
    }
    if not facts["name"]:
        warnings.append("could not determine name from the first lines; user must fill it")
    if not facts["college"]:
        warnings.append("no college keyword found; user must fill it")
    return facts, warnings


def _split_sections(lines: list[str]) -> dict[str, list[str]]:
    out: dict[str, list[str]] = {}
    current: str | None = None
    for ln in lines:
        stripped = ln.strip().lower().rstrip(":")
        matched = None
        if len(stripped) <= 40:
            for key, names in HEADERS.items():
                if stripped in names:
                    matched = key
                    break
        if matched:
            current = matched
            out.setdefault(current, [])
        elif current and ln.strip():
            out[current].append(ln.strip())
    return out


def _name(lines: list[str], warnings: list[str]) -> str:
    for ln in lines[:6]:
        s = ln.strip()
        if not s or "@" in s or "http" in s.lower():
            continue
        words = s.split()
        if 2 <= len(words) <= 4 and all(w[0].isupper() for w in words if w):
            return s
    warnings.append("name heuristic did not match; returning first non-empty line")
    for ln in lines:
        if ln.strip():
            return ln.strip()
    return ""


# Word-boundary match: "\bdu\b" matches "DU" / "Delhi University" but not
# "eDUcation". Without this, "education" contains "du" and every CV that has
# an Education header returns that header as the college.
_COLLEGE_RE = re.compile(
    r"\b(" + "|".join(re.escape(k) for k in COLLEGE_KEYWORDS) + r")\b",
    re.IGNORECASE,
    )


def _college(text: str, warnings: list[str]) -> str:
    if not _COLLEGE_RE.search(text):
        return ""
    for ln in text.splitlines():
        if _COLLEGE_RE.search(ln):
            return ln.strip()
    return ""


def _degree(text: str) -> str:
    low = text.lower()
    for k in DEGREE_KEYWORDS:
        idx = low.find(k)
        if idx >= 0:
            return text[idx:idx + len(k)].strip()
    return ""


def _grad_year(text: str) -> int:
    m = re.search(r"\b(19|20)\d{2}\b", text)
    if m:
        return int(m.group(0))
    return 0


def _city(text: str) -> str:
    for city in KNOWN_CITIES:
        if re.search(rf"\b{re.escape(city)}\b", text):
            return city
    return ""


def _skills(text: str) -> list[str]:
    low = text.lower()
    seen: list[str] = []
    for s in KNOWN_SKILLS:
        if s.lower() in low and s not in seen:
            seen.append(s)
    return seen


def _companies(experience: list[str]) -> list[str]:
    out: list[str] = []
    for ln in experience:
        # "Role at Company (dates)" — most common
        if m := re.search(r"\bat\s+([A-Z][\w&.\- ]{1,40})", ln):
            out.append(m.group(1).strip().rstrip(","))
            continue
        # "Role — Company — Dates" — company is the middle segment
        if m := re.search(r"[—\-–]\s*([A-Z][\w&.\- ]{1,40}?)\s*[—\-–]", ln):
            out.append(m.group(1).strip().rstrip(","))
            continue
        # "Company — Role" — company first
        if m := re.search(r"^([A-Z][\w&.\- ]{1,40})\s*[—\-–]", ln):
            out.append(m.group(1).strip().rstrip(","))
    return out


def _positions(experience: list[str]) -> list[str]:
    out: list[str] = []
    for ln in experience:
        m = re.search(r"^([A-Z][\w ]{2,40})\s+(at|—|-|–)", ln)
        if m:
            out.append(m.group(1).strip())
    return out


def _projects(projects: list[str]) -> list[dict]:
    out: list[dict] = []
    for ln in projects:
        name = ln.lstrip("-*• ").strip()
        if not name:
            continue
        out.append({"name": name[:120], "description": "", "tech": []})
    return out


def _split_list(lines: list[str]) -> list[str]:
    out: list[str] = []
    for ln in lines:
        for item in re.split(r"[,;]", ln.lstrip("-*• ")):
            s = item.strip()
            if s:
                out.append(s)
    return out