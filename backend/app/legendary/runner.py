"""Legendary CLI runner.

Runs Legendary in an isolated, per-invocation XDG config/data directory.
This allows us to store credentials in the DB and materialize them only
for the duration of a command.

Implementation notes:
- We use subprocess to invoke the `legendary` executable.
- We rely on `legendary --json` outputs where available.
"""

from __future__ import annotations

import asyncio
import json
import os
import re
import shutil
import subprocess
import tempfile
from dataclasses import dataclass
from pathlib import Path
from typing import Any


@dataclass
class LegendaryResult:
    stdout: str
    stderr: str
    returncode: int


class LegendaryError(RuntimeError):
    pass


def _parse_code_input(code_or_json: str) -> str:
    """Accept either raw authorizationCode or JSON containing authorizationCode."""
    s = (code_or_json or "").strip()
    if not s:
        raise LegendaryError("authorizationCode is required")

    # If it looks like JSON, try to parse.
    if s.startswith("{") and s.endswith("}"):
        try:
            obj = json.loads(s)
            code = (obj.get("authorizationCode") or "").strip()
            if code:
                return code
        except Exception:
            # fall through to treat as raw code
            pass

    return s


def _humanize_legendary_error_output(output: str) -> str:
    """Convert Legendary CLI stderr/stdout (possibly with traceback) into a short user-facing message."""
    s = (output or "").strip()
    if not s:
        return "Unknown Legendary error"

    # Common known case: credential blob missing or not written to our sandbox.
    if "No saved credentials" in s:
        return (
            "No saved Epic credentials found. Click Disconnect, then Connect again to re-authenticate."
        )

    lines = [ln.rstrip("\n") for ln in s.splitlines() if ln.strip()]

    # Drop noisy traceback frames + caret markers to avoid flooding UI.
    filtered: list[str] = []
    for ln in lines:
        stripped = ln.strip()
        if stripped.startswith("Traceback (most recent call last):"):
            continue
        if stripped.startswith("File \"") and ", line" in stripped:
            continue
        if set(stripped) <= {"~", "^"}:
            continue
        # Hide absolute home paths
        stripped = re.sub(r"/home/[^\s]+", "<path>", stripped)
        filtered.append(stripped)

    if not filtered:
        return "Legendary failed (no details)"

    # Prefer the final exception line if present (e.g. ValueError: ...)
    for ln in reversed(filtered):
        if re.match(r"^[A-Za-z_][A-Za-z0-9_]*(Error|Exception):\s+.+$", ln):
            return ln

    # Otherwise use the last non-empty line.
    return filtered[-1][:500]


def _format_legendary_failure(op: str, res: LegendaryResult) -> str:
    combined = "\n".join([part for part in [res.stderr.strip(), res.stdout.strip()] if part])
    details = _humanize_legendary_error_output(combined)
    return f"Legendary {op} failed: {details}"


async def run_legendary(
    args: list[str],
    *,
    xdg_root: Path,
    timeout_seconds: int = 120,
) -> LegendaryResult:
    """Run legendary with isolated XDG dirs rooted at xdg_root.

    We also sandbox HOME to ensure Legendary does not read/write to the real
    ~/.config/legendary.
    """

    env = os.environ.copy()

    # Sandboxed HOME
    env["HOME"] = str(xdg_root)

    # Use conventional XDG locations under the sandboxed HOME
    env["XDG_CONFIG_HOME"] = str(xdg_root / ".config")
    env["XDG_DATA_HOME"] = str(xdg_root / ".local" / "share")
    env["XDG_CACHE_HOME"] = str(xdg_root / ".cache")

    # Ensure dirs exist
    for k in ("XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_CACHE_HOME"):
        Path(env[k]).mkdir(parents=True, exist_ok=True)

    proc = await asyncio.create_subprocess_exec(
        "legendary",
        *args,
        stdout=asyncio.subprocess.PIPE,
        stderr=asyncio.subprocess.PIPE,
        env=env,
    )

    try:
        stdout_b, stderr_b = await asyncio.wait_for(proc.communicate(), timeout=timeout_seconds)
    except asyncio.TimeoutError:
        proc.kill()
        raise LegendaryError(f"legendary timed out after {timeout_seconds}s")

    stdout = stdout_b.decode("utf-8", errors="replace")
    stderr = stderr_b.decode("utf-8", errors="replace")

    return LegendaryResult(stdout=stdout, stderr=stderr, returncode=proc.returncode or 0)


