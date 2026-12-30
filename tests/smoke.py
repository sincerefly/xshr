#!/usr/bin/env python3
"""Disposable CLI/server smoke test; add --browser for a local TLS reverse proxy."""
import argparse
import hashlib
import http.client
import json
import os
from pathlib import Path
import secrets
import shutil
import socket
import ssl
import subprocess
import tempfile
import threading
import time
import urllib.error
import urllib.request
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

ROOT = Path(__file__).resolve().parents[1]
parser = argparse.ArgumentParser()
parser.add_argument("--binary", default=str(ROOT / "xshr"))
parser.add_argument("--browser", action="store_true")
parser.add_argument("--compose", action="store_true")
parser.add_argument("--screenshot")
parser.add_argument("--expiry", action="store_true")
args = parser.parse_args()
binary = str(Path(args.binary).resolve())

def port():
    with socket.socket() as s:
        s.bind(("127.0.0.1", 0))
        return s.getsockname()[1]

def status(url):
    try:
        with urllib.request.urlopen(url, timeout=3) as response:
            return response.status
    except urllib.error.HTTPError as e:
        return e.code

with tempfile.TemporaryDirectory(prefix="xshr-smoke-") as temp:
    d = Path(temp)
    backend = port()
    origin = f"http://127.0.0.1:{backend}"
    public = origin
    proxy = None
    if args.browser:
        cert, key = d / "cert.pem", d / "key.pem"
        subprocess.run(["openssl", "req", "-x509", "-newkey", "rsa:2048", "-nodes",
                        "-days", "1", "-subj", "/CN=localhost", "-addext",
                        "subjectAltName=DNS:localhost", "-keyout", str(key), "-out",
                        str(cert)], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, check=True)

        class Proxy(BaseHTTPRequestHandler):
            def log_message(self, *a):
                pass  # URLs can contain share keys.
            def do_GET(self):
                conn = http.client.HTTPConnection("127.0.0.1", backend, timeout=15)
                try:
                    conn.request("GET", self.path, headers={k: v for k, v in self.headers.items()
                                 if k.lower() not in ("host", "connection", "accept-encoding")})
                    r = conn.getresponse()
                    data = r.read()
                    self.send_response(r.status)
                    for k, v in r.getheaders():
                        if k.lower() not in ("connection", "transfer-encoding", "content-length"):
                            self.send_header(k, v)
                    self.send_header("Content-Length", str(len(data)))
                    self.end_headers()
                    self.wfile.write(data)
                finally:
                    conn.close()
        proxy = ThreadingHTTPServer(("127.0.0.1", 0), Proxy)
        ctx = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
        ctx.load_cert_chain(cert, key)
        proxy.socket = ctx.wrap_socket(proxy.socket, server_side=True)
        threading.Thread(target=proxy.serve_forever, daemon=True).start()
        public = f"https://localhost:{proxy.server_port}"

    token, admin = secrets.token_urlsafe(32), secrets.token_urlsafe(32)
    (d / "cookie").write_bytes(secrets.token_bytes(32))
    (d / "cookie").chmod(0o444)  # private temporary parent, bind-mounted read-only for container UID
    config = {
        "listen": "0.0.0.0:8080" if args.compose else f"127.0.0.1:{backend}",
        "public_url": public, "data_dir": "/data" if args.compose else str(d/"data"),
        "cookie_secret_file": "/run/secrets/xshr-cookie" if args.compose else str(d/"cookie"),
        "min_free_bytes": 0, "gc_interval": "1s",
        "admin_token_hash": hashlib.sha256(admin.encode()).hexdigest(),
        "spaces": {"example": {"tokens": [{"id": "smoke", "hash": hashlib.sha256(token.encode()).hexdigest()}],
                                "default_ttl": "7d", "max_ttl":"30d", "allow_scripts":True}},
    }
    (d/"server.local.yaml").write_text(json.dumps(config))
    (d/"server.local.yaml").chmod(0o444)
    env = dict(os.environ, XSHR_SERVER=origin, XSHR_SPACE="example", XSHR_TOKEN=token, XSHR_ADMIN_TOKEN=admin)
    env.pop("XSHR_PUBLIC_URL", None)
    # Do not inherit an unrelated user's client configuration.
    env["XDG_CONFIG_HOME"] = str(d/"client-config")
    env["HOME"] = str(d)
    def cli(*a):
        p = subprocess.run([binary, *a, "--json"], env=env, capture_output=True)
        if p.returncode:
            raise RuntimeError("CLI failed: " + a[0])
        return json.loads(p.stdout)
    proc = None
    compose = None
    if args.compose:
        (d/"secrets").mkdir()
        shutil.copyfile(d/"cookie", d/"secrets/xshr-cookie")
        (d/"secrets/xshr-cookie").chmod(0o444)
        cfg = (ROOT/"deploy/compose.yaml").read_text().replace("image: ${XSHR_IMAGE:-ghcr.io/sincerefly/xshr:v0.1.1}", f"build:\n      context: {json.dumps(str(ROOT))}\n    image: xshr:smoke-{d.name}").replace("127.0.0.1:8080:8080", f"127.0.0.1:{backend}:8080")
        (d/"compose.yaml").write_text(cfg)
        compose = ["docker", "compose", "-p", "xshr-smoke-"+secrets.token_hex(4), "-f", str(d/"compose.yaml")]
    def start():
        global proc
        if compose:
            subprocess.run(compose+["up","-d","--build"],check=True)
        else:
            proc = subprocess.Popen([binary,"serve","--config",str(d/"server.local.yaml")],env=env,stdout=subprocess.DEVNULL,stderr=subprocess.DEVNULL)
        for _ in range(100):
            try:
                if status(origin+"/readyz")==200:
                    return
            except OSError:
                pass
            time.sleep(.2)
        raise RuntimeError("server not ready")
    def stop():
        global proc
        if compose:
            subprocess.run(compose+["stop"],check=True)
        elif proc:
            proc.terminate()
            proc.wait(timeout=35)
            proc = None
    def local_url(url):
        return url.replace(public, origin, 1)
    def check_key(url, expected):
        # With HTTPS configured, the Secure cookie cannot be replayed on HTTP.
        # Use Bearer auth against the loopback backend for raw content.
        from urllib.parse import urlsplit, parse_qs
        u=urlsplit(local_url(url))
        key=parse_qs(u.query)["key"][0]
        req=urllib.request.Request(origin+u.path,headers={"Authorization":"Bearer "+key})
        try:
            with urllib.request.urlopen(req,timeout=5) as res:
                assert res.status==expected
        except urllib.error.HTTPError as e:
            assert e.code==expected
    try:
        start()
        expiring = None
        if args.expiry:
            expiry_doc=d/"expiry.md"
            expiry_doc.write_text("# Expiry fixture")
            expiring=cli("publish",str(expiry_doc),"--ttl","1m")
            expiry_start=time.monotonic()
        assert cli("doctor")["publish_ready"]
        md=d/"report.md"
        md.write_text("# Synthetic report\n\nA disposable smoke test.")
        m=cli("publish",str(md),"--ttl","1m")
        assert status(local_url(m["url"]).split("?")[0])==404
        check_key(m["url"],200)
        md.write_text("# Updated report")
        updated=cli("update",m["id"],str(md))
        assert updated["id"]==m["id"] and "url" not in updated
        check_key(m["url"],200)
        stop()
        start()
        check_key(m["url"],200)
        new=cli("rotate",m["id"])
        check_key(m["url"],404)
        check_key(new["url"],200)
        cli("delete",m["id"])
        check_key(new["url"],404)
        if args.browser:
            report=cli("publish",str(ROOT/"tests/fixtures/report"),"--template","report")
            app=cli("publish",str(ROOT/"tests/fixtures/app"),"--template","none")
            md.write_text("# Markdown smoke\n\n[External](https://example.com/) [HTTP](http://example.com/) [relative](./b.md#sec) [unsafe](../b.md) visit www.example.com\n\n- [x] done\n- [ ] todo\n\n```go\npackage main\n```")
            notes=cli("publish",str(md),"--template","report")
            benv=dict(os.environ,XSHR_REPORT_URL=report["url"],XSHR_APP_URL=app["url"],XSHR_MARKDOWN_URL=notes["url"],XSHR_TEST_TLS="1")
            if args.screenshot:
                demo=cli("publish",str(ROOT/"examples/incident-report"),"--entry","index.html","--template","report","--style","light")
                benv["XSHR_EXAMPLE_URL"]=demo["url"]
                benv["XSHR_SCREENSHOT"]=args.screenshot
            subprocess.run(["node",str(ROOT/"tests/browser-smoke.cjs")],env=benv,check=True)
            cli("delete",report["id"]);cli("delete",app["id"]);cli("delete",notes["id"])
            if args.screenshot: cli("delete",demo["id"])
        if expiring:
            time.sleep(max(0, 62-(time.monotonic()-expiry_start)))
            check_key(expiring["url"],404)
        cli("gc")
        if expiring:
            assert not any(item["id"]==expiring["id"] for item in cli("list")["items"])
        print("CLI lifecycle smoke passed")
    finally:
        if compose:
            subprocess.run(compose+["down","-v"],check=False)
        elif proc:
            stop()
        if proxy:
            proxy.shutdown()
            proxy.server_close()
