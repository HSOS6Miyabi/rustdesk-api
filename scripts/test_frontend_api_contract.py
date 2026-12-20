#!/usr/bin/env python3
"""Check the HTTP contracts used by the browser clients against a fresh API database."""

import base64
import contextlib
import json
import os
from pathlib import Path
import re
import secrets
import shutil
import signal
import socket
import threading
import subprocess
import sys
import tempfile
import time
import urllib.error
import urllib.parse
import urllib.request

ROOT = Path(__file__).resolve().parents[1]
PREFIX = "/api/admin"


def check(value, message):
    if not value:
        raise AssertionError(message)


def backend_routes():
    routes = set()
    func = re.compile(r"(?m)^func\s+(\w+)\s*\(([^)]*)\)\s*\{")
    group = re.compile(r"(\w+)\s*:?=\s*(\w+)\.Group\(\"([^\"]+)\"\)")
    alias = re.compile(r"(\w+)\s*:?=\s*(\w+)\.Use\(")
    method = re.compile(r'\b(\w+)\.(GET|POST|PUT|PATCH|DELETE|OPTIONS)\("([^"]+)"')
    for path in (ROOT / "http/router/admin.go", ROOT / "http/controller/admin/device_deployment.go"):
        source = path.read_text(encoding="utf-8")
        for item in func.finditer(source):
            name = item.group(1)
            if not (name.endswith("Bind") or name == "Init" and path.name == "admin.go"):
                continue
            depth = 1
            end = item.end()
            while depth and end < len(source):
                depth += (source[end] == "{") - (source[end] == "}")
                end += 1
            variables = {item.group(2).split()[0]: "" if name == "Init" else PREFIX}
            for line in source[item.end():end-1].splitlines():
                for match in group.finditer(line):
                    child, parent, suffix = match.groups()
                    if parent in variables:
                        variables[child] = variables[parent] + suffix
                for match in alias.finditer(line):
                    child, parent = match.groups()
                    if parent in variables:
                        variables[child] = variables[parent]
                for match in method.finditer(line):
                    parent, verb, suffix = match.groups()
                    if parent in variables:
                        routes.add((verb, variables[parent] + suffix))
    return routes


def browser_routes():
    routes = set()
    pages = {}
    for path in (ROOT / "resources/admin/app.js", ROOT / "resources/web2/app.js"):
        code = path.read_text(encoding="utf-8")
        for match in re.finditer(
            r'''request\(\s*["'](/[^"']+)["']\s*(?:,\s*["'](GET|POST|PATCH|PUT|DELETE)["'])?''', code
        ):
            uri, method = match.groups()
            routes.add((method or "GET", PREFIX + uri.split("?")[0]))
        for match in re.finditer(
            r'''(?m)^\s*(\w+):\s*\{[^\n]*?endpoint:"([^"]+)"''', code
        ):
            pages[match.group(1)] = match.group(2)
    readonly = {"deployed", "trash", "myconnections", "mytransfers", "myalarms",
                "alarms", "operations", "myloginlogs", "loginlogs", "connections",
                "transfers", "notifications", "activeSessions", "disconnectHistory", "sessions",
                "mysessions", "myactiveSessions", "myDisconnectHistory"}
    for page, endpoint in pages.items():
        uri = PREFIX + "/" + endpoint
        routes.add(("GET", uri + "/list"))
        if page not in readonly:
            if page != "mydevices":
                routes.add(("POST", uri + "/create"))
            if page not in ("invitations", "apiTokens"):
                routes.add(("POST", uri + "/update"))
                routes.add(("POST", uri + "/delete"))
    # The legacy WebClient sends two additional API requests outside the
    # administration URL prefix. Keep their HTTP methods in the inventory.
    legacy=(ROOT / "resources/web/js/src/ljw.js").read_text(encoding="utf-8")
    for match in re.finditer(r'fetch\(apiserver\s*\+\s*"(/api/[^"]+)"\s*,\s*\{\s*method:\s*["\'](\w+)["\']', legacy):
        routes.add((match.group(2).upper(), match.group(1)))
    for endpoint in ("address_book", "address_book_collection", "tag"):
        for operation in ("list", "create", "update", "delete"):
            routes.add(("GET" if operation == "list" else "POST",
                        PREFIX + "/my/" + endpoint + "/" + operation))
    extra = {
        "GET": ("/audit/export", "/client_builder/tasks/:id/download", "/my/group/members",
                "/my/group/anchors", "/group/members", "/group/anchors",
                "/address_book/export", "/my/address_book/export", "/my/peer/list"),
        "POST": ("/my/group/members/batch", "/my/group/anchors", "/group/members/batch",
                 "/group/anchors", "/address_book/import", "/my/address_book/import",
                 "/my/address_book/trash/batchRestore", "/my/address_book/trash/batchPurge",
                 "/my/address_book/trash/restore", "/my/address_book/trash/purge",
                 "/address_book/trash/batchRestore", "/address_book/trash/batchPurge",
                 "/address_book/trash/restore", "/address_book/trash/purge",
                 "/settings/overrides/reset", "/mfa/disable", "/mfa/recovery/regenerate",
                 "/my/peer/update", "/my/peer/delete", "/peer/transfer"),
        "PATCH": ("/settings/overrides",),
    }
    for verb, paths in extra.items():
        routes.update((verb, PREFIX + path) for path in paths)
    routes = {x for x in routes if not x[1].endswith("/client_builder/tasks/")}
    dynamic_routes = {
        PREFIX + "/user/detail/": PREFIX + "/user/detail/:id",
        PREFIX + "/user/relations/": PREFIX + "/user/relations/:id",
    }
    routes = {(method, dynamic_routes.get(uri, uri)) for method, uri in routes}
    return routes, pages


class Client:
    def __init__(self, url, token=""):
        self.url, self.token, self.count = url, token, 0

    def send(self, method, path, body=None, raw=False):
        uri = path if path.startswith("/api/") else PREFIX + path
        headers = {"Accept": "application/json", "Accept-Language": "zh-CN"}
        if self.token:
            headers["api-token"] = self.token
            if uri.startswith("/api/") and not uri.startswith(PREFIX + "/"):
                headers["Authorization"] = "Bearer " + self.token
        if body is not None:
            headers["Content-Type"] = "application/json"
        request = urllib.request.Request(
            self.url + uri, method=method, headers=headers,
            data=json.dumps(body).encode() if body is not None else None
        )
        try:
            with urllib.request.urlopen(request, timeout=7) as reply:
                status, payload = reply.status, reply.read(2_000_000)
                content_type = reply.headers.get("Content-Type", "")
        except urllib.error.HTTPError as error:
            status, payload = error.code, error.read(2_000_000)
            content_type = error.headers.get("Content-Type", "")
        self.count += 1
        check(status < 500, f"{method} {uri} returned HTTP {status}")
        if raw:
            return status, payload
        check(status != 404 or payload.startswith(b"{"), f"Unregistered API: {method} {uri}")
        check("json" in content_type or payload.startswith(b"{"),
              f"Unexpected response type for {method} {uri}: HTTP {status}")
        try:
            return status, json.loads(payload)
        except (ValueError, UnicodeDecodeError):
            raise AssertionError(f"Invalid JSON from {method} {uri}")

    def success(self, method, path, body=None):
        status, value = self.send(method, path, body)
        check(status == 200 and value.get("code") == 0,
              f"{method} {path}: HTTP {status}, {value.get('message', value.get('error'))}")
        return value.get("data")


