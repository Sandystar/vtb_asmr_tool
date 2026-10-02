from __future__ import annotations

from dataclasses import replace
from types import SimpleNamespace
from typing import Any, Callable

import pytest

from spider_vtbasmr_gui.config.fnos_config import FnosConfig, FnosConfigStore
from spider_vtbasmr_gui.integrations.netdisk.auth_capture import (
    FnosAuthCaptureService,
    _CapturedAuth,
)
from spider_vtbasmr_gui.integrations.netdisk.credential import FnosCredential, FnosCredentialStore


class FakeLocator:
    def __init__(self, page: "FakePage", selector: str) -> None:
        self._page = page
        self._selector = selector

    def count(self) -> int:
        if self._selector in {"#username", "#password", 'button[type="submit"]'}:
            return int(self._page.login_form_visible)
        if "iframe" in self._selector:
            return int(self._page.app_launched)
        return 0

    @property
    def first(self) -> "FakeLocator":
        return self

    def fill(self, value: str) -> None:
        self._page.filled_values[self._selector] = value

    def click(self, **_: object) -> None:
        if self._selector == 'button[type="submit"]':
            self._page.login_submitted = True
            self._page.login_form_visible = False
            self._page.url = "http://fnos.test/"
        elif "data-desktop-item-id" in self._selector:
            self._page.launch_app()


class FakeContext:
    def __init__(self) -> None:
        self._listeners: dict[str, Callable[[Any], None]] = {}

    def on(self, event: str, callback: Callable[[Any], None]) -> None:
        self._listeners[event] = callback

    def remove_listener(self, event: str, _: Callable[[Any], None]) -> None:
        self._listeners.pop(event, None)

    def cookies(self, _: list[str]) -> list[dict[str, str]]:
        return [{"name": "language", "value": "zh-CN"}]


class FakeResponse:
    def __init__(self, url: str, payload: dict[str, object], request: object = None) -> None:
        self.url = url
        self._payload = payload
        self.request = request

    def json(self) -> dict[str, object]:
        return self._payload


class FakePage:
    def __init__(self, *, emit_auth_request: bool, authorization_code: int) -> None:
        self.url = "about:blank"
        self._emit_auth_request = emit_auth_request
        self._authorization_code = authorization_code
        self.context = FakeContext()
        self.goto_urls: list[str] = []
        self.login_form_visible = False
        self.login_state_waited = False
        self.login_submitted = False
        self.app_launched = False
        self.filled_values: dict[str, str] = {}

    def goto(self, url: str, **_: object) -> None:
        self.goto_urls.append(url)
        self.url = url
        if not self.login_submitted:
            self.url = "http://fnos.test/login"

    def launch_app(self) -> None:
        self.app_launched = True
        if not self._emit_auth_request:
            return
        list_url = "http://fnos.test/app-baidu-netdisk/api/v1/p/rest/2.0/xpan/file?method=list&dir=%2F&page=1"
        request = SimpleNamespace(
            url=list_url,
            all_headers=lambda: {"authorization": "trim test-token", "user-agent": "test-browser"},
        )
        self.context._listeners["request"](request)
        self.context._listeners["response"](
            FakeResponse(list_url, {"errno": self._authorization_code, "list": []}, request)
        )
        self.context._listeners["response"](
            FakeResponse(
                "http://fnos.test/app-baidu-netdisk/api/v1/user/info",
                {"data": {"deviceId": "device-1", "appId": "app-1"}},
            )
        )

    def locator(self, selector: str) -> FakeLocator:
        return FakeLocator(self, selector)

    def wait_for_function(self, expression: str, **_: object) -> None:
        if "data-desktop-item-id" in expression or "document.querySelector(icon)" in expression:
            return
        if "document.querySelector('#username')" in expression:
            self.login_state_waited = True
            self.login_form_visible = True
            return
        if "location.pathname" in expression and self.login_submitted:
            return
        raise TimeoutError("login state did not change")

    def wait_for_timeout(self, _: int) -> None:
        return None

    def evaluate(self, expression: str, _: object = None) -> object:
        if "navigator.userAgent" in expression:
            return "test-browser"
        return {"data": {"deviceId": "device-1", "appId": "app-1"}}


