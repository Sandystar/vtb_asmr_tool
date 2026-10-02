import json
from pathlib import Path
from unittest.mock import Mock

import pytest

from spider_vtbasmr.core.crawler import VtbCrawler
from spider_vtbasmr.manager.base_config import BaseConfigStore, SpiderBaseConfig
from spider_vtbasmr.manager.config_manager import ConfigManager
from spider_vtbasmr.manager.log_manager import LogManager
from spider_vtbasmr.manager.vtb_config_manager import VtbConfigManager
from spider_vtbasmr.scraper.detail_page_scraper import DetailPageResult
from spider_vtbasmr.scraper.tag_page_scraper import CoverItem, TagPageResult


def build_crawler(tmp_path: Path, *, access_status: str = "available") -> tuple[VtbCrawler, Mock]:
    base_path = tmp_path / "base.json"
    BaseConfigStore(base_path, project_root=tmp_path).save(
        SpiderBaseConfig(
            login_url="https://site.test/login",
            username="user",
            password="password",
            resource_link_markers=("https://pan.baidu.com",),
            log_dir="logs",
            storage_state={"cookies": [], "origins": []},
        )
    )
    tag_path = tmp_path / "tags.json"
    tag_path.write_text(
        json.dumps(
            {
                str(index): {
                    "name": f"Display {index}",
                    "url": f"https://site.test/tag/{index}",
                    "archive_file_path": f"archive/{index}.txt",
                    "save_dir_path": f"save/{index}",
                }
                for index in (1, 2)
            }
        ),
        encoding="utf-8",
    )
    tag_scraper, detail_scraper, browser = Mock(), Mock(), Mock()

    def scrape_tag(page_url: str, **_: object) -> TagPageResult:
        identifier = page_url.rsplit("/", 1)[-1]
        return TagPageResult(
            page_url,
            identifier,
            [
                CoverItem(
                    identifier,
                    "Title",
                    f"https://site.test/{identifier}.html",
                    "",
                    "",
                    "2026-09-27",
                    "",
                    [],
                )
            ],
            [],
        )

    tag_scraper.scrape_tag_page.side_effect = scrape_tag
    detail_scraper.scrape_detail_page.return_value = DetailPageResult(
        "https://site.test/1.html",
        "Title",
        "2026-09-27",
        "",
        [],
        access_status,
        "",
        "",
        "",
        [],
        "",
        "",
    )
    crawler = VtbCrawler(
        VtbConfigManager(tag_path, project_root=tmp_path),
        tag_scraper,
        detail_scraper,
        browser,
        ConfigManager(base_path, project_root=tmp_path),
    )
    return crawler, browser


def test_batch_reuses_one_browser_and_resolves_config_keys(tmp_path: Path) -> None:
    crawler, browser = build_crawler(tmp_path)
    result = crawler.crawl_vtb_list()
    assert len(result.crawl_summaries) == 2
    assert result.failed_tag_names == []
    browser.open_logged_in_browser_session.assert_called_once()
    browser.close_browser_session.assert_called_once_with(browser.open_logged_in_browser_session.return_value)
    assert (tmp_path / "archive/1.txt").read_text() == "1\n"
    assert (tmp_path / "archive/2.txt").read_text() == "2\n"


def test_log_failure_does_not_mark_post_archived_and_closes_browser(tmp_path: Path, monkeypatch) -> None:
    crawler, browser = build_crawler(tmp_path)

    def fail(*_: object) -> None:
        raise OSError("disk full")

    monkeypatch.setattr(LogManager, "append", fail)
    with pytest.raises(OSError, match="disk full"):
        crawler.crawl_single_vtb("1")
    assert not (tmp_path / "archive/1.txt").exists()
    assert (tmp_path / "save/1/2026/09/1.json").is_file()
    browser.close_browser_session.assert_called_once()


def test_daily_limit_stops_the_rest_of_the_batch(tmp_path: Path) -> None:
    crawler, browser = build_crawler(tmp_path, access_status="daily_limit_reached")
    result = crawler.crawl_vtb_list()
    assert result.stopped_reason == "daily_limit_reached"
    assert len(result.crawl_summaries) == 1
    assert not (tmp_path / "archive/1.txt").exists()
    assert not (tmp_path / "save/2").exists()
    browser.close_browser_session.assert_called_once()


def test_batch_keeps_failure_details_and_closes_shared_browser(tmp_path: Path, monkeypatch) -> None:
    crawler, browser = build_crawler(tmp_path)

    def fail(*_: object) -> None:
        raise OSError("disk full")

    monkeypatch.setattr(LogManager, "append", fail)
    result = crawler.crawl_vtb_list()
    assert result.failed_tag_errors == {"1": "disk full", "2": "disk full"}
    browser.close_browser_session.assert_called_once()