@contextlib.contextmanager
def live_server(binary, directory, port):
    logfile = open(directory / "api-test.log", "ab", buffering=0)
    process = subprocess.Popen([str(binary)], cwd=directory, stdout=logfile,
                               stderr=subprocess.STDOUT, start_new_session=True)
    url = f"http://127.0.0.1:{port}"
    try:
        for _ in range(120):
            if process.poll() is not None:
                raise AssertionError("The test API exited during startup")
            try:
                with urllib.request.urlopen(url + PREFIX + "/config/admin", timeout=.5) as reply:
                    if reply.status == 200:
                        break
            except (urllib.error.URLError, TimeoutError):
                time.sleep(.1)
        else:
            raise AssertionError("The test API failed to start")
        yield Client(url)
    finally:
        if process.poll() is None:
            process.send_signal(signal.SIGTERM)
            try:
                process.wait(timeout=60)
            except subprocess.TimeoutExpired:
                process.kill()
                process.wait(timeout=5)
        logfile.close()


def install(directory):
    check(os.environ.get("RUSTDESK_API_GORM_TYPE") == "postgresql"
          and os.environ.get("RUSTDESK_API_POSTGRESQL_HOST") == "127.0.0.1"
          and os.environ.get("RUSTDESK_API_POSTGRESQL_DBNAME") == "rustdesk_ci_http_contract",
          "The API contract requires its isolated TimescaleDB fixture")
    shutil.copytree(ROOT / "conf", directory / "conf")
    (directory / "data").mkdir()
    (directory / "runtime").mkdir()
    (directory / "resources").symlink_to(ROOT / "resources", target_is_directory=True)
    def free_port():
        with socket.socket(socket.AF_INET, socket.SOCK_STREAM) as sock:
            sock.bind(("127.0.0.1", 0))
            return sock.getsockname()[1]
    port = free_port()
    id_console_port = free_port()
    while id_console_port >= 65534 or id_console_port == port:
        id_console_port = free_port()
    relay_console_port = free_port()
    while relay_console_port in (port, id_console_port, id_console_port + 1):
        relay_console_port = free_port()
    path = directory / "conf/config.yaml"
    source = path.read_text()
    check('"0.0.0.0:21114"' in source, "Unexpected listener configuration")
    check("id-server-port: 21116" in source and "relay-server-port: 21117" in source,
          "Cannot configure isolated RustDesk management ports")
    source = source.replace('"0.0.0.0:21114"', f'"127.0.0.1:{port}"')
    source = source.replace("id-server-port: 21116",
                            f"id-server-port: {id_console_port + 1}")
    source = source.replace("relay-server-port: 21117",
                            f"relay-server-port: {relay_console_port}")
    path.write_text(source)
    return port, id_console_port, relay_console_port



@contextlib.contextmanager
def console_protocol_servers(id_port, relay_port):
    """Exercise the actual HTTP-to-TCP path using controlled RustDesk console replies."""
    closed = threading.Event()
    ready = []
    threads = []

    def serve(listener, target):
        while not closed.is_set():
            try:
                connection, _ = listener.accept()
            except socket.timeout:
                continue
            except OSError:
                return
            with connection:
                connection.settimeout(2)
                try:
                    command = connection.recv(4096).decode("utf-8", "replace").strip()
                    name, _, option = command.partition(" ")
                    if target == "id":
                        replies = {
                            "always-use-relay": "ALWAYS_USE_RELAY: true\n",
                            "must-login": "MUST_LOGIN: false\n",
                            "relay-servers": "relay-1.example.test:21117\nrelay-2.example.test:21117\n",
                            "ip-blocker": "1\n192.0.2.7: 2/9s 3/12s\n",
                            "ip-changes": "1\n123456: 11s [\"192.0.2.1\", \"192.0.2.2\"]\n",
                            "punch-requests": "2026-11-12T01:01:01Z 192.0.2.1 -> 123456@192.0.2.2\n",
                            "reload-geo": "GeoLite2 country data reload requested\n",
                        }
                    else:
                        replies = {
                            "usage": "192.0.2.5: 80s 12.50MB 160kb/s 40kb/s 25kb/s\n",
                            "limit-speed": "12.5Mb/s\n",
                            "blacklist": "192.0.2.7\n198.51.100.2\n",
                            "blocklist": "false\n" if option else "203.0.113.4\n",
                            "h": "usage(u)\nlimit-speed(ls) [value(Mb/s)]\n",
                        }
                    # RustDesk uses an empty response to acknowledge most changes.
                    if option and name in ("always-use-relay", "must-login", "relay-servers",
                                            "limit-speed", "blacklist-add", "blacklist-remove",
                                            "blocklist-add", "blocklist-remove"):
                        reply = ""
                    else:
                        reply = replies.get(name, "")
                    connection.sendall(reply.encode("utf-8"))
                except (OSError, ValueError):
                    continue

    try:
        for port, target in ((id_port, "id"), (relay_port, "relay")):
            listener = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
            listener.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
            listener.bind(("127.0.0.1", port))
            listener.listen(16)
            listener.settimeout(0.2)
            ready.append(listener)
            thread = threading.Thread(target=serve, args=(listener, target), daemon=True)
            thread.start()
            threads.append(thread)
        yield
    finally:
        closed.set()
        for listener in ready:
            listener.close()
        for thread in threads:
            thread.join(timeout=2)


def verify_rustdesk_console_contract(admin, ordinary):
    """Test authenticated HTTP requests, socket replies and typed result rendering."""
    def execute(target, command, option=""):
        return admin.success("POST", "/rustdesk/execute",
                             {"target": target, "cmd": command, "option": option})

    relay = execute("21115", "relay-servers")
    check(relay.get("kind") == "list" and relay.get("count") == 2
          and relay["rows"][0]["address"] == "relay-1.example.test:21117",
          "ID server relay entries were not parsed")
    for name, expected in (("always-use-relay", True), ("must-login", False)):
        status = execute("21115", name)
        check(status.get("kind") == "boolean" and status.get("active") is expected,
              f"{name} did not return its current state")
    blockers = execute("21115", "ip-blocker")
    check(blockers.get("kind") == "table" and blockers.get("total") == 1
          and blockers.get("rows"), "ID server IP blocking records were not parsed")
    usage = execute("21117", "usage")
    check(usage.get("kind") == "usage" and usage.get("count") == 1
          and usage["rows"][0]["address"] == "192.0.2.5"
          and usage["rows"][0]["megabytes"] == "12.50",
          "Relay usage statistics were not parsed")
    limit = execute("21117", "limit-speed")
    check(limit.get("kind") == "metric" and limit.get("value") == 12.5
          and limit.get("unit") == "Mb/s", "Relay speed setting was not parsed")
    current = execute("21117", "blocklist", "203.0.113.4")
    check(current.get("kind") == "boolean" and current.get("active") is False,
          "The relay IP membership response was not parsed")
    update = execute("21117", "limit-speed", "15")
    check(update.get("kind") == "notice", "A successful mutation was incorrectly reported")
    legacy = admin.success("POST", "/rustdesk/sendCmd",
                           {"target": "21115", "cmd": "always-use-relay", "option": ""})
    check("ALWAYS_USE_RELAY" in legacy, "The compatible server command endpoint changed behavior")
    for path in ("/rustdesk/execute", "/rustdesk/sendCmd"):
        _, reply = ordinary.send("POST", path,
                                 {"target": "21115", "cmd": "always-use-relay", "option": ""})
        check(reply.get("code") != 0,
              f"An ordinary account could access protected server controls: {path}")


