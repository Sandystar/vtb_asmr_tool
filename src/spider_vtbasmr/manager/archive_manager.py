from pathlib import Path

from spider_vtbasmr.storage import atomic_write_text


class ArchiveManager:
    def __init__(self, archive_file_path: str | Path) -> None:
        self.archive_file_path = Path(archive_file_path)
        self.archive_item_ids: list[str] = []
        self._archive_ids: set[str] = set()
        self.load_archive()

    def load_archive(self) -> None:
        self.archive_item_ids = []
        self._archive_ids = set()
        if not self.archive_file_path.exists():
            return

        with self.archive_file_path.open("r", encoding="utf-8") as archive_file:
            for line in archive_file:
                archive_item_id = line.strip()
                if archive_item_id and archive_item_id not in self._archive_ids:
                    self.archive_item_ids.append(archive_item_id)
                    self._archive_ids.add(archive_item_id)

    def save_archive(self) -> None:
        atomic_write_text(self.archive_file_path, "".join(item + "\n" for item in self.archive_item_ids))
        self._archive_ids = set(self.archive_item_ids)

    def is_in_archive(self, archive_item_id: str) -> bool:
        return archive_item_id in self._archive_ids

    def add_to_archive(self, archive_item_id: str) -> None:
        if self.is_in_archive(archive_item_id):
            return
        self.archive_item_ids.append(archive_item_id)
        self._commit()

    def remove_from_archive(self, archive_item_id: str) -> None:
        if not self.is_in_archive(archive_item_id):
            return
        self.archive_item_ids.remove(archive_item_id)
        self._commit()

    def _commit(self) -> None:
        try:
            self.save_archive()
        except OSError:
            self.load_archive()
            raise