class FakeBrowserClient:
    emit_auth_request = True
    authorization_code = 0
    last_instance: "FakeBrowserClient | None" = None

    def __init__(self) -> None:
        self.page = FakePage(
            emit_auth_request=self.emit_auth_request,
            authorization_code=self.authorization_code,
        )
        self.context = self.page.context
        self.closed = False
        self.__class__.last_instance = self

    def open_browser_session(
        self,
        *,
        is_headless: bool,
        **options: object,
    ) -> SimpleNamespace:
        assert is_headless is True
        self.options = options
        return SimpleNamespace(page=self.page, context=self.context)

    def save_storage_state(self, _: object) -> dict[str, object]:
        return {"cookies": [], "origins": [{"origin": "http://fnos.test", "localStorage": []}]}

    def close_browser_session(self, _: object) -> None:
        self.closed = True


def build_store(tmp_path) -> FnosCredentialStore:
    config_path = tmp_path / "fnos.json"
    FnosConfigStore(config_path).save(
        FnosConfig(
            credential=FnosCredential(
                base_url="http://fnos.test/",
                username="user",
                password="password",
                device_id=None,
            ),
            transfer_root_dir="/transfer",
            nas_download_dir="/nas/download",
        )
    )
    return FnosCredentialStore(config_path)


def test_capture_uses_authorization_header_when_token_cookie_is_absent(tmp_path) -> None:
    FakeBrowserClient.emit_auth_request = True
    FakeBrowserClient.authorization_code = 0
    store = build_store(tmp_path)
    service = FnosAuthCaptureService(store, browser_factory=FakeBrowserClient)  # type: ignore[arg-type]

    captured = service.capture(timeout_milliseconds=100)

    assert captured.cookie == "language=zh-CN; fnos-token=test-token"
    assert captured.device_id == "device-1"
    assert captured.appid == "app-1"
    assert store.load() == captured
    persisted_config = FnosConfigStore(store.config_path).load()
    assert persisted_config.transfer_root_dir == "/transfer"
    assert persisted_config.nas_download_dir == "/nas/download"
    assert captured.storage_state is not None
    assert store.load().storage_state == captured.storage_state
    assert FakeBrowserClient.last_instance is not None
    assert FakeBrowserClient.last_instance.closed is True
    assert FakeBrowserClient.last_instance.page.goto_urls == ["http://fnos.test/"]
    assert FakeBrowserClient.last_instance.page.app_launched is True
    assert FakeBrowserClient.last_instance.page.login_state_waited is True
    assert FakeBrowserClient.last_instance.page.login_submitted is True
    assert FakeBrowserClient.last_instance.page.filled_values == {
        "#username": "user",
        "#password": "password",
    }
    assert FakeBrowserClient.last_instance.context._listeners == {}


def test_capture_restores_saved_browser_state_and_https_setting(tmp_path) -> None:
    FakeBrowserClient.emit_auth_request = True
    FakeBrowserClient.authorization_code = 0
    store = build_store(tmp_path)
    state = {"cookies": [], "origins": [], "session_storage": {"http://fnos.test": {"device": "saved"}}}
    store.save(replace(store.load(), storage_state=state, verify_ssl=False, browser_channel="msedge"))
    service = FnosAuthCaptureService(store, browser_factory=FakeBrowserClient)
    service.capture(timeout_milliseconds=100)
    assert FakeBrowserClient.last_instance.options == {
        "storage_state": state,
        "ignore_https_errors": True,
        "channel": "msedge",
    }


def test_capture_reports_missing_api_auth_and_closes_browser(tmp_path) -> None:
    FakeBrowserClient.emit_auth_request = False
    FakeBrowserClient.authorization_code = 0
    service = FnosAuthCaptureService(
        build_store(tmp_path),
        browser_factory=FakeBrowserClient,  # type: ignore[arg-type]
    )

    with pytest.raises(RuntimeError, match="Authorization: trim"):
        service.capture(timeout_milliseconds=1)

    assert FakeBrowserClient.last_instance is not None
    assert FakeBrowserClient.last_instance.closed is True
    assert FakeBrowserClient.last_instance.context._listeners == {}


