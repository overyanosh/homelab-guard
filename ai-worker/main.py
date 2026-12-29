import logging
import os
from typing import Optional
import yaml
from fastapi import FastAPI, HTTPException
from fastapi.responses import JSONResponse
import openai
from pydantic import BaseModel
from openai import OpenAI

app = FastAPI(title="Homelab Guard AI Worker")
logger = logging.getLogger("homelab-guard-ai-worker")


@app.middleware("http")
async def json_errors(request, call_next):
    """Never return FastAPI's HTML 500 page: the console expects JSON."""
    try:
        return await call_next(request)
    except Exception as exc:  # pragma: no cover - defensive boundary
        logger.exception("unhandled AI worker error")
        return JSONResponse(status_code=502, content={"detail": {"error": "internal_error"}})


def provider_failure(exc: Exception) -> HTTPException:
    status = getattr(exc, "status_code", 0) or 0
    provider = ""
    try:
        response = getattr(exc, "response", None)
        if response is not None:
            provider = response.text[:4000]
    except Exception:
        provider = ""
    if not provider:
        provider = str(exc)
    logger.error("AI provider error status=%s body=%s", status, provider)
    return HTTPException(
        status_code=502,
        detail={
            "error": "provider_error",
            "provider_status": status,
            "provider_response": provider,
        },
    )

DEFAULT_BASE_URL = os.getenv("AI_BASE_URL", "http://host.docker.internal:11434/v1")
DEFAULT_API_KEY = os.getenv("AI_API_KEY", "sk-local")
DEFAULT_MODEL = os.getenv("AI_MODEL", "qwen2.5-coder:14b")


def make_client(base_url: Optional[str], api_key: Optional[str]) -> OpenAI:
    return OpenAI(
        base_url=(base_url or DEFAULT_BASE_URL).rstrip("/"),
        api_key=api_key or DEFAULT_API_KEY or "sk-local",
        timeout=120,
    )


def resolve_model(model: Optional[str]) -> str:
    return (model or DEFAULT_MODEL).strip()


@app.get("/health")
def health():
    return {
        "status": "ok",
        "model": DEFAULT_MODEL,
        "base_url": DEFAULT_BASE_URL,
    }

SYSTEM_PROMPT = """Tu es l'agent d'exploitation de Homelab Guard.
Génère uniquement du YAML docker-compose valide et sécurisé (no-new-privileges, réseaux isolés).
Intègre systématiquement les labels guard.* pertinents :
- guard.enable=true
- guard.group=<groupe>
- guard.update.mode=notify|auto
- guard.test.strategy=healthcheck|http|tcp
- guard.test.endpoint=<url_ou_port_si_applicable>
- guard.ai.context=<description_courte>
Ne renvoie aucun texte hors du bloc YAML."""


class AIEndpointRequest(BaseModel):
    base_url: Optional[str] = None
    api_key: Optional[str] = None
    model: Optional[str] = None


class ComposeRequest(AIEndpointRequest):
    prompt: str
    group: str = "default"
    auto_update: bool = False


class RegressionDiagnosisRequest(AIEndpointRequest):
    service_name: str
    ai_context: str
    container_logs: str


class ChatRequest(AIEndpointRequest):
    messages: list[dict]
    tools: Optional[list[dict]] = None


@app.post("/ai/generate-compose")
def generate_compose(req: ComposeRequest):
    user_msg = (
        f"Besoin: {req.prompt}\n"
        f"Groupe: {req.group}\n"
        f"Mode de mise à jour souhaité: {'auto' if req.auto_update else 'notify'}"
    )
    try:
        resp = make_client(req.base_url, req.api_key).chat.completions.create(
            model=resolve_model(req.model),
            temperature=0.1,
            messages=[
                {"role": "system", "content": SYSTEM_PROMPT},
                {"role": "user", "content": user_msg},
            ],
        )
    except openai.APIError as exc:
        raise provider_failure(exc) from None
    raw = resp.choices[0].message.content.strip()
    clean_yaml = raw.removeprefix("```yaml").removeprefix("```").removesuffix("```").strip()

    try:
        yaml.safe_load(clean_yaml)
    except yaml.YAMLError as exc:
        raise HTTPException(status_code=422, detail=f"Invalid YAML generated: {exc}")

    return {"compose_yaml": clean_yaml}


@app.post("/ai/chat")
def chat(req: ChatRequest):
    kwargs = {
        "model": resolve_model(req.model),
        "temperature": 0.1,
        "messages": req.messages,
    }
    if req.tools:
        kwargs["tools"] = req.tools
        kwargs["tool_choice"] = "auto"
    try:
        resp = make_client(req.base_url, req.api_key).chat.completions.create(**kwargs)
    except openai.APIError as exc:
        raise provider_failure(exc) from None
    message = resp.choices[0].message
    return {"message": message.model_dump(exclude_none=True)}


@app.post("/ai/diagnose-regression")
def diagnose_regression(req: RegressionDiagnosisRequest):
    try:
        resp = make_client(req.base_url, req.api_key).chat.completions.create(
            model=resolve_model(req.model),
            temperature=0.2,
            messages=[
                {
                    "role": "system",
                    "content": "Analyse l'échec de démarrage d'un conteneur sandbox après mise à jour. Identifie la cause racine et propose un correctif précis.",
                },
                {
                    "role": "user",
                    "content": f"Service: {req.service_name}\nContexte: {req.ai_context}\nLogs:\n{req.container_logs[-4000:]}",
                },
            ],
        )
    except openai.APIError as exc:
        raise provider_failure(exc) from None
    return {"analysis": resp.choices[0].message.content}
