import os
from pathlib import Path

from fastapi import FastAPI, HTTPException
from pydantic import BaseModel, Field
from sentence_transformers import SentenceTransformer


MODEL_ID = "BAAI/bge-small-zh-v1.5"
MODEL_DIRECTORY = Path(os.environ.get(
    "FORGEDATA_EMBEDDING_MODEL_DIR", ".local/models-download/bge-small-zh-v1.5"
)).resolve(strict=True)
encoder = SentenceTransformer(str(MODEL_DIRECTORY), local_files_only=True, device="cpu")
app = FastAPI()


class EmbeddingRequest(BaseModel):
    model: str
    input: list[str] = Field(min_length=1)


@app.post("/v1/embeddings")
def embeddings(request: EmbeddingRequest):
    if request.model != MODEL_ID:
        raise HTTPException(status_code=400, detail="向量模型名称与本机模型不一致")
    vectors = encoder.encode(request.input, normalize_embeddings=True).tolist()
    return {
        "object": "list",
        "model": MODEL_ID,
        "data": [
            {"object": "embedding", "index": index, "embedding": vector}
            for index, vector in enumerate(vectors)
        ],
    }
