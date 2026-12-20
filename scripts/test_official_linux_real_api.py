#!/usr/bin/env python3
"""Run the installed official RustDesk Linux CLI against an actual local API process."""

import base64
import json
import os
from pathlib import Path
import secrets
import shutil
import subprocess
import sys
import tempfile
import time
from urllib.error import URLError
from urllib.request import Request, urlopen
import socket


def available_port():
    with socket.socket(socket.AF_INET, socket.SOCK_STREAM) as sock:
        sock.bind(("127.0.0.1", 0))
        return sock.getsockname()[1]


def client_cli(*args):
    completed = subprocess.run(
        ["rustdesk", *args],
        capture_output=True, text=True, timeout=40, check=False,
        env=os.environ.copy(),
    )
    result = (completed.stdout + completed.stderr).strip()
    if completed.returncode:
        raise AssertionError(
            f"Official RustDesk {args[0]} returned {completed.returncode}: {result[-500:]}"
        )
    return result


def wait_for_api(url, process):
    deadline = time.monotonic() + 50
    while time.monotonic() < deadline:
        if process.poll() is not None:
            raise RuntimeError("API process terminated during startup")
        try:
            with urlopen(url + "/_admin/", timeout=3) as response:
                if response.status == 200:
                    return
        except (OSError, URLError):
            pass
        time.sleep(0.25)
    raise TimeoutError("API management page was not ready")


def api_request(url, path, payload):
    request = Request(
        url + path, data=json.dumps(payload).encode("utf-8"),
        headers={"Content-Type": "application/json"}, method="POST",
    )
    with urlopen(request, timeout=8) as response:
        return response.read().decode("utf-8")


def fixture_query(sql, **params):
    fixture = os.environ
    if (fixture.get("RUSTDESK_API_GORM_TYPE") != "postgresql"
            or fixture.get("RUSTDESK_API_POSTGRESQL_HOST") != "127.0.0.1"
            or fixture.get("RUSTDESK_API_POSTGRESQL_DBNAME") != "rustdesk_ci_native_client"):
        raise RuntimeError("The native API test requires its isolated TimescaleDB fixture")
    psql_env = {key: value for key, value in fixture.items() if not key.startswith("PG")}
    psql_env["PGPASSWORD"] = fixture["RUSTDESK_API_POSTGRESQL_PASSWORD"]
    args = [
        "psql", "-X", "-w", "-qAt", "-v", "ON_ERROR_STOP=1",
        "-h", "127.0.0.1", "-p", fixture["RUSTDESK_API_POSTGRESQL_PORT"],
        "-U", fixture["RUSTDESK_API_POSTGRESQL_USER"], "-d", "rustdesk_ci_native_client",
    ]
    for name, value in params.items():
        args.extend(["-v", f"{name}={value}"])
    result = subprocess.run(args, input=sql, capture_output=True, text=True,
                            env=psql_env, timeout=15, check=False)
    if result.returncode != 0:
        raise AssertionError("PostgreSQL fixture query failed")
    output = result.stdout.strip()
    return tuple(json.loads(output)) if output else None


def issue_isolated_token():
    token = secrets.token_urlsafe(32)
    admin = fixture_query(
        """INSERT INTO user_tokens (user_id, token, expired_at)
        SELECT id, :'token', EXTRACT(EPOCH FROM now() + INTERVAL '30 minutes')::bigint
        FROM users WHERE username='admin' RETURNING json_build_array(user_id);""",
        token=token,
    )
    if admin is None:
        raise AssertionError("API did not create the isolated administrator account")
    return admin[0], token


