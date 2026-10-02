from __future__ import annotations

from collections.abc import Callable
from dataclasses import dataclass, replace
from time import monotonic
from typing import Any
from urllib.parse import parse_qs, urlparse

from spider_vtbasmr.browser.playwright_browser_client import PlaywrightBrowserClient
from spider_vtbasmr_gui.config.fnos_config import FnosCredential, FnosCredentialStore
from spider_vtbasmr_gui.integrations.netdisk.errors import NetdiskAuthenticationError


@dataclass(slots=True)
class _CapturedAuth:
    cookie_header: str = ""
    token: str = ""
    device_id: str = ""
    appid: str = ""
    authorized: bool = False


class FnosAuthCaptureService:
    _APP_FRAME_SELECTOR = 'iframe[src*="/app-baidu-netdisk"]'
    _APP_ICON_SELECTOR = '[data-desktop-item-id]:has(img[alt="百度网盘"])'

    def __init__(
        self,
        credential_store: FnosCredentialStore,
        *,
        browser_factory: type[PlaywrightBrowserClient] = PlaywrightBrowserClient,
    ) -> None:
        self._credential_store = credential_store
        self._browser_factory = browser_factory

    def capture(self, *, is_headless: bool = True, timeout_milliseconds: int = 60000) -> FnosCredential:
        credential = self._credential_store.load()
        if not credential.base_url:
            raise ValueError("FNOS 配置缺少 base_url")

        browser_client = self._browser_factory()
        session = browser_client.open_browser_session(
            is_headless=is_headless,
            storage_state=credential.storage_state,
            ignore_https_errors=not credential.verify_ssl,
            channel=credential.browser_channel,
        )
        page = session.page
        base_url = self._origin(credential.base_url)
        captured = _CapturedAuth(
            device_id=str(credential.device_id or "").strip(),
            appid=credential.appid,
        )

        def handle_request(request: Any) -> None:
            if not self._is_authorized_api_url(request.url, base_url):
                return
            try:
                headers = {key.lower(): value for key, value in request.all_headers().items()}
            except Exception:
                return

            request_cookie = headers.get("cookie", "")
            context_cookie = self._context_cookie_header(session.context, request.url)
            cookie_header = self._merge_cookie_headers(context_cookie, request_cookie)
            token = self._authorization_token(headers.get("authorization", "")) or self._cookie_value(
                cookie_header, "fnos-token"
            )
            if token:
                captured.token = token
                captured.cookie_header = self._with_cookie_value(
                    cookie_header,
                    "fnos-token",
                    token,
                )
            query = parse_qs(urlparse(request.url).query)
            if query.get("device_id", [""])[0]:
                captured.device_id = query["device_id"][0].strip()
            if query.get("appid", [""])[0]:
                captured.appid = query["appid"][0].strip()

        def handle_response(response: Any) -> None:
            is_authorization_response = self._is_authorized_api_url(response.url, base_url)
            is_user_info_response = self._is_user_info_url(response.url, base_url)
            if not is_authorization_response and not is_user_info_response:
                return
            try:
                payload = response.json()
            except Exception:
                return

            if is_authorization_response:
                handle_request(response.request)
                raw_code = payload.get("errno", payload.get("code")) if isinstance(payload, dict) else None
                try:
                    captured.authorized = int(raw_code) == 0
                except (TypeError, ValueError):
                    captured.authorized = False
            if not is_user_info_response:
                return

            device_id = self._nested_value(payload, "deviceId")
            appid = self._nested_value(payload, "appId")
            if device_id:
                captured.device_id = str(device_id).strip()
            if appid:
                captured.appid = str(appid).strip()

        # The desktop hosts the app in an iframe; OAuth may also open another page.
        session.context.on("request", handle_request)
        session.context.on("response", handle_response)
        try:

            def complete_fnos_login() -> None:
                self._open_netdisk_from_desktop(
                    page=page,
                    credential=credential,
                    base_url=base_url,
                    timeout_milliseconds=(timeout_milliseconds if is_headless else None),
                    navigation_timeout=timeout_milliseconds,
                )

            complete_fnos_login()
            self._wait_for_authorized_token(
                page=page,
                captured=captured,
                timeout_milliseconds=(timeout_milliseconds if is_headless else None),
                on_login=complete_fnos_login,
            )

            if not captured.cookie_header:
                context_cookie = self._context_cookie_header(session.context, base_url)
                captured.cookie_header = self._with_cookie_value(
                    context_cookie,
                    "fnos-token",
                    captured.token,
                )
            if not captured.device_id:
                user_info = self._request_json(
                    page,
                    "/app-baidu-netdisk/api/v1/user/info",
                    captured.token,
                )
                device_id = self._nested_value(user_info, "deviceId")
                appid = self._nested_value(user_info, "appId")
                if device_id:
                    captured.device_id = str(device_id).strip()
                if appid:
                    captured.appid = str(appid).strip()
            if not captured.device_id:
                raise RuntimeError("已捕获 FNOS Token，但未捕获到 device_id")

            language = self._cookie_value(captured.cookie_header, "language") or credential.language
            result = replace(
                credential,
                base_url=base_url,
                cookie=captured.cookie_header,
                language=language,
                appid=captured.appid or credential.appid,
                device_id=captured.device_id,
                storage_state=browser_client.save_storage_state(session),
            )
            self._credential_store.save(result)
            return result
        finally:
            try:
                session.context.remove_listener("request", handle_request)
                session.context.remove_listener("response", handle_response)
            finally:
                browser_client.close_browser_session(session)

    @classmethod
    def _open_netdisk_from_desktop(
        cls,
        *,
        page: Any,
        credential: FnosCredential,
        base_url: str,
        timeout_milliseconds: int | None,
        navigation_timeout: int,
    ) -> None:
        page.goto(f"{base_url}/", wait_until="domcontentloaded", timeout=navigation_timeout)
        # fnOS is a SPA: DOMContentLoaded may precede the redirect to /login.
        cls._wait_for_login_state(
            page=page,
            expression=r"""() => location.pathname.replace(/\/+$/, '') === '/login' ||
                document.querySelector('[data-desktop-item-id]') !== null ||
                document.querySelector('iframe[src*="/app-baidu-netdisk"]') !== null""",
            timeout_milliseconds=timeout_milliseconds,
            timeout_message="飞牛桌面未完成加载",
        )
        cls._ensure_fnos_login(
            page=page,
            credential=credential,
            timeout_milliseconds=timeout_milliseconds,
        )
        cls._wait_for_login_state(
            page=page,
            expression="""([icon, frame]) => document.querySelector(icon) !== null ||
                document.querySelector(frame) !== null""",
            argument=[cls._APP_ICON_SELECTOR, cls._APP_FRAME_SELECTOR],
            timeout_milliseconds=timeout_milliseconds,
            timeout_message="未找到飞牛桌面的百度网盘图标；请将百度网盘添加到桌面，或在打开的桌面中手动启动它",
        )
        # Some desktop versions restore the last open app automatically.
        if not page.locator(cls._APP_FRAME_SELECTOR).count():
            page.locator(cls._APP_ICON_SELECTOR).first.click(
                timeout=timeout_milliseconds if timeout_milliseconds is not None else 0,
            )

    @classmethod
    def _ensure_fnos_login(
        cls,
        *,
        page: Any,
        credential: FnosCredential,
        timeout_milliseconds: int | None,
    ) -> None:
        cls._wait_for_login_state(
            page=page,
            expression=r"""
                () => location.pathname.replace(/\/+$/, '') !== '/login' || (
                    document.querySelector('#username') !== null &&
                    document.querySelector('#password') !== null
                )
            """,
            timeout_milliseconds=timeout_milliseconds,
            timeout_message="FNOS 登录页未完成加载",
        )
        if not cls._is_login_url(page.url):
            return

        username = page.locator("#username")
        password = page.locator("#password")
        if not username.count() or not password.count():
            raise RuntimeError("FNOS 登录页状态异常：未找到登录表单")

        if credential.username and credential.password:
            username.fill(credential.username)
            password.fill(credential.password)
            page.locator('button[type="submit"]').click(
                timeout=(timeout_milliseconds if timeout_milliseconds is not None else 0)
            )
        elif timeout_milliseconds is not None:
            raise NetdiskAuthenticationError("FNOS 尚未登录，且配置中没有自动登录账号或密码")

        cls._wait_for_login_state(
            page=page,
            expression=r"() => location.pathname.replace(/\/+$/, '') !== '/login'",
            timeout_milliseconds=timeout_milliseconds,
            timeout_message="FNOS 登录未完成",
        )

    @staticmethod
    def _wait_for_login_state(
        *,
        page: Any,
        expression: str,
        timeout_milliseconds: int | None,
        timeout_message: str,
        argument: Any = None,
    ) -> None:
        try:
            page.wait_for_function(
                expression,
                arg=argument,
                timeout=(timeout_milliseconds if timeout_milliseconds is not None else 0),
            )
        except Exception as error:
            is_closed = getattr(page, "is_closed", None)
            if timeout_milliseconds is None or (callable(is_closed) and is_closed()):
                raise RuntimeError("浏览器窗口已关闭，FNOS 登录未完成") from error
            raise NetdiskAuthenticationError(f"{timeout_message}；请检查 FNOS 地址或登录配置") from error

    @staticmethod
    def _is_login_url(url: str) -> bool:
        return urlparse(url).path.rstrip("/") == "/login"

    @staticmethod
    def _wait_for_authorized_token(
        *,
        page: Any,
        captured: _CapturedAuth,
        timeout_milliseconds: int | None,
        on_login: Callable[[], None] | None = None,
    ) -> None:
        deadline = monotonic() + max(timeout_milliseconds, 1) / 1000 if timeout_milliseconds is not None else None
        while deadline is None or monotonic() < deadline:
            if captured.token and captured.authorized:
                return
            is_closed = getattr(page, "is_closed", None)
            if callable(is_closed) and is_closed():
                raise RuntimeError("浏览器窗口已关闭，FNOS 百度网盘认证未完成")
            if on_login is not None and FnosAuthCaptureService._is_login_url(page.url):
                on_login()
            try:
                page.wait_for_timeout(200)
            except Exception as error:
                if deadline is None:
                    raise RuntimeError("浏览器窗口已关闭，FNOS 百度网盘认证未完成") from error
                raise
        if captured.token:
            raise NetdiskAuthenticationError(
                "已观察到 FNOS Token，但百度网盘文件列表接口未确认授权成功；请在打开的窗口中完成百度网盘登录后重试"
            )
        raise NetdiskAuthenticationError(
            "未观察到携带 Authorization: trim ... 或 fnos-token Cookie 的百度网盘文件列表请求；"
            "请在打开的窗口中完成百度网盘登录后重试"
        )

    @staticmethod
    def _request_json(page: Any, request_path: str, token: str) -> Any | None:
        try:
            return page.evaluate(
                """
                async ({requestPath, token}) => {
                    const controller = new AbortController();
                    const timeoutId = window.setTimeout(() => controller.abort(), 5000);
                    try {
                        const response = await fetch(requestPath, {
                            credentials: 'include',
                            headers: {Authorization: `trim ${token}`},
                            signal: controller.signal,
                        });
                        return await response.json();
                    } catch (_) {
                        return null;
                    } finally {
                        window.clearTimeout(timeoutId);
                    }
                }
                """,
                {"requestPath": request_path, "token": token},
            )
        except Exception:
            return None

    @classmethod
    def _is_netdisk_api_url(cls, url: str, base_url: str) -> bool:
        parsed = urlparse(url)
        target = urlparse(base_url)
        return (
            parsed.scheme == target.scheme
            and parsed.netloc == target.netloc
            and parsed.path.startswith("/app-baidu-netdisk/api/v1/")
        )

    @classmethod
    def _is_authorized_api_url(cls, url: str, base_url: str) -> bool:
        if not cls._is_netdisk_api_url(url, base_url):
            return False
        parsed = urlparse(url)
        if parsed.path != "/app-baidu-netdisk/api/v1/p/rest/2.0/xpan/file":
            return False
        return parse_qs(parsed.query).get("method", [""])[0] == "list"

    @classmethod
    def _is_user_info_url(cls, url: str, base_url: str) -> bool:
        return cls._is_netdisk_api_url(url, base_url) and urlparse(url).path.endswith("/user/info")

    @staticmethod
    def _authorization_token(authorization: str) -> str | None:
        scheme, separator, value = authorization.strip().partition(" ")
        if separator and scheme.lower() == "trim" and value.strip():
            return value.strip()
        return None

    @staticmethod
    def _context_cookie_header(context: Any, base_url: str) -> str:
        try:
            cookies = context.cookies([base_url])
        except Exception:
            return ""
        return "; ".join(f"{item.get('name')}={item.get('value')}" for item in cookies if item.get("name"))

    @staticmethod
    def _merge_cookie_headers(*cookie_headers: str) -> str:
        merged: dict[str, str] = {}
        for cookie_header in cookie_headers:
            for part in cookie_header.split(";"):
                name, separator, value = part.strip().partition("=")
                if separator and name.strip():
                    merged[name.strip()] = value.strip()
        return "; ".join(f"{name}={value}" for name, value in merged.items())

    @classmethod
    def _with_cookie_value(
        cls,
        cookie_header: str,
        name: str,
        value: str,
    ) -> str:
        return cls._merge_cookie_headers(cookie_header, f"{name}={value}")

    @staticmethod
    def _origin(url: str) -> str:
        parsed = urlparse(url)
        return f"{parsed.scheme}://{parsed.netloc}" if parsed.scheme and parsed.netloc else ""

    @staticmethod
    def _cookie_value(cookie_header: str, key: str) -> str | None:
        for part in cookie_header.split(";"):
            name, separator, value = part.strip().partition("=")
            if separator and name == key:
                return value.strip()
        return None

    @classmethod
    def _nested_value(cls, payload: Any, key: str) -> Any | None:
        if isinstance(payload, dict):
            if key in payload:
                return payload[key]
            for value in payload.values():
                if (result := cls._nested_value(value, key)) is not None:
                    return result
        if isinstance(payload, list):
            for value in payload:
                if (result := cls._nested_value(value, key)) is not None:
                    return result
        return None
