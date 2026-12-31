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


def _file(stream):
    try:
        stream.fileno()
        return stream
    except (AttributeError, OSError, ValueError):
        return subprocess.PIPE if stream is not None else subprocess.DEVNULL


def terminal(mode="interactive", *, stdin=None, stdout=None, stderr=None):
    """Test the current Python streams, including replacements and redirects."""
    try:
        return subprocess.run([_RENDERER, "--terminal", mode],
                              stdin=_file(sys.stdin if stdin is None else stdin),
                              stdout=_file(sys.stdout if stdout is None else stdout),
                              stderr=_file(sys.stderr if stderr is None else stderr)).returncode == 0
    except (OSError, ValueError):
        return False


def roll(command=None, *, lines=10, indent=2, keep=False, tee=False, stdin=None):
    """Show one command or filter stdin. Return the process exit status."""
    args = [_RENDERER, "--roll", "--lines", str(lines), "--indent", str(indent)]
    if keep:
        args.append("--keep")
    if tee:
        args.append("--tee")
    if command is not None:
        if not command or isinstance(command, (str, bytes)):
            raise ValueError("expected a command argument list")
        args.extend(["--", *command])
    source = sys.stdin if stdin is None else stdin
    streams = dict(stdout=sys.stdout, stderr=sys.stderr)
    options = {name: _file(stream) for name, stream in streams.items()}
    for stream in streams.values():
        if stream is not None:
            stream.flush()
    if _file(source) == subprocess.PIPE:
        data = source.read()
        options["input"] = data.encode() if isinstance(data, str) else data
    else:
        options["stdin"] = _file(source)
    data = options.pop("input", None)
    if data is not None:
        options["stdin"] = subprocess.PIPE
    interrupted = False
    with subprocess.Popen(args, **options) as process:
        try:
            outputs = process.communicate(data)
        except KeyboardInterrupt:
            # The terminal also interrupted the child. Keep the renderer
            # alive while the child finishes writing cleanup diagnostics.
            interrupted = True
            outputs = process.communicate()
    for stream, data in zip(streams.values(), outputs):
        if data:
            stream.write(data.decode("utf-8", "replace"))
            stream.flush()
    if interrupted:
        raise KeyboardInterrupt
    return process.returncode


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


def roll_frame(text):
    """Return up to ten muted lines for a UI which owns its own cursor."""
    text = str(text).replace("\0", "")
    if len(text.encode("utf-8", "replace")) + 11 > 1048576:
        # Feed the full history through streaming redaction before taking
        # the tail. A credential may start before the last ten lines.
        result = subprocess.run([_RENDERER, "--roll"], input=text.encode("utf-8", "replace"),
                                stderr=subprocess.PIPE, check=True)
        return result.stderr.decode().splitlines()[-10:]
    return _notify("window", (), "", snapshot=text).splitlines()


def _notify(level, parts, label, snapshot=None):
    global _worker
    stream = sys.stderr
    if label:
        level += ":" + label.replace("\0", "")
    fields = [level, "1" if stream.isatty() else "0", (snapshot or "").replace("\0", "")]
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
        if snapshot is not None:
            return text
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
