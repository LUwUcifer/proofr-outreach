"""Rule-based fact extraction from CV text.

Returns a dict matching ProfileFacts in api-go/internal/models/models.go.

Honest limits: section-header driven, so unusual layouts miss. Everything
here is a first draft for the user to correct on the facts form; the
warnings list says what was guessed or skipped. The optional LLM step
(ENABLE_OLLAMA) cleans up messy CVs in a later phase.
"""
from __future__ import annotations

import re

# ---------------------------------------------------------------- vocabulary

# Matched case-insensitively with word boundaries.
_SAFE_CI = [
    "Python", "Java", "JavaScript", "TypeScript", "Kotlin", "Django", "Flask",
    "FastAPI", "Postgres", "MySQL", "MongoDB", "Redis", "Kafka", "RabbitMQ",
    "Docker", "Kubernetes", "Terraform", "Ansible", "TensorFlow", "PyTorch",
    "scikit-learn", "pandas", "NumPy", "GraphQL", "gRPC", "HTML", "CSS",
    "Tailwind", "Linux", "AWS", "GCP", "Azure",
]
# Matched case-sensitively (the lowercase word is common English).
_SAFE_CS = ["React", "Next.js", "Node", "Git"]
# Also English words. Counted only inside a skills section, or on a line that
# also names an unambiguous skill ("using Go and Kafka" yes, "Spring 2020" no).
_AMBIGUOUS_CS = ["Go", "Rust", "Swift", "Spring", "Spark", "Rails", "REST"]
_ALIASES_CI = {
    "postgresql": "Postgres", "golang": "Go", "node.js": "Node", "nodejs": "Node",
    "reactjs": "React", "react.js": "React", "nextjs": "Next.js", "k8s": "Kubernetes",
}

KNOWN_CITIES = [
    "Bengaluru", "Bangalore", "Mumbai", "Delhi", "Gurugram", "Gurgaon", "Noida",
    "Pune", "Hyderabad", "Chennai", "Kolkata", "Ahmedabad", "Jaipur", "Chandigarh",
    "Indore", "Kochi", "Coimbatore", "Trivandrum", "Bhubaneswar",
]
CITY_ALIASES = {"Bangalore": "Bengaluru", "Gurgaon": "Gurugram"}

COLLEGE_KEYWORDS = [
    "university", "college", "institute", "iit", "nit", "iiit", "bits pilani",
    "vit", "srm", "manipal", "jadavpur", "iim", "iisc", "du", "dtu", "nsut",
]

# Achievement signals inside project descriptions. A bullet is treated as an
# achievement if it contains an outcome word or a metric unit. Descriptions
# stay as "what it does"; achievements as "what happened".
_ACHIEVEMENT_WORDS = [
    "won", "winner", "award", "awarded", "achieved", "achievement",
    "scaled", "grew", "growth", "reached", "served", "shipped to",
    "reduced", "improved", "increased", "launched", "published",
    "top", "ranked", "selected", "finalist", "runner-up",
]

_METRIC_RE = re.compile(
    r"\b\d[\d,.]*\s*(?:k|K|M|B|%|x|users?|downloads?|stars?|subscribers?"
    r"|customers?|teams?|requests?|qps|rps|ms|MB|GB)\b"
)


def _is_achievement(text: str) -> bool:
    low = text.lower()
    if any(w in low for w in _ACHIEVEMENT_WORDS):
        return True
    return bool(_METRIC_RE.search(text))

HEADERS = {
    "education": ["education", "academic", "academics", "qualification", "qualifications",
                  "academic background", "education and qualifications"],
    "experience": ["experience", "work experience", "professional experience", "employment",
                   "employment history", "work history", "internships", "internship experience",
                   "relevant experience"],
    "projects": ["projects", "personal projects", "academic projects", "technical projects",
                 "key projects", "side projects", "portfolio"],
    "skills": ["skills", "technical skills", "technologies", "tech stack", "core competencies",
               "skills and tools", "tools and technologies", "technical skills and tools"],
    "interests": ["interests", "hobbies", "hobbies and interests", "interests and hobbies",
                  "outside work"],
    "achievements": ["achievements", "awards", "honours", "honors", "accomplishments",
                     "awards and achievements", "achievements and awards"],
    # Recognised only so they END the previous section instead of leaking into it.
    "other": ["summary", "objective", "profile", "about", "certifications", "publications",
              "languages", "references", "extracurricular", "extracurriculars",
              "extracurricular activities", "volunteering", "volunteer experience",
              "leadership", "courses", "coursework", "positions of responsibility"],
}

