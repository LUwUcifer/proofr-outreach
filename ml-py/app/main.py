"""FastAPI entrypoint: /health for now, /parse and /embed next."""
from contextlib import asynccontextmanager

from fastapi import FastAPI
from pydantic import BaseModel
from pydantic_settings import BaseSettings, SettingsConfigDict


class Settings(BaseSettings):
    """Read ML_* env vars. Extra keys ignored so the container is forgiving."""

    model_config = SettingsConfigDict(env_prefix="", extra="ignore")

    ml_addr: str = "0.0.0.0"
    ml_port: int = 8000
    enable_ollama: bool = False
    ollama_url: str = "http://localhost:11434"


class Health(BaseModel):
    status: str
    checks: dict[str, str] = {}


@asynccontextmanager
async def lifespan(app: FastAPI):
    # Model load (bge-small / MiniLM) goes here once the embedder lands.
    app.state.settings = Settings()
    yield


app = FastAPI(title="proofr-ml", version="0.1.0", lifespan=lifespan)


@app.get("/health", response_model=Health)
async def health() -> Health:
    """Liveness + (future) model-load check. The Go API polls this."""
    return Health(status="ok", checks={})


@app.get("/")
async def root() -> dict[str, str]:
    return {"service": "proofr-ml", "version": "0.1.0"}