def test_capture_rejects_token_when_file_list_is_unauthorized(tmp_path) -> None:
    FakeBrowserClient.emit_auth_request = True
    FakeBrowserClient.authorization_code = 401
    store = build_store(tmp_path)
    service = FnosAuthCaptureService(store, browser_factory=FakeBrowserClient)  # type: ignore[arg-type]

    with pytest.raises(RuntimeError, match="文件列表接口"):
        service.capture(timeout_milliseconds=1)

    assert store.load().cookie is None
    assert FakeBrowserClient.last_instance is not None
    assert FakeBrowserClient.last_instance.closed is True


def test_login_state_waits_for_delayed_form_then_submits_credentials() -> None:
    page = FakePage(emit_auth_request=False, authorization_code=0)
    page.url = "http://fnos.test/login"

    FnosAuthCaptureService._ensure_fnos_login(
        page=page,
        credential=FnosCredential(username="user", password="password"),
        timeout_milliseconds=100,
    )

    assert page.login_state_waited is True
    assert page.login_submitted is True
    assert page.url == "http://fnos.test/"


def test_visible_login_waits_without_deadline_for_manual_fnos_login() -> None:
    class ManualLoginPage(FakePage):
        def __init__(self) -> None:
            super().__init__(emit_auth_request=False, authorization_code=0)
            self.url = "http://fnos.test/login"
            self.timeouts: list[int] = []

        def wait_for_function(self, expression: str, *, timeout: int, arg: object = None) -> None:
            self.timeouts.append(timeout)
            if "document.querySelector('#username')" in expression:
                self.login_form_visible = True
            else:
                self.login_form_visible = False
                self.url = "http://fnos.test/"

    page = ManualLoginPage()
    FnosAuthCaptureService._ensure_fnos_login(
        page=page,
        credential=FnosCredential(),
        timeout_milliseconds=None,
    )

    assert page.timeouts == [0, 0]
    assert page.login_submitted is False
    assert page.url == "http://fnos.test/"


def test_headless_login_rejects_missing_credentials_after_form_renders() -> None:
    page = FakePage(emit_auth_request=False, authorization_code=0)
    page.url = "http://fnos.test/login"

    with pytest.raises(RuntimeError, match="没有自动登录账号或密码"):
        FnosAuthCaptureService._ensure_fnos_login(
            page=page,
            credential=FnosCredential(),
            timeout_milliseconds=100,
        )


def test_visible_login_stops_when_user_closes_browser() -> None:
    class ClosedLoginPage:
        url = "http://fnos.test/login"

        def wait_for_function(self, _: str, **__: object) -> None:
            raise RuntimeError("Target page has been closed")

        def is_closed(self) -> bool:
            return True

    with pytest.raises(RuntimeError, match="浏览器窗口已关闭"):
        FnosAuthCaptureService._ensure_fnos_login(
            page=ClosedLoginPage(),
            credential=FnosCredential(),
            timeout_milliseconds=None,
        )


def test_visible_capture_waits_without_deadline_until_manual_login() -> None:
    captured = _CapturedAuth()

    class DelayedAuthPage:
        def __init__(self) -> None:
            self.wait_count = 0

        def is_closed(self) -> bool:
            return False

        def wait_for_timeout(self, _: int) -> None:
            self.wait_count += 1
            if self.wait_count == 3:
                captured.token = "manual-token"
                captured.authorized = True

    page = DelayedAuthPage()
    FnosAuthCaptureService._wait_for_authorized_token(
        page=page,
        captured=captured,
        timeout_milliseconds=None,
    )

    assert page.wait_count == 3


def test_visible_capture_stops_when_user_closes_browser() -> None:
    page = SimpleNamespace(is_closed=lambda: True)

    with pytest.raises(RuntimeError, match="浏览器窗口已关闭"):
        FnosAuthCaptureService._wait_for_authorized_token(
            page=page,
            captured=_CapturedAuth(),
            timeout_milliseconds=None,
        )
