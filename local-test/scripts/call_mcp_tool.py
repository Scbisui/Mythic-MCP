#!/usr/bin/env python3
"""Manual MCP tool-call helper for the Mythic MCP server.

Performs the MCP initialize handshake and calls a single tool over either
Streamable HTTP (default) or stdio, printing pretty-printed JSON to stdout.
Diagnostics and errors are written to stderr.

Dependency-free (Python 3.9+ standard library only).
"""

from __future__ import annotations

import argparse
import base64
import json
import os
import queue
import shlex
import socket
import subprocess
import sys
import threading
import time
import urllib.error
import urllib.parse
import urllib.request
from typing import Any, Dict, List, Optional, Tuple


DEFAULT_URL = "http://127.0.0.1:3333/mcp"
DEFAULT_COMMAND = "go run ./cmd/mythic-mcp"
DEFAULT_PROTOCOL_VERSION = "2024-11-05"
CLIENT_INFO = {
    "name": "MythicMCPManualCall",
    "version": "1.0.0",
}


class UserError(Exception):
    """Expected CLI/connection/protocol error reported without a traceback."""


class CliParser(argparse.ArgumentParser):
    """ArgumentParser that reports errors concisely and exits with code 1."""

    def error(self, message: str) -> None:
        sys.stderr.write(f"error: {message}\n")
        raise SystemExit(1)


def parse_args(argv: Optional[List[str]] = None) -> argparse.Namespace:
    parser = CliParser(
        description=(
            "Call a single Mythic MCP tool manually and print pure JSON to stdout. "
            "Server diagnostics/errors go to stderr."
        )
    )
    parser.add_argument(
        "--transport",
        choices=("http", "stdio"),
        default="http",
        help="MCP transport to use (default: http)",
    )
    parser.add_argument(
        "--url",
        default=DEFAULT_URL,
        help=f"MCP Streamable HTTP endpoint (default: {DEFAULT_URL})",
    )
    parser.add_argument(
        "--command",
        default=DEFAULT_COMMAND,
        help=f"Command to spawn for stdio transport (default: {DEFAULT_COMMAND!r})",
    )
    parser.add_argument(
        "--tool",
        required=True,
        help="Name of the MCP tool to call",
    )
    args_group = parser.add_mutually_exclusive_group()
    args_group.add_argument(
        "--args",
        dest="args_json",
        default=None,
        help="Tool arguments as a JSON object string (default: {})",
    )
    args_group.add_argument(
        "--args-file",
        default=None,
        help="Path to a JSON file containing tool arguments; '-' reads stdin",
    )
    parser.add_argument(
        "--timeout",
        type=float,
        default=120.0,
        help="Timeout in seconds (default: 120)",
    )
    parser.add_argument(
        "--protocol-version",
        default=DEFAULT_PROTOCOL_VERSION,
        help=f"MCP protocol version to request (default: {DEFAULT_PROTOCOL_VERSION})",
    )
    parser.add_argument(
        "--decode-response-text",
        action="store_true",
        help=(
            "Recursively decode base64 response_text fields (whitespace/newlines "
            "allowed) into sibling response_text_decoded fields (original value is preserved)"
        ),
    )
    parser.add_argument(
        "--full-result",
        action="store_true",
        help="Print the complete MCP result object instead of structuredContent",
    )
    ns = parser.parse_args(argv)
    if ns.timeout <= 0:
        raise UserError("--timeout must be greater than 0")
    return ns


def load_tool_arguments(args: argparse.Namespace) -> Dict[str, Any]:
    if args.args_json is not None:
        source = "--args"
        raw = args.args_json
    elif args.args_file is not None:
        source = "--args-file"
        if args.args_file == "-":
            raw = sys.stdin.read()
        else:
            try:
                with open(args.args_file, "r", encoding="utf-8") as handle:
                    raw = handle.read()
            except OSError as exc:
                raise UserError(f"failed to read {args.args_file}: {exc}")
    else:
        return {}

    try:
        parsed = json.loads(raw)
    except json.JSONDecodeError as exc:
        raise UserError(f"{source} is not valid JSON: {exc}")
    if not isinstance(parsed, dict):
        raise UserError(f"{source} must contain a JSON object")
    return parsed


def normalize_url(url: str) -> str:
    parsed = urllib.parse.urlsplit(url)
    if parsed.scheme not in ("http", "https"):
        raise UserError(
            f"unsupported URL scheme {parsed.scheme!r}; use http or https"
        )
    if not parsed.netloc:
        raise UserError(f"invalid URL {url!r}: missing host")
    path = parsed.path
    if path in ("", "/"):
        path = "/mcp"
    return urllib.parse.urlunsplit(
        (parsed.scheme, parsed.netloc, path, parsed.query, parsed.fragment)
    )


