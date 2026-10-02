from dataclasses import replace
from pathlib import Path
from unittest.mock import Mock

import pytest

from spider_vtbasmr_gui.config.fnos_config import FnosCredential, FnosCredentialStore
from spider_vtbasmr_gui.integrations.netdisk.auth_service import FnosAuthService
from spider_vtbasmr_gui.integrations.netdisk.errors import NetdiskAuthenticationError, NetdiskConnectionError


def make_store(tmp_path: Path, *, state: bool = True) -> FnosCredentialStore:
    store = FnosCredentialStore(tmp_path / "fnos.json")
    store.save(
        FnosCredential(
            base_url="http://fnos.test",
            cookie="old-token",
            device_id="device",
            storage_state={"cookies": [], "origins": []} if state else None,
        )
    )
    return store


def test_restart_reuses_persisted_credentials_without_browser(tmp_path: Path) -> None:
    store = make_store(tmp_path)
    client = Mock()
    capture = Mock()
    for _ in range(2):
        service = FnosAuthService(
            FnosCredentialStore(store.config_path), client_factory=lambda _: client, capture=capture
        )
        assert service.authenticated_client() is client
    assert client.check_auth.call_count == 2
    capture.capture.assert_not_called()


def test_expired_token_recovers_from_browser_state_without_visible_login(tmp_path: Path) -> None:
    store = make_store(tmp_path)
    stale, fresh = Mock(), Mock()
    stale.check_auth.side_effect = NetdiskAuthenticationError("expired")
    capture = Mock()
    capture.capture.return_value = replace(store.load(), cookie="new-token")
    service = FnosAuthService(
        store, client_factory=lambda credential: fresh if credential.cookie == "new-token" else stale, capture=capture
    )
    assert service.authenticated_client() is fresh
    capture.capture.assert_called_once_with(is_headless=True, timeout_milliseconds=10000)


def test_expired_browser_login_opens_one_interactive_session(tmp_path: Path) -> None:
    store = make_store(tmp_path)
    stale, fresh = Mock(), Mock()
    stale.check_auth.side_effect = NetdiskAuthenticationError("expired")
    capture = Mock()
    capture.capture.side_effect = [
        NetdiskAuthenticationError("login required"),
        replace(store.load(), cookie="new-token"),
    ]
    service = FnosAuthService(
        store, client_factory=lambda credential: fresh if credential.cookie == "new-token" else stale, capture=capture
    )
    assert service.authenticated_client() is fresh
    assert [call.kwargs["is_headless"] for call in capture.capture.call_args_list] == [True, False]


@pytest.mark.parametrize("error", [NetdiskConnectionError("NAS unavailable"), RuntimeError("browser missing")])
def test_network_or_browser_failure_does_not_trigger_another_login(tmp_path: Path, error: Exception) -> None:
    store = make_store(tmp_path)
    client = Mock()
    capture = Mock()
    if isinstance(error, NetdiskConnectionError):
        client.check_auth.side_effect = error
    else:
        client.check_auth.side_effect = NetdiskAuthenticationError("expired")
        capture.capture.side_effect = error
    service = FnosAuthService(store, client_factory=lambda _: client, capture=capture)
    with pytest.raises(type(error), match=str(error)):
        service.authenticated_client()
    assert all(call.kwargs["is_headless"] for call in capture.capture.call_args_list)


def test_noninteractive_missing_credentials_never_opens_visible_browser(tmp_path: Path) -> None:
    store = FnosCredentialStore(tmp_path / "fnos.json")
    capture = Mock()
    service = FnosAuthService(store, capture=capture)
    with pytest.raises(NetdiskAuthenticationError):
        service.authenticated_client(interactive=False)
    capture.capture.assert_not_called()
