"""Exercise both clients with the real renderer and isolated settings."""
import os
from pathlib import Path
import pty
import shutil
import signal
import struct
import fcntl
import subprocess
import sys
import tempfile
import termios
import unittest


def run(helpers, language, script, tty=False, **settings):
    env = {"PATH": os.environ["PATH"], "TERM": "xterm-256color", **settings}
    if language == "bash":
        command = ["bash", "-euo", "pipefail", "-c", "source ./lib-notice\n" + script]
    else:
        command = [sys.executable, "-c", "import cli_notice as n\n" + script]
    if tty:
        master, slave = pty.openpty()
        attrs = termios.tcgetattr(slave)
        attrs[1] &= ~termios.OPOST
        termios.tcsetattr(slave, termios.TCSANOW, attrs)
    try:
        result = subprocess.run(command, env=env, cwd=helpers, check=True, timeout=10,
                                stdout=subprocess.PIPE, stderr=slave if tty else subprocess.PIPE)
        assert not result.stdout
        return os.read(master, 4096) if tty else result.stderr
    finally:
        if tty:
            os.close(slave)
            os.close(master)


BASH = r'''
notice_error 'bad 100% %s'
worker=$_CLI_NOTICE_PID
notice_warn 'on ' date 'Thursday' text ' at ' time '09:00'
notice_info 'reading ' path 'a b' text $'\n' ref 'main'
notice_ok $'\e[31mpassword=' detail 'private'
notice_debug 'test'
[[ $_CLI_NOTICE_PID == "$worker" ]]
notice_close
'''
PYTHON = r'''
n.error("bad 100% %s")
worker = n._worker
n.warn("on ", n.date("Thursday"), " at ", n.time("09:00"))
n.info("reading ", n.path("a b"), "\n", n.ref("main"))
n.ok("\033[31mpassword=", n.detail("private"))
n.debug("test")
assert n._worker is worker
n.close()
'''


class NoticeTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        tmp = tempfile.TemporaryDirectory()
        cls.addClassCleanup(tmp.cleanup)
        cls.helpers = Path(tmp.name)
        # Exercise the flat layout shared by all release archives.
        if "NOTICE_DIR" in os.environ:
            for name in ("cli-notice", "cli_notice.py", "lib-notice"):
                shutil.copy(Path(os.environ["NOTICE_DIR"]) / name, cls.helpers)
        else:
            root = Path(__file__).resolve().parents[1]
            shutil.copy(root / "bindings/bash/lib-notice", cls.helpers)
            shutil.copy(root / "bindings/python/cli_notice.py", cls.helpers)
            subprocess.run(["go", "build", "-o", cls.helpers / "cli-notice", "./cmd/cli-notice"],
                           cwd=root, check=True)

    def test_plain_redacted_and_one_worker(self):
        expected = (b"ERROR: bad 100% %s\nWARN: on Thursday at 09:00\n"
                    b"INFO: reading a b\n      main\nOK: password=[REDACTED]\n")
        for lang, script in (("bash", BASH), ("python", PYTHON)):
            assert run(self.helpers, lang, script) == expected
            assert run(self.helpers, lang, script, CLI_NOTICE_DEBUG="1") == expected + b"+ test\n"

    def test_cli(self):
        command = [self.helpers / "cli-notice", "warn", "--theme", "badge", "--color", "never", "100%", "done"]
        result = subprocess.run(command, capture_output=True, check=True, env={"PATH": os.environ["PATH"]})
        self.assertEqual(result.stdout, b"")
        self.assertEqual(result.stderr, b"WARN: 100% done\n")

    def test_terminal_and_roll(self):
        master, slave = pty.openpty()
        self.addCleanup(os.close, slave)
        self.addCleanup(os.close, master)
        fcntl.ioctl(slave, termios.TIOCSWINSZ, struct.pack("HHHH", 5, 28, 0, 0))
        env = {"PATH": os.environ["PATH"], "TERM": "xterm"}

        def probe(mode, **kwargs):
            streams = dict(stdin=slave, stdout=slave, stderr=slave, env=env)
            streams.update(kwargs)
            return subprocess.run([self.helpers / "cli-notice", "--terminal", mode],
                                  timeout=5, **streams).returncode

        self.assertEqual(probe("pretty"), 0)
        for key in ("stdin", "stdout", "stderr"):
            self.assertEqual(probe("pretty", **{key: subprocess.DEVNULL}), 1)
        for settings in (dict(CI="true"), dict(TERM="dumb"), dict(TERM=""),
                         dict(NO_COLOR=""), dict(CLI_NOTICE_COLOR="never")):
            self.assertEqual(probe("pretty", env={**env, **settings}), 1)
        self.assertEqual(probe("interactive", env={**env, "NO_COLOR": ""}), 0)
        self.assertEqual(probe("animate", stdin=subprocess.DEVNULL), 0)
        for code in (0, 17):
            result = subprocess.run([self.helpers / "cli-notice", "--roll", "--tee", "--",
                                     "sh", "-c", f"seq 1 11; echo failed >&2; exit {code}"],
                                    stdout=subprocess.PIPE, stderr=slave, env=env, timeout=5)
            self.assertEqual(result.returncode, code)
            self.assertEqual(result.stdout, b"1\n2\n3\n4\n5\n6\n7\n8\n9\n10\n11\nfailed\n")
            output = os.read(master, 8192).replace(b"\r", b"")
            self.assertIn(b"  + failed", output)
            self.assertEqual(output.endswith(b"\033[J"), code == 0)
            if code:
                tail = output.rsplit(b"\033[J", 1)[-1]
                self.assertEqual(tail.count(b"  + "), 4)
                self.assertIn(b"  + 9", tail)

    def test_roll_interrupt_drains_cleanup(self):
        command = [self.helpers / "cli-notice", "--roll", "--", sys.executable, "-c", """
import signal, sys, time
def cleanup(*_):
    time.sleep(.05)
    print('cleanup')
    sys.exit(23)
signal.signal(signal.SIGINT, cleanup)
print('ready', flush=True)
time.sleep(5)
"""]
        with subprocess.Popen(command, start_new_session=True, stderr=subprocess.PIPE) as proc:
            self.assertEqual(proc.stderr.readline(), b"  + ready\n")
            os.killpg(proc.pid, signal.SIGINT)
            self.assertEqual(proc.communicate(timeout=6)[1], b"  + cleanup\n")
            self.assertEqual(proc.returncode, 23)
        wrapper = """import cli_notice as notice, sys
try:
    notice.roll(sys.argv[1:])
except KeyboardInterrupt:
    sys.exit(42)
"""
        with subprocess.Popen([sys.executable, "-c", wrapper, *command[3:]], cwd=self.helpers,
                              start_new_session=True, stderr=subprocess.PIPE) as proc:
            self.assertEqual(proc.stderr.readline(), b"  + ready\n")
            os.killpg(proc.pid, signal.SIGINT)
            self.assertEqual(proc.communicate(timeout=6)[1], b"  + cleanup\n")
            self.assertEqual(proc.returncode, 42)

    def test_roll_bindings(self):
        killed = subprocess.run([self.helpers / "cli-notice", "--roll", "--", "sh", "-c", "kill -TERM $$"])
        self.assertEqual(killed.returncode, 143)
        self.assertEqual(run(self.helpers, "bash", "echo input | notice_roll; notice_roll -- true"), b"  + input\n")
        run(self.helpers, "python", """
import contextlib, io
out, err = io.StringIO(), io.StringIO()
with contextlib.redirect_stderr(err), contextlib.redirect_stdout(out):
    assert n.roll(stdin=io.StringIO('data'), tee=True) == 0
assert out.getvalue() == 'data\\n' and err.getvalue() == '  + data\\n'
assert n.roll_frame('password=value') == ['  + password=[REDACTED]']
assert n.roll_frame('0123456789\\n' * 100000 + 'tail')[-1] == '  + tail'
assert n.roll_frame('\\n'.join(map(str,range(40)))) == ['  + '+str(i) for i in range(30,40)]
""")
        for lang, script in (("bash", "! notice_terminal pretty; notice_roll -- sh -c 'echo ok'"),
                             ("python", "assert not n.terminal('pretty'); assert n.roll(['sh', '-c', 'echo ok']) == 0")):
            self.assertEqual(run(self.helpers, lang, script, CLI_NOTICE_COLOR="always"), b"  + ok\n")
            self.assertEqual(run(self.helpers, lang, script, tty=True, CI="true"), b"  + ok\n")

    def test_auto_highlights_and_colon(self):
        message = "Reading /tmp/app.log · v1.2.3 - 42% | 09:30"
        for lang, script in (("bash", f'notice_info "{message}"'), ("python", f'n.info("{message}")')):
            with self.subTest(language=lang):
                self.assertEqual(run(self.helpers, lang, script, CLI_NOTICE_NO_COLON="1"),
                                 f"INFO {message}\n".encode())
                painted = run(self.helpers, lang, script, CLI_NOTICE_NO_COLON="1", CLI_NOTICE_COLOR="always")
                for token in ("INFO", "/tmp/app.log", "·", "v1.2.3", "-", "42%", "|", "09:30"):
                    self.assertIn(f"m{token}\033[0m".encode(), painted)
                self.assertNotIn(b"m:\033", painted)
                plain = run(self.helpers, lang, script, CLI_NOTICE_NO_HIGHLIGHT="1", CLI_NOTICE_COLOR="always")
                self.assertIn(message.encode(), plain)

    def test_debug_is_muted_in_every_theme(self):
        for layout in ("line", "badge", "bar", "block"):
            for lang, script in (("bash", 'notice_debug "GET " path "/x" text " | 09:30"'),
                                 ("python", 'n.debug("GET ", n.path("/x"), " | 09:30")')):
                with self.subTest(layout=layout, language=lang):
                    env = dict(CLI_NOTICE_DEBUG="1", CLI_NOTICE_THEME=layout, CLI_NOTICE_BACKGROUND="dark")
                    self.assertEqual(run(self.helpers, lang, script, **env), b"+ GET /x | 09:30\n")
                    output = run(self.helpers, lang, script, CLI_NOTICE_COLOR="always", **env)
                    self.assertEqual(output, b"\033[38;5;242m+ GET /x | 09:30\033[0m\n")

    def test_custom_labels_share_one_worker(self):
        bash = """
notice_label info Queued "Job " detail 42
worker=$_CLI_NOTICE_PID
notice_label info "Working: 50%" "Job 42"
notice_info "Job 43"
notice_warn "Retry"
[[ $_CLI_NOTICE_PID == "$worker" ]]
"""
        python = """
n.info("Job ", n.detail(42), label="Queued")
worker = n._worker
n.info("Job 42", label="Working: 50%")
n.info("Job 43")
n.warn("Retry")
assert n._worker is worker
"""
        for lang, script in (("bash", bash), ("python", python)):
            with self.subTest(language=lang):
                output = run(self.helpers, lang, script, CLI_NOTICE_LABEL_INFO="pending")
                self.assertEqual(output, b"Queued: Job 42\nWorking: 50%: Job 42\npending: Job 43\nWARN: Retry\n")

    def test_lines_and_status_columns(self):
        bash = """
notice_heading "Work"
worker=$_CLI_NOTICE_PID
notice_muted "100% at 09:30"
notice_text "  " primary "data" text " " secondary "file"
notice_label info VPN " connected"
notice_debug "hidden"
[[ $_CLI_NOTICE_PID == "$worker" ]]
"""
        python = """
n.heading("Work")
worker = n._worker
n.muted("100% at 09:30")
n.text("  ", n.primary("data"), " ", n.secondary("file"))
n.info(" connected", label="VPN")
n.debug("hidden")
assert n._worker is worker
"""
        env = dict(CLI_NOTICE_LABEL_WIDTH="7", CLI_NOTICE_LABEL_ROLES="VPN=secondary,Wi-Fi=primary", CLI_NOTICE_BOLD_LABELS="1",
                   CLI_NOTICE_NO_COLON="1", CLI_NOTICE_BACKGROUND="dark")
        for lang, script in (("bash", bash), ("python", python)):
            with self.subTest(language=lang):
                self.assertEqual(run(self.helpers, lang, script, **env),
                                 b"Work\n100% at 09:30\n  data file\n    VPN  connected\n")
                output = run(self.helpers, lang, script, CLI_NOTICE_COLOR="always", **env)
                self.assertIn(b"\033[1mWork\033[0m\n", output)
                self.assertIn(b"\033[38;5;242m100% at 09:30\033[0m\n", output)
                self.assertIn(b"\033[1;38;5;218m    VPN\033[0m  connected\n", output)

    def test_bash_label_usage(self):
        for command, usage in (('notice_label info Queued "Job" detail', "notice_label LEVEL LABEL"),
                               ('notice_info "Job" detail', "notice_info")):
            with self.subTest(command=command):
                diagnostic = run(self.helpers, "bash", f"{command} && exit 1 || [[ $? == 2 ]]")
                self.assertEqual(diagnostic, f"usage: {usage} MESSAGE [ROLE VALUE]...\n".encode())

    def test_clients_match(self):
        for layout in ("line", "badge", "bar", "block"):
            for scheme in ("default", "muted", "deep", "pastel", "nexus"):
                with self.subTest(layout=layout, scheme=scheme):
                    self.compare_clients(layout, scheme)

    def compare_clients(self, layout, scheme):
        env = dict(CLI_NOTICE_THEME=layout, CLI_NOTICE_SCHEME=scheme, CLI_NOTICE_DEBUG="1",
                   CLI_NOTICE_COLOR="always", COLORTERM="truecolor", COLORFGBG="0;15")
        output = run(self.helpers, "bash", BASH, **env)
        assert output == run(self.helpers, "python", PYTHON, **env)
        assert b"\033[" in output
        assert (b"\033[K" in output) == (layout in ("bar", "block"))
        assert b"private" not in output and b"[REDACTED]" in output

    def test_terminal_detection(self):
        for lang, script in (("bash", 'notice_info "hello"'), ("python", 'n.info("hello")')):
            with self.subTest(language=lang):
                self.check_terminal(lang, script)

    def check_terminal(self, lang, script):
        plain = b"INFO: hello\n"
        for env in ({"TERM": "dumb"}, {"NO_COLOR": ""}, {"CLI_NOTICE_COLOR": "never"}):
            assert run(self.helpers, lang, script, tty=True, **env) == plain
        assert run(self.helpers, lang, script) == plain
        assert b"\033[38;5;" in run(self.helpers, lang, script, tty=True)
        colored = run(self.helpers, lang, script, tty=True, CLI_NOTICE_NO_FILL="1", CLI_NOTICE_THEME="block",
                      CLI_NOTICE_PADDING="0,2", COLORTERM="24bit", CLI_NOTICE_SCHEME="pastel")
        assert b"\033[48;2;180;216;240;38;2;13;38;56m\033[1mINFO   \033[22m hello \033[0m\n" == colored

    def test_subshell_does_not_consume_parent_replies(self):
        assert run(self.helpers, "bash", '''
notice_info before
(notice_ok child; notice_close)
notice_warn after
notice_close
''') == b"INFO: before\nOK: child\nWARN: after\n"

    def test_python_concurrent_callers(self):
        output = run(self.helpers, "python", '''
from concurrent.futures import ThreadPoolExecutor
with ThreadPoolExecutor(4) as pool:
    list(pool.map(n.info, range(100)))
''')
        assert sorted(output.splitlines()) == sorted(f"INFO: {i}".encode() for i in range(100))

    def test_python_interruption_discards_unread_reply(self):
        assert run(self.helpers, "python", '''
from unittest.mock import patch
n.info("before")
with patch.object(n, "_reply", side_effect=KeyboardInterrupt):
    try:
        n.info("interrupted")
    except KeyboardInterrupt:
        pass
    else:
        raise AssertionError("interrupt swallowed")
n.warn("after")
''') == b"INFO: before\nWARN: after\n"

    def test_python_fork_drops_inherited_pipes(self):
        assert run(self.helpers, "python", '''
import os
import warnings
warnings.simplefilter("always", ResourceWarning)
n.info("parent")
worker = n._worker
pid = os.fork()
if pid == 0:
    assert worker.stdin.closed and worker.stdout.closed
    n.ok("child")
    n.close()
    os._exit(0)
assert os.waitpid(pid, 0)[1] == 0
n.warn("parent")
assert n._worker is worker
''') == b"INFO: parent\nOK: child\nWARN: parent\n"

    def test_long_messages_and_redirects(self):
        for lang, script in (("bash", '''
printf -v data '%0100000d' 0
notice_info "$data" 2>capture
notice_ok done
'''), ("python", '''
from contextlib import redirect_stderr
with open("capture", "w") as out, redirect_stderr(out):
    n.info("0" * 100000)
n.ok("done")
''')):
            assert run(self.helpers, lang, script) == b"OK: done\n"
            assert (self.helpers / "capture").read_bytes() == b"INFO: " + b"0" * 100000 + b"\n"


if __name__ == "__main__":
    unittest.main()
