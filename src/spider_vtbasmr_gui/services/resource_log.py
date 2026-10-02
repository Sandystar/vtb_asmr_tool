"""Parse crawl logs into validated, deduplicated transfer inputs."""

from __future__ import annotations

from dataclasses import dataclass
from datetime import date
from pathlib import Path, PureWindowsPath

from spider_vtbasmr.storage import read_json
from spider_vtbasmr_gui.integrations.netdisk.paths import parse_share_url


@dataclass(frozen=True, slots=True)
class TransferResourceItem:
    tag_name: str
    published_at: str
    detail_file_stem: str
    link_url: str


@dataclass(frozen=True, slots=True)
class ParsedResourceLogResult:
    log_file_path: str
    resource_items: list[TransferResourceItem]
    summary_text: str


def parse_resource_log(log_file_path: str | Path) -> ParsedResourceLogResult:
    path = Path(log_file_path).expanduser().resolve(strict=False)
    if not path.is_file() or path.suffix.lower() != ".json":
        raise ValueError(f"请选择有效的 JSON 日志文件: {path}")
    records = read_json(path, expected_type=list)
    items: list[TransferResourceItem] = []
    seen: set[TransferResourceItem] = set()
    skipped = 0
    for record in records:
        if not isinstance(record, dict):
            skipped += 1
            continue
        tag = str(record.get("tag_name") or "").strip()
        published = str(record.get("published_at") or "").strip()
        stem = PureWindowsPath(str(record.get("saved_detail_file_path") or "")).stem.strip()
        links = record.get("download_links")
        try:
            published = date.fromisoformat(published[:10]).isoformat()
        except ValueError:
            skipped += 1
            continue
        if not tag or not stem or not isinstance(links, list):
            skipped += 1
            continue
        for link in links:
            url = str(link.get("link_url") or "").strip() if isinstance(link, dict) else ""
            try:
                parse_share_url(url)
            except ValueError:
                skipped += 1
                continue
            item = TransferResourceItem(tag, published, stem, url)
            if item not in seen:
                seen.add(item)
                items.append(item)
    suffix = f" 已跳过 {skipped} 条无效记录或链接。" if skipped else ""
    return ParsedResourceLogResult(str(path), items, f"解析完成，共获得 {len(items)} 条可转存资源。{suffix}")
