"""Nile CLI runner helpers for Amazon Games integration.

Runs the external `nile` executable in an isolated, per-invocation config directory.
The config directory can be serialized into an encrypted credential blob and restored
for later calls, matching the pattern used by [`app.legendary.runner`](backend/app/legendary/runner.py:1).
"""

from __future__ import annotations

import asyncio
import io
import json
import os
import re
import shutil
import tarfile
import tempfile
from dataclasses import dataclass
from pathlib import Path
from typing import Any

from app.config import settings


@dataclass
class NileResult:
    stdout: str
    stderr: str
    returncode: int


@dataclass
class NileAuthBootstrap:
    login_url: str
    client_id: str
    code_verifier: str
    serial: str


class NileError(RuntimeError):
    """Raised when a Nile CLI operation fails."""


_JSON_OBJECT_PATTERN = re.compile(r"\{.*\}", re.DOTALL)


def _humanize_nile_error_output(output: str) -> str:
    """Convert noisy Nile output into a short user-facing message."""
    message = (output or "").strip()
    if not message:
        return "Unknown Nile error"

    lines = [line.strip() for line in message.splitlines() if line.strip()]
    if not lines:
        return "Unknown Nile error"

    for line in reversed(lines):
        if "error" in line.lower() or "failed" in line.lower():
            return line[:500]

    return lines[-1][:500]


def _format_nile_failure(op: str, res: NileResult) -> str:
    combined = "\n".join(part for part in [res.stderr.strip(), res.stdout.strip()] if part)
    return f"Nile {op} failed: {_humanize_nile_error_output(combined)}"


def _extract_json_object(output: str) -> dict[str, Any]:
    """Extract the last JSON object found in command output."""
    text = (output or "").strip()
    if not text:
        raise NileError("Nile command returned no output.")

    candidates: list[str] = []

    # Try line-based parsing first (most reliable for CLI output with logs).
    for line in reversed(text.splitlines()):
        line = line.strip()
        if line.startswith("{") and line.endswith("}"):
            candidates.append(line)

    # Fall back to a greedy object match over the full payload.
    if not candidates:
        match = _JSON_OBJECT_PATTERN.search(text)
        if match:
            candidates.append(match.group(0))

    for candidate in candidates:
        try:
            parsed = json.loads(candidate)
        except json.JSONDecodeError:
            continue
        if isinstance(parsed, dict):
            return parsed

    raise NileError("Failed to parse JSON object from Nile output.")


def _extract_json_array(output: str) -> list[dict[str, Any]]:
    """Extract a JSON array payload from command output."""
    text = (output or "").strip()
    if not text:
        return []

    # Prefer full-payload parsing first since `nile library list --json` should print raw JSON.
    try:
        parsed = json.loads(text)
        if isinstance(parsed, list):
            return [item for item in parsed if isinstance(item, dict)]
    except json.JSONDecodeError:
        pass

    for line in reversed(text.splitlines()):
        candidate = line.strip()
        if not (candidate.startswith("[") and candidate.endswith("]")):
            continue
        try:
            parsed = json.loads(candidate)
        except json.JSONDecodeError:
            continue
        if isinstance(parsed, list):
            return [item for item in parsed if isinstance(item, dict)]

    raise NileError("Failed to parse JSON array from Nile output.")


async def run_nile(
    args: list[str],
    *,
    config_root: Path,
    timeout_seconds: int = 180,
    nile_bin: str | None = None,
) -> NileResult:
    """Run Nile with an isolated config root."""
    env = os.environ.copy()
    env["NILE_CONFIG_PATH"] = str(config_root)
    resolved_nile_bin = nile_bin or settings.NILE_BIN

    config_root.mkdir(parents=True, exist_ok=True)

    proc = await asyncio.create_subprocess_exec(
        resolved_nile_bin,
        *args,
        stdout=asyncio.subprocess.PIPE,
        stderr=asyncio.subprocess.PIPE,
        env=env,
    )

    try:
        stdout_b, stderr_b = await asyncio.wait_for(
            proc.communicate(), timeout=timeout_seconds
        )
    except asyncio.TimeoutError:
        proc.kill()
        raise NileError(f"nile timed out after {timeout_seconds}s")

    return NileResult(
        stdout=stdout_b.decode("utf-8", errors="replace"),
        stderr=stderr_b.decode("utf-8", errors="replace"),
        returncode=proc.returncode or 0,
    )


def materialize_nile_blob(blob_bytes: bytes, config_root: Path) -> None:
    """Restore a tar.gz snapshot into the target Nile config directory."""
    if config_root.exists():
        shutil.rmtree(config_root)
    config_root.mkdir(parents=True, exist_ok=True)

    with tarfile.open(fileobj=io.BytesIO(blob_bytes), mode="r:gz") as archive:
        archive.extractall(path=config_root)


