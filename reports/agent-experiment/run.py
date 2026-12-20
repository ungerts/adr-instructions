"""Runs experiment runs. Usage: run.py plan <reps> | run.py go <rid>... | run.py all [parallel]

Each run copies base/ into runs/<rid>/work, adds the variant files, runs
`claude -p` headless and then the black-box checks. The run ID is random;
the variant is stored only in mapping.json, so grading can stay blind.
"""
import json, os, random, secrets, shutil, subprocess, sys, time
from concurrent.futures import ThreadPoolExecutor

E = os.path.dirname(os.path.abspath(__file__))
RUNS = os.path.join(E, "runs")
MAP = os.path.join(E, "mapping.json")
TASKS = json.load(open(os.path.join(E, "tasks.json"), encoding="utf-8"))
SKILL = os.path.join(E, "..", "..", "skills", "architecture-context")
MODEL = "claude-sonnet-5-5"
VIEWS = """views:
  implementation:
    description: Instructions for code changes
    includeSections: [patterns, antiPatterns, agentGuidance, implementationReferences]
  full:
    description: All supported ADR information
    includeSections: [confirmation, context, decisionDrivers, consideredOptions, prosAndCons, moreInformation, patterns, antiPatterns, agentGuidance, implementationReferences]
"""
ALLOWED = ["Read", "Edit", "Write", "Glob", "Grep", "Skill", "TodoWrite", "Bash", "PowerShell"]
DISALLOWED = ["WebFetch", "WebSearch", "Agent", "Task"]


def load():
    return json.load(open(MAP, encoding="utf-8")) if os.path.exists(MAP) else {}


def plan(reps):
    m = load()
    items = [(t, v) for t in sorted(TASKS) for v in "AB" for _ in range(reps)]
    random.shuffle(items)
    for t, v in items:
        m[secrets.token_hex(4)] = {"task": t, "variant": v, "order": len(m)}
    json.dump(m, open(MAP, "w", encoding="utf-8"), indent=1)
    print(len(m), "runs planned")


def git(cwd, *args):
    subprocess.run(["git", *args], cwd=cwd, check=True, capture_output=True)


def go(rid):
    spec = load()[rid]
    d = os.path.join(RUNS, rid)
    if os.path.exists(os.path.join(d, "result.json")):
        return
    shutil.rmtree(d, ignore_errors=True)
    work = os.path.join(d, "work")
    shutil.copytree(os.path.join(E, "base"), work)
    env = dict(os.environ)
    if spec["variant"] == "B":
        shutil.copytree(SKILL, os.path.join(work, ".claude", "skills", "architecture-context"))
        open(os.path.join(work, ".adr-instructions.yaml"), "w", encoding="utf-8", newline="\n").write(VIEWS)
        env["PATH"] = os.path.join(E, "bin") + os.pathsep + env["PATH"]
    git(work, "init", "-q")
    git(work, "add", "-A")
    git(work, "-c", "user.name=exp", "-c", "user.email=exp@example.invalid", "commit", "-qm", "base")
    cmd = ["claude", "-p", TASKS[spec["task"]], "--model", MODEL, "--output-format", "stream-json", "--verbose",
           "--setting-sources", "project", "--strict-mcp-config", "--no-session-persistence",
           "--permission-mode", "dontAsk", "--max-turns", "80",
           "--allowedTools", *ALLOWED, "--disallowedTools", *DISALLOWED]
    t0 = time.time()
    with open(os.path.join(d, "transcript.jsonl"), "w", encoding="utf-8") as out:
        p = subprocess.run(cmd, cwd=work, env=env, stdout=out, stderr=subprocess.PIPE, stdin=subprocess.DEVNULL,
                           text=True, encoding="utf-8", timeout=45 * 60, shell=(os.name == "nt"))
    dur = time.time() - t0
    diff = subprocess.run(["git", "diff", "HEAD"], cwd=work, capture_output=True, text=True, encoding="utf-8").stdout
    subprocess.run(["git", "add", "-A", "-N"], cwd=work)
    diff = subprocess.run(["git", "diff", "HEAD", "--", ".", ":!.claude", ":!.adr-instructions.yaml"], cwd=work,
                          capture_output=True, text=True, encoding="utf-8").stdout
    open(os.path.join(d, "diff.patch"), "w", encoding="utf-8").write(diff)
    tests = subprocess.run(["go", "test", "./..."], cwd=work, capture_output=True, text=True)
    shutil.copy(os.path.join(E, "checks", "zz_check_test.go.txt"), os.path.join(work, "internal", "httpapi"))
    chk = subprocess.run(["go", "test", "./internal/httpapi", "-run", "Check", "-v", "-count=1"], cwd=work,
                         capture_output=True, text=True)
    os.remove(os.path.join(work, "internal", "httpapi", "zz_check_test.go"))
    results = {}
    for line in chk.stdout.splitlines():
        if "RESULT " in line:
            t, verdict, *detail = line.split("RESULT ", 1)[1].split(" ")
            results[t] = {"verdict": verdict, "detail": " ".join(detail)}
    res = {"exit": p.returncode, "stderr": p.stderr[-2000:], "seconds": round(dur), "tests_pass": tests.returncode == 0,
           "tests_tail": tests.stdout[-1500:] + tests.stderr[-500:], "check_compiles": bool(results),
           "check_output": "" if results else (chk.stdout + chk.stderr)[-2000:], "checks": results}
    json.dump(res, open(os.path.join(d, "result.json"), "w", encoding="utf-8"), indent=1)
    print(rid, spec["task"], "exit", p.returncode, f"{dur:.0f}s", results.get(spec["task"], {}).get("verdict", "no-check"), flush=True)


if __name__ == "__main__":
    if sys.argv[1] == "plan":
        plan(int(sys.argv[2]))
    elif sys.argv[1] == "go":
        for rid in sys.argv[2:]:
            go(rid)
    elif sys.argv[1] == "all":
        m = load()
        todo = sorted((r for r in m if not os.path.exists(os.path.join(RUNS, r, "result.json"))), key=lambda r: m[r]["order"])
        with ThreadPoolExecutor(int(sys.argv[2]) if len(sys.argv) > 2 else 2) as ex:
            list(ex.map(go, todo))
