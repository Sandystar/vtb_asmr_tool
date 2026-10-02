from __future__ import annotations

import json

from spider_vtbasmr.core import CrawlMode, PageOrder, VtbCrawler

TARGET_LOG_FILE_NAME = "批量抓取-测试日志"


def main() -> None:
    vtb_crawler = VtbCrawler()
    batch_crawl_result = vtb_crawler.crawl_vtb_list(
        crawl_mode=CrawlMode.UNTIL_ARCHIVED,
        page_order=PageOrder.ASCENDING,
        log_file_name=TARGET_LOG_FILE_NAME,
        is_headless=True,
    )
    print(json.dumps(batch_crawl_result.to_dict(), ensure_ascii=False, indent=2))


if __name__ == "__main__":
    main()