ROLE_WORDS = re.compile(
    r"\b(engineer|developer|intern|internship|manager|analyst|designer|scientist|lead|"
    r"consultant|founder|co-founder|head|associate|architect|sde|researcher|trainee|"
    r"officer|director|executive|programmer|administrator|specialist)\b",
    re.IGNORECASE,
)

# ------------------------------------------------------------------ compiled

_ALL = _SAFE_CI + _SAFE_CS + _AMBIGUOUS_CS


def _pat(form: str, ignore_case: bool) -> re.Pattern[str]:
    return re.compile(
        r"(?<![A-Za-z0-9+#])" + re.escape(form) + r"(?![A-Za-z+#])",
        re.IGNORECASE if ignore_case else 0,
        )


_UNAMBIGUOUS = (
        [(_pat(s, True), s) for s in _SAFE_CI]
        + [(_pat(s, False), s) for s in _SAFE_CS]
        + [(_pat(a, True), c) for a, c in _ALIASES_CI.items()]
)
_AMBIGUOUS = [(_pat(s, False), s) for s in _AMBIGUOUS_CS]
_SKILL_WORDS = {s.lower() for s in _ALL}

_HEADER_KEY = {name: key for key, names in HEADERS.items() for name in names}
_INLINE_HEADER = re.compile(r"^([A-Za-z &/]{3,40}):\s*(\S.*)$")
_BULLET = re.compile(r"^[-*\u2022\u2013\u25aa\u2023\u00b7]\s+")
_ALLCAPS = re.compile(r"[A-Z][A-Z &/]{2,39}")

_COLLEGE_RE = re.compile(
    r"\b(" + "|".join(re.escape(k) for k in COLLEGE_KEYWORDS) + r")\b", re.IGNORECASE
)
_SEGMENT_SPLIT = re.compile(r"\s*[,;|(]\s*|\s+[\u2013\u2014-]\s+")
_YEAR = re.compile(r"\b(19[89]\d|20[0-3]\d)\b")

_DEGREE_RE = re.compile(
    r"(?<![A-Za-z])("
    r"B\.?\s?Tech|M\.?\s?Tech|B\.?E\.?|M\.?E\.?|B\.?\s?Sc|M\.?\s?Sc|B\.?\s?Des|M\.?\s?Des|"
    r"BCA|MCA|MBA|Ph\.?D|"
    r"Bachelor(?:'s)?(?: of [A-Za-z]+(?: [A-Za-z]+)?)?|"
    r"Master(?:'s)?(?: of [A-Za-z]+(?: [A-Za-z]+)?)?"
    r")(?![A-Za-z])"
)

_MONTH = r"(?:Jan|Feb|Mar|Apr|May|Jun|Jul|Aug|Sep|Sept|Oct|Nov|Dec)[a-z]*\.?"
_DATE_RE = re.compile(
    rf"\(?\b(?:{_MONTH},?\s+)?(?:19|20)\d{{2}}\b\)?|\(?\b(?:Present|Current|Ongoing|Now)\b\)?",
    re.IGNORECASE,
)
_JOB_SPLIT = re.compile(r"\s+(?:at|@)\s+|\s+[\u2013\u2014-]\s+|\s*\|\s*|,\s*")

_STOP_NAMES = {"resume", "curriculum vitae", "cv", "profile", "bio data", "biodata"}
_NAME_PARTICLES = {"de", "van", "von", "bin", "al", "da", "di", "la", "le", "du"}


# ------------------------------------------------------------------- helpers

def _norm(s: str) -> str:
    return re.sub(r"\s+", " ", s.strip().lower().rstrip(":").replace("&", "and")).strip()


def _header_key(line: str) -> str | None:
    n = _norm(line)
    return _HEADER_KEY.get(n) if len(n) <= 40 else None


def _unique(items: list[str]) -> list[str]:
    seen: set[str] = set()
    out = []
    for it in items:
        if it not in seen:
            seen.add(it)
            out.append(it)
    return out


def _strip_bullet(line: str) -> str:
    return _BULLET.sub("", line.strip()).strip()


# ------------------------------------------------------------------ sections

