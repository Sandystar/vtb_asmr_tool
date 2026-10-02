"""Shared durable storage for configuration, crawl logs and saved resources."""

from __future__ import annotations

import json
import os
from pathlib import Path
from tempfile import NamedTemporaryFile
from typing import Any


def read_json(path: Path, *, expected_type: type, missing: Any = None) -> Any:
    """Read UTF-8 JSON without silently discarding damaged files."""
    if not path.exists():
        if missing is not None:
            return missing
        raise FileNotFoundError(f"文件不存在: {path}")
    try:
        payload = json.loads(path.read_text(encoding="utf-8-sig"))
    except (json.JSONDecodeError, UnicodeError) as error:
        raise ValueError(f"JSON 文件损坏，请检查或恢复备份: {path}") from error
    if not isinstance(payload, expected_type):
        raise ValueError(f"JSON 文件必须包含 {expected_type.__name__}: {path}")
    return payload


def atomic_write_text(path: Path, text: str) -> None:
    """Flush a sibling temporary file before replacing the previous version."""
    path.parent.mkdir(parents=True, exist_ok=True)
    temporary_path: Path | None = None
    try:
        with NamedTemporaryFile(
            mode="w",
            encoding="utf-8",
            dir=path.parent,
            prefix=f".{path.name}.",
            suffix=".tmp",
            delete=False,
        ) as temporary_file:
            temporary_path = Path(temporary_file.name)
            temporary_file.write(text)
            temporary_file.flush()
            os.fsync(temporary_file.fileno())
        temporary_path.replace(path)
    finally:
        if temporary_path is not None:
            temporary_path.unlink(missing_ok=True)


def atomic_write_json(path: Path, payload: object) -> None:
    """Serialize before writing so serialization failures cannot damage a file."""
    atomic_write_text(path, json.dumps(payload, ensure_ascii=False, indent=2) + "\n")
