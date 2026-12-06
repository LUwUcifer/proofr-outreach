"""FastAPI ML service: /parse, /embed, /health."""
from contextlib import asynccontextmanager

from fastapi import FastAPI, File, HTTPException, UploadFile
from pydantic import BaseModel
from pydantic_settings import BaseSettings, SettingsConfigDict

from app.embed import embed
from app.extract import extract_text
from app.facts import extract_facts

MAX_UPLOAD = 5 * 1024 * 1024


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


@app.post("/parse", response_model=ParseResponse)
async def parse(file: UploadFile = File(...)) -> ParseResponse:
    data = await file.read()
    if len(data) > MAX_UPLOAD:
        raise HTTPException(status_code=413, detail="file too large (max 5 MB)")
    if not data:
        raise HTTPException(status_code=400, detail="empty file")
    try:
        text = extract_text(file.filename or "", data)
    except ValueError as e:
        raise HTTPException(status_code=415, detail=str(e))
    except Exception as e:  # malformed PDF/DOCX
        raise HTTPException(status_code=422, detail=f"could not read file: {e}")
    if not text:
        raise HTTPException(status_code=422, detail="no text extracted; scanned PDF?")
    facts, warnings = extract_facts(text)
    return ParseResponse(facts=facts, warnings=warnings, raw_text_chars=len(text))


@app.post("/embed", response_model=EmbedResponse)
async def embed_endpoint(req: EmbedRequest) -> EmbedResponse:
    vec, backend = embed(req.text)
    return EmbedResponse(embedding=vec, dim=len(vec), backend=backend)