def _split_sections(lines: list[str]) -> dict[str, list[str]]:
    out: dict[str, list[str]] = {}
    current: str | None = None
    for raw in lines:
        ln = raw.strip()
        if not ln:
            continue
        key = _header_key(ln)
        if key:
            current = key
            out.setdefault(key, [])
            continue
        m = _INLINE_HEADER.match(ln)  # "Skills: Go, Python" on one line
        if m and (k := _HEADER_KEY.get(_norm(m.group(1)))):
            current = k
            out.setdefault(k, []).append(m.group(2).strip())
            continue
        if _ALLCAPS.fullmatch(ln) and ln.lower() not in _SKILL_WORDS:
            current = "other"  # unknown ALL-CAPS header ends the section
            continue
        if current:
            out.setdefault(current, []).append(ln)
    return out


# -------------------------------------------------------------------- fields

def _name(lines: list[str], warnings: list[str]) -> str:
    candidates = []
    for ln in lines[:8]:
        s = ln.strip()
        if not s or "@" in s or "http" in s.lower() or re.search(r"\d", s):
            continue
        if _norm(s) in _STOP_NAMES or _header_key(s):
            continue
        words = s.split()
        if len(words) > 4:
            continue
        candidates.append((s, words))
    for s, words in candidates:
        if len(words) >= 2 and all(w[0].isupper() or w.lower() in _NAME_PARTICLES for w in words):
            return s
    if candidates:
        warnings.append("name heuristic did not match; using the first plausible line")
        return candidates[0][0]
    return ""


def _clean_institution(seg: str) -> str:
    seg = re.sub(r"\s*\b(19|20)\d{2}\b.*$", "", seg)
    return seg.strip(" .:-")


def _college(edu: list[str], lines: list[str], warnings: list[str]) -> str:
    """Institution name only: not the degree or year that share its line."""
    pool = edu
    if not pool:
        pool = [ln.strip() for ln in lines if ln.strip() and not _BULLET.match(ln.strip())]
        if pool:
            warnings.append("no Education section found; college is a guess")
    for ln in pool:
        for seg in _SEGMENT_SPLIT.split(ln):
            if _COLLEGE_RE.search(seg):
                return _clean_institution(seg)
    return ""


def _degree(edu: list[str]) -> str:
    for ln in edu:
        if m := _DEGREE_RE.search(ln):
            return m.group(0).strip()
    return ""


def _grad_year(edu: list[str], warnings: list[str]) -> int:
    """Latest year in the Education section (the end of '2016 - 2020')."""
    years = [int(y) for ln in edu for y in _YEAR.findall(ln)]
    if years:
        return max(years)
    warnings.append("could not determine graduation year; add it if you want it used")
    return 0


def _city(lines: list[str], edu: list[str]) -> str:
    def canon(c: str) -> str:
        return CITY_ALIASES.get(c, c)

    # 1. the contact block: first lines of the CV, minus anything in Education
    edu_set = set(edu)
    top = [ln for ln in lines if ln.strip() and ln.strip() not in edu_set][:6]
    head = "\n".join(top)
    hits = [
        (m.start(), canon(c))
        for c in KNOWN_CITIES
        for m in re.finditer(rf"\b{re.escape(c)}\b", head)
    ]
    if hits:
        return min(hits)[1]
    # 2. otherwise the most frequent city outside the Education section
    body = "\n".join(ln for ln in lines if ln.strip() not in edu_set)
    counts: dict[str, int] = {}
    first: dict[str, int] = {}
    for c in KNOWN_CITIES:
        for m in re.finditer(rf"\b{re.escape(c)}\b", body):
            k = canon(c)
            counts[k] = counts.get(k, 0) + 1
            first[k] = min(first.get(k, m.start()), m.start())
    if not counts:
        return ""
    return max(counts, key=lambda k: (counts[k], -first[k]))


def _find_skills(lines: list[str], skill_lines: list[str]) -> list[str]:
    in_skills = set(skill_lines)
    found: set[str] = set()
    for raw in lines:
        ln = raw.strip()
        if not ln:
            continue
        sure = {canon for pat, canon in _UNAMBIGUOUS if pat.search(ln)}
        found |= sure
        inline = _INLINE_HEADER.match(ln)
        skills_line = ln in in_skills or bool(
            inline and _HEADER_KEY.get(_norm(inline.group(1))) == "skills"
        )
        if sure or skills_line:
            found |= {canon for pat, canon in _AMBIGUOUS if pat.search(ln)}
    return [s for s in _ALL if s in found]