def main():
    if os.geteuid() != 0:
        raise RuntimeError("Installed RustDesk Linux CLI commands require administrator privileges")
    if len(sys.argv) != 2:
        raise SystemExit("Usage: test_official_linux_real_api.py /path/to/apimain")
    binary = Path(sys.argv[1]).resolve()
    if not binary.is_file():
        raise FileNotFoundError(binary)
    if fixture_query("""SELECT json_build_array(
        (SELECT count(*) FROM pg_extension WHERE extname='timescaledb'),
        (SELECT count(*) FROM information_schema.tables
         WHERE table_schema='public' AND table_type='BASE TABLE'));""") != (1, 0):
        raise AssertionError("Native smoke test requires a fresh TimescaleDB fixture")
    source = Path(__file__).resolve().parents[1]
    port = available_port()
    url = f"http://127.0.0.1:{port}"
    with tempfile.TemporaryDirectory(prefix="rustdesk-official-client-api-") as directory:
        root = Path(directory)
        shutil.copytree(source / "conf", root / "conf")
        shutil.copytree(
            source / "resources", root / "resources",
            ignore=shutil.ignore_patterns("node_modules", ".git"),
        )
        (root / "data").mkdir()
        (root / "runtime").mkdir()
        config = root / "conf/config.yaml"
        original = 'api-addr: "0.0.0.0:21114"'
        contents = config.read_text(encoding="utf-8")
        if original not in contents:
            raise AssertionError("Standard API listen address is missing")
        config.write_text(
            contents.replace(original, f'api-addr: "127.0.0.1:{port}"'),
            encoding="utf-8",
        )
        env = os.environ.copy()
        env.update({
            "REQUIRE_DEVICE_DEPLOYMENT": "Y",
            "RUSTDESK_API_INTERNAL_KEY": secrets.token_urlsafe(32),
        })
        logpath = root / "api.log"
        with logpath.open("wb") as stream:
            process = subprocess.Popen(
                [str(binary), "--config", "./conf/config.yaml"],
                cwd=root, env=env, stdout=stream, stderr=subprocess.STDOUT,
            )
            try:
                wait_for_api(url, process)
                admin_id, token = issue_isolated_token()
                client_cli("--option", "api-server", url)
                if client_cli("--option", "api-server").strip() != url:
                    raise AssertionError("Official client did not retain the local API address")
                device_id = client_cli("--get-id").strip()
                if not (6 <= len(device_id) <= 253):
                    raise AssertionError("Official client returned an invalid device ID")
                result = client_cli("--deploy", "--token", token)
                if "Device deployed." not in result:
                    raise AssertionError("Official deployment did not return success")
                row = fixture_query(
                    "SELECT json_build_array(uuid, public_key, owner_user_id, status) "
                    "FROM device_deployments WHERE device_id = :'device_id';",
                    device_id=device_id,
                )
                if row is None or row[2:] != (admin_id, "approved"):
                    raise AssertionError("Official deployment did not create the expected database row")
                if len(base64.b64decode(row[0])) < 8 or len(base64.b64decode(row[1])) != 32:
                    raise AssertionError("Official client supplied an invalid identity")
                created = fixture_query(
                    "SELECT json_build_array(uuid, user_id) FROM peers WHERE id = :'device_id';",
                    device_id=device_id,
                )
                if created != (row[0], admin_id):
                    raise AssertionError("Deployment did not create the owned device inventory")
                result = client_cli("--deploy", "--token", token)
                if "Device deployed." not in result:
                    raise AssertionError("Repeated deployment was not idempotent")

                result = client_cli(
                    "--assign", "--token", token, "--device_name", "CI Office",
                )
                if "Done!" not in result:
                    raise AssertionError("Official assignment before sysinfo did not succeed")
                registered = fixture_query(
                    "SELECT json_build_array(uuid, hostname, user_id) FROM peers WHERE id = :'device_id';",
                    device_id=device_id,
                )
                deployment = fixture_query(
                    "SELECT json_build_array(uuid, public_key, owner_user_id, status) "
                    "FROM device_deployments WHERE device_id = :'device_id';",
                    device_id=device_id,
                )
                if registered != (row[0], "CI Office", admin_id) or deployment != row:
                    raise AssertionError("Official assignment did not preserve device identity and owner")

                response = api_request(url, "/api/sysinfo", {
                    "id": device_id, "uuid": row[0], "hostname": "CI Office",
                    "os": "Linux", "version": "1.5.1",
                })
                if response != "SYSINFO_UPDATED":
                    raise AssertionError(f"Approved device sysinfo request was rejected: {response!r}")
                print(
                    "Official Linux 1.5.1 client: actual API deployment and direct assignment passed; "
                    "owned inventory, identity, repeated deployment and sysinfo verified."
                )
            except Exception:
                stream.flush()
                print(
                    f"\nAPI output:\n{logpath.read_text(errors='replace')[-3500:]}",
                    file=sys.stderr,
                )
                raise
            finally:
                if process.poll() is None:
                    process.terminate()
                    try:
                        process.wait(timeout=8)
                    except subprocess.TimeoutExpired:
                        process.kill()
                        process.wait(timeout=8)


if __name__ == "__main__":
    main()
