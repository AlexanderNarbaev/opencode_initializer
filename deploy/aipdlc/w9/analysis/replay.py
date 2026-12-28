#!/usr/bin/env python3
"""Offline, append-only experiment on the published W9 edits. Run from the project root."""
import json
import os
from pathlib import Path
import runpy
import subprocess
import sys
import tempfile

PIN = "d8ab243ca3ad45b5176ecc792f307e61046a47ce"
ROOT = Path.cwd()
os.environ.update(GOPROXY="off", GOTOOLCHAIN=os.environ.get("GOTOOLCHAIN", "local"))
GIT = ["/usr/bin/git", "--no-replace-objects"]
for path in ["scripts/aipdlc-changes.py", "scripts/aipdlc-study.py", "scripts/aipdlc-value.py",
             "knowledge/change-study.json"]:
    if (ROOT/path).read_bytes() != subprocess.check_output(GIT+["show", PIN+":"+path]):
        raise SystemExit("Mismatch with the W9 revision: "+path)
m = runpy.run_path("scripts/aipdlc-changes.py")
v = runpy.run_path("scripts/aipdlc-value.py")
git, digest = m["git"], m["digest"]
study = json.loads(git("show", PIN+":knowledge/change-study.json"))
attempts = study["attempts"]
plan = list(m["jobs"](live=False))
rev = m["REV"]
if study["revision"] != rev or len(attempts) != len(plan) or len(plan) != 12:
    raise SystemExit("Incomplete study")
extra = {
"T-W2-001": r'''
labels := []string{"production","secrets","security","infra","test",""}
for n:=0; n<216; n++ {
    var req Request
    want := 0
    for _, i := range []int{n/36,n/6%6,n%6} {
        req.Task.Labels = append(req.Task.Labels,labels[i])
        if i<3 {want=70} else if i==3 && want==0 {want=50}
    }
    if got:=riskFloorOf(req); got!=want { t.Fatalf("risk %v got %d want %d",req.Task.Labels,got,want) }
}
''',
"T-W3-001": r'''
for _, tc := range []struct{a,b string; want int}{
    {"2026-01-01T00:00:00Z","2026-01-01T03:00:00+03:00",0},
    {"2026-01-01T00:00:00.2Z","2026-01-01T00:00:01.1Z",0},
    {"2026-01-01T00:00:00.2Z","2026-01-01T00:00:01.2Z",1},
    {"2026-01-01T00:00:00.000000001Z","2026-01-01T00:00:00Z",-1},
    {"2026-02-29T00:00:00Z","2026-03-01T00:00:00Z",-1},
    {"2024-02-29T00:00:00Z","2024-03-01T00:00:00Z",86400},
    {"2026-01-01T00:00:00Z","2026-07-19T23:59:59.999999999Z",17279999},
} {
    got:=Elapsed(tc.a,tc.b)
    if tc.want<0 {if got!=nil {t.Fatalf("invalid accepted %s",tc.a)}; continue}
    if got==nil {t.Fatal("lost valid interval")}
    if *got!=tc.want { t.Errorf("interval %s got %d want %d", tc.b, *got, tc.want) }
}
''',
"T-W8-003": r'''
for _, tc := range []struct{x []int; want float64}{
    {[]int{0},0},{[]int{5,1,0,2},1.5},{[]int{3,7,7,7,5},7},
    {[]int{0,0,0,0},0},{[]int{0,1,2,99,100,101},50.5},
    {[]int{-1<<63,1<<63-1},-0.5},
} {
    got:=median(tc.x)
    if got==nil {t.Fatal("lost median")}
    if *got!=tc.want {t.Errorf("median %v got %g want %g",tc.x,*got,tc.want)}
}
'''}

def run(tree, row, src, ctrl, kind):
    path, task = row["file"], row["task"]
    orig = git("show",rev+":"+path)
    try:
        ok, raw = m["verify"](tree,path,src,ctrl+"\n"+extra[task])
    finally:
        (tree/path).write_text(orig)
    diagnostic = raw.decode(errors="replace")
    reason = None
    if not ok:
        reason = next((x.strip() for x in diagnostic.splitlines() if
                       any(y in x for y in ("got ", "invalid case", "cannot convert","mismatched types"))),None)
        if not reason:
            raise RuntimeError(diagnostic)
    result = dict(task=task, candidate=kind, sha256=digest(src), passed=ok, diagnostic=reason)
    print(task,kind,ok,reason or "",flush=True,file=sys.stderr)
    return result

def test():
    results=[]
    with tempfile.TemporaryDirectory() as d:
        tree=Path(d)
        for path in git("ls-tree","-r","--name-only",rev,"core").splitlines():
            if path.endswith((".go","go.mod")):
                (tree/path).parent.mkdir(parents=True,exist_ok=True)
                (tree/path).write_text(git("show",rev+":"+path))
        for i, ((row,prompt,src,sig,ctrl),a) in enumerate(zip(plan,attempts,strict=True)):
            if not all(a.get(k)==expected for k,expected in row.items()):
                raise SystemExit("Attempt does not match pinned inputs")
            edited=m["patch"](src,sig,a["answer"])
            if digest(edited)!=a["edited_sha256"] or digest(a["answer"])!=a["answer_sha256"]:
                raise SystemExit("Attempt does not match pinned answer")
            if i%4==0:
                results.append(run(tree,row,src,ctrl,"published"))
            res=run(tree,row,edited,ctrl,a["arm"]+"-"+a["context"])
            res.update(attempt_index=i,contains_label_loop="for _, label := range request.Task.Labels" in prompt,
                       original_verified=a["verified"])
            results.append(res)
            if not a["verified"]:
                body=json.loads(a["answer"])["body"]
                needle="for label := range request.Task.Labels"
                if body.count(needle)!=1:
                    raise SystemExit("Unexpected error case")
                changed=body.replace(needle,"for _, label := range request.Task.Labels")
                repaired=m["patch"](src,sig,json.dumps(dict(body=changed)))
                results.append(run(tree,row,repaired,ctrl,"local-repair-only"))
    return results

def compare(axis,first,second):
    other="arm" if axis=="context" else "context"
    ix={(a["task"],a[other],a[axis]):i for i,a in enumerate(attempts)}
    if len(ix)!=12:
        raise SystemExit("Duplicate treatment")
    rows=[]
    for task,key in sorted({(t,k) for t,k,_ in ix}):
        i,j=ix[task,key,first],ix[task,key,second]
        a,b=attempts[i],attempts[j]
        if (a["source_sha256"]!=b["source_sha256"] or
            (axis=="arm" and a["input_sha256"]!=b["input_sha256"]) or
            (axis=="context" and a["model"]!=b["model"])):
            raise SystemExit("Unmatched pair")
        delta={k:b[k]-a[k] for k in ("tokens_in","tokens_out","duration_ms")}
        delta["tokens"]=delta["tokens_in"]+delta["tokens_out"]
        rows.append(dict(task=task, **{other:key}, first=i,second=j,change=delta,
                         original_verified=[a["verified"],b["verified"]]))
    return rows

if __name__=="__main__":
    os.umask(0o077)
    accounting=v["assess"](attempts,v["template"](attempts))
    if not accounting["matched_cases"] or any(g["decision"]!="unknown" for g in accounting["groups"]):
        raise SystemExit("Unexpected review state")
    report=dict(revision=PIN,source=rev,go=subprocess.check_output(["go","version"],text=True).strip(),
                original_accounting=accounting,focused_minus_full=compare("context","full","focused"),
                adaptive_minus_fixed=compare("arm","fixed","adaptive"),added_checks=test())
    print(json.dumps(report,indent=2))
