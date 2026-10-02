from __future__ import annotations

import json
from pathlib import Path
from types import SimpleNamespace
from typing import Any

import pytest

from spider_vtbasmr_gui.config import AppConfig
from spider_vtbasmr_gui.config.fnos_config import FnosConfig
from spider_vtbasmr_gui.integrations.netdisk.errors import NetdiskConnectionError, NetdiskGatewayError
from spider_vtbasmr_gui.services.resource_transfer_service import ResourceTransferService, TransferResourceItem


class StaticContextProvider:
    def __init__(self, config: AppConfig) -> None:
        self._context = SimpleNamespace(app_config=config)

    def require(self) -> Any:
        return self._context


class RecordingNetdiskClient:
    def __init__(self) -> None:
        self.created: list[str] = []
        self.transferred: list[tuple[str, str]] = []
        self.downloads: list[tuple[str, list[str]]] = []

    def create_folder(self, path: str) -> None:
        self.created.append(path)

    def transfer_share_all(self, link: str, target: str) -> None:
        self.transferred.append((link, target))

    def download_by_paths(self, target: str, paths: list[str]) -> None:
        self.downloads.append((target, paths))


def test_parse_and_transfer_resource_flow_uses_injected_client(tmp_path: Path) -> None:
    log_path = tmp_path / "crawl.json"
    log_path.write_text(
        json.dumps(
            [
                {
                    "tag_name": "Example",
                    "published_at": "2026-03-14",
                    "saved_detail_file_path": ".data/save/Example/123.json",
                    "download_links": [
                        {"link_url": "https://pan.baidu.com/s/1abc?pwd=1234"},
                        {"link_url": ""},
                    ],
                }
            ]
        ),
        encoding="utf-8",
    )
    provider = StaticContextProvider(
        AppConfig(
            fnos_config=FnosConfig(
                transfer_root_dir="/vtbasmr",
                nas_download_dir="/nas/download",
            )
        )
    )
    client = RecordingNetdiskClient()
    service = ResourceTransferService(
        provider,  # type: ignore[arg-type]
        client_factory=lambda _: client,  # type: ignore[arg-type,return-value]
    )

    parsed = service.parse_log_file(log_path)
    result = service.transfer_resources(parsed.resource_items)

    assert len(parsed.resource_items) == 1
    assert client.created == result.transferred_paths
    assert client.transferred[0][0] == "https://pan.baidu.com/s/1abc?pwd=1234"
    assert client.downloads == [("/nas/download", [result.batch_root_path])]
    assert "/Example/123/2026-03-14" in result.transferred_paths[0]


def transfer_service(client: RecordingNetdiskClient) -> ResourceTransferService:
    provider = StaticContextProvider(
        AppConfig(fnos_config=FnosConfig(transfer_root_dir="/transfer", nas_download_dir="/nas"))
    )
    return ResourceTransferService(provider, client_factory=lambda _: client)


def resource(post: str) -> TransferResourceItem:
    return TransferResourceItem("Tag", "2026-09-27", post, "https://pan.baidu.com/s/1" + post)


def test_partial_failure_keeps_successes_and_continues_other_shares() -> None:
    class PartlyFailingClient(RecordingNetdiskClient):
        def transfer_share_all(self, link: str, target: str) -> None:
            if "bad" in link:
                raise NetdiskGatewayError("expired share")
            super().transfer_share_all(link, target)

    client = PartlyFailingClient()
    result = transfer_service(client).transfer_resources([resource("first"), resource("bad"), resource("last")])
    assert len(result.transferred_paths) == 2
    assert len(result.failures) == 1
    assert result.download_submitted
    assert client.downloads[0][1] == result.transferred_paths


def test_connection_failure_stops_writes_without_replaying_current_share() -> None:
    class OfflineClient(RecordingNetdiskClient):
        def transfer_share_all(self, link: str, target: str) -> None:
            raise NetdiskConnectionError("offline")

    client = OfflineClient()
    result = transfer_service(client).transfer_resources([resource("first"), resource("last")])
    assert len(client.created) == 1
    assert len(result.failures) == 2
    assert not result.download_submitted
    assert not client.downloads


def test_failed_download_retains_transferred_paths_and_reports_failure() -> None:
    class FailedDownloadClient(RecordingNetdiskClient):
        def download_by_paths(self, target: str, paths: list[str]) -> None:
            raise NetdiskGatewayError("download failed")

    result = transfer_service(FailedDownloadClient()).transfer_resources([resource("first")])
    assert len(result.transferred_paths) == 1
    assert not result.download_submitted
    assert "download failed" in result.summary_text


def test_duplicate_resources_create_and_transfer_once() -> None:
    client = RecordingNetdiskClient()
    transfer_service(client).transfer_resources([resource("first"), resource("first")])
    assert len(client.created) == 1
    assert len(client.transferred) == 1


def test_invalid_resource_is_rejected_before_remote_writes() -> None:
    client = RecordingNetdiskClient()
    items = [resource("first"), TransferResourceItem("Tag", "2026-09-27", "bad", "https://other.test/s/1bad")]
    with pytest.raises(ValueError):
        transfer_service(client).transfer_resources(items)
    assert not client.created


def test_parser_deduplicates_and_normalizes_windows_paths(tmp_path: Path) -> None:
    log = tmp_path / "crawl.json"
    record = {
        "tag_name": "Tag",
        "published_at": "2026-09-27 12:34:56",
        "saved_detail_file_path": r"C:\data\123.json",
        "download_links": [{"link_url": "https://pan.baidu.com/s/1abc"}],
    }
    log.write_text(
        json.dumps([record, record, {**record, "download_links": [{"link_url": "https://other.test/s/1abc"}]}]),
        encoding="utf-8",
    )
    result = transfer_service(RecordingNetdiskClient()).parse_log_file(log)
    assert result.resource_items == [TransferResourceItem("Tag", "2026-09-27", "123", "https://pan.baidu.com/s/1abc")]


def test_transfer_report_persists_partial_success(tmp_path: Path) -> None:
    provider = StaticContextProvider(
        AppConfig(fnos_config=FnosConfig(transfer_root_dir="/transfer", nas_download_dir="/nas"))
    )
    client = RecordingNetdiskClient()
    service = ResourceTransferService(provider, client_factory=lambda _: client, report_directory=tmp_path / "reports")
    result = service.transfer_resources([resource("first")])
    assert result.report_file_path is not None
    payload = json.loads(Path(result.report_file_path).read_text(encoding="utf-8"))
    assert payload["transferred_paths"] == result.transferred_paths
    assert payload["download_submitted"] is True
