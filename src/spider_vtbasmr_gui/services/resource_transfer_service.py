from __future__ import annotations

from dataclasses import asdict, dataclass, field, replace
from datetime import datetime
from pathlib import Path
from typing import Callable
from uuid import uuid4

from spider_vtbasmr.storage import atomic_write_json
from spider_vtbasmr_gui.integrations.netdisk import (
    FnosAuthCaptureService,
    NetdiskClient,
)
from spider_vtbasmr_gui.integrations.netdisk.auth_service import FnosAuthService
from spider_vtbasmr_gui.integrations.netdisk.errors import (
    NetdiskAuthenticationError,
    NetdiskConnectionError,
    NetdiskGatewayError,
)
from spider_vtbasmr_gui.integrations.netdisk.paths import normalize_netdisk_path, parse_share_url
from spider_vtbasmr_gui.services.resource_log import (
    ParsedResourceLogResult,
    TransferResourceItem,
    parse_resource_log,
)
from spider_vtbasmr_gui.services.runtime_context import RuntimeContext, RuntimeContextProvider


@dataclass(frozen=True, slots=True)
class FailedTransfer:
    item: TransferResourceItem
    message: str


@dataclass(frozen=True, slots=True)
class ResourceTransferResult:
    batch_root_path: str
    download_target_path: str
    transferred_paths: list[str]
    summary_text: str
    failures: list[FailedTransfer] = field(default_factory=list)
    download_submitted: bool = True
    report_file_path: str | None = None


class ResourceTransferService:
    def __init__(
        self,
        context_provider: RuntimeContextProvider,
        *,
        client_factory: Callable[[RuntimeContext], NetdiskClient] | None = None,
        capture_factory: Callable[[RuntimeContext], FnosAuthCaptureService] | None = None,
        report_directory: Path | None = None,
    ) -> None:
        self._context_provider = context_provider
        self._client_factory = client_factory or self._build_client
        self._capture_factory = capture_factory or self._build_capture
        self._report_directory = report_directory

    def default_log_directory(self) -> Path:
        return self._context_provider.require().spider_config.get_log_dir_path()

    def capture_fnos_auth(self) -> str:
        context = self._context_provider.require()
        FnosAuthService(context.credential_store, capture=self._capture_factory(context)).authenticated_client()
        return "FNOS 认证有效，后续转存会自动验证并复用。"

    def auth_status(self) -> str:
        return FnosAuthService(self._context_provider.require().credential_store).local_status()

    def parse_log_file(self, log_file_path: str | Path) -> ParsedResourceLogResult:
        return parse_resource_log(log_file_path)

    def transfer_resources(self, items: list[TransferResourceItem]) -> ResourceTransferResult:
        if not items:
            raise ValueError("没有可转存资源")
        context = self._context_provider.require()
        fnos_config = context.app_config.fnos_config
        if fnos_config is None or not fnos_config.has_transfer_settings():
            raise ValueError("请先配置网盘转存目录和 NAS 下载目录")
        timestamp = datetime.now().strftime("%Y-%m-%d %H-%M-%S") + "-" + uuid4().hex[:8]
        parent = self._netdisk_path(fnos_config.transfer_root_dir or "/")
        batch_root = self._join_path(parent, timestamp)
        transferred: list[str] = []
        failures: list[FailedTransfer] = []
        created: set[str] = set()
        unique_items = list(dict.fromkeys(items))
        targets: list[str] = []
        for item in unique_items:
            parse_share_url(item.link_url)
            targets.append(
                self._join_path(
                    batch_root,
                    self._safe_segment(item.tag_name),
                    self._safe_segment(item.detail_file_stem),
                    self._safe_segment(item.published_at),
                )
            )
        client = self._client_factory(context)
        for index, (item, target) in enumerate(zip(unique_items, targets, strict=True)):
            try:
                if target not in created:
                    client.create_folder(target)
                    created.add(target)
                client.transfer_share_all(item.link_url, target)
            except (NetdiskAuthenticationError, NetdiskConnectionError) as error:
                failures.append(FailedTransfer(item, str(error)))
                failures.extend(FailedTransfer(pending, "任务中断，尚未处理") for pending in unique_items[index + 1 :])
                break
            except NetdiskGatewayError as error:
                failures.append(FailedTransfer(item, str(error)))
                continue
            transferred.append(target)
        submitted = False
        download_error = ""
        if transferred:
            try:
                client.download_by_paths(
                    fnos_config.nas_download_dir or "",
                    list(dict.fromkeys(transferred)) if failures else [batch_root],
                )
                submitted = True
            except NetdiskGatewayError as error:
                download_error = f" NAS 下载未提交：{error}。"
        detail = ""
        if failures:
            detail = "\n" + "\n".join(
                f"{failed.item.tag_name}/{failed.item.detail_file_stem}：{failed.message}" for failed in failures
            )
        result = ResourceTransferResult(
            batch_root_path=batch_root,
            download_target_path=fnos_config.nas_download_dir or "",
            transferred_paths=transferred,
            summary_text=(
                f"已转存 {len(transferred)} 条资源，失败或未处理 {len(failures)} 条。"
                f"{'已提交 NAS 下载。' if submitted else '未提交 NAS 下载。'}"
                f" 网盘目录：{batch_root}{download_error}{detail}"
            ),
            failures=failures,
            download_submitted=submitted,
        )
        if self._report_directory is not None:
            report_path = self._report_directory / f"{timestamp}.json"
            result = replace(result, report_file_path=str(report_path))
            try:
                atomic_write_json(report_path, asdict(result))
            except OSError:
                result = replace(
                    result,
                    report_file_path=None,
                    summary_text=result.summary_text + "\n转存结果报告保存失败，请检查本地磁盘。",
                )
        return result

    def _build_client(self, context: RuntimeContext) -> NetdiskClient:
        return FnosAuthService(context.credential_store, capture=self._capture_factory(context)).authenticated_client()

    @staticmethod
    def _build_capture(context: RuntimeContext) -> FnosAuthCaptureService:
        return FnosAuthCaptureService(context.credential_store)

    @staticmethod
    def _netdisk_path(path: str) -> str:
        return normalize_netdisk_path(path)

    @staticmethod
    def _safe_segment(value: str) -> str:
        segment = value.strip().replace("/", "_").replace("\\", "_")
        if not segment or segment in {".", ".."}:
            raise ValueError("资源目录名不能为空或包含 .、..")
        return segment

    @classmethod
    def _join_path(cls, *parts: str) -> str:
        return cls._netdisk_path("/".join(parts))
