from __future__ import annotations

import json

from spider_vtbasmr.scraper.tag_page_scraper import TagPageScraper

TARGET_TAG_URL = "https://vtbasmr.xyz/tag/%e5%88%a9%e9%a6%99"


def main() -> None:
    tag_page_scraper = TagPageScraper()
    tag_page_result = tag_page_scraper.scrape_tag_page(
        page_url=TARGET_TAG_URL,
        is_headless=True,
    )
    print(json.dumps(tag_page_result.to_dict(), ensure_ascii=False, indent=2))


if __name__ == "__main__":
    main()
