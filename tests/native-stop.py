"""Exercise the release CLI against our own TCP listener on macOS and Windows."""
import base64
import json
import os
import signal
import socket
import subprocess
import sys

if sys.argv[1] == "receive":
    inherited = (socket.fromshare(base64.b64decode(sys.stdin.readline())) if os.name == "nt"
                 else socket.socket(fileno=int(sys.argv[2])))
    with inherited as listener:
        print(listener.getsockname()[1], flush=True)
        listener.settimeout(90)
        listener.accept()
    sys.exit(0)

if sys.argv[1] == "share":
    with socket.socket() as listener:
        listener.bind(("127.0.0.1", 0))
        listener.listen()
        command = [sys.executable, __file__, "receive"]
        if os.name == "nt":
            with subprocess.Popen(command, stdin=subprocess.PIPE, text=True) as child:
                child.stdin.write(base64.b64encode(listener.share(child.pid)).decode() + "\n")
                child.stdin.flush()
                child.wait(timeout=95)
        else:
            subprocess.run([*command, str(listener.fileno())], pass_fds=(listener.fileno(),),
                           check=True, timeout=95)
    sys.exit(0)

if sys.argv[1] == "overlap":
    with socket.socket() as listener:
        listener.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEPORT, 1)
        listener.bind((sys.argv[2], int(sys.argv[3])))
        listener.listen()
        print(listener.getsockname()[1], flush=True)
        sys.stdin.readline()
    sys.exit(0)

if sys.argv[1] in ("listen", "ignore", "udp"):
    if sys.argv[1] == "ignore":
        signal.signal(signal.SIGTERM, signal.SIG_IGN)
    udp = sys.argv[1] == "udp"
    with socket.socket(type=socket.SOCK_DGRAM if udp else socket.SOCK_STREAM) as listener:
        listener.bind(("127.0.0.1", 0))
        if not udp:
            listener.listen()
        print(listener.getsockname()[1], flush=True)
        listener.settimeout(90)
        if udp:
            listener.recv(1)
        else:
            listener.accept()
    sys.exit(0)

for mode in (["listen", "udp"] if os.name == "nt" else ["listen", "udp", "ignore"]):
    with subprocess.Popen([sys.executable, __file__, mode], stdout=subprocess.PIPE,
                          text=True) as server:
        try:
            port = server.stdout.readline().strip()
            assert port.isdecimal(), port
            command = [sys.argv[1], "stop", port + ("/udp" if mode == "udp" else ""), "--json"]
            if os.name == "nt" or mode == "ignore":
                command.append("--force")
            planned = subprocess.run(command, capture_output=True, text=True, timeout=60)
            plan = json.loads(planned.stdout)
            assert len(plan.get("targets", [])) == 1, plan
            assert plan["targets"][0]["process"]["pid"] == server.pid, plan
            assert server.poll() is None
            subprocess.run([*command, "--yes", "--expect", plan["plan_id"]],
                           check=True, timeout=90)
            server.wait(timeout=5)
            with socket.socket(type=socket.SOCK_DGRAM if mode == "udp" else socket.SOCK_STREAM) as probe:
                probe.bind(("127.0.0.1", int(port)))
        finally:
            server.kill()

# Hidden owners and shared listeners must produce an empty plan.
fixtures = [[sys.executable, __file__, "share"]]
if sys.platform == "darwin":
    fixtures.append(["sudo", "-n", sys.executable, __file__, "listen"])
for fixture in fixtures:
    with subprocess.Popen(fixture, stdout=subprocess.PIPE,
                          text=True) as binder:
        try:
            port = binder.stdout.readline().strip()
            assert port.isdecimal(), port
            refused = subprocess.run([sys.argv[1], "stop", port, "--force", "--json"],
                                     capture_output=True, text=True, timeout=60)
            report = json.loads(refused.stdout)
            assert not report["targets"] and report["results"][0]["status"] == "refused", report
            with socket.create_connection(("127.0.0.1", int(port)), timeout=5):
                pass
            binder.wait(timeout=5)
        finally:
            binder.kill()

if sys.platform == "darwin":
    # A wildcard and a loopback listener can coexist on the same port on macOS.
    command = [sys.executable, __file__, "overlap"]
    pipes = dict(stdin=subprocess.PIPE, stdout=subprocess.PIPE, text=True)
    with subprocess.Popen([*command, "0.0.0.0", "0"], **pipes) as wildcard:
        try:
            port = wildcard.stdout.readline().strip()
            assert port.isdecimal(), port
            with subprocess.Popen([*command, "127.0.0.1", port], **pipes) as local:
                try:
                    assert local.stdout.readline().strip() == port
                    result = subprocess.run([sys.argv[1], "stop", port, "--force", "--json"],
                                            capture_output=True, text=True, timeout=60)
                    plan = json.loads(result.stdout)
                    assert not plan["targets"], plan
                    assert plan["results"][0]["error"]["code"] == "ambiguous_owner", plan
                finally:
                    local.kill()
        finally:
            wildcard.kill()
