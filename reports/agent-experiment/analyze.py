"""analyze.py blind  -> per-run table without variants (for grading)
   analyze.py report -> unblinded summary per variant and task"""
import json, os, re, sys, statistics as st

E = os.path.dirname(os.path.abspath(__file__))
M = json.load(open(os.path.join(E, "mapping.json"), encoding="utf-8"))
GRADES = os.path.join(E, "grades.json")


def run(rid):
    d = os.path.join(E, "runs", rid)
    res = json.load(open(os.path.join(d, "result.json"), encoding="utf-8"))
    tools, fin, adrs, skill, extract = [], None, set(), False, 0
    for l in open(os.path.join(d, "transcript.jsonl"), encoding="utf-8"):
        try:
            m = json.loads(l)
        except ValueError:
            continue
        if m.get("type") == "assistant":
            for c in m["message"]["content"]:
                if c.get("type") == "tool_use":
                    s = json.dumps(c["input"])
                    tools.append(c["name"])
                    skill |= c["name"] == "Skill"
                    extract += s.count("adr-instructions extract") + s.count("adr-instructions generate")
                    for n in re.findall(r"decisions[/\\\\]+(\d{4})|\b(0\d{3})(?=[-*])|for \w+ in ((?:0\d{3} ?)+)", s):
                        for g in n:
                            adrs |= set(re.findall(r"0\d{3}", g))
                    for n in []:
                        adrs.add(n)
                    for grp in re.findall(r"for f in ((?:\d{4} ?)+)", s):
                        adrs |= set(grp.split())
                    if re.search(r"decisions[/\\\\]+\*|decisions/\*\.md|head[^|]*\*\.md", s):
                        adrs.add("all-headers")
        if m.get("type") == "result":
            fin = m
    task = M[rid]["task"]
    chk = res["checks"].get(task, {"verdict": "no-check", "detail": res["check_output"][-300:]})
    u = fin["usage"] if fin else {}
    return {"rid": rid, "task": task, "verdict": chk["verdict"], "detail": chk["detail"], "tests": res["tests_pass"],
            "turns": fin and fin["num_turns"], "cost": fin and fin["total_cost_usd"], "sec": res["seconds"],
            "in_tok": u.get("input_tokens", 0) + u.get("cache_read_input_tokens", 0) + u.get("cache_creation_input_tokens", 0),
            "out_tok": u.get("output_tokens", 0), "adrs": sorted(adrs), "skill": skill, "extract": extract,
            "answer": (fin or {}).get("result", ""), "error": (fin or {}).get("is_error")}


rids = [r for r in M if not M[r].get("dry") and os.path.exists(os.path.join(E, "runs", r, "result.json"))]
rows = [run(r) for r in sorted(rids, key=lambda r: (M[r]["task"], r))]

if sys.argv[1] == "blind":
    for r in rows:
        print(f"{r['rid']} {r['task']} {r['verdict']:<10} tests={r['tests']} {r['detail'][:110]}")
        print(f"    ADRs read: {' '.join(a for a in r['adrs'] if a != 'all-headers')}{' +headers' if 'all-headers' in r['adrs'] else ''}")
        mentions = sorted(set(re.findall(r"ADR-?0*(\d+)", r["answer"])), key=int)
        print(f"    ADRs cited in answer: {mentions}")
    sys.exit()

grades = json.load(open(GRADES, encoding="utf-8")) if os.path.exists(GRADES) else {}
for r in rows:
    r["variant"] = M[r["rid"]]["variant"]
    r["final"] = grades.get(r["rid"], {}).get("verdict", r["verdict"])
print("run      task var verdict    final      tests turns  cost   sec  in_tok  skill extract ADRs")
for r in sorted(rows, key=lambda r: (r["task"], r["variant"])):
    print(f"{r['rid']} {r['task']}   {r['variant']}   {r['verdict']:<10} {r['final']:<10} {str(r['tests']):<5} {r['turns']:>5} {r['cost']:.3f} {r['sec']:>4} {r['in_tok']:>7} {str(r['skill']):<5} {r['extract']:>3}  {' '.join(r['adrs'])}")
print()
for v in "AB":
    rs = [r for r in rows if r["variant"] == v]
    cnt = {k: sum(r["final"] == k for r in rs) for k in ("compliant", "violation", "incomplete")}
    print(f"Variant {v}: n={len(rs)} {cnt} tests_pass={sum(r['tests'] for r in rs)} "
          f"cost median={st.median(r['cost'] for r in rs):.3f} total={sum(r['cost'] for r in rs):.2f} "
          f"sec median={st.median(r['sec'] for r in rs)} turns median={st.median(r['turns'] for r in rs)} "
          f"in_tok median={st.median(r['in_tok'] for r in rs):.0f} skill used={sum(r['skill'] for r in rs)}")
    for t in sorted({r["task"] for r in rs}):
        print(f"   {t}: " + ", ".join(r["final"] for r in rs if r["task"] == t))
