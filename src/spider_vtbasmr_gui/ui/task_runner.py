"""Run blocking work off the GUI thread and deliver callbacks through QObject slots."""

from __future__ import annotations

import logging
import traceback
from collections.abc import Callable
from dataclasses import dataclass

from PySide6.QtCore import QObject, QRunnable, Qt, QThreadPool, QTimer, Signal, Slot

logger = logging.getLogger(__name__)


class TaskSignals(QObject):
    succeeded = Signal(object, object)
    failed = Signal(object, object)
    finished = Signal(object)


class CallableTask(QRunnable):
    def __init__(self, task: Callable[[], object]) -> None:
        super().__init__()
        # Python keeps the native runnable alive until the thread pool is idle.
        self.setAutoDelete(False)
        self._task = task
        self.signals = TaskSignals()

    def run(self) -> None:
        try:
            result = self._task()
        except Exception as error:
            self.signals.failed.emit(self, error)
        else:
            self.signals.succeeded.emit(self, result)
        finally:
            self.signals.finished.emit(self)


@dataclass(frozen=True, slots=True)
class _TaskCallbacks:
    on_success: Callable[[object], None]
    on_error: Callable[[str, str], None]
    on_finished: Callable[[], None]


class TaskRunner(QObject):
    def __init__(self, parent: QObject | None = None, thread_pool: QThreadPool | None = None) -> None:
        super().__init__(parent)
        self._thread_pool = thread_pool or QThreadPool(self)
        self._active_tasks: dict[CallableTask, _TaskCallbacks] = {}
        self._completed_tasks: set[CallableTask] = set()
        self._cleanup_timer = QTimer(self)
        self._cleanup_timer.setInterval(10)
        self._cleanup_timer.timeout.connect(self._cleanup_completed)

    def run(
        self,
        task: Callable[[], object],
        *,
        on_success: Callable[[object], None],
        on_error: Callable[[str, str], None],
        on_finished: Callable[[], None],
    ) -> None:
        runnable = CallableTask(task)
        self._active_tasks[runnable] = _TaskCallbacks(on_success, on_error, on_finished)
        runnable.signals.succeeded.connect(self._succeeded, Qt.ConnectionType.QueuedConnection)
        runnable.signals.failed.connect(self._failed, Qt.ConnectionType.QueuedConnection)
        runnable.signals.finished.connect(self._finished, Qt.ConnectionType.QueuedConnection)
        try:
            self._thread_pool.start(runnable)
        except RuntimeError:
            self._active_tasks.pop(runnable, None)
            raise

    @Slot(object, object)
    def _succeeded(self, runnable: CallableTask, result: object) -> None:
        self._active_tasks[runnable].on_success(result)

    @Slot(object, object)
    def _failed(self, runnable: CallableTask, error: BaseException) -> None:
        message = str(error)
        logger.error("后台任务失败：%s", message)
        self._active_tasks[runnable].on_error(message, "".join(traceback.format_exception(error)))

    @Slot(object)
    def _finished(self, runnable: CallableTask) -> None:
        callbacks = self._active_tasks.pop(runnable)
        self._completed_tasks.add(runnable)
        self._cleanup_timer.start()
        callbacks.on_finished()

    @Slot()
    def _cleanup_completed(self) -> None:
        if self._thread_pool.activeThreadCount():
            return
        self._cleanup_timer.stop()
        self._completed_tasks.clear()
