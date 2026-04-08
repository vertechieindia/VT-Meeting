"""Auth endpoints — delegate to AuthService."""

from typing import Annotated

from fastapi import APIRouter, Depends

from vt_api.app.api.v1.deps import get_auth_service
from vt_api.app.schemas.user import RefreshRequest, TokenPair, UserLogin
from vt_api.app.services.auth_service import AuthService

router = APIRouter(prefix="/auth", tags=["auth"])


@router.post("/login", response_model=TokenPair)
async def login(
    body: UserLogin,
    auth: Annotated[AuthService, Depends(get_auth_service)],
) -> TokenPair:
    return await auth.login(body.email, body.password)


@router.post("/refresh", response_model=TokenPair)
async def refresh(
    body: RefreshRequest,
    auth: Annotated[AuthService, Depends(get_auth_service)],
) -> TokenPair:
    return await auth.refresh(body.refresh_token)
