"""
Media resolver for cover image URL validation.

Validates portrait cover URLs via HTTP HEAD requests with concurrency control.
Falls back to landscape URL if portrait is not available.
"""
import asyncio
import logging
from dataclasses import dataclass

import httpx

logger = logging.getLogger(__name__)

# Maximum concurrent HEAD requests to avoid hammering CDNs
MAX_CONCURRENT_REQUESTS = 10


@dataclass
class ResolvedCover:
    portrait_url: str | None
    landscape_url: str | None


async def check_url_exists(client: httpx.AsyncClient, url: str) -> bool:
    """Check if a URL returns 200 via HEAD request."""
    try:
        response = await client.head(url, follow_redirects=True, timeout=10.0)
        return response.status_code == 200
    except Exception:
        return False


async def resolve_cover(
    portrait_candidate: str | None,
    portrait_fallback: str | None,
    landscape_url: str | None,
    client: httpx.AsyncClient,
    semaphore: asyncio.Semaphore,
) -> ResolvedCover:
    """
    Resolve the best available cover URLs for a single game.

    Priority:
    1. portrait_candidate (e.g. library_600x900_2x.jpg)
    2. portrait_fallback (e.g. library_600x900.jpg)
    3. None for portrait (landscape will be used as fallback in UI)

    Landscape URL is always set if provided (header.jpg is always available on Steam).
    """
    async with semaphore:
        # Try primary portrait URL
        if portrait_candidate and await check_url_exists(client, portrait_candidate):
            return ResolvedCover(
                portrait_url=portrait_candidate,
                landscape_url=landscape_url,
            )

        # Try fallback portrait URL
        if portrait_fallback and await check_url_exists(client, portrait_fallback):
            return ResolvedCover(
                portrait_url=portrait_fallback,
                landscape_url=landscape_url,
            )

        # No portrait available — UI will use landscape or placeholder
        return ResolvedCover(
            portrait_url=None,
            landscape_url=landscape_url,
        )


async def resolve_covers_batch(
    items: list[dict],
    max_concurrency: int = MAX_CONCURRENT_REQUESTS,
) -> list[ResolvedCover]:
    """
    Resolve cover URLs for a batch of games concurrently.

    Each item in `items` should be a dict with:
    - portrait_candidate: str | None
    - portrait_fallback: str | None
    - landscape_url: str | None

    Returns a list of ResolvedCover in the same order as input.
    """
    if not items:
        return []

    semaphore = asyncio.Semaphore(max_concurrency)

    async with httpx.AsyncClient(
        headers={"User-Agent": "GameLibraryHub/0.1"},
        timeout=15.0,
    ) as client:
        tasks = [
            resolve_cover(
                portrait_candidate=item.get("portrait_candidate"),
                portrait_fallback=item.get("portrait_fallback"),
                landscape_url=item.get("landscape_url"),
                client=client,
                semaphore=semaphore,
            )
            for item in items
        ]
        results = await asyncio.gather(*tasks, return_exceptions=True)

    resolved = []
    for i, result in enumerate(results):
        if isinstance(result, Exception):
            logger.warning("Cover resolution failed for item %d: %s", i, result)
            resolved.append(ResolvedCover(
                portrait_url=None,
                landscape_url=items[i].get("landscape_url"),
            ))
        else:
            resolved.append(result)

    return resolved


def build_steam_cover_items(appids: list[str]) -> list[dict]:
    """
    Build cover resolution items for a list of Steam appids.

    Uses the standard Steam CDN URL patterns.
    """
    return [
        {
            "portrait_candidate": f"https://steamcdn-a.akamaihd.net/steam/apps/{appid}/library_600x900_2x.jpg",
            "portrait_fallback": f"https://steamcdn-a.akamaihd.net/steam/apps/{appid}/library_600x900.jpg",
            "landscape_url": f"https://steamcdn-a.akamaihd.net/steam/apps/{appid}/header.jpg",
        }
        for appid in appids
    ]