def verify_personal_session_contract(admin, account, other, username, password, user_id, device_id):
    """Verify account isolation and revocation against a running application and database."""
    personal = account.success("GET", "/my/user_token/list?page=1&page_size=20")
    check(personal["list"] and all(row.get("user_id") == user_id for row in personal["list"]),
          "Personal login sessions are not restricted to the current account")
    current = next((row for row in personal["list"] if row.get("current")), None)
    check(current is not None and current.get("active"),
          "The current login session is not marked as active")
    check(current.get("login_ip") and current.get("client") == "webadmin"
          and current.get("platform") == "web",
          "The login session is missing the real login IP, client and platform")
    check(all("token" not in row for row in personal["list"]),
          "The login-session API disclosed an access credential")
    admin_sessions = admin.success("GET", "/user_token/list?page=1&page_size=100")
    check(admin_sessions["list"] and all("token" not in x for x in admin_sessions["list"]),
          "The administrator login-session API disclosed an access credential")
    filtered = admin.success("GET", f"/user_token/list?user_id={user_id}&page=1&page_size=100")
    check(filtered["list"] and all(row["user_id"] == user_id for row in filtered["list"]),
          "Administrator session user filter was ignored")
    stranger_sessions = other.success("GET", "/my/user_token/list?page=1&page_size=20")
    check(all(row["user_id"] != user_id for row in stranger_sessions["list"]),
          "Another user can read personal authentication records")
    _, denied = other.send("POST", "/my/user_token/revoke", {"id": current["id"]})
    check(denied.get("code") != 0, "Another account could revoke someone else's login")
    check(account.success("GET", "/user/current")["username"] == username,
          "A denied cross-account revocation destroyed the current login")
    second = Client(account.url)
    login = second.success("POST", "/login",
                           {"username": username, "password": password, "platform": "web"})
    second.token = login["token"]
    sessions = second.success("GET", "/my/user_token/list?page=1&page_size=20")["list"]
    current_second = next((row for row in sessions if row.get("current")), None)
    check(current_second and current_second["id"] != current["id"],
          "A second login is not recorded as a distinct session")
    account.success("POST", "/my/user_token/revoke", {"id": current_second["id"]})
    _, ended = second.send("GET", "/user/current")
    check(ended.get("code") != 0, "The revoked session can still access the API")
    check(account.success("GET", "/user/current")["username"] == username,
          "Revoking a secondary session affected the current login")
    for path in ("/my/session/list", "/my/session/disconnect/list"):
        own = account.success("GET", path + "?page=1&page_size=10")
        stranger = other.success("GET", path + "?page=1&page_size=10")
        check(isinstance(own.get("list"), list) and isinstance(stranger.get("list"), list),
              f"Personal connection records returned an invalid data structure: {path}")
    _, denied = other.send("POST", "/my/session/disconnect",
                           {"device_id": device_id, "conn_id": 77})
    check(denied.get("code") != 0,
          "An unrelated account could end an owner's remote connection")
    _, missing = account.send("POST", "/my/session/disconnect",
                              {"device_id": device_id, "conn_id": 77})
    check(missing.get("code") != 0,
          "The server accepted a disconnect request for a nonexistent connection")
    return second.count


def all_route_requests(client, contracts):
    tested = set()
    invalid_responses = []
    for verb, route in sorted(contracts):
        if route.endswith("/logout"):
            continue
        if route in ("/api/shared-peer", "/api/server-config"):
            continue
        path = route.replace(":id", "0")
        if verb == "GET" and (path.endswith("/export") or path.endswith("/download")):
            client.send(verb, path, raw=True)
            tested.add((verb, route))
            continue
        if verb == "GET":
            params = {"page": "1", "page_size": "5"}
            if path.endswith("/members") or path.endswith("/anchors"):
                params["group_id"] = "1"
            if path.endswith("/lookup"):
                params["username"] = "no-such-user"
            path += "?" + urllib.parse.urlencode(params)
            status, result = client.send(verb, path)
            if route.endswith("/list") and status == 200 and result.get("code") == 0:
                value = result.get("data")
                is_list = isinstance(value, dict) and "list" in value and (
                    value["list"] is None or isinstance(value["list"], list))
                is_contacts = (route.endswith("/contact/list") and isinstance(value, dict)
                               and "incoming" in value and "outgoing" in value)
                if not (is_list or is_contacts):
                    invalid_responses.append((route, str(value)[:200]))
        else:
            client.send(verb, path, {})
        tested.add((verb, route))
    check(not invalid_responses, f"Browser list response mismatches: {invalid_responses}")
    check(len(tested) >= 100, "Too few real browser API calls were tested")
    return len(tested)



def verify_browser_response_shapes(client):
    """Check properties actually accessed by the administration and WebClient screens."""
    contracts = {
        "/config/admin": ("title",),
        "/config/server": ("id_server", "relay_server", "api_server", "key"),
        "/login-options": ("ops", "need_captcha", "disable_pwd"),
        "/contact/list": ("incoming", "outgoing"),
        "/shared_devices/list?page=1&page_size=5": ("list",),
        "/shared_devices/sources": ("sources",),
        "/push/channels": ("list",),
        "/push/history?page=1&page_size=5": ("list", "total"),
        "/notification/settings": ("settings", "catalog"),
        "/notification/list?page=1&page_size=5": ("list", "total"),
        "/mail/settings": ("enabled",),
        "/client_builder/profiles?page=1&page_size=5": ("list",),
        "/client_builder/tasks?page=1&page_size=5": ("list",),
        "/settings/effective": ("items",),
        "/settings/overview": ("summary", "outbox"),
        "/settings/history?limit=5": ("list",),
        "/settings/outbox?category=push": ("list",),
        "/mfa/status": ("enabled",),
        "/mfa/email/status": ("enabled",),
    }
    for path, keys in contracts.items():
        data=client.success("GET",path)
        check(isinstance(data,dict), f"Invalid browser response object: {path}")
        missing=set(keys)-set(data)
        check(not missing, f"Browser response at {path} is missing: {sorted(missing)}")
    device_data=client.success("POST","/geoip/lookup",{
        "ips":["127.0.0.1"],"device_ids":["does-not-exist"]
    })
    check(isinstance(device_data,dict)
          and "locations" in device_data and "device_status" in device_data,
          "Device presence response is incompatible with the browser")