def capture_nile_blob(config_root: Path) -> bytes:
    """Serialize the entire Nile config directory into a tar.gz blob."""
    config_root.mkdir(parents=True, exist_ok=True)

    buffer = io.BytesIO()
    with tarfile.open(fileobj=buffer, mode="w:gz") as archive:
        for child in config_root.iterdir():
            archive.add(child, arcname=child.name)
    return buffer.getvalue()


async def nile_begin_login(*, existing_blob: bytes | None = None) -> NileAuthBootstrap:
    """Start a non-interactive Nile login flow and return the PKCE bootstrap payload."""
    with tempfile.TemporaryDirectory(prefix="nile-config-") as tmp:
        config_root = Path(tmp)
        if existing_blob:
            materialize_nile_blob(existing_blob, config_root)

        res = await run_nile(
            ["auth", "--login", "--non-interactive"],
            config_root=config_root,
            timeout_seconds=120,
        )
        if res.returncode != 0:
            raise NileError(_format_nile_failure("auth login", res))

        payload = _extract_json_object(res.stdout)

        login_url = str(
            payload.get("url")
            or payload.get("Url")
            or payload.get("login_url")
            or payload.get("LoginUrl")
            or ""
        ).strip()
        client_id = str(payload.get("client_id") or payload.get("clientId") or "").strip()
        code_verifier = str(
            payload.get("code_verifier") or payload.get("codeVerifier") or ""
        ).strip()
        serial = str(payload.get("serial") or payload.get("device_serial") or "").strip()

        if not all([login_url, client_id, code_verifier, serial]):
            raise NileError("Nile login bootstrap response was missing required fields.")

        return NileAuthBootstrap(
            login_url=login_url,
            client_id=client_id,
            code_verifier=code_verifier,
            serial=serial,
        )


async def nile_complete_login(
    *,
    code: str,
    client_id: str,
    code_verifier: str,
    serial: str,
    existing_blob: bytes | None = None,
) -> tuple[bytes, dict[str, Any]]:
    """Finish Nile device registration and return the updated credential blob + status."""
    normalized_code = (code or "").strip()
    if not normalized_code:
        raise NileError("Amazon authorization code is required.")

    with tempfile.TemporaryDirectory(prefix="nile-config-") as tmp:
        config_root = Path(tmp)
        if existing_blob:
            materialize_nile_blob(existing_blob, config_root)

        register_res = await run_nile(
            [
                "register",
                "--code",
                normalized_code,
                "--client-id",
                client_id,
                "--code-verifier",
                code_verifier,
                "--serial",
                serial,
            ],
            config_root=config_root,
            timeout_seconds=180,
        )
        if register_res.returncode != 0:
            raise NileError(_format_nile_failure("register", register_res))

        status = await nile_status_from_config(config_root=config_root)
        blob = capture_nile_blob(config_root)
        return blob, status


async def nile_status(*, creds_blob: bytes) -> dict[str, Any]:
    """Read Nile auth status using a stored credential blob."""
    with tempfile.TemporaryDirectory(prefix="nile-config-") as tmp:
        config_root = Path(tmp)
        materialize_nile_blob(creds_blob, config_root)
        return await nile_status_from_config(config_root=config_root)


async def nile_status_from_config(*, config_root: Path) -> dict[str, Any]:
    """Read Nile auth status from an already-materialized config root."""
    res = await run_nile(["auth", "--status"], config_root=config_root, timeout_seconds=60)
    if res.returncode != 0:
        raise NileError(_format_nile_failure("auth status", res))

    payload = _extract_json_object(res.stdout)
    return payload


async def nile_list_games(*, creds_blob: bytes, force_refresh: bool = True) -> list[dict[str, Any]]:
    """Sync the Amazon library (optional) and return `nile library list --json` output."""
    with tempfile.TemporaryDirectory(prefix="nile-config-") as tmp:
        config_root = Path(tmp)
        materialize_nile_blob(creds_blob, config_root)

        if force_refresh:
            sync_args = ["library", "sync"]
            sync_res = await run_nile(sync_args, config_root=config_root, timeout_seconds=300)
            if sync_res.returncode != 0:
                raise NileError(_format_nile_failure("library sync", sync_res))

        list_res = await run_nile(
            ["library", "list", "--json"],
            config_root=config_root,
            timeout_seconds=120,
        )
        if list_res.returncode != 0:
            raise NileError(_format_nile_failure("library list", list_res))

        return _extract_json_array(list_res.stdout)


async def nile_logout(*, creds_blob: bytes) -> None:
    """Log out of Nile using a stored credential blob (best effort)."""
    with tempfile.TemporaryDirectory(prefix="nile-config-") as tmp:
        config_root = Path(tmp)
        materialize_nile_blob(creds_blob, config_root)
        await run_nile(["auth", "--logout"], config_root=config_root, timeout_seconds=120)
