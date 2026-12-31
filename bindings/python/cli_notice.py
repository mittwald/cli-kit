"""cli-kit notices on stderr. Example: info("Reading ", path(file), " at ", time(start))."""
import atexit
from contextlib import suppress
import os
from pathlib import Path
import subprocess
import sys
import threading
from typing import NamedTuple

_RENDERER = Path(__file__).resolve().with_name("cli-notice.exe" if os.name == "nt" else "cli-notice")
_worker = None
_lock = threading.Lock()


def available():
    return _RENDERER.is_file() and os.access(_RENDERER, os.X_OK)


class _Value(NamedTuple):
    role: str
    value: object


def date(value):
    return _Value("date", value)


def time(value):
    return _Value("time", value)


def detail(value):
    return _Value("detail", value)


def ref(value):
    return _Value("ref", value)


def path(value):
    return _Value("path", value)


def primary(value):
    return _Value("primary", value)


def secondary(value):
    return _Value("secondary", value)


def _close():
    global _worker
    if _worker is not None:
        with _worker:
            _worker = None


def _after_fork():
    # The renderer belongs to the parent. Drop the child's copies of both
    # pipe ends so it cannot consume a reply or keep the parent waiting on EOF.
    try:
        _close()
    finally:
        _lock.release()


if hasattr(os, "register_at_fork"):
    os.register_at_fork(before=_lock.acquire, after_in_parent=_lock.release, after_in_child=_after_fork)


@atexit.register
def close():
    """End this process's session. The next notice reads settings afresh."""
    with _lock:
        _close()


def _reply(stream):
    # There is only one outstanding request. No read can cross into another reply.
    result = bytearray()
    while True:
        chunk = stream.read1(65536)
        if not chunk:
            raise BrokenPipeError("cli-notice closed the pipe")
        result.extend(chunk)
        if chunk.endswith(b"\0"):
            return result[:-1].decode("utf-8")


def _notify(level, parts, label):
    global _worker
    stream = sys.stderr
    if label:
        level += ":" + label.replace("\0", "")
    fields = [level, "1" if stream.isatty() else "0", ""]
    if len(parts) > 1024:
        raise ValueError("too many notice values")
    for part in parts:
        role, value = part if isinstance(part, _Value) else ("text", part)
        fields.extend((role, str(value).replace("\0", "")))
    request = ("\0".join(fields) + "\0\0").encode("utf-8", "replace")
    if len(request) > 1048576:
        raise ValueError("notice exceeds 1 MiB")
    with _lock:
        try:
            if _worker is None or _worker.poll() is not None:
                _close()
                _worker = subprocess.Popen([_RENDERER, "--stream"], stdin=subprocess.PIPE, stdout=subprocess.PIPE)
                if _reply(_worker.stdout) != "ready/1":
                    raise RuntimeError("cli-notice failed to start")
            _worker.stdin.write(request)
            _worker.stdin.flush()
            text = _reply(_worker.stdout)
        except BaseException:
            # An interrupted exchange can leave half a request or an unread
            # reply. The next caller must start with a clean pair of pipes.
            with suppress(BrokenPipeError):
                _close()
            raise
        if text:
            stream.write(text)
            stream.flush()


def error(*parts, label=""):
    _notify("error", parts, label)


def warn(*parts, label=""):
    _notify("warn", parts, label)


def info(*parts, label=""):
    _notify("info", parts, label)


def ok(*parts, label=""):
    _notify("ok", parts, label)


def debug(*parts, label=""):
    _notify("debug", parts, label)


def muted(*parts):
    _notify("muted", parts, "")


def heading(*parts):
    _notify("heading", parts, "")


def text(*parts):
    _notify("text", parts, "")
