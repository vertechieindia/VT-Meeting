"""Contract-to-runtime parity: OpenAPI paths must match registered API routes."""
from __future__ import annotations

from fastapi import FastAPI
from fastapi.routing import APIRoute

from vt_api.main import app


def _collect_fastapi_paths(application: FastAPI) -> set[str]:
    """Paths that appear in the OpenAPI document (exclude docs/redoc mounts)."""
    return {
        r.path
        for r in application.routes
        if isinstance(r, APIRoute) and getattr(r, "include_in_schema", True)
    }


def test_openapi_paths_match_registered_routes() -> None:
    """OpenAPI path set must match the set of registered API route paths."""
    schema = app.openapi()
    openapi_paths = set(schema.get("paths", {}).keys())
    route_paths = _collect_fastapi_paths(app)
    assert openapi_paths == route_paths, (
        f"OpenAPI paths != FastAPI routes.\n"
        f"  only in OpenAPI: {sorted(openapi_paths - route_paths)}\n"
        f"  only in routes: {sorted(route_paths - openapi_paths)}"
    )
