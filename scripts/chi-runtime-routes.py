#!/usr/bin/env python3
"""Record the routes the chi fixtures really serve, and their middleware.

chi does not print its routes, so every fixture is built with a copy of chi that
lists them (scripts/chiroutes/chi.go.txt) and a copy of Go whose HTTP server asks
for that list instead of listening (scripts/chiroutes/http.go.txt). Both copies
live in a temporary directory. A fixture runs as scripts/runtime-routes.py runs
the gin ones: from a copy, without network, killed after a few seconds.

The list goes to internal/routermodel/testdata/chi_runtime_routes.txt, one
"fixture VERB path middleware,middleware" per line. A fixture that serves
nothing, or something that is not a chi router, is named in the output here.

usage: scripts/chi-runtime-routes.py [fixture ...]
"""

import concurrent.futures
import importlib.util
import os
import re
import shutil
import subprocess
import sys
import tempfile
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
OUTPUT = ROOT / "internal" / "routermodel" / "testdata" / "chi_runtime_routes.txt"
DUMP = ROOT / "scripts" / "chiroutes"
SERVES = ("ListenAndServe() error {", "ListenAndServeTLS(certFile, keyFile string) error {",
          "Serve(l net.Listener) error {")
# A fixture with more routes than this mounts a router on itself.
MAX_ROUTES = 1000

sys.dont_write_bytecode = True
spec = importlib.util.spec_from_file_location("runtime_routes", ROOT / "scripts" / "runtime-routes.py")
gin = importlib.util.module_from_spec(spec)
spec.loader.exec_module(gin)


def patched_go(tmp):
    """A copy of the Go installation whose HTTP server lists routes."""
    root = subprocess.run(["go", "env", "GOROOT"], capture_output=True, text=True, check=True, cwd=ROOT).stdout.strip()
    copy = tmp / "go"
    shutil.copytree(root, copy, symlinks=True)
    subprocess.run(["chmod", "-R", "u+w", str(copy)], check=True)
    server = copy / "src/net/http/server.go"
    text = server.read_text()
    for name in SERVES:
        head = re.search(r"func \(\w+ \*Server\) " + re.escape(name), text)
        if not head:
            sys.exit(f"net/http has no {name}")
        recv = re.match(r"func \((\w+)", head[0])[1]
        text = text.replace(head[0], f"{head[0]}\n\tapispecServe({recv})")
    server.write_text(text)
    shutil.copy(DUMP / "http.go.txt", copy / "src/net/http/apispec_dump.go")
    return copy


def routes_of(fixture, go):
    with tempfile.TemporaryDirectory() as d:
        tmp = Path(d).resolve()
        src = tmp / "src"
        shutil.copytree(fixture, src)
        env = dict(os.environ, GOFLAGS="-mod=mod", GOWORK="off", GOPROXY="off", GOSUMDB="off",
                   GOTOOLCHAIN="local", GOROOT=str(go), PATH=f"{go}/bin:{os.environ['PATH']}")
        _, out, _ = gin.run(["go", "list", "-m", "-f", "{{.Path}} {{.Dir}}", "all"], src, env, 120)
        for i, (module, where) in enumerate(re.findall(r"^(github\.com/go-chi/chi(?:/v\d+)?) (\S+)$", out, re.M)):
            chi = tmp / f"chi{i}"
            shutil.copytree(where, chi, ignore=shutil.ignore_patterns("_examples", "*_test.go"))
            chi.chmod(0o755)
            shutil.copy(DUMP / "chi.go.txt", chi / "apispec_dump.go")
            gin.run(["go", "mod", "edit", f"-replace={module}={chi}"], src, env, 60)
        code, out, err = gin.run(
            ["go", "list", "-f", '{{if eq .Name "main"}}{{.ImportPath}}{{end}}', "./..."], src, env, 120)
        if code:
            return fixture.name, set(), "go list failed: " + err.strip()[-200:]
        found, problem = set(), ""
        run_env = {"PATH": "/usr/bin:/bin", "HOME": str(tmp), "TMPDIR": str(tmp), "PORT": "0"}
        for i, pkg in enumerate(out.split()):
            binary = tmp / f"bin{i}"
            code, out2, err = gin.run(["go", "build", "-o", str(binary), pkg], src, env, 300)
            if code:
                return fixture.name, set(), "build failed: " + (out2 + err).strip()[-200:]
            _, out2, err = gin.run(gin.sandbox(tmp) + [str(binary)], tmp, run_env, 10)
            lines = {l[8:].rstrip() for l in out2.splitlines() if l.startswith("APISPEC ")}
            found |= {l for l in lines if not l.startswith("OTHER")}
            crash = gin.CRASH.search(err)
            if crash:
                problem = crash[0][:120]
        if len(found) > MAX_ROUTES:
            return fixture.name, set(), f"{len(found)} routes, left out"
        return fixture.name, found, problem or ("" if found else "listed no route")


def main():
    names = sys.argv[1:]
    fixtures = [p.parent for p in sorted(gin.TESTDATA.glob("*/go.mod"))
                if any(b'"github.com/go-chi/chi' in s for s in gin.go_files(p.parent).values())]
    unknown = set(names) - {f.name for f in fixtures}
    if unknown:
        sys.exit(f"no such chi fixture: {', '.join(sorted(unknown))}")
    gin.check_sandbox()
    lines = OUTPUT.read_text().splitlines() if names and OUTPUT.exists() else []
    lines = {l for l in lines if l and l[0] != "#" and l.split(" ")[0] not in names}
    with tempfile.TemporaryDirectory() as d:
        go = patched_go(Path(d).resolve())
        with concurrent.futures.ThreadPoolExecutor(5) as pool:
            for name, found, problem in pool.map(lambda f: routes_of(f, go),
                                                 [f for f in fixtures if not names or f.name in names]):
                lines |= {f"{name} {l}" for l in found}
                if problem:
                    print(f"  {name}: {problem}")
    OUTPUT.write_text("# Routes the chi fixtures serve, and the middleware in front of each.\n"
                      "# Generated by scripts/chi-runtime-routes.py; do not edit by hand.\n"
                      + "".join(l + "\n" for l in sorted(lines)))
    print(f"{len(lines)} routes in {OUTPUT.relative_to(ROOT)}")


if __name__ == "__main__":
    main()
