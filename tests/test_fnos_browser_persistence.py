"""Exercise the fnOS desktop bridge across two real Chromium instances."""

import json
from dataclasses import replace
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
from threading import Thread

import pytest
from playwright.sync_api import sync_playwright

from spider_vtbasmr_gui.config.fnos_config import FnosCredential, FnosCredentialStore
from spider_vtbasmr_gui.integrations.netdisk.auth_capture import FnosAuthCaptureService


@pytest.mark.browser
@pytest.mark.parametrize("launch_mode", ["iframe", "popup", "restored"])
def test_desktop_bridge_and_browser_restart_restore_authentication(tmp_path: Path, launch_mode: str) -> None:
    with sync_playwright() as driver:
        if not Path(driver.chromium.executable_path).is_file():
            pytest.skip("Install Playwright Chromium to run browser integration tests")

    counters = {"logins": 0, "apps": 0, "desktops": 0, "standalone": 0}

    class Handler(BaseHTTPRequestHandler):
        def log_message(self, *_: object) -> None:
            pass

        def send(self, payload: object, *, html: bool = False, cookie: bool = False) -> None:
            self.send_response(200)
            self.send_header("Content-Type", "text/html; charset=utf-8" if html else "application/json")
            if cookie:
                self.send_header("Set-Cookie", "fnos-token=test-token; Path=/; HttpOnly")
            self.end_headers()
            self.wfile.write((str(payload) if html else json.dumps(payload)).encode())

        def do_GET(self) -> None:
            if self.path == "/login":
                self.send(
                    """<form>
                    <input id="username"><input id="password" type="password">
                    <button type="submit">Login</button></form><script>
                    document.querySelector('form').onsubmit = async e => {
                        e.preventDefault(); await fetch('/do-login'); location.href = '/';
                    };</script>""",
                    html=True,
                )
            elif self.path == "/do-login":
                counters["logins"] += 1
                self.send({}, cookie=True)
            elif self.path == "/":
                if "fnos-token=test-token" not in self.headers.get("Cookie", ""):
                    # fnOS redirects asynchronously after loading its SPA bundle.
                    self.send("<script>setTimeout(() => location.href = '/login', 50)</script>", html=True)
                    return
                counters["desktops"] += 1
                launch = (
                    "window.open('/app-baidu-netdisk/', 'oauth-test')"
                    if launch_mode == "popup"
                    else "document.body.insertAdjacentHTML('beforeend', "
                    "'<iframe src=\"/app-baidu-netdisk/\"></iframe>')"
                )
                self.send(
                    """<div data-desktop-item-id="entry:baidu">
                    <button id="launch"><img alt="百度网盘">百度网盘</button></div><script>
                    window.addEventListener('message', e => {
                        if (e.origin === location.origin && e.data === 'app-ready')
                            e.source.postMessage('desktop-authorized', e.origin);
                    });
                    document.querySelector('[data-desktop-item-id]').onclick = () => { LAUNCH; };
                    RESTORE
                    </script>""".replace("LAUNCH", launch).replace(
                        "RESTORE", launch + ";" if launch_mode == "restored" else ""
                    ),
                    html=True,
                )
            elif self.path == "/app-baidu-netdisk/":
                counters["apps"] += 1
                self.send(
                    """<script>(async () => {
                    const host = window.parent === window ? window.opener : window.parent;
                    if (!host) {
                        document.body.textContent = '未登录'; await fetch('/standalone'); return;
                    }
                    await new Promise(resolve => {
                        window.addEventListener('message', e => {
                            if (e.source === host && e.origin === location.origin &&
                                e.data === 'desktop-authorized') resolve();
                        });
                        host.postMessage('app-ready', location.origin);
                    });
                    const first = FIRST;
                    if (first) {
                        localStorage.setItem('authorized', 'yes');
                        sessionStorage.setItem('device', 'device-1');
                    }
                    const db = await new Promise(resolve => {
                        const request = indexedDB.open('auth', 1);
                        request.onupgradeneeded = () => request.result.createObjectStore('tokens');
                        request.onsuccess = () => resolve(request.result);
                    });
                    if (first) await new Promise(resolve => {
                        const tx = db.transaction('tokens', 'readwrite');
                        tx.objectStore('tokens').put('saved', 'token'); tx.oncomplete = resolve;
                    });
                    const stored = await new Promise(resolve => {
                        const request = db.transaction('tokens').objectStore('tokens').get('token');
                        request.onsuccess = () => resolve(request.result);
                    });
                    const restored = stored === 'saved' && localStorage.authorized === 'yes'
                        && sessionStorage.device === 'device-1';
                    await fetch('/app-baidu-netdisk/api/v1/p/rest/2.0/xpan/file?method=list&restored=' + restored,
                        {headers: {Authorization: 'trim test-token'}});
                })();</script>""".replace("FIRST", "true" if counters["apps"] == 1 else "false"),
                    html=True,
                )
            elif "/user/info" in self.path:
                if self.headers.get("Authorization") == "trim test-token":
                    self.send({"data": {"deviceId": "device-1", "appId": "app-1"}})
                else:
                    self.send({"code": 401})
            elif "method=list" in self.path:
                valid = "restored=true" in self.path and self.headers.get("Authorization") == "trim test-token"
                self.send({"errno": 0 if valid else 401, "list": []})
            elif self.path == "/standalone":
                counters["standalone"] += 1
                self.send({})
            else:
                self.send({})

    server = ThreadingHTTPServer(("127.0.0.1", 0), Handler)
    worker = Thread(target=server.serve_forever, daemon=True)
    worker.start()
    try:
        store = FnosCredentialStore(tmp_path / "fnos.json")
        store.save(
            FnosCredential(
                base_url=f"http://127.0.0.1:{server.server_port}/app-baidu-netdisk/login?redirect=%2Ffile",
                username="user",
                password="password",
            )
        )
        first = FnosAuthCaptureService(store).capture(timeout_milliseconds=5000)
        assert first.storage_state["session_storage"]
        assert first.storage_state["origins"][0]["indexedDB"]
        # The second browser must rely on saved state, with no credentials to log in again.
        store.save(replace(first, username=None, password=None))
        second = FnosAuthCaptureService(FnosCredentialStore(store.config_path)).capture(timeout_milliseconds=5000)
        assert second.device_id == "device-1"
        assert counters == {"logins": 1, "apps": 2, "desktops": 2, "standalone": 0}
    finally:
        server.shutdown()
        server.server_close()
        worker.join(timeout=2)
