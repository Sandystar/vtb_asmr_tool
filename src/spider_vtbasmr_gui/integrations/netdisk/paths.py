"""Validated share identifiers and netdisk paths used by UI-independent services."""

from urllib.parse import parse_qs, urlparse


def parse_share_url(share_url: str) -> tuple[str, str]:
    parsed = urlparse(share_url.strip())
    parts = [part for part in parsed.path.split("/") if part]
    if (
        parsed.scheme not in {"http", "https"}
        or parsed.hostname != "pan.baidu.com"
        or len(parts) != 2
        or parts[0] != "s"
    ):
        raise ValueError("百度网盘分享链接格式无效")
    share_id = parts[-1]
    short_url = share_id[1:] if share_id.startswith("1") else share_id
    if not short_url:
        raise ValueError("百度网盘分享链接缺少分享 ID")
    password = parse_qs(parsed.query).get("pwd", [""])[0].strip()
    if password and len(password) != 4:
        raise ValueError("分享链接提取码必须是 4 个字符")
    return short_url, password


def normalize_netdisk_path(path_value: str) -> str:
    segments = [part for part in str(path_value).replace("\\", "/").split("/") if part]
    if any(part in {".", ".."} for part in segments):
        raise ValueError("网盘路径不能包含 . 或 ..")
    return "/" + "/".join(segments) if segments else "/"
