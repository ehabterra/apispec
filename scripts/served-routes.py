#!/usr/bin/env python3
"""Record the routes the fixtures really serve.

Most routers do not print their routes, so every fixture is built with copies of
its router library that can list them (scripts/servedroutes) and a copy of Go
whose HTTP server asks for that list instead of listening. All copies live in a
temporary directory. A fixture runs as scripts/runtime-routes.py runs the gin
ones: from a copy, without network, killed after a few seconds.

The lists go to internal/routermodel/testdata/<router>_runtime_routes.txt, one
"fixture VERB path" per line, for chi with the middleware in front. A fixture
that crashes, serves nothing or serves something that is not a router is named
in the output here. One that cannot be built keeps its old lines, and the script
exits with 1.

usage: scripts/served-routes.py [-r ROUTER] [fixture ...]
"""

import argparse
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
OUTPUT = ROOT / "internal" / "routermodel" / "testdata"
DUMP = ROOT / "scripts" / "servedroutes"
# The router libraries: their module, and the file that lists the routes.
LIBRARIES = {
    "chi": [(r"github\.com/go-chi/chi(?:/v\d+)?", "chi.go.txt")],
    "echo": [(r"github\.com/labstack/echo/v4", "echo4.go.txt"), (r"github\.com/labstack/echo/v5", "echo5.go.txt")],
    "fiber": [(r"github\.com/gofiber/fiber/v[23]", "fiber.go.txt")],
    "mux": [(r"github\.com/gorilla/mux", "mux.go.txt")],
    "nethttp": [],
}
SERVES = ("ListenAndServe() error {", "ListenAndServeTLS(certFile, keyFile string) error {",
          "Serve(l net.Listener) error {")
# These open their port themselves, which the sandbox refuses, so they are stopped first.
START = re.compile(r"^func \((\w+) (\*App|\*Echo|StartConfig)\) (Listen|Start)\w*\(.*\) error \{$", re.M)
DUMPS = {("*App", "Listen"): "apispecServe({})", ("*Echo", "Start"): "http.ApispecServe({})",
         ("StartConfig", "Start"): "http.ApispecServe(h)"}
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
    text = text.replace("func (mux *ServeMux) registerErr(patstr string, handler Handler) error {", """\
func (mux *ServeMux) registerErr(patstr string, handler Handler) error {
	apispecRegister(mux, patstr, handler)""")
    # A module below Go 1.22 registers here, where "GET /x" is no verb and path.
    for name in ("mux", "DefaultServeMux"):
        for call, handler in (("handle", "handler"), ("handleFunc", "HandlerFunc(handler)")):
            line = f"{name}.mux121.{call}(pattern, handler)"
            text = text.replace(f"\t{line}", f"\tapispecRegister({name}, pattern, {handler})\n\t\t{line}")
    text = text.replace("func StripPrefix(prefix string, h Handler) Handler {", """\
func StripPrefix(prefix string, h Handler) Handler {
	out := apispecStrip(prefix, h)
	if prefix != "" {
		apispecCuts(out, prefix, h)
	}
	return out
}

func apispecStrip(prefix string, h Handler) Handler {""")
    if text.count("apispecRegister(") != 5 or "apispecStrip(" not in text:
        sys.exit("net/http has changed: ServeMux or StripPrefix is not as expected")
    server.write_text(text)
    shutil.copy(DUMP / "http.go.txt", copy / "src/net/http/apispec_dump.go")
    return copy


