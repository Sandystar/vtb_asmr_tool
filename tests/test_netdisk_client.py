from __future__ import annotations

import io
import json
from http.client import RemoteDisconnected
from typing import Any
from urllib.error import HTTPError

import pytest

from spider_vtbasmr_gui.config.fnos_config import FnosCredential
from spider_vtbasmr_gui.integrations.netdisk.client import NetdiskClient
from spider_vtbasmr_gui.integrations.netdisk.errors import NetdiskAuthenticationError, NetdiskConnectionError
from spider_vtbasmr_gui.integrations.netdisk.gateway import NetdiskGateway, NetdiskGatewayError


class FakeGateway:
    appid = "app-id"
    product = "netdisk"
    device_id = "device-id"

    def __init__(self, responses: list[dict[str, Any]]) -> None:
        self.responses = list(responses)
        self.requests: list[dict[str, Any]] = []

    def request_json(self, **request: Any) -> dict[str, Any]:
        self.requests.append(request)
        return self.responses.pop(0)


def test_transfer_share_all_builds_verified_transfer_request() -> None:
    gateway = FakeGateway(
        [
            {"errno": 0, "data": {"spwd": "verified"}},
            {"errno": 0, "data": {"list": [{"fsid": 10}, {"fs_id": "20"}]}},
            {"errno": 0, "data": {"task_id": 1}},
        ]
    )
    client = NetdiskClient(gateway)  # type: ignore[arg-type]

    client.transfer_share_all(
        "https://pan.baidu.com/s/1abc123?pwd=a1b2",
        "/target/folder",
    )

    assert [request["path"].rsplit("/", 1)[-1] for request in gateway.requests] == [
        "verify",
        "list",
        "transfer",
    ]
    transfer = gateway.requests[-1]
    assert transfer["params"]["device_id"] == "device-id"
    assert json.loads(transfer["form_data"]["fsid_list"]) == ["10", "20"]
    assert transfer["form_data"]["to_path"] == "/target/folder"


def test_download_by_paths_resolves_file_id_before_submitting() -> None:
    gateway = FakeGateway(
        [
            {"errno": 0, "list": [{"server_filename": "batch", "fs_id": 42}]},
            {"code": 0, "data": {"task_id": "task"}},
        ]
    )
    client = NetdiskClient(gateway)  # type: ignore[arg-type]

    client.download_by_paths("/nas/download", ["/transfer/batch"])

    assert gateway.requests[0]["params"]["dir"] == "/transfer"
    assert gateway.requests[1]["json_data"] == {
        "targetPath": "/nas/download",
        "fsIds": [42],
        "rtype": 1,
    }


def test_nonzero_api_code_is_reported_without_network_retry() -> None:
    gateway = FakeGateway([{"errno": -1, "message": "denied"}])
    client = NetdiskClient(gateway)  # type: ignore[arg-type]

    with pytest.raises(NetdiskGatewayError, match="code=-1"):
        client.create_folder("/target")

    assert len(gateway.requests) == 1


def test_gateway_does_not_expose_http_response_body() -> None:
    response_body = b"token=secret-cookie; password=secret-password"

    class FailingOpener:
        def __call__(self, *_: object, **__: object) -> object:
            raise HTTPError(
                url="http://fnos.test/api",
                code=500,
                msg="server error",
                hdrs=None,
                fp=io.BytesIO(response_body),
            )

    gateway = NetdiskGateway(
        FnosCredential(
            base_url="http://fnos.test",
            cookie="fnos-token=opaque-token",
            device_id="device-id",
        ),
        opener=FailingOpener(),
    )

    with pytest.raises(NetdiskGatewayError) as error:
        gateway.request_json("GET", "/api")

    assert "500" in str(error.value)
    assert "secret-cookie" not in str(error.value)
    assert "secret-password" not in str(error.value)


def test_share_transfer_fetches_every_page_before_synchronous_transfer() -> None:
    gateway = FakeGateway(
        [
            {"errno": 0, "spwd": "verified"},
            {"errno": 0, "list": [{"fsid": index} for index in range(100)]},
            {"errno": 0, "list": [{"fsid": 100}]},
            {"errno": 0},
        ]
    )
    NetdiskClient(gateway).transfer_share_all("https://pan.baidu.com/s/1abc", "/target")
    assert gateway.requests[1]["form_data"]["page"] == 1
    assert gateway.requests[2]["form_data"]["page"] == 2
    assert len(json.loads(gateway.requests[-1]["form_data"]["fsid_list"])) == 101
    assert gateway.requests[-1]["form_data"]["async"] == 0


@pytest.mark.parametrize(
    "url",
    ["https://other.test/s/1abc", "file:///s/1abc", "https://pan.baidu.com/s/1", "https://pan.baidu.com/s/1abc/extra"],
)
def test_invalid_share_urls_fail_before_network(url: str) -> None:
    gateway = FakeGateway([])
    with pytest.raises(ValueError):
        NetdiskClient(gateway).transfer_share_all(url, "/target")
    assert not gateway.requests


@pytest.mark.parametrize("code", [401, 403, -6, 110, 111])
def test_authentication_api_errors_are_distinct_from_operation_errors(code: int) -> None:
    with pytest.raises(NetdiskAuthenticationError):
        NetdiskClient(FakeGateway([{"errno": code}])).check_auth()


def test_disconnected_nas_reports_connection_error() -> None:
    def opener(*_: object, **__: object) -> None:
        raise RemoteDisconnected("server closed")

    gateway = NetdiskGateway(FnosCredential(base_url="http://fnos.test", cookie="token", device_id="id"), opener=opener)
    with pytest.raises(NetdiskConnectionError):
        gateway.request_json("GET", "/api")
