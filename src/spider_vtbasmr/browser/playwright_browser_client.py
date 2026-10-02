from __future__ import annotations

import json
import os
import sys
from dataclasses import dataclass
from pathlib import Path
from typing import Any

from playwright.sync_api import Browser, BrowserContext, Page, Playwright, sync_playwright
from playwright.sync_api import Error as PlaywrightError

from spider_vtbasmr.manager.config_manager import ConfigManager


@dataclass(slots=True)
class BrowserSession:
    playwright: Playwright
    playwright_driver: Any
    browser: Browser | None
    context: BrowserContext
    page: Page


class PlaywrightBrowserClient:
    def __init__(self, *, config_manager: ConfigManager | None = None) -> None:
        self._config_manager = config_manager

    def open_browser_session(
        self,
        *,
        is_headless: bool = False,
        storage_state: dict[str, Any] | None = None,
        ignore_https_errors: bool = False,
        channel: str | None = None,
    ) -> BrowserSession:
        self._configure_frozen_browser_path()
        playwright_driver = sync_playwright()
        playwright = playwright_driver.start()

        browser = None
        try:
            if channel:
                browser = playwright.chromium.launch(headless=is_headless, channel=channel)
            else:
                browser = self._launch_browser(playwright=playwright, is_headless=is_headless)
            restored_state = dict(storage_state) if storage_state is not None else None
            session_storage = restored_state.pop("session_storage", {}) if restored_state else {}
            context = browser.new_context(storage_state=restored_state, ignore_https_errors=ignore_https_errors)
            if session_storage:
                context.add_init_script(
                    "const savedSessionStorage = " + json.dumps(session_storage, ensure_ascii=True) + ";"
                    "for (const [key, value] of Object.entries(savedSessionStorage[location.origin] || {})) {"
                    "sessionStorage.setItem(key, value); }"
                )
            page = self._create_controlled_page(context)
        except Exception:
            try:
                if browser is not None:
                    browser.close()
            finally:
                playwright.stop()
            raise

        return BrowserSession(
            playwright=playwright,
            playwright_driver=playwright_driver,
            browser=browser,
            context=context,
            page=page,
        )

    def open_logged_in_browser_session(
        self,
        *,
        storage_state: dict[str, object],
        is_headless: bool = False,
    ) -> BrowserSession:
        if not storage_state:
            raise ValueError("Login state is empty. Please log in again.")
        return self.open_browser_session(is_headless=is_headless, storage_state=storage_state)

    def save_storage_state(self, browser_session: BrowserSession) -> dict[str, object]:
        try:
            state = browser_session.context.storage_state(indexed_db=True)
            if not isinstance(state, dict):
                raise RuntimeError("Playwright returned an invalid login state")
            session_storage: dict[str, dict[str, str]] = {}
            for page in reversed(browser_session.context.pages):
                for frame in page.frames:
                    try:
                        snapshot = frame.evaluate("() => ({ origin: location.origin, values: {...sessionStorage} })")
                    except PlaywrightError:
                        # OAuth popups and frames may disappear while collecting state.
                        continue
                    if snapshot["origin"] != "null":
                        session_storage.setdefault(snapshot["origin"], {}).update(snapshot["values"])
            if session_storage:
                state["session_storage"] = session_storage
        except PlaywrightError as error:
            raise RuntimeError("登录窗口已被关闭，无法保存登录状态。请保持登录窗口开启，等待程序自动关闭。") from error
        return state

    def close_browser_session(self, browser_session: BrowserSession) -> None:
        try:
            browser_session.context.close()
        except PlaywrightError:
            pass
        if browser_session.browser is not None:
            try:
                browser_session.browser.close()
            except PlaywrightError:
                pass
        browser_session.playwright.stop()

    @staticmethod
    def _create_controlled_page(context: BrowserContext) -> Page:
        page = context.new_page()
        for startup_page in tuple(context.pages):
            if startup_page is page:
                continue
            try:
                startup_page.close()
            except PlaywrightError:
                pass
        return page

    @staticmethod
    def _launch_browser(playwright: Playwright, is_headless: bool) -> Browser:
        try:
            return playwright.chromium.launch(headless=is_headless)
        except PlaywrightError as error:
            raise RuntimeError(
                "Unable to launch Playwright Chromium. "
                "Run `python -m playwright install chromium` before starting the application."
            ) from error

    @staticmethod
    def _configure_frozen_browser_path() -> None:
        if not getattr(sys, "frozen", False):
            return
        bundle_root = Path(getattr(sys, "_MEIPASS", Path(sys.executable).parent))
        browser_root = bundle_root / "ms-playwright"
        if browser_root.is_dir():
            os.environ["PLAYWRIGHT_BROWSERS_PATH"] = str(browser_root)
