"""FastAPI ML service: /parse, /embed, /health."""
import logging
from contextlib import asynccontextmanager
from typing import Annotated

from fastapi import FastAPI, File, HTTPException, UploadFile
from pydantic import BaseModel
from pydantic_settings import BaseSettings, SettingsConfigDict

from app.embed import embed
from app.extract import UnsupportedFileType, extract_text
from app.facts import extract_facts

MAX_UPLOAD = 5 * 1024 * 1024

log = logging.getLogger("proofr-ml")


class Settings(BaseSettings):
    model_config = SettingsConfigDict(env_prefix="", extra="ignore")
    enable_ollama: bool = False
    ollama_url: str = "http://localhost:11434"


class Health(BaseModel):
    status: str
    checks: dict[str, str] = {}


class ParseResponse(BaseModel):
    facts: dict
    warnings: list[str]
    raw_text_chars: int


class EmbedRequest(BaseModel):
    text: str


class EmbedResponse(BaseModel):
    embedding: list[float]
    dim: int
    backend: str


@asynccontextmanager
async def lifespan(app: FastAPI):
    app.state.settings = Settings()
    yield


app = FastAPI(title="proofr-ml", version="0.2.0", lifespan=lifespan)


@app.get("/health", response_model=Health)
async def health() -> Health:
    return Health(status="ok", checks={})


@app.get("/")
async def root() -> dict[str, str]:
    return {"service": "proofr-ml", "version": "0.2.0"}


# `def`, not `async def`: PDF parsing is CPU-bound, and FastAPI runs sync
# endpoints in a threadpool, so a slow parse cannot block /health.
@app.post("/parse", response_model=ParseResponse)
def parse(file: Annotated[UploadFile, File()]) -> ParseResponse:
    data = file.file.read(MAX_UPLOAD + 1)  # never buffer more than the cap
    if len(data) > MAX_UPLOAD:
        raise HTTPException(status_code=413, detail="file too large (max 5 MB)")
    if not data:
        raise HTTPException(status_code=400, detail="empty file")
    try:
        text = extract_text(file.filename or "", data)
    except UnsupportedFileType as e:
        raise HTTPException(status_code=415, detail=str(e)) from e
    except Exception as e:  # malformed or encrypted PDF/DOCX
        log.warning("could not read %r: %s", file.filename, e)
        raise HTTPException(
            status_code=422, detail="could not read file (corrupt or password-protected?)"
        ) from e
    if not text:
        raise HTTPException(status_code=422, detail="no text extracted; scanned PDF?")
    facts, warnings = extract_facts(text)
    return ParseResponse(facts=facts, warnings=warnings, raw_text_chars=len(text))


@app.post("/embed", response_model=EmbedResponse)
def embed_endpoint(req: EmbedRequest) -> EmbedResponse:
    vec, backend = embed(req.text)
    return EmbedResponse(embedding=vec, dim=len(vec), backend=backend)

# After the existing imports:
from app.draft import RewriteError, rewrite


# Add to the models section:
class DraftRequest(BaseModel):
    template: str
    subject: str
    hooks: list[dict] = []
    profile: dict = {}
    founder: dict = {}
    startup: dict = {}


class DraftResponse(BaseModel):
    body: str
    model: str


# Add to the endpoints section:
@app.post("/draft", response_model=DraftResponse)
async def draft_endpoint(req: DraftRequest) -> DraftResponse:
    if not req.template.strip():
        raise HTTPException(status_code=400, detail="template is required")
    try:
        out = await rewrite(
            req.template, req.subject, req.hooks,
            req.profile, req.founder, req.startup,
        )
    except RewriteError as e:
        raise HTTPException(status_code=503, detail=str(e)) from e
    return DraftResponse(**out)