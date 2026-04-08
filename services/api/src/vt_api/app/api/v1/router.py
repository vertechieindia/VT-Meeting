"""Aggregate v1 API routes (health probes live at ``/health`` on the app root)."""

from fastapi import APIRouter

from vt_api.app.api.v1.routes import auth, media, users

api_v1_router = APIRouter()
api_v1_router.include_router(users.router)
api_v1_router.include_router(auth.router)
api_v1_router.include_router(media.router)