def try_decode_base64_text(value: str) -> Optional[str]:
    compact = "".join(value.split())
    if not compact:
        return ""
    compact += "=" * (-len(compact) % 4)
    try:
        raw = base64.b64decode(compact, validate=True)
        return raw.decode("utf-8", errors="strict")
    except Exception:
        return None


def decode_response_text(value: Any) -> Any:
    if isinstance(value, dict):
        result: Dict[str, Any] = {
            key: decode_response_text(item) for key, item in value.items()
        }
        response_text = value.get("response_text")
        if isinstance(response_text, str) and "response_text_decoded" not in result:
            decoded = try_decode_base64_text(response_text)
            if decoded is not None:
                result["response_text_decoded"] = decoded
        return result
    if isinstance(value, list):
        return [decode_response_text(item) for item in value]
    return value


def make_initialize_request(protocol_version: str) -> Dict[str, Any]:
    return {
        "jsonrpc": "2.0",
        "id": 1,
        "method": "initialize",
        "params": {
            "protocolVersion": protocol_version,
            "capabilities": {},
            "clientInfo": dict(CLIENT_INFO),
        },
    }


def make_initialized_notification() -> Dict[str, Any]:
    return {"jsonrpc": "2.0", "method": "notifications/initialized"}


def make_tools_call_request(tool: str, arguments: Dict[str, Any]) -> Dict[str, Any]:
    return {
        "jsonrpc": "2.0",
        "id": 2,
        "method": "tools/call",
        "params": {"name": tool, "arguments": arguments},
    }


def find_response(payload: Any, request_id: int) -> Optional[Dict[str, Any]]:
    messages = payload if isinstance(payload, list) else [payload]
    for message in messages:
        if not isinstance(message, dict):
            continue
        message_id = message.get("id")
        if isinstance(message_id, bool) or message_id != request_id:
            continue
        if "result" in message or "error" in message:
            return message
    return None


def iter_sse_data(body: str) -> List[str]:
    events: List[str] = []
    data_lines: List[str] = []
    for raw_line in body.splitlines():
        line = raw_line.rstrip("\r")
        if line == "":
            if data_lines:
                events.append("\n".join(data_lines))
                data_lines = []
            continue
        if line.startswith(":"):
            continue
        field, sep, value = line.partition(":")
        if sep and value.startswith(" "):
            value = value[1:]
        if field == "data":
            data_lines.append(value)
    if data_lines:
        events.append("\n".join(data_lines))
    return events


def response_snippet(text: str, limit: int = 500) -> str:
    cleaned = " ".join(text.split())
    if len(cleaned) > limit:
        return cleaned[:limit] + "..."
    return cleaned


