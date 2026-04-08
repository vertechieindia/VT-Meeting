"""Normalize client IP for stable rate-limit keys (IPv4/IPv6)."""

from __future__ import annotations

import ipaddress


def normalize_client_ip(host: str | None) -> str:
    """Return canonical IP string, or lowercased non-IP host for unknown shapes."""
    if not host:
        return "unknown"
    h = host.strip()
    if not h:
        return "unknown"
    try:
        return str(ipaddress.ip_address(h))
    except ValueError:
        return h.lower()
