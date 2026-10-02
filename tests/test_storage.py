from pathlib import Path

import pytest

from spider_vtbasmr.manager.archive_manager import ArchiveManager
from spider_vtbasmr.manager.log_manager import LogManager, LogRecord
from spider_vtbasmr.storage import atomic_write_json, read_json


def test_invalid_json_log_is_preserved_instead_of_overwritten(tmp_path: Path) -> None:
    log_path = tmp_path / "crawl.json"
    log_path.write_text("[corrupted", encoding="utf-8")
    manager = LogManager(log_file_name="crawl", log_dir_path=tmp_path, config_manager=object())
    with pytest.raises(ValueError, match="JSON"):
        manager.append(LogRecord("Tag", "2026-09-27", "123.json", []))
    assert log_path.read_text(encoding="utf-8") == "[corrupted"


def test_serialization_failure_leaves_previous_file_intact(tmp_path: Path) -> None:
    path = tmp_path / "config.json"
    atomic_write_json(path, {"old": True})
    with pytest.raises(TypeError):
        atomic_write_json(path, {"bad": object()})
    assert read_json(path, expected_type=dict) == {"old": True}
    assert not list(tmp_path.glob("*.tmp"))


def test_failed_archive_commit_restores_memory_and_file(tmp_path: Path, monkeypatch: pytest.MonkeyPatch) -> None:
    path = tmp_path / "archive.txt"
    path.write_text("123\n", encoding="utf-8")
    archive = ArchiveManager(path)

    def fail(*_: object) -> None:
        raise OSError("disk full")

    monkeypatch.setattr("spider_vtbasmr.manager.archive_manager.atomic_write_text", fail)
    with pytest.raises(OSError, match="disk full"):
        archive.add_to_archive("456")
    assert archive.archive_item_ids == ["123"]
    assert not archive.is_in_archive("456")
    assert path.read_text(encoding="utf-8") == "123\n"