def verify_management_crud(admin, account_id, device_id):
    """Run the management forms with valid request bodies and stored records."""
    suffix=secrets.token_hex(4)
    def rows(endpoint):
        return admin.success("GET",endpoint+"/list?page=1&page_size=100")["list"] or []
    def create(endpoint,body,match="name"):
        result=admin.success("POST",endpoint+"/create",body)
        selected=next((item for item in rows(endpoint) if item.get(match)==body[match]),None)
        if selected is None and isinstance(result,dict):
            selected=next((item for item in rows(endpoint) if item.get("id")==result.get("id")),None)
        check(selected is not None,f"Created record missing from {endpoint}")
        if "enabled" in body:
            check(selected.get("enabled") is body["enabled"],
                  f"Created record has incorrect enabled state at {endpoint}")
            if isinstance(result,dict) and "enabled" in result:
                check(result["enabled"] is body["enabled"],
                      f"Create response has incorrect enabled state at {endpoint}")
        return selected["id"]
    def update(endpoint,record_id,body):
        admin.success("POST",endpoint+"/update",{"id":record_id,**body})
        return rows(endpoint)
    def delete(endpoint,record_id):
        admin.success("POST",endpoint+"/delete",{"id":record_id})

    group=create("/device_group",{"name":"DeviceGroup "+suffix})
    changed=update("/device_group",group,{"name":"RenamedDeviceGroup "+suffix})
    check(any(x["id"]==group and x["name"]=="RenamedDeviceGroup "+suffix for x in changed),
          "Device group edits did not persist")
    policy=create("/device_policy",{"name":"Policy "+suffix,"status":1,
                                    "id_whitelist":device_id})
    changed=update("/device_policy",policy,{"name":"UpdatedPolicy "+suffix,"status":1,
                                             "id_whitelist":device_id})
    check(any(x["id"]==policy and x["name"]=="UpdatedPolicy "+suffix for x in changed),
          "Device policy edits did not persist")
    for endpoint,identity in (
        ("/device_policy/assignment",{"device_id":device_id,"policy_id":policy}),
        ("/device_policy/user_assignment",{"user_id":account_id,"policy_id":policy}),
        ("/device_policy/group_assignment",{"group_id":group,"policy_id":policy}),
    ):
        identifier=create(endpoint,identity,list(identity)[0])
        update(endpoint,identifier,identity)
        delete(endpoint,identifier)
    role=create("/admin_role",{"name":"AdminRole "+suffix,"permissions":"users.view",
                               "scope_type":"global","enabled":False})
    changed=update("/admin_role",role,{"name":"UpdatedAdminRole "+suffix,"permissions":"users.view",
                                      "scope_type":"global","enabled":True})
    check(any(x["id"]==role and x.get("enabled") is True for x in changed),
          "Administrator role could not be enabled")
    assignment=create("/admin_role_assignment",{"user_id":account_id,"role_id":role},"role_id")
    delete("/admin_role_assignment",assignment)
    control=create("/control_role",{"name":"ControlRole "+suffix,
                                   "keyboard":2,"clipboard":1})
    changed=update("/control_role",control,{"name":"UpdatedControlRole "+suffix,
                                           "keyboard":1,"clipboard":2})
    check(any(x["id"]==control and x["keyboard"]==1 for x in changed),
          "Control-role edits did not persist")
    assignment=create("/control_assignment",{"target_type":"device","target_id":device_id,
                                             "role_id":control},"target_id")
    delete("/control_assignment",assignment)
    access=create("/access_rule",{"name":"AccessRule "+suffix,"source_type":"all",
                                  "source_id":0,"target_type":"device","target_id":device_id,
                                  "effect":"allow","enabled":False})
    changed=update("/access_rule",access,{"name":"UpdatedAccessRule "+suffix,"source_type":"all",
                                         "source_id":0,"target_type":"device","target_id":device_id,
                                         "effect":"allow","enabled":True})
    check(any(x["id"]==access and x.get("enabled") is True for x in changed),
          "Connection access rule could not be enabled")
    relay=create("/relay",{"name":"Relay "+suffix,
                           "address":"relay-"+suffix+".example.test:21117",
                           "priority":10,"enabled":True})
    changed=update("/relay",relay,{"name":"UpdatedRelay "+suffix,
                                   "address":"relay-"+suffix+".example.test:21117",
                                   "priority":5,"enabled":True})
    check(any(x["id"]==relay and x["priority"]==5 for x in changed),
          "Relay changes did not persist")
    for endpoint,record in (
        ("/relay",relay),("/access_rule",access),("/control_role",control),
        ("/admin_role",role),("/device_policy",policy),("/device_group",group),
    ):
        delete(endpoint,record)


def verify_share_group_alarm_contract(admin, user, stranger, user_id, device_id, row_id, entry_id):
    public = Client(admin.url)

    def rejected(client, method, path, body=None):
        status, result = client.send(method, path, body)
        check(status != 200 or result.get("code") != 0, f"Unexpected success: {method} {path}")

    def share(client, peer, expire=0):
        return client.success("POST", "/address_book/shareByWebClient", {
            "id": peer, "password_type": "fixed",
            "password": "integration-share-password", "expire": expire,
        })["share_token"]

    def records(client, endpoint="/my/share_record/list"):
        return {row["share_token"]: row for row in
                client.success("GET", endpoint + ("&" if "?" in endpoint else "?") +
                               "page=1&page_size=100")["list"]}

    default_peer = "default-" + secrets.token_hex(4)
    user.success("POST", "/my/address_book/create", {
        "id": default_peer, "hostname": "Shared workstation", "platform": "Linux",
    })
    config = user.success("POST", "/api/server-config", {})
    check(config["peers"][default_peer]["info"]["id"] == default_peer,
          "WebClient address book entry is missing its device ID")
    check(entry_id not in config["peers"], "WebClient default book included another collection")

    rejected(user, "POST", "/address_book/shareByWebClient", {
        "id": default_peer, "password_type": "fixed", "password": "test", "expire": -1,
    })
    first = share(user, default_peer)
    second = share(user, default_peer, 9223372036854775807)
    third = share(user, default_peer)
    foreign_peer = "foreign-" + secrets.token_hex(4)
    stranger.success("POST", "/my/address_book/create", {"id": foreign_peer})
    foreign = share(stranger, foreign_peer)
    own, other = records(user), records(stranger)
    check(set(own) == {first, second, third} and set(other) == {foreign},
          "Share record lists crossed account boundaries")
    check(all(row["user_id"] == user_id for row in own.values()),
          "Share records were assigned to an incorrect owner")
    check(set(records(admin, f"/share_record/list?user_id={user_id}")) == set(own),
          "Administrator share-record owner filter is incorrect")
    for token in (first, second):
        peer = public.success("POST", "/api/shared-peer", {"share_token": token})["peer"]
        check(peer["info"]["id"] == default_peer and peer["info"]["platform"] == "Linux"
              and peer["info"]["hostname"] == "Shared workstation",
              "Shared WebClient device metadata is incomplete")
    rejected(stranger, "POST", "/my/share_record/delete", {"id": own[first]["id"]})
    rejected(user, "POST", "/my/share_record/batchDelete",
             {"ids": [own[first]["id"], other[foreign]["id"]]})
    check(set(records(user)) == set(own), "Rejected share deletion was partially committed")
    user.success("POST", "/my/share_record/delete", {"id": own[first]["id"]})
    rejected(public, "POST", "/api/shared-peer", {"share_token": first})
    user.success("POST", "/my/share_record/batchDelete",
                 {"ids": [own[second]["id"], own[second]["id"], own[third]["id"]]})
    check(not records(user), "Personal bulk share deletion left records")
    admin.success("POST", "/share_record/delete", {"id": other[foreign]["id"]})
    rejected(public, "POST", "/api/shared-peer", {"share_token": foreign})
    a, b = share(user, default_peer), share(user, default_peer)
    current = records(user)
    admin.success("POST", "/share_record/batchDelete",
                  {"ids": [current[a]["id"], current[b]["id"]]})
    check(not records(user), "Administrator bulk share deletion left records")

    name = "Contract device group " + secrets.token_hex(3)
    admin.success("POST", "/device_group/create", {"name": name})
    group_id = next(row["id"] for row in admin.success(
        "GET", "/device_group/list?page=1&page_size=100")["list"] if row["name"] == name)
    path = f"/device_group/devices?group_id={group_id}&page=1&page_size=20"
    body = {"group_id": group_id, "peer_row_ids": [row_id], "action": "add"}
    rejected(stranger, "GET", path)
    rejected(stranger, "POST", "/device_group/devices/batch", body)
    rejected(admin, "POST", "/device_group/devices/batch",
             {**body, "peer_row_ids": [row_id, 99999999]})
    check(admin.success("GET", path)["total"] == 0, "Invalid group assignment partially committed")
    admin.success("POST", "/device_group/devices/batch", body)
    members = admin.success("GET", path + "&keyword=" + urllib.parse.quote(device_id))
    check(members["total"] == 1 and members["list"][0]["row_id"] == row_id,
          "Device group membership was not saved")
    admin.success("POST", "/device_group/devices/batch", {**body, "action": "remove"})
    check(admin.success("GET", path)["total"] == 0, "Device group removal did not persist")
    rejected(admin, "POST", "/device_group/devices/batch", {**body, "action": "remove"})
    admin.success("POST", "/device_group/delete", {"id": group_id})

    alarm = {"id": device_id, "typ": 127, "info": {"reason": "integration test"},
             "nonce": "contract-alarm-" + secrets.token_hex(8)}
    alarm_path = "/audit_alarm/list?peer_id=" + urllib.parse.quote(device_id) + "&typ=127"
    before = admin.success("GET", alarm_path)["total"]
    public.success("POST", "/api/audit/alarm", alarm)
    public.success("POST", "/api/audit/alarm", alarm)
    check(admin.success("GET", alarm_path)["total"] == before + 1,
          "Alarm retry generated duplicate audit records")
    alarms = user.success("GET", "/my/audit_alarm/list?page=1&page_size=100")["list"] or []
    check(any(row["peer_id"] == device_id and isinstance(row["id"], int) and row["id"] > 0 and row["typ"] == 127 and row["to_user_id"] == user_id
              for row in alarms), "Device owner could not view the alarm")
    others = stranger.success("GET", "/my/audit_alarm/list?page=1&page_size=100")["list"] or []
    check(not any(row["peer_id"] == device_id and row["typ"] == 127 for row in others),
          "Unrelated account could read a private alarm")
    for invalid in ({**alarm, "typ": -1}, {**alarm, "typ": "invalid"},
                    {**alarm, "info": "invalid json"}):
        rejected(public, "POST", "/api/audit/alarm", invalid)
    return public.count


