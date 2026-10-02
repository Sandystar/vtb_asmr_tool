from __future__ import annotations

from dataclasses import asdict, dataclass, field, fields, replace
from pathlib import Path
from typing import Mapping
from urllib.parse import urlsplit

from spider_vtbasmr.storage import atomic_write_json, read_json


@dataclass(frozen=True, slots=True)
class FnosCredential:
    base_url: str | None = None
    username: str | None = None
    password: str | None = field(default=None, repr=False)
    cookie: str | None = field(default=None, repr=False)
    verify_ssl: bool = True
    language: str = "zh-CN"
    appid: str = "116623829"
    product: str = "netdisk"
    device_id: str | None = None
    storage_state: dict[str, object] | None = field(default=None, repr=False, compare=False)
    browser_channel: str | None = None
    use_system_proxy: bool = True

    def __post_init__(self) -> None:
        for name in ("base_url", "username", "password", "cookie", "device_id", "browser_channel"):
            value = getattr(self, name)
            if value is not None and not isinstance(value, str):
                raise ValueError(f"FNOS 配置 {name} 必须是字符串")
        if not isinstance(self.verify_ssl, bool):
            raise ValueError("FNOS 配置 verify_ssl 必须是布尔值")
        if not isinstance(self.use_system_proxy, bool):
            raise ValueError("FNOS 配置 use_system_proxy 必须是布尔值")
        if self.base_url:
            parsed = urlsplit(self.base_url)
            if parsed.scheme not in {"http", "https"} or not parsed.hostname or parsed.username or parsed.password:
                raise ValueError("FNOS 地址必须是有效的 HTTP/HTTPS 地址")
        if self.storage_state is not None and not isinstance(self.storage_state, dict):
            raise ValueError("FNOS storage_state 必须是 JSON object")

    @property
    def has_api_access(self) -> bool:
        return all(isinstance(value, str) and value.strip() for value in (self.base_url, self.cookie, self.device_id))

    @classmethod
    def from_mapping(cls, payload: Mapping[str, object]) -> "FnosCredential":
        field_names = {field.name for field in fields(cls)}
        values = {key: value for key, value in payload.items() if key in field_names}
        return cls(**values)

    def require_api_access(self) -> None:
        missing = [
            label
            for label, value in [
                ("base_url", self.base_url),
                ("cookie", self.cookie),
                ("device_id", self.device_id),
            ]
            if not value
        ]
        if missing:
            raise ValueError(f"FNOS 认证配置缺少字段: {', '.join(missing)}")

    def to_dict(self) -> dict[str, object]:
        return asdict(self)


@dataclass(frozen=True, slots=True)
class FnosConfig:
    credential: FnosCredential = FnosCredential()
    transfer_root_dir: str | None = None
    nas_download_dir: str | None = None

    @classmethod
    def from_mapping(cls, payload: Mapping[str, object]) -> "FnosConfig":
        return cls(
            credential=FnosCredential.from_mapping(payload),
            transfer_root_dir=cls._text(payload.get("trans_share_dir")),
            nas_download_dir=cls._text(payload.get("download_dir")),
        )

    def has_transfer_settings(self) -> bool:
        return bool(self.transfer_root_dir and self.nas_download_dir)

    def to_dict(self) -> dict[str, object]:
        return {
            **self.credential.to_dict(),
            "trans_share_dir": self.transfer_root_dir,
            "download_dir": self.nas_download_dir,
        }

    @staticmethod
    def _text(value: object) -> str | None:
        if value is None:
            return None
        text = str(value).strip()
        return text or None


class FnosConfigStore:
    def __init__(self, config_path: Path) -> None:
        self._config_path = config_path.expanduser().resolve(strict=False)

    @property
    def config_path(self) -> Path:
        return self._config_path

    def load(self) -> FnosConfig:
        return FnosConfig.from_mapping(self._load_payload())

    def save(self, config: FnosConfig) -> None:
        payload = self._load_payload()
        payload.update(config.to_dict())
        self._atomic_write(payload)

    def update_visible_fields(
        self,
        *,
        base_url: str | None,
        username: str | None,
        password: str | None,
        transfer_root_dir: str | None,
        nas_download_dir: str | None,
    ) -> FnosConfig:
        current = self.load()
        identity_changed = (current.credential.base_url or "").rstrip("/") != (self._text(base_url) or "").rstrip(
            "/"
        ) or current.credential.username != self._text(username)
        updated = replace(
            current,
            credential=replace(
                current.credential,
                base_url=self._text(base_url),
                username=self._text(username),
                password=self._text(password),
                cookie=None if identity_changed else current.credential.cookie,
                device_id=None if identity_changed else current.credential.device_id,
                storage_state=None if identity_changed else current.credential.storage_state,
            ),
            transfer_root_dir=self._text(transfer_root_dir),
            nas_download_dir=self._text(nas_download_dir),
        )
        self.save(updated)
        return updated

    def _load_payload(self) -> dict[str, object]:
        return read_json(self._config_path, expected_type=dict, missing={})

    def _atomic_write(self, payload: Mapping[str, object]) -> None:
        atomic_write_json(self._config_path, dict(payload))

    @staticmethod
    def _text(value: object) -> str | None:
        return FnosConfig._text(value)


class FnosCredentialStore:
    def __init__(self, config_path: Path) -> None:
        self._config_store = FnosConfigStore(config_path)

    @property
    def config_path(self) -> Path:
        return self._config_store.config_path

    def load(self) -> FnosCredential:
        return self._config_store.load().credential

    def save(self, credential: FnosCredential) -> None:
        current = self._config_store.load()
        self._config_store.save(replace(current, credential=credential))

    def update_visible_fields(
        self,
        *,
        base_url: str | None,
        username: str | None,
        password: str | None,
    ) -> FnosCredential:
        current = self._config_store.load()
        updated = self._config_store.update_visible_fields(
            base_url=base_url,
            username=username,
            password=password,
            transfer_root_dir=current.transfer_root_dir,
            nas_download_dir=current.nas_download_dir,
        )
        return updated.credential