class HttpMcpClient:
    def __init__(self, url: str, timeout: float, protocol_version: str) -> None:
        self.url = normalize_url(url)
        self.timeout = timeout
        self.protocol_version = protocol_version
        self.session_id: Optional[str] = None
        self.deadline = time.monotonic() + timeout

    def _remaining(self) -> float:
        remaining = self.deadline - time.monotonic()
        if remaining <= 0:
            raise UserError(f"timed out after {self.timeout:g}s")
        return remaining

    def _headers(self, include_protocol: bool) -> Dict[str, str]:
        headers = {
            "Content-Type": "application/json",
            "Accept": "application/json, text/event-stream",
        }
        if include_protocol and self.protocol_version:
            headers["Mcp-Protocol-Version"] = self.protocol_version
        if self.session_id:
            headers["Mcp-Session-Id"] = self.session_id
        return headers

    def _request(
        self,
        payload: Dict[str, Any],
        request_id: Optional[int],
        include_protocol: bool,
    ) -> Tuple[Optional[Dict[str, Any]], Any]:
        timeout = self._remaining()
        data = json.dumps(payload, ensure_ascii=False).encode("utf-8")
        request = urllib.request.Request(
            self.url,
            data=data,
            method="POST",
            headers=self._headers(include_protocol),
        )
        try:
            with urllib.request.urlopen(request, timeout=timeout) as response:
                status = getattr(response, "status", None) or response.getcode()
                headers = response.headers
                try:
                    raw_body = response.read()
                except (socket.timeout, TimeoutError, OSError) as exc:
                    raise UserError(
                        f"connection error while reading response: {exc}"
                    )
        except urllib.error.HTTPError as exc:
            body = ""
            try:
                body = exc.read().decode("utf-8", errors="replace")
            except Exception:
                pass
            detail = response_snippet(body) if body else str(exc.reason)
            raise UserError(f"HTTP {exc.code} {exc.reason}: {detail}")
        except urllib.error.URLError as exc:
            reason = exc.reason
            if isinstance(reason, (socket.timeout, TimeoutError)):
                raise UserError(f"request timed out after {self.timeout:g}s")
            raise UserError(f"connection error: {reason}")
        except (socket.timeout, TimeoutError):
            raise UserError(f"request timed out after {self.timeout:g}s")
        except OSError as exc:
            raise UserError(f"connection error: {exc}")

        body_text = raw_body.decode("utf-8", errors="replace")
        if not (200 <= status < 300):
            detail = response_snippet(body_text) if body_text else ""
            raise UserError(f"HTTP {status}: {detail}")

        if request_id is None:
            return None, headers
        return self._parse_jsonrpc_response(headers, body_text, request_id), headers

    def _parse_jsonrpc_response(
        self, headers: Any, body: str, request_id: int
    ) -> Dict[str, Any]:
        content_type = (headers.get("Content-Type") or "").lower()
        is_sse = "text/event-stream" in content_type
        if not content_type and body.lstrip().startswith(("event:", "data:", ":")):
            is_sse = True

        if is_sse:
            for data in iter_sse_data(body):
                if data.strip() == "[DONE]":
                    continue
                try:
                    payload = json.loads(data)
                except json.JSONDecodeError:
                    continue
                message = find_response(payload, request_id)
                if message is not None:
                    return message
            raise UserError(
                f"no JSON-RPC response with id {request_id} found in SSE stream: "
                f"{response_snippet(body)}"
            )

        if not body.strip():
            raise UserError(
                f"HTTP response body was empty (expected JSON-RPC response id {request_id})"
            )
        try:
            payload = json.loads(body)
        except json.JSONDecodeError as exc:
            raise UserError(
                f"invalid JSON response: {exc}: {response_snippet(body)}"
            )
        message = find_response(payload, request_id)
        if message is None:
            raise UserError(
                f"no JSON-RPC response with id {request_id} found in response: "
                f"{response_snippet(body)}"
            )
        return message

    def initialize(self) -> Dict[str, Any]:
        response, headers = self._request(
            make_initialize_request(self.protocol_version),
            request_id=1,
            include_protocol=False,
        )
        if "error" in response:
            return response
        if headers is not None:
            session_id = headers.get("Mcp-Session-Id")
            if session_id:
                self.session_id = session_id
        result = response.get("result")
        if not isinstance(result, dict):
            raise UserError("initialize response is missing a result object")
        negotiated = result.get("protocolVersion")
        if isinstance(negotiated, str) and negotiated:
            self.protocol_version = negotiated
        return response

    def notify_initialized(self) -> None:
        self._request(
            make_initialized_notification(),
            request_id=None,
            include_protocol=True,
        )

    def call_tool(self, tool: str, arguments: Dict[str, Any]) -> Dict[str, Any]:
        response, _ = self._request(
            make_tools_call_request(tool, arguments),
            request_id=2,
            include_protocol=True,
        )
        return response

    def close_session(self) -> None:
        if not self.session_id:
            return
        headers: Dict[str, str] = {"Mcp-Session-Id": self.session_id}
        if self.protocol_version:
            headers["Mcp-Protocol-Version"] = self.protocol_version
        request = urllib.request.Request(self.url, method="DELETE", headers=headers)
        try:
            timeout = max(0.1, min(5.0, self.deadline - time.monotonic()))
            with urllib.request.urlopen(request, timeout=timeout) as response:
                try:
                    response.read()
                except Exception:
                    pass
        except Exception:
            pass