def check_real_changes(admin):
    username = "contract_" + secrets.token_hex(4)
    password = "Contract-" + secrets.token_hex(8)
    admin.success("POST", "/user/create", {
        "username": username, "password": password, "nickname": "First",
        "group_id": 1, "is_admin": False, "status": 1, "remark": "",
    })
    users = admin.success("GET", "/user/list?keyword=" + username + "&page=1&page_size=30")
    user_id = next(row["id"] for row in users["list"] if row["username"] == username)
    admin.success("POST", "/user/update", {
        "id": user_id, "username": username, "nickname": "Updated",
        "group_id": 1, "is_admin": False, "status": 1, "remark": "",
    })
    check(admin.success("GET", f"/user/detail/{user_id}")["nickname"] == "Updated",
          "Account editing did not persist")
    for resource, name in (("/group", "Global group"), ("/my/group", "Personal group")):
        admin.success("POST", resource + "/create", {"name": name, "type": 1})
        rows = admin.success("GET", resource + "/list?page=1&page_size=100")["list"]
        group_id = next(row["id"] for row in rows if row["name"] == name)
        admin.success("POST", resource + "/update", {"id": group_id, "name": name + " updated", "type": 1})
        check(any(row["name"] == name + " updated" for row in
                  admin.success("GET", resource + "/list?page=1&page_size=100")["list"]),
              "Group changes did not persist")
        admin.success("POST", resource + "/update", {"id": group_id, "name": name + " updated", "type": 3})
        public = {"group_id": group_id, "user_ids": [user_id]}
        _, denied = admin.send("POST", resource + "/anchors", public)
        check(denied.get("code") != 0, "A nonmember became a public member")
        def change(action):
            admin.success("POST", resource + "/members/batch", {**public, "action": action})
        def anchor_ids():
            return admin.success("GET", resource + f"/anchors?group_id={group_id}")["user_ids"] or []
        change("add")
        admin.success("POST", resource + "/anchors", public)
        check(anchor_ids() == [user_id], "Public membership was not saved")
        change("remove")
        check(not anchor_ids(), "A removed user remained a public member")
        change("add")
        check(not anchor_ids(), "Rejoining restored public membership")
        admin.success("POST", resource + "/delete", {"id": group_id})
    device_id = "contract-device-" + secrets.token_hex(4)
    admin.success("POST", "/peer/create", {"id": device_id, "hostname": "Test device", "alias": "First"})
    peers = admin.success("GET", "/peer/list?keyword=" + device_id + "&page=1&page_size=30")
    row_id = next(row["row_id"] for row in peers["list"] if row["id"] == device_id)
    admin.success("POST", "/peer/transfer", {"row_id": row_id, "user_id": user_id})
    user = Client(admin.url)
    response = user.success("POST", "/login", {"username": username, "password": password, "platform": "web"})
    user.token = response["token"]
    before_profile = user.success("GET", "/user/current")
    check(before_profile["id"] == user_id and not before_profile["profile_completion_required"],
          "A complete account incorrectly requires profile completion")
    updated_profile = user.success("POST", "/user/profile", {"username": username, "nickname": ""})
    check(updated_profile["id"] == user_id and updated_profile["username"] == username
          and updated_profile["nickname"] == "", "Optional real name was not cleared")
    check(user.success("GET", "/user/current")["nickname"] == "", "Profile update did not persist")
    user.success("POST", "/user/profile", {"username": username, "nickname": "Updated"})
    _, denied = user.send("POST", "/user/profile", {"username": "admin", "nickname": "Invalid"})
    check(denied.get("code") != 0, "Personal profile update claimed another username")
    rows = user.success("GET", "/my/peer/list?keyword=" + device_id + "&page=1&page_size=30")["list"]
    check(any(row["id"] == device_id for row in rows), "Device is missing from owner listing")
    user.success("POST", "/my/peer/update", {"row_id": row_id, "alias": "Personal update", "note": "Owner note"})
    rows = user.success("GET", "/my/peer/list?keyword=" + device_id + "&page=1&page_size=30")["list"]
    check(any(row["alias"] == "Personal update" and row["note"] == "Owner note" for row in rows),
          "Personal device editing did not persist")
    collection_name = "Contract collection " + secrets.token_hex(3)
    user.success("POST", "/my/address_book_collection/create", {"name": collection_name})
    collections = user.success("GET", "/my/address_book_collection/list?page=1&page_size=100")["list"]
    collection_id = next(row["id"] for row in collections if row["name"] == collection_name)
    user.success("POST", "/my/address_book_collection/update", {
        "id": collection_id, "name": "Renamed collection", "user_id": 999999,
    })
    collections = user.success("GET", "/my/address_book_collection/list?page=1&page_size=100")["list"]
    changed = next(row for row in collections if row["id"] == collection_id)
    check(changed["name"] == "Renamed collection" and changed["user_id"] == user_id,
          "A personal collection changed its owner or failed to update")
    _, denied = admin.send("POST", "/address_book_collection/update", {
        "id": collection_id, "name": "Invalid ownership change", "user_id": 999999,
    })
    check(denied.get("code") != 0, "Administrator collection edit changed its owner")
    admin.success("POST", "/address_book_collection/update", {
        "id": collection_id, "name": "Renamed collection",
    })

    entry_id = "book-" + secrets.token_hex(4)
    user.success("POST", "/my/address_book/create", {
        "id": entry_id, "alias": "Original alias", "hostname": "Original host",
        "collection_id": collection_id, "hash": "keep-original-hash", "tags": ["keep-tag"],
    })
    address_books = user.success("GET", "/my/address_book/list?page=1&page_size=100")["list"]
    entry = next(row for row in address_books if row["id"] == entry_id)
    user.success("POST", "/my/address_book/update", {
        "row_id": entry["row_id"], "id": entry_id, "alias": "Updated alias",
        "hostname": "Updated host", "collection_id": collection_id,
    })
    address_books = user.success("GET", "/my/address_book/list?page=1&page_size=100")["list"]
    entry = next(row for row in address_books if row["id"] == entry_id)
    check(entry["alias"] == "Updated alias" and entry["hash"] == "keep-original-hash"
          and entry["user_id"] == user_id and "keep-tag" in json.dumps(entry.get("tags")),
          "Personal address book edits erased fields or changed the owner")

    user.success("POST", "/my/address_book_collection_rule/create", {
        "collection_id": collection_id, "type": 3, "to_id": 0, "rule": 1,
    })
    rules = user.success("GET", "/my/address_book_collection_rule/list?page=1&page_size=100")["list"]
    rule_id = next(row["id"] for row in rules if row["collection_id"] == collection_id)
    user.success("POST", "/my/address_book_collection_rule/update", {
        "id": rule_id, "collection_id": collection_id, "type": 3, "to_id": 0,
        "rule": 2, "user_id": 999999,
    })
    rules = user.success("GET", "/my/address_book_collection_rule/list?page=1&page_size=100")["list"]
    check(any(row["id"] == rule_id and row["rule"] == 2 and row["user_id"] == user_id for row in rules),
          "Personal address book rule edit failed or reassigned its owner")

    tag_name = "Contract label " + secrets.token_hex(3)
    user.success("POST", "/my/tag/create", {"name": tag_name, "color": 4282744575,
                                              "collection_id": collection_id})
    tags = user.success("GET", "/my/tag/list?page=1&page_size=100")["list"]
    tag_id = next(row["id"] for row in tags if row["name"] == tag_name)
    user.success("POST", "/my/tag/update", {
        "id": tag_id, "name": "Updated label", "color": 4282744575,
        "collection_id": collection_id,
    })
    tags = user.success("GET", "/my/tag/list?page=1&page_size=100")["list"]
    check(any(row["id"] == tag_id and row["name"] == "Updated label"
              and row["user_id"] == user_id for row in tags),
          "Personal tag editing failed or changed its owner")
    user.success("POST", "/my/tag/update", {
        "id": tag_id, "name": "Transparent label", "color": 0,
        "collection_id": collection_id,
    })
    tags = user.success("GET", "/my/tag/list?page=1&page_size=100")["list"]
    check(any(row["id"] == tag_id and row["color"] == 0 for row in tags),
          "A transparent black ARGB color must be saved without modification")

    _, denied = user.send("POST", "/user/create", {"username": "denied", "password": "denied"})
    check(denied.get("code") != 0, "An ordinary user could manage administrator accounts")
    other_name = "contract_other_" + secrets.token_hex(3)
    other_password = "Other-" + secrets.token_hex(8)
    admin.success("POST", "/user/create", {
        "username": other_name, "password": other_password, "group_id": 1,
        "is_admin": False, "status": 1,
    })
    stranger = Client(admin.url)
    stranger.token = stranger.success("POST", "/login", {
        "username": other_name, "password": other_password, "platform": "web",
    })["token"]
    verify_rustdesk_console_contract(admin, stranger)
    # Directory search must run before pagination and retain the caller's scope.
    query = "?page=1&page_size=1&keyword=" + urllib.parse.quote("Updated alias")
    result = user.success("GET", "/my/address_book/list" + query)
    check(result["total"] == 1 and result["list"][0]["id"] == entry_id,
          "Address book keyword search missed a matching device")
    check(stranger.success("GET", "/my/address_book/list" + query)["total"] == 0,
          "Address book search leaked another account's device")
    check(admin.success("GET", "/address_book/list" + query)["total"] == 1,
          "Administrator address book search returned an incorrect page")
    result = user.success("GET", "/my/address_book_collection/list?page=1&page_size=1&keyword=Renamed")
    check(result["total"] == 1 and result["list"][0]["id"] == collection_id,
          "Address book collection search missed a matching collection")
    _, denied = stranger.send("POST", "/my/address_book/batchCreateFromPeers", {
        "collection_id": collection_id, "peer_ids": [row_id],
    })
    check(denied.get("code") != 0, "Another account could import devices into a private collection")
    _, denied = admin.send("POST", "/address_book/batchCreateFromPeers", {
        "collection_id": collection_id, "peer_ids": [row_id], "user_id": 999999,
    })
    check(denied.get("code") != 0, "Batch import accepted an invalid collection owner")
    _, denied = user.send("POST", "/my/address_book/batchCreateFromPeers", {
        "collection_id": collection_id, "peer_ids": [row_id, 999999],
    })
    check(denied.get("code") != 0, "Batch import accepted a missing device")
    result = user.success("GET", "/my/address_book/list?keyword="+urllib.parse.quote(device_id))
    check(result["total"] == 0, "Rejected batch import partially committed")
    user.success("POST", "/my/address_book/batchCreateFromPeers", {
        "collection_id": collection_id, "peer_ids": [row_id],
    })
    result = user.success("GET", "/my/address_book/list?keyword="+urllib.parse.quote(device_id))
    check(result["total"] == 1, "Batch import did not save the selected device")
    additional_requests = verify_personal_session_contract(
        admin, user, stranger, username, password, user_id, device_id)
    additional_requests += verify_share_group_alarm_contract(
        admin, user, stranger, user_id, device_id, row_id, entry_id)
    _, denied = stranger.send("POST", "/my/address_book/update", {
        "row_id": entry["row_id"], "id": entry_id, "alias": "Unauthorized edit",
    })
    check(denied.get("code") != 0, "Another account can modify a private address book")
    _, denied = stranger.send("POST", "/my/address_book_collection/update", {
        "id": collection_id, "name": "Unauthorized rename",
    })
    check(denied.get("code") != 0, "Another account can modify a private collection")
    for path, payload in (
        ("/my/peer/update",{"row_id":row_id,"alias":"Unauthorized"}),
        ("/my/tag/update",{"id":tag_id,"name":"Unauthorized","color":0}),
        ("/my/address_book_collection_rule/update",{
            "id":rule_id,"collection_id":collection_id,"type":3,"to_id":0,"rule":2,
        }),
    ):
        _,denied=stranger.send("POST",path,payload)
        check(denied.get("code")!=0,f"Cross-account modification accepted at {path}")
    for path in (
        "/user/list","/peer/list","/group/list","/admin_role/list",
        "/settings/effective","/audit_conn/list","/device_deployment/list",
    ):
        status,denied=stranger.send("GET",path+"?page=1&page_size=5")
        check(status!=200 or denied.get("code")!=0,
              f"An ordinary user could read administrator-only records at {path}")
    for method,path,payload in (
        ("POST","/user/delete",{"id":user_id}),
        ("POST","/peer/delete",{"row_id":row_id}),
        ("POST","/group/update",{"id":1,"name":"Unauthorized","type":1}),
        ("PATCH","/settings/overrides",{"changes":[]}),
    ):
        _,denied=stranger.send(method,path,payload)
        check(denied.get("code")!=0,
              f"An ordinary user could change administrator-only data at {path}")
    # Verify searches, details and actual shared-device permissions from normal sessions.
    user_matches=user.success("GET","/my/directory/users?keyword="+urllib.parse.quote(username[:10]))["list"]
    check(any(record["id"]==user_id for record in user_matches),
          "Ordinary account directory cannot find a username")
    nickname_matches=user.success("GET","/my/directory/users?keyword=Updated")["list"]
    check(any(record["id"]==user_id for record in nickname_matches),
          "Ordinary account directory cannot search nicknames")
    detail=user.success("GET","/my/directory/user?id="+urllib.parse.quote(username))
    check(detail["id"]==user_id and "password" not in detail,
          "Public user details must be accessible without disclosing passwords")
    own=user.success("GET","/my/directory/device?id="+urllib.parse.quote(device_id))
    check(own["id"]==device_id and own["owned"] is True,
          "Owned device details do not match the logged-in owner")
    relations=admin.success("GET","/user/relations/"+str(user_id))
    check(isinstance(relations.get("groups"),list) and
          isinstance(relations.get("devices"),list) and
          isinstance(relations.get("device_total"),int),
          "Administrator user relations must include groups and device counts")
    check(any(record["id"]==device_id for record in relations["devices"]),
          "The assigned device is absent from its owner's details")
    personal_relations=user.success("GET","/my/directory/user/relations?id="+str(user_id))
    check(any(record["id"]==device_id for record in personal_relations["devices"]),
          "Personal user details did not include owned devices")
    check(isinstance(personal_relations.get("groups"),list),
          "Personal user groups are missing")
    another_person=stranger.success("GET","/my/directory/user/relations?id="+str(user_id))
    check(not any(record["id"]==device_id for record in another_person["devices"]),
          "Another account could view a private device in user details")
    check(not another_person["groups"],
          "Another account could read a user's private group memberships")
    _,private_relations=stranger.send("GET","/user/relations/"+str(user_id))
    check(private_relations.get("code")!=0,
          "An unrelated account could see another user's group and device inventory")
    own_results=user.success("GET","/my/directory/devices?keyword=Personal")["list"]
    check(any(item["id"]==device_id for item in own_results),
          "Device search does not search aliases")
    _,unshared=stranger.send("GET","/my/directory/device?id="+urllib.parse.quote(device_id))
    check(unshared.get("code")!=0,"An unrelated user could read another user's device")
    _,unshared_search=stranger.send("GET","/my/directory/devices?keyword="+urllib.parse.quote(device_id))
    check(unshared_search.get("code")==0 and not unshared_search["data"]["list"],
          "An unrelated user could find another user's private devices")
    user.success("POST","/contact/add",{"username":other_name})
    shared=stranger.success("GET","/my/directory/device?id="+urllib.parse.quote(device_id))
    check(shared["id"]==device_id and shared["owned"] is False
          and shared["owner_username"]==username,
          "Shared device details were missing or had the wrong owner")
    shared_search=stranger.success("GET","/my/directory/devices?keyword="+urllib.parse.quote(device_id))["list"]
    check(any(row["id"]==device_id for row in shared_search),
          "Shared device search does not return permitted devices")
    stranger.success("GET","/my/directory/user?id="+urllib.parse.quote(username))
    user.success("POST","/contact/delete",{"username":other_name})
    _,unshared=stranger.send("GET","/my/directory/device?id="+urllib.parse.quote(device_id))
    check(unshared.get("code")!=0,"Revoked device sharing retained access")

    verify_management_crud(admin,user_id,device_id)

    # Sort two or more pages in the database before applying pagination.
    prefix="zsort_"+secrets.token_hex(3)
    names=[prefix+"_zulu",prefix+"_alpha",prefix+"_echo",prefix+"_bravo",
           prefix+"_delta",prefix+"_charlie",prefix+"_foxtrot",prefix+"_golf"]
    for name in names: admin.success("POST","/group/create",{"name":name,"type":1})
    def sorted_page(path,column,direction,per_page=3):
        first=admin.success("GET",path+"?page=1&page_size="+str(per_page)+
                            "&sort_by="+column+"&sort_dir="+direction)
        all_rows=list(first["list"])
        for page_index in range(2,(first["total"]+per_page-1)//per_page+1):
            nxt=admin.success("GET",path+"?page="+str(page_index)+
                              "&page_size="+str(per_page)+"&sort_by="+column+
                              "&sort_dir="+direction)
            all_rows.extend(nxt["list"])
        check(len(all_rows)==first["total"],"Sorting skipped or duplicated records")
        return all_rows
    ascending=sorted_page("/group/list","name","asc")
    check([row["name"] for row in ascending]==sorted(
          [row["name"] for row in ascending],key=str.casefold),
          "Group ordering must be consistent across pages")
    descending=sorted_page("/group/list","name","desc")
    check([row["name"] for row in descending]==sorted(
          [row["name"] for row in descending],key=str.casefold,reverse=True),
          "Descending sorting must operate over all pages")
    users_asc=sorted_page("/user/list","username","asc",1)
    check([x["username"] for x in users_asc]==sorted(
          [x["username"] for x in users_asc],key=str.casefold),
          "User sorting did not apply before pagination")
    peers_asc=sorted_page("/peer/list","id","asc",1)
    check([x["id"] for x in peers_asc]==sorted(
          [x["id"] for x in peers_asc],key=str.casefold),
          "Device sorting did not apply before pagination")
    admin.success("GET","/user/list?page=1&page_size=5&sort_by="+
                  urllib.parse.quote("username;DROP TABLE users")+"&sort_dir=desc")
    check(admin.success("GET","/user/list?page=1&page_size=3")["total"]>=3,
          "An unsupported sort column affected stored accounts")
    return user.count + stranger.count + additional_requests


def check_avatar_lifecycle(client, directory):
    image = base64.b64decode("UklGRsAAAABXRUJQVlA4ILQAAAAwEQCdASoAAQABPnk8nEskoyKhoCgAkA8JaW7hdrEe3AAAFZu14uTkPfbJyHvtk5D32ych77ZOQ99snIe+2TkPfbJyHvtk5D32ych77ZOQ99snIe+2TkPfbJyHvtk5D32ych77ZOQ99snIe+2TkPfbJyHvtk5D32ych77ZOQ99snIe+2TkPfbJyHvtk5D32ycfwAD+/z5Vf//iHOhzoczGf//Ys5bAtKd1tdwIAAAAAAAAAAA=")
    def fetch(method, path, body=None, headers=None):
        request = urllib.request.Request(client.url + path, data=body,
                                         method=method, headers=headers or {})
        client.count += 1
        try:
            with urllib.request.urlopen(request, timeout=7) as reply:
                return reply.status, reply.read(), reply.headers
        except urllib.error.HTTPError as error:
            return error.code, error.read(), error.headers

    user = client.success("GET", "/user/current")
    auth = {"api-token": client.token, "Content-Type": "image/webp"}
    endpoint = "/api/admin/user/avatar"
    status, result, _ = fetch("POST", endpoint, image, {"Content-Type": "image/webp"})
    check(status in (401, 403) or (status == 200 and json.loads(result).get("code") != 0),
          "Anonymous avatar upload was accepted")
    for data, content_type, expected in ((b"invalid","image/webp",400),
                                        (image,"image/png",415),
                                        (b"x"*(256*1024+1),"image/webp",413)):
        status, _, _ = fetch("POST", endpoint, data, {**auth,"Content-Type":content_type})
        check(status == expected, f"Avatar validation returned HTTP {status}, expected {expected}")
    def upload():
        status, result, _ = fetch("POST", endpoint, image, auth)
        check(status == 200 and json.loads(result).get("code") == 0,
              "Avatar upload did not succeed")
        path = json.loads(result)["data"]["avatar"]
        check(re.fullmatch(r"/avatar/[1-9][0-9]*/[a-f0-9]{48}\.webp", path),
              "Invalid managed avatar address")
        return path

    first = upload()
    status, content, headers = fetch("GET", first)
    check(status == 200 and headers.get_content_type() == "image/webp" and content == image,
          "Native client image request failed")
    status, content, head = fetch("HEAD", first)
    check(status == 200 and not content and int(head["Content-Length"]) == len(image),
          "Avatar HEAD response is invalid")
    status, _, _ = fetch("GET", first, headers={"If-None-Match":headers["ETag"]})
    check(status == 304, "Avatar conditional GET did not return 304")
    status, _, _ = fetch("GET", first.replace(f"/avatar/{user['id']}/","/avatar/999999999/"))
    check(status == 404, "An unrelated user ID could access an avatar")
    stored = directory / "data/files/avatars" / str(user["id"]) / first.rsplit("/",1)[1]
    check(stored.read_bytes() == image, "Avatar was not written to configured local storage")
    profiles = client.success("POST","/my/directory/avatars",{"ids":[user["id"]],"usernames":[user["username"]]})
    check(any(row["id"] == user["id"] and row["avatar"] == first for row in profiles["list"]),
          "Account directory did not return the current avatar")
    native = {"Authorization":"Bearer "+client.token,"Content-Type":"application/json"}
    status, content, _ = fetch("POST","/api/currentUser",b"{}",native)
    payload = json.loads(content)
    check(status == 200 and payload.get("avatar") == first and "display_name" in payload,
          "RustDesk currentUser did not return the native avatar fields")
    second = upload()
    check(second != first and not stored.exists(), "Replacement did not retire the previous file")
    check(fetch("GET", first)[0] == 404, "Previous avatar address is still accessible")
    client.success("DELETE","/user/avatar")
    check(fetch("GET", second)[0] == 404, "Removed avatar is still accessible")
    check(not (stored.parent / second.rsplit("/",1)[1]).exists(), "Removed avatar remains in storage")
    check(not client.success("GET","/user/current").get("avatar"), "Account retained a removed avatar")


def main():
    browser, pages = browser_routes()
    backend = backend_routes()
    backend.update({("POST","/api/shared-peer"),("POST","/api/server-config"),("POST","/api/server-config-v2")})
    missing = browser - backend
    check(not missing, f"Unregistered browser API calls: {sorted(missing)}")
    check(len(browser) >= 212 and len(pages) >= 35, "The browser API inventory is incomplete")
    if len(sys.argv) == 2 and sys.argv[1] == "--static":
        print(f"Matched {len(browser)} browser routes, {len(pages)} views, {len(backend)} server routes")
        return
    check(len(sys.argv) == 2, "Provide an API executable or --static")
    binary = Path(sys.argv[1]).resolve()
    with tempfile.TemporaryDirectory(prefix="rustdesk-api-contract-") as temporary:
        directory = Path(temporary)
        port, id_port, relay_port = install(directory)
        with live_server(binary, directory, port):
            pass
        password = "Admin-" + secrets.token_hex(9)
        reset = subprocess.run([str(binary), "reset-admin-pwd", password],
                               cwd=directory, stdout=subprocess.DEVNULL,
                               stderr=subprocess.DEVNULL, timeout=45)
        check(reset.returncode == 0, "Administrator password setup failed")
        with console_protocol_servers(id_port, relay_port), live_server(binary, directory, port) as client:
            result = client.success("POST", "/login", {"username": "admin", "password": password, "platform": "web"})
            client.token = result["token"]
            headers={"Authorization":"Bearer "+client.token,"Content-Type":"application/json"}
            webclient=urllib.request.Request(
                client.url+"/api/server-config", data=b"{}",
                headers=headers, method="POST"
            )
            with urllib.request.urlopen(webclient, timeout=7) as reply:
                config=json.load(reply)
            check(config.get("code")==0 and isinstance(config["data"].get("peers"),dict),
                  "Legacy WebClient server-config did not return its required data")
            status,share=client.send("POST","/api/shared-peer",{"share_token":123})
            check(status<500 and share.get("code")!=0,
                  "Malformed WebClient sharing token must be rejected safely")
            for invalid_share in ({}, {"share_token":None}, {"share_token":[]}, {"share_token":""}):
                status,result=client.send("POST","/api/shared-peer",invalid_share)
                check(status<500 and result.get("code")!=0,
                      "Invalid shared-peer payload should return a validation error")
            webclient_v2=urllib.request.Request(
                client.url+"/api/server-config-v2", data=b"{}",
                headers=headers, method="POST")
            with urllib.request.urlopen(webclient_v2, timeout=7) as reply:
                response=json.load(reply)
            check(response.get("code")==0 and "id_server" in response.get("data",{}),
                  "Legacy WebClient server-config-v2 is inconsistent")
            check("*" in (client.success("GET", "/user/current").get("route_names") or []),
                  "Administrator authentication failed")
            tested = all_route_requests(client, browser)
            verify_browser_response_shapes(client)
            personal_requests = check_real_changes(client)
            check_avatar_lifecycle(client, directory)
            logout_client = Client(client.url)
            logout_client.token=logout_client.success("POST","/login",{
                "username":"admin","password":password,"platform":"web"
            })["token"]
            logout_client.success("POST","/logout",{})
            _,revoked=logout_client.send("GET","/user/current")
            check(revoked.get("code")!=0,"Logout did not revoke the browser session")
            print(f"Passed {tested} browser API routes, {client.count + personal_requests + logout_client.count + 7} real HTTP requests, "
                  f"{len(pages)} views, and authenticated administrator/personal CRUD operations.")


if __name__ == "__main__":
    main()
