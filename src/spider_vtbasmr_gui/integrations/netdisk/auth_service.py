"""Authentication lifecycle, independent of UI and resource transfer logic."""

from __future__ import annotations

from collections.abc import Callable

from spider_vtbasmr_gui.config.fnos_config import FnosCredential, FnosCredentialStore
from spider_vtbasmr_gui.integrations.netdisk.auth_capture import FnosAuthCaptureService
from spider_vtbasmr_gui.integrations.netdisk.client import NetdiskClient
from spider_vtbasmr_gui.integrations.netdisk.errors import NetdiskAuthenticationError
from spider_vtbasmr_gui.integrations.netdisk.gateway import NetdiskGateway


class FnosAuthService:
    """Reuse credentials; recover expired tokens without retrying remote writes."""

    def __init__(
        self,
        store: FnosCredentialStore,
        *,
        client_factory: Callable[[FnosCredential], NetdiskClient] | None = None,
        capture: FnosAuthCaptureService | None = None,
    ) -> None:
        self._store = store
        self._client_factory = client_factory or (lambda credential: NetdiskClient(NetdiskGateway(credential)))
        self._capture = capture or FnosAuthCaptureService(store)

    def local_status(self) -> str:
        credential = self._store.load()
        if credential.has_api_access:
            return "已保存 FNOS 认证，转存时自动验证并复用。"
        if credential.storage_state:
            return "已保存浏览器登录状态，转存时自动恢复认证。"
        return "尚未认证。首次登录后会保存状态，后续转存自动复用。"

    def authenticated_client(self, *, interactive: bool = True) -> NetdiskClient:
        credential = self._store.load()
        if credential.has_api_access:
            try:
                return self._validated_client(credential)
            except NetdiskAuthenticationError:
                pass

        if credential.storage_state:
            try:
                recovered = self._capture.capture(is_headless=True, timeout_milliseconds=10000)
            except NetdiskAuthenticationError as error:
                if not interactive:
                    raise NetdiskAuthenticationError("保存的登录状态已过期，请刷新 FNOS 认证") from error
            else:
                try:
                    return self._validated_client(recovered)
                except NetdiskAuthenticationError:
                    if not interactive:
                        raise

        if not interactive:
            raise NetdiskAuthenticationError("缺少有效 FNOS 认证，请先登录并保存状态")
        return self._validated_client(self._capture.capture(is_headless=False))

    def _validated_client(self, credential: FnosCredential) -> NetdiskClient:
        client = self._client_factory(credential)
        client.check_auth()
        return client