def routes_of(fixture, go):
    """Return the name, the routes, None if it could not be built, and what to say about it."""
    with tempfile.TemporaryDirectory() as d:
        tmp = Path(d).resolve()
        src = tmp / "src"
        shutil.copytree(fixture, src)
        env = dict(os.environ, GOFLAGS="-mod=mod", GOWORK="off", GOPROXY="off", GOSUMDB="off",
                   GOTOOLCHAIN="local", GOROOT=str(go), PATH=f"{go}/bin:{os.environ['PATH']}")
        code, out, err = gin.run(["go", "list", "-m", "-f", "{{.Path}} {{.Dir}}", "all"], src, env, 120)
        if code:
            return fixture.name, None, "go list -m failed: " + err.strip()[-200:]
        libraries = [lib for libs in LIBRARIES.values() for lib in libs]
        for i, (module, where) in enumerate(re.findall(r"^(\S+) (\S+)$", out, re.M)):
            dump = next((d for m, d in libraries if re.fullmatch(m, module)), None)
            if not dump:
                continue
            lib = tmp / f"lib{i}"
            shutil.copytree(where, lib, ignore=shutil.ignore_patterns("_examples", "*_test.go"))
            subprocess.run(["chmod", "-R", "u+w", str(lib)], check=True)
            shutil.copy(DUMP / dump, lib / "apispec_dump.go")
            for file in lib.glob("*.go"):
                text = file.read_text()
                file.write_text(START.sub(lambda m: f"{m[0]}\n\tif true {{\n\t\t{DUMPS[m[2], m[3]].format(m[1])}\n"
                                          "\t\treturn nil\n\t}", text))
            gin.run(["go", "mod", "edit", f"-replace={module}={lib}"], src, env, 60)
        code, out, err = gin.run(
            ["go", "list", "-f", '{{if eq .Name "main"}}{{.ImportPath}}{{end}}', "./..."], src, env, 120)
        if code:
            return fixture.name, None, "go list failed: " + err.strip()[-200:]
        found, problem = set(), ""
        run_env = {"PATH": "/usr/bin:/bin", "HOME": str(tmp), "TMPDIR": str(tmp), "PORT": "0"}
        for i, pkg in enumerate(out.split()):
            binary = tmp / f"bin{i}"
            code, out2, err = gin.run(["go", "build", "-o", str(binary), pkg], src, env, 300)
            if code:
                return fixture.name, None, "build failed: " + (out2 + err).strip()[-200:]
            _, out2, err = gin.run(gin.sandbox(tmp) + [str(binary)], tmp, run_env, 10)
            lines = {line[8:].rstrip() for line in out2.splitlines() if line.startswith("APISPEC ")}
            other = sorted(line[6:] for line in lines if line.startswith("OTHER "))
            found |= {line for line in lines if not line.startswith("OTHER ")}
            if other:
                problem = "serves something that is not a known router: " + ", ".join(other)
            crash = gin.CRASH.search(err)
            if crash:
                problem = crash[0][:120]
        if len(found) > MAX_ROUTES:
            return fixture.name, set(), f"{len(found)} routes, left out"
        return fixture.name, found, problem or ("" if found else "listed no route")


def fixtures_of(router):
    """The fixtures that import the router; for net/http, those that import none."""
    def imports(fixture, modules):
        return any(re.search(rb'"' + m.encode() + rb'[/"]', s) for s in gin.go_files(fixture).values() for m in modules)
    everything = [p.parent for p in sorted(gin.TESTDATA.glob("*/go.mod"))]
    if router != "nethttp":
        return [f for f in everything if imports(f, [m for m, _ in LIBRARIES[router]])]
    others = [m for libs in LIBRARIES.values() for m, _ in libs] + [r"github\.com/gin-gonic/gin"]
    return [f for f in everything if not imports(f, others)]


def write(router, names, go):
    """Write the list of a router. Return whether every fixture could be built."""
    output = OUTPUT / f"{router}_runtime_routes.txt"
    saved = output.read_text().splitlines() if output.exists() else []
    saved = [line for line in saved if line and line[0] != "#"]
    lines, built = {line for line in saved if names and line.split(" ")[0] not in names}, True
    with concurrent.futures.ThreadPoolExecutor(5) as pool:
        for name, found, problem in pool.map(lambda f: routes_of(f, go),
                                             [f for f in fixtures_of(router) if not names or f.name in names]):
            if found is None:  # keep what was saved
                found, built = {line.split(" ", 1)[1] for line in saved if line.split(" ")[0] == name}, False
            lines |= {f"{name} {route}" for route in found}
            if problem:
                print(f"  {name}: {problem}")
    what = "and the middleware in front of each" if router == "chi" else "as the router lists them"
    output.write_text(f"# Routes the {router} fixtures serve, {what}.\n"
                      "# Generated by scripts/served-routes.py; do not edit by hand.\n"
                      + "".join(line + "\n" for line in sorted(lines)))
    print(f"{len(lines)} routes in {output.relative_to(ROOT)}", flush=True)
    return built


def main():
    args = argparse.ArgumentParser(usage=__doc__.split("usage: ")[1])
    args.add_argument("-r", "--router", action="append", choices=LIBRARIES)
    args.add_argument("fixture", nargs="*")
    args = args.parse_args()
    OUTPUT.mkdir(parents=True, exist_ok=True)
    routers = args.router or list(LIBRARIES)
    unknown = set(args.fixture) - {f.name for r in routers for f in fixtures_of(r)}
    if unknown:
        sys.exit(f"no such fixture: {', '.join(sorted(unknown))}")
    gin.check_sandbox()
    with tempfile.TemporaryDirectory() as d:
        go = patched_go(Path(d).resolve())
        built = [write(router, args.fixture, go) for router in routers]
    sys.exit(0 if all(built) else 1)


if __name__ == "__main__":
    main()
