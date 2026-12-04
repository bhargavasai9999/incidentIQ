"""Qdrant-backed RAG engine across runbooks, postmortems, incidents, ADRs, and architecture docs."""

from __future__ import annotations

import hashlib
import math
import re
import uuid
from typing import Any

import structlog

logger = structlog.get_logger()

COLLECTIONS = ["runbooks", "postmortems", "incidents", "adrs", "architecture"]
VECTOR_SIZE = 384

_STOP_WORDS = {
    "the", "and", "for", "with", "that", "this", "from", "are", "was", "were",
    "into", "when", "then", "than", "also", "only", "not", "all", "can", "will",
    "have", "has", "had", "been", "being", "under", "after", "before", "over",
}


def _fallback_embed(text: str, dims: int = VECTOR_SIZE) -> list[float]:
    """Deterministic stopword-filtered unigram + bigram hash embedding for offline/fast RAG."""
    vec = [0.0] * dims
    tokens = [
        tok for tok in re.findall(r"[a-z0-9_]{2,}", text.lower())
        if tok not in _STOP_WORDS
    ]
    if not tokens:
        return vec

    features = list(tokens)
    features.extend(f"{tokens[i]}_{tokens[i + 1]}" for i in range(len(tokens) - 1))

    for idx_pos, feat in enumerate(features):
        weight = 1.4 if idx_pos >= len(tokens) else 1.0  # slightly boost domain bigrams
        digest = hashlib.sha256(feat.encode("utf-8")).digest()
        idx = int.from_bytes(digest[:4], "big") % dims
        sign = 1.0 if digest[4] % 2 == 0 else -1.0
        vec[idx] += sign * weight

    norm = math.sqrt(sum(v * v for v in vec)) or 1.0
    return [v / norm for v in vec]


class RAGEngine:
    """Manages vector ingestion and similarity search across IncidentIQ Qdrant collections."""

    def __init__(self, qdrant_url: str, client: Any = None, embedder: Any = None) -> None:
        self.qdrant_url = qdrant_url
        self.client = client
        self.embedder = embedder

        if self.client is None:
            try:
                from qdrant_client import QdrantClient

                self.client = QdrantClient(url=qdrant_url, timeout=5.0)
            except Exception as exc:
                logger.warning("qdrant_init_failed", url=qdrant_url, error=str(exc))
                self.client = None

        if self.embedder is None:
            try:
                from sentence_transformers import SentenceTransformer

                self.embedder = SentenceTransformer("all-MiniLM-L6-v2")
            except Exception as exc:
                logger.warning("sentence_transformer_unavailable_using_fallback", error=str(exc))
                self.embedder = None

        self._ensure_collections()

    def _encode(self, text: str) -> list[float]:
        if self.embedder is not None:
            vec = self.embedder.encode(text)
            return vec.tolist() if hasattr(vec, "tolist") else list(vec)
        return _fallback_embed(text)

    def _ensure_collections(self) -> None:
        if self.client is None:
            return
        try:
            from qdrant_client.models import Distance, VectorParams

            existing = {c.name for c in self.client.get_collections().collections}
            for col in COLLECTIONS:
                if col not in existing:
                    self.client.create_collection(
                        collection_name=col,
                        vectors_config=VectorParams(size=VECTOR_SIZE, distance=Distance.COSINE),
                    )
        except Exception as exc:
            logger.warning("qdrant_ensure_collections_failed", error=str(exc))

    def ingest(self, collection: str, text: str, metadata: dict[str, Any] | None = None) -> str:
        if collection not in COLLECTIONS:
            raise ValueError(f"unknown collection {collection!r}; expected one of {COLLECTIONS}")
        doc_id = str(uuid.uuid4())
        if self.client is None:
            return doc_id

        from qdrant_client.models import PointStruct

        payload = dict(metadata or {})
        payload["text"] = text
        vector = self._encode(text)
        self.client.upsert(
            collection_name=collection,
            points=[PointStruct(id=doc_id, vector=vector, payload=payload)],
        )
        return doc_id

    def search(self, collection: str, query: str, limit: int = 5) -> list[dict[str, Any]]:
        if self.client is None:
            return []
        try:
            vector = self._encode(query)
            hits = self.client.search(collection_name=collection, query_vector=vector, limit=limit)
            out: list[dict[str, Any]] = []
            for r in hits:
                payload = dict(r.payload or {})
                text = payload.pop("text", "")
                out.append({
                    "id": str(r.id),
                    "collection": collection,
                    "score": float(r.score),
                    "text": text,
                    "metadata": payload,
                })
            return out
        except Exception as exc:
            logger.warning("rag_search_failed", collection=collection, error=str(exc))
            return []

    def search_all(self, query: str, limit_per_collection: int = 3) -> list[dict[str, Any]]:
        results: list[dict[str, Any]] = []
        for col in COLLECTIONS:
            results.extend(self.search(col, query, limit=limit_per_collection))
        return sorted(results, key=lambda x: x["score"], reverse=True)

    def find_similar_incidents(self, description: str, limit: int = 5) -> list[dict[str, Any]]:
        inc_hits = self.search("incidents", description, limit=limit)
        pm_hits = self.search("postmortems", description, limit=limit)
        combined = inc_hits + pm_hits
        return sorted(combined, key=lambda x: x["score"], reverse=True)[:limit]

    def find_runbooks(self, service: str, error_type: str = "", limit: int = 3) -> list[dict[str, Any]]:
        query = f"{service} {error_type} runbook remediation".strip()
        return self.search("runbooks", query, limit=limit)
