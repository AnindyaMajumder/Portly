"""Exercise the release CLI against our own TCP listener on macOS and Windows."""
import base64
import json
import os
import socket
import subprocess
import sys

if sys.argv[1] == "receive":
    with socket.fromshare(base64.b64decode(sys.stdin.readline())) as listener:
        print(listener.getsockname()[1], flush=True)
        listener.settimeout(90)
        listener.accept()
    sys.exit(0)

if sys.argv[1] == "share":
    with socket.socket() as listener:
        listener.bind(("127.0.0.1", 0))
        listener.listen()
        with subprocess.Popen([sys.executable, __file__, "receive"],
                              stdin=subprocess.PIPE, text=True) as child:
            child.stdin.write(base64.b64encode(listener.share(child.pid)).decode() + "\n")
            child.stdin.flush()
            child.wait(timeout=95)
    sys.exit(0)

if sys.argv[1] == "listen":
    with socket.socket() as listener:
        listener.bind(("127.0.0.1", 0))
        listener.listen()
        print(listener.getsockname()[1], flush=True)
        listener.accept()
    sys.exit(0)

with subprocess.Popen([sys.executable, __file__, "listen"], stdout=subprocess.PIPE,
                      text=True) as server:
    try:
        port = server.stdout.readline().strip()
        assert port.isdecimal(), port
        command = [sys.argv[1], "stop", port, "--json"]
        if os.name == "nt":
            command.append("--force")
        planned = subprocess.run(command, capture_output=True, text=True, timeout=60)
        plan = json.loads(planned.stdout)
        assert len(plan.get("targets", [])) == 1, plan
        assert plan["targets"][0]["process"]["pid"] == server.pid, plan
        assert server.poll() is None
        subprocess.run([*command, "--yes", "--expect", plan["plan_id"]],
                       check=True, timeout=90)
        server.wait(timeout=5)
        with socket.socket() as probe:
            probe.bind(("127.0.0.1", int(port)))
    finally:
        server.kill()

if os.name == "nt":
    with subprocess.Popen([sys.executable, __file__, "share"], stdout=subprocess.PIPE,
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
