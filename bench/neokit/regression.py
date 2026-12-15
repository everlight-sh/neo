"""Paired NeoKit regression runs on Linux. See README.md for pinned inputs."""
import argparse
import contextlib
import http.client
import importlib.util
import json
import os
from pathlib import Path
import re
from statistics import median
import subprocess
import tempfile
import time

# The first three routes also have historical minimum rates on apteva-test.
ROUTES = {
    "json": ("saas", "/api/metrics?range=90", 66307),
    "cached": ("features", "/cached", 62752),
    "customers": ("saas", "/customers?records=10000", 9402),
    "large": ("catalog", "/large?n=1000&seed=17&token=compile-benchmark", 0),
}
PAIRS = 7


@contextlib.contextmanager
def serve(build, app):
    with tempfile.TemporaryDirectory(dir=Path.cwd().parent) as folder:
        env = {"NEOKIT_CACHE_DIR": str(Path(folder) / "cache")} if app == "features" else {}
        proc, port = ssr.start([str(build / app / "server")], 0, env)
        try:
            yield proc, port
        finally:
            ssr.stop(proc)


@contextlib.contextmanager
def get(port, path, headers=None):
    conn = http.client.HTTPConnection("127.0.0.1", port, timeout=10)
    try:
        conn.request("GET", path, headers=headers or {})
        response = conn.getresponse()
        if response.status != 200:
            raise RuntimeError((path, response.status))
        yield response
    finally:
        conn.close()


def validate(port, case, cache_state=None):
    with get(port, ROUTES[case][1]) as response:
        body = response.read()
        if case == "json":
            expected = [1400 + 31*i + (79*i + 90*17) % 600 for i in range(90)]
            assert json.loads(body)["revenue"] == expected
        elif case == "customers":
            assert body.count(b"data-customer-id=") == 25 and b"10,000" in body
        elif case == "cached":
            assert b"cached-stamp" in body
            assert response.getheader("X-NeoKit-Cache") == cache_state
        else:
            ssr.validate(body, 1000, 17, "compile-benchmark", False)


def measure_http(build, case, seconds, connections):
    app, path, _ = ROUTES[case]
    with serve(build, app) as (proc, port):
        validate(port, case, "MISS")
        if case == "cached":
            validate(port, case, "HIT")

        def load(duration):
            output = subprocess.check_output([
                "wrk", "-t1", f"-c{connections}", "--latency", "--timeout", "5s",
                f"-d{duration}s", f"http://127.0.0.1:{port}{path}"
            ], text=True, stderr=subprocess.STDOUT)
            if any(error in output for error in ("Socket errors", "Non-2xx", "error:")):
                raise RuntimeError(output)
            return output

        load(1)
        before = ssr.group_cpu(proc.pid)
        raw = load(seconds)
        cpu = ssr.group_cpu(proc.pid) - before
        validate(port, case, "STALE")
        requests = int(re.search(r"(\d+) requests in", raw)[1])
        rate = float(re.search(r"Requests/sec:\s+([\d.]+)", raw)[1])
        p99 = ssr.unit_us(re.search(r"^\s+99%\s+(\S+)", raw, re.M)[1])
        assert requests > 0 and rate > 0 and p99 > 0
        return dict(rps=rate, p99_us=p99, cpu_us=cpu*1e6/requests, raw=raw)


def measure_stream(build):
    first, end = [], []
    with serve(build, "features") as (_, port):
        for _ in range(10):
            start = time.perf_counter()
            with get(port, "/stream") as response:
                prefix = b"<!doctype html><html><body><p>Shell ready</p>"
                assert response.read(len(prefix)) == prefix
                first.append((time.perf_counter() - start)*1000)
                assert b"Slow data ready" in response.read()
                end.append((time.perf_counter() - start)*1000)
    return dict(shell_ms=median(first), end_ms=median(end), early=first, complete=end)


def event(response):
    fields = {}
    for _ in range(50):
        line = response.readline()
        if not line:
            break
        if line.strip():
            key, value = line.decode().split(":", 1)
            fields[key] = value.strip()
        elif fields.get("event") == "dashboard":
            return fields["id"], json.loads(fields["data"]), time.time_ns()/1e6
        else:
            fields.clear()
    raise RuntimeError("Missing dashboard event")


def measure_realtime(build):
    samples = []
    with serve(build, "saas") as (_, port), contextlib.ExitStack() as stack:
        peers = [stack.enter_context(get(port, "/api/events")) for _ in range(64)]
        for tick in range(4):
            group = [event(peer) for peer in peers]
            assert all(item[:2] == group[0][:2] for item in group)
            current = group[0][0]
            if tick:
                assert int(current.split(".")[-1]) == int(previous.split(".")[-1]) + 1
                samples.extend(t - body["stamp"] for _, body, t in group)
            if tick == 2:
                replay_from = current
            previous = current
        with get(port, "/api/events", {"Last-Event-ID": replay_from}) as replay:
            assert event(replay)[:2] == group[0][:2]
    return dict(delivery_ms=median(samples), latencies=samples, replay=True)


def compare(case, baseline, candidate, floor):
    fields = {"stream": ("shell_ms", "end_ms"), "sse": ("delivery_ms",)}
    passed = True
    for key in fields.get(case, ("rps", "p99_us")):
        old, new = [[r[key] for r in rows] for rows in (baseline, candidate)]
        a, b = median(old), median(new)
        deltas = [y-x for x, y in zip(old, new)]
        ok = b >= max(a, floor) if key == "rps" else b <= a
        print(f"{case:10} {key:12} {a:.3f} -> {b:.3f}  "
              f"paired delta [{min(deltas):+.3f}, {max(deltas):+.3f}]  "
              f"{'PASS' if ok else 'FAIL'}", flush=True)
        passed &= ok
    return passed


def main():
    global ssr
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("kit", type=Path)
    parser.add_argument("candidate", type=Path)
    parser.add_argument("output", type=Path)
    parser.add_argument("--seconds", type=int, choices=range(4, 9), default=4)
    args = parser.parse_args()
    if not __debug__:
        parser.error("Enable Python assertions for the fixture validators")
    kit = args.kit.resolve()
    candidate = args.candidate.resolve()
    output = args.output.resolve()
    os.chdir(kit)
    os.sched_setaffinity(0, {1})
    os.environ.update(NEO_THREADS="1", NODE_ENV="production", NO_PROXY="*")
    spec = importlib.util.spec_from_file_location("ssr", kit / "bench/ssr-compare/run.py")
    ssr = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(ssr)
    passed = True
    with output.open("x") as out:
        for case in [*ROUTES, "stream", "sse"]:
            floor = ROUTES[case][2] if case in ROUTES else 0
            reference = "22" if floor else "26"
            builds = [kit / "build" / reference, candidate]
            assert candidate not in (kit / "build/22", kit / "build/26")
            rows = [[], []]
            for i in range(PAIRS):
                for index in (i % 2, 1 - i % 2):
                    build = builds[index]
                    if case == "stream":
                        row = measure_stream(build)
                    elif case == "sse":
                        row = measure_realtime(build)
                    else:
                        row = measure_http(build, case, args.seconds, 32)
                    row.update(case=case, server=str(build), round=i)
                    rows[index].append(row)
                    print(json.dumps(row), file=out, flush=True)
            passed &= compare(case, *rows, floor)
    return int(not passed)


if __name__ == "__main__":
    raise SystemExit(main())