class StdioMcpClient:
    def __init__(self, command: str, timeout: float, protocol_version: str) -> None:
        try:
            argv = shlex.split(command)
        except ValueError as exc:
            raise UserError(f"invalid --command: {exc}")
        if not argv:
            raise UserError("--command must not be empty")

        env = os.environ.copy()
        env["MCP_TRANSPORT"] = "stdio"

        self.timeout = timeout
        self.protocol_version = protocol_version
        self.deadline = time.monotonic() + timeout
        self._queue: "queue.Queue[Optional[str]]" = queue.Queue()
        try:
            self.proc = subprocess.Popen(
                argv,
                stdin=subprocess.PIPE,
                stdout=subprocess.PIPE,
                stderr=None,
                text=True,
                encoding="utf-8",
                errors="replace",
                bufsize=1,
                env=env,
            )
        except OSError as exc:
            raise UserError(f"failed to start server command: {exc}")
        self._reader = threading.Thread(target=self._read_stdout, daemon=True)
        self._reader.start()

    def _read_stdout(self) -> None:
        try:
            if self.proc.stdout is not None:
                for line in self.proc.stdout:
                    self._queue.put(line)
        except Exception:
            pass
        finally:
            self._queue.put(None)

    def _write(self, message: Dict[str, Any]) -> None:
        if self.proc.stdin is None:
            raise UserError("server stdin is not available")
        line = json.dumps(message, ensure_ascii=False) + "\n"
        try:
            self.proc.stdin.write(line)
            self.proc.stdin.flush()
        except (BrokenPipeError, OSError, ValueError) as exc:
            raise UserError(f"failed to write to server stdin: {exc}")

    def _wait_for_response(self, request_id: int) -> Dict[str, Any]:
        while True:
            remaining = self.deadline - time.monotonic()
            if remaining <= 0:
                raise UserError(
                    f"timed out after {self.timeout:g}s waiting for server response"
                )
            try:
                item = self._queue.get(timeout=remaining)
            except queue.Empty:
                raise UserError(
                    f"timed out after {self.timeout:g}s waiting for server response"
                )
            if item is None:
                code = self.proc.poll()
                if code is None:
                    try:
                        code = self.proc.wait(timeout=0.5)
                    except subprocess.TimeoutExpired:
                        code = self.proc.poll()
                suffix = f" (exit code {code})" if code is not None else ""
                raise UserError(f"server closed stdout before responding{suffix}")

            line = item.strip()
            if not line:
                continue
            try:
                payload = json.loads(line)
            except json.JSONDecodeError:
                continue
            message = find_response(payload, request_id)
            if message is not None:
                return message

    def initialize(self) -> Dict[str, Any]:
        self._write(make_initialize_request(self.protocol_version))
        response = self._wait_for_response(1)
        if "error" in response:
            return response
        result = response.get("result")
        if not isinstance(result, dict):
            raise UserError("initialize response is missing a result object")
        negotiated = result.get("protocolVersion")
        if isinstance(negotiated, str) and negotiated:
            self.protocol_version = negotiated
        return response

    def notify_initialized(self) -> None:
        self._write(make_initialized_notification())

    def call_tool(self, tool: str, arguments: Dict[str, Any]) -> Dict[str, Any]:
        self._write(make_tools_call_request(tool, arguments))
        return self._wait_for_response(2)

    def close(self) -> None:
        proc = getattr(self, "proc", None)
        if proc is None:
            return
        try:
            if proc.stdin is not None and not proc.stdin.closed:
                proc.stdin.close()
        except Exception:
            pass
        try:
            proc.wait(timeout=2)
        except subprocess.TimeoutExpired:
            try:
                proc.terminate()
            except Exception:
                pass
            try:
                proc.wait(timeout=2)
            except subprocess.TimeoutExpired:
                try:
                    proc.kill()
                except Exception:
                    pass
                try:
                    proc.wait(timeout=2)
                except Exception:
                    pass
        except Exception:
            pass
        try:
            if proc.stdout is not None:
                proc.stdout.close()
        except Exception:
            pass


def print_json(value: Any) -> None:
    sys.stdout.write(json.dumps(value, indent=2, ensure_ascii=False) + "\n")
    sys.stdout.flush()


def emit_tool_response(
    response: Any, args: argparse.Namespace
) -> int:
    if not isinstance(response, dict):
        raise UserError("invalid JSON-RPC response")
    if "error" in response:
        print_json(response)
        return 1

    result = response.get("result")
    if not isinstance(result, dict):
        raise UserError("tools/call response is missing a result object")

    if args.full_result:
        output = result
    else:
        structured = result.get("structuredContent")
        output = structured if structured is not None else result

    if args.decode_response_text:
        output = decode_response_text(output)
    print_json(output)

    if result.get("isError") is True:
        return 1
    return 0


def run_http(args: argparse.Namespace, tool_args: Dict[str, Any]) -> int:
    client = HttpMcpClient(args.url, args.timeout, args.protocol_version)
    try:
        init_response = client.initialize()
        if "error" in init_response:
            print_json(init_response)
            return 1
        client.notify_initialized()
        response = client.call_tool(args.tool, tool_args)
        return emit_tool_response(response, args)
    finally:
        client.close_session()


def run_stdio(args: argparse.Namespace, tool_args: Dict[str, Any]) -> int:
    client = StdioMcpClient(args.command, args.timeout, args.protocol_version)
    try:
        init_response = client.initialize()
        if "error" in init_response:
            print_json(init_response)
            return 1
        client.notify_initialized()
        response = client.call_tool(args.tool, tool_args)
        return emit_tool_response(response, args)
    finally:
        client.close()


def main(argv: Optional[List[str]] = None) -> int:
    try:
        args = parse_args(argv)
        tool_args = load_tool_arguments(args)
        if args.transport == "http":
            return run_http(args, tool_args)
        return run_stdio(args, tool_args)
    except UserError as exc:
        sys.stderr.write(f"error: {exc}\n")
        return 1
    except BrokenPipeError:
        return 1
    except KeyboardInterrupt:
        sys.stderr.write("error: interrupted\n")
        return 130
    except Exception as exc:  # Never dump a traceback for CLI usage
        sys.stderr.write(f"error: {exc}\n")
        return 1


if __name__ == "__main__":
    sys.exit(main())