def _parse_job(line: str) -> tuple[str, str] | None:
    """(role, company) from a job header line; None for bullets and prose."""
    s = line.strip()
    if _BULLET.match(s) or len(s) > 100:
        return None
    parts = [
        p.strip(" ,;:|.")
        for p in _JOB_SPLIT.split(_DATE_RE.sub(" ", s))
        if p and re.search(r"\w", p)
    ]
    if len(parts) < 2:
        return None
    role = next((p for p in parts if ROLE_WORDS.search(p)), None)
    if role is None:
        return None
    company = next(
        (p for p in parts if p != role and p[0].isupper() and not ROLE_WORDS.search(p)), None
    )
    return (role, company) if company else None


def _looks_like_project_title(text: str) -> bool:
    if not text:
        return False
    # Wrapped descriptions often start with a lowercase letter or punctuation
    if text[0].islower():
        return False
    # Semi-colons indicate a compound description, not a title
    if ";" in text:
        return False
    # A line that's mostly a date is a description (e.g., "Sep 2026 – Present")
    if _DATE_RE.search(text) and len(text) < 40:
        return False
    # Wrapped sentences often end with these
    if text.endswith((",", ";", "-", "and", "or", "the", "a", "an")):
        return False
    # Real titles are rarely > 100 chars without a separator like | or –
    if len(text) > 100 and "|" not in text and "–" not in text:
        return False
    return True


def _projects(lines: list[str]) -> list[dict]:
    """A title line starts a project; everything else appends to its description.

    PDFs often lose bullet characters and wrap long lines, resulting in dates
    and lowercase sentences starting new lines. `_looks_like_project_title`
    filters those out so they become description text rather than fake projects.
    """
    if not lines:
        return []

    blocks: list[tuple[str, list[str]]] = []

    for ln in lines:
        text = _strip_bullet(ln)
        if not text:
            continue

        is_bullet = bool(_BULLET.match(ln))

        # If it's a bullet, or it doesn't look like a title, append to previous.
        if (is_bullet or not _looks_like_project_title(text)) and blocks:
            blocks[-1][1].append(text)
        else:
            blocks.append((text.rstrip(":"), []))

    out = []
    for name, desc in blocks:
        block_lines = [name, *desc]
        achievements = [d for d in desc if _is_achievement(d)][:5]
        # Description is everything that isn't an achievement
        description = " ".join(d for d in desc if d not in achievements)[:500]
        out.append({
            "name": name[:120],
            "description": description,
            "tech": _find_skills(block_lines, []),
            "achievements": achievements,
        })
    return out

def _interests(lines: list[str]) -> list[str]:
    out: list[str] = []
    for ln in lines:
        for item in re.split(r"[,;]", _strip_bullet(ln)):
            if item.strip():
                out.append(item.strip())
    return _unique(out)


def _achievements(lines: list[str]) -> list[str]:
    """One per line. Never split on commas: 'among 10,000 teams' is one fact."""
    return _unique([t for ln in lines if (t := _strip_bullet(ln))])


# -------------------------------------------------------------------- public

def extract_facts(text: str) -> tuple[dict, list[str]]:
    """Return (facts, warnings). Warnings explain what was guessed or skipped."""
    warnings: list[str] = []
    lines = [ln.rstrip() for ln in text.splitlines()]
    sections = _split_sections(lines)
    edu = sections.get("education", [])
    exp = sections.get("experience", [])

    jobs = [j for ln in exp if (j := _parse_job(ln))]
    if exp and not jobs:
        warnings.append("experience section found but no employers recognised; add them manually")

    facts: dict = {
        "name": _name(lines, warnings),
        "college": _college(edu, lines, warnings),
        "degree": _degree(edu),
        "grad_year": _grad_year(edu, warnings),
        "city": _city(lines, edu),
        "skills": _find_skills(lines, sections.get("skills", [])),
        "companies": _unique([c for _, c in jobs]),
        "projects": _projects(sections.get("projects", [])),
        "positions": _unique([r for r, _ in jobs]),
        "interests": _interests(sections.get("interests", [])),
        "achievements": _achievements(sections.get("achievements", [])),
    }
    if not facts["name"]:
        warnings.append("could not determine name from the first lines; user must fill it")
    if not facts["college"]:
        warnings.append("no college keyword found; user must fill it")
    return facts, warnings