def materialize_legendary_blob(blob_bytes: bytes, xdg_root: Path) -> None:
    """Write a tar.gz archive blob into xdg_root (extract)."""
    import tarfile
    import io

    xdg_root.mkdir(parents=True, exist_ok=True)
    bio = io.BytesIO(blob_bytes)
    with tarfile.open(fileobj=bio, mode="r:gz") as tf:
        tf.extractall(path=xdg_root)


def capture_legendary_blob(xdg_root: Path) -> bytes:
    """Create tar.gz archive of xdg_root for storage."""
    import tarfile
    import io

    bio = io.BytesIO()
    with tarfile.open(fileobj=bio, mode="w:gz") as tf:
        # Store only the directory structure under xdg_root
        for child in xdg_root.iterdir():
            tf.add(child, arcname=child.name)
    return bio.getvalue()


async def epic_auth_with_code(*, code_or_json: str, existing_blob: bytes | None) -> tuple[bytes, dict[str, Any]]:
    """Authenticate via legendary auth --code and return updated credential blob + status JSON."""

    code = _parse_code_input(code_or_json)

    with tempfile.TemporaryDirectory(prefix="legendary-xdg-") as tmp:
        xdg_root = Path(tmp)

        if existing_blob:
            materialize_legendary_blob(existing_blob, xdg_root)

        # Auth (non-interactive)
        res = await run_legendary(["auth", "--disable-webview", "--code", code], xdg_root=xdg_root)
        if res.returncode != 0:
            raise LegendaryError(_format_legendary_failure("auth", res))

        # Status JSON for account name
        st = await run_legendary(["status", "--json"], xdg_root=xdg_root)
        if st.returncode != 0:
            raise LegendaryError(_format_legendary_failure("status", st))

        try:
            status_obj = json.loads(st.stdout.strip() or "{}")
        except Exception as e:
            raise LegendaryError(f"Failed to parse legendary status JSON: {e}")

        blob = capture_legendary_blob(xdg_root)
        return blob, status_obj


async def epic_list_games(*, creds_blob: bytes) -> list[dict[str, Any]]:
    """Return list of games from legendary list --json."""

    with tempfile.TemporaryDirectory(prefix="legendary-xdg-") as tmp:
        xdg_root = Path(tmp)
        materialize_legendary_blob(creds_blob, xdg_root)

        res = await run_legendary(["list", "--json"], xdg_root=xdg_root, timeout_seconds=300)
        if res.returncode != 0:
            raise LegendaryError(_format_legendary_failure("list", res))

        try:
            data = json.loads(res.stdout)
            if isinstance(data, list):
                return data
            # Some variants might wrap
            if isinstance(data, dict) and "games" in data and isinstance(data["games"], list):
                return data["games"]
            raise LegendaryError("Unexpected legendary list JSON shape")
        except json.JSONDecodeError as e:
            raise LegendaryError(f"Failed to parse legendary list JSON: {e}")


async def epic_logout(*, creds_blob: bytes) -> None:
    """Logout (best effort)."""

    with tempfile.TemporaryDirectory(prefix="legendary-xdg-") as tmp:
        xdg_root = Path(tmp)
        materialize_legendary_blob(creds_blob, xdg_root)
        # Legendary supports `auth --delete`
        await run_legendary(["auth", "--delete"], xdg_root=xdg_root)


def ensure_clean_dir(path: Path) -> None:
    if path.exists():
        shutil.rmtree(path)
    path.mkdir(parents=True, exist_ok=True)
