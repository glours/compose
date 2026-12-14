#!/usr/bin/env python3
"""Time to first useful screen (grid criterion 1) against a real engine.

Runs `docker compose tui` in a pseudo-terminal of 80x24 and reports when the
frame (1) first lists every service and (2) first shows their states instead
of the loading placeholder.

    pip install pyte   # a dev tool of this script only
    python3 docs/tui/tapes/first_frame.py bin/build/docker-compose -f <file> -p <name> tui [services...]
"""
import fcntl, os, pty, select, struct, sys, termios, time

import pyte

cmd = sys.argv[1:]
cols, rows = 80, 24
pid, fd = pty.fork()
if pid == 0:
    os.execvp(cmd[0], cmd)
fcntl.ioctl(fd, termios.TIOCSWINSZ, struct.pack("HHHH", rows, cols, 0, 0))
screen = pyte.Screen(cols, rows)
stream = pyte.ByteStream(screen)
start = time.monotonic()
t_names = t_states = None
want = os.environ.get("FIRST_FRAME_SERVICES", "").split(",")
while time.monotonic() - start < 15 and t_states is None:
    r, _, _ = select.select([fd], [], [], 0.005)
    if not r:
        continue
    try:
        data = os.read(fd, 65536)
    except OSError:
        break
    stream.feed(data)
    text = "\n".join(screen.display)
    if t_names is None and all(s in text for s in want if s):
        t_names = time.monotonic() - start
    if t_names is not None and "loading" not in text and "Compose Deck" in text and "connecting" not in text:
        t_states = time.monotonic() - start
os.write(fd, b"q")
print(f"every service listed: {t_names*1000:.0f} ms" if t_names else "services never listed")
print(f"states shown:         {t_states*1000:.0f} ms" if t_states else "states never shown")
