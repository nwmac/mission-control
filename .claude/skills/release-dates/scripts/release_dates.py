#!/usr/bin/env python3
"""Read and change the release dates of Mission Control projects (SoftwareProject resources).

    release_dates.py projects                       the projects, and how many dated milestones each has
    release_dates.py show PROJECT                   the dates set in Mission Control, as JSON
    release_dates.py milestones PROJECT             the project's milestones on GitHub, with their dates
    release_dates.py set PROJECT [--replace] [--dry-run] < changes.json

changes.json is a list of milestones:

    [{"milestone": "v2.16.1", "date": "2026-12-15", "codeFreeze": "2026-12-01",
      "bugComplete": "2026-11-27", "featureComplete": "2026-11-06"},
     {"milestone": "v2.15.7", "codeFreeze": null},         # null takes one date away
     {"milestone": "v2.14.9", "remove": true}]             # takes all of its dates away

Only the fields given change; with --replace, each milestone given gets exactly the dates given.
Milestones that are not given are never touched. All changes to a project are one update, which
is retried if someone else changed the project meanwhile. Needs kubectl, and get and update on
softwareprojects (and get on services/proxy for milestones) in the namespace.

Common options: --namespace (default: workbench), --context, --kubeconfig, and for milestones
--backend URL to call the Mission Control backend directly instead of through the Kubernetes
API's service proxy.
"""
import argparse
import datetime
import json
import subprocess
import sys

KEYS = ["date", "codeFreeze", "bugComplete", "featureComplete", "codeComplete"]
STEPS = KEYS[1:]
ATTEMPTS = 5


class Failed(Exception):
    pass


def kubectl(args, opts, stdin=None):
    cmd = ["kubectl"]
    if opts.kubeconfig:
        cmd += ["--kubeconfig", opts.kubeconfig]
    if opts.context:
        cmd += ["--context", opts.context]
    p = subprocess.run(cmd + args, input=stdin, capture_output=True, text=True)
    if p.returncode != 0:
        raise Failed(p.stderr.strip() or p.stdout.strip())
    return p.stdout


def projects_path(opts, name=""):
    # Plain REST paths: no API discovery is needed, which not every account may do
    return f"/apis/workbench.cattle.io/v1alpha1/namespaces/{opts.namespace}/softwareprojects" + (f"/{name}" if name else "")


def get_project(name, opts):
    return json.loads(kubectl(["get", "--raw", projects_path(opts, name)], opts))


def check_date(value, where):
    try:
        datetime.date.fromisoformat(value)
    except (TypeError, ValueError):
        raise Failed(f"{where}: {value!r} is not a date like 2026-12-15")


def validate(changes):
    """Returns the changes by milestone, or raises Failed with every problem at once."""
    if not isinstance(changes, list):
        raise Failed("the input must be a JSON list of milestones")
    problems, out = [], {}
    for i, c in enumerate(changes):
        where = f"item {i + 1}"
        if not isinstance(c, dict) or not isinstance(c.get("milestone"), str) or not c["milestone"].strip():
            problems.append(f"{where}: needs \"milestone\", the milestone's title as on GitHub")
            continue
        m = c["milestone"]
        where = f"{m}"
        if m in out:
            problems.append(f"{where}: given twice")
        unknown = set(c) - set(KEYS) - {"milestone", "remove"}
        if unknown:
            problems.append(f"{where}: unknown fields {sorted(unknown)}; dates are {KEYS}")
        for k in KEYS:
            if c.get(k) is not None:
                try:
                    check_date(c[k], f"{where} {k}")
                except Failed as e:
                    problems.append(str(e))
        if c.get("remove") and any(k in c for k in KEYS):
            problems.append(f"{where}: \"remove\" takes all dates away; give no dates with it")
        out[m] = c
    if problems:
        raise Failed("\n".join(problems))
    return out


def merged(entry, change, replace):
    """The milestone's entry after the change; None if it has no dates left."""
    if change.get("remove"):
        return None
    new = {} if replace else {k: v for k, v in entry.items() if k in KEYS}
    for k in KEYS:
        if k in change:
            if change[k] is None:
                new.pop(k, None)
            else:
                new[k] = change[k]
    problems = []
    release = new.get("date")
    for k in STEPS:
        if release and k in new and new[k] > release:
            problems.append(f"{change['milestone']}: {k} {new[k]} is after the release date {release}")
    if problems:
        raise Failed("\n".join(problems))
    return {"milestone": change["milestone"], **{k: new[k] for k in KEYS if k in new}} if new else None


def apply_changes(dates, changes, replace):
    by = {d["milestone"]: d for d in dates}
    report = []
    for m, change in changes.items():
        before = by.get(m)
        after = merged(before or {}, change, replace)
        if after == before or (after is None and before is None):
            report.append((m, "unchanged", before))
            continue
        if after is None:
            by.pop(m, None)
            report.append((m, "removed", None))
        else:
            by[m] = after
            report.append((m, "set" if before else "added", after))
    return sorted(by.values(), key=lambda d: d["milestone"]), report


def cmd_set(opts):
    changes = validate(json.load(sys.stdin))
    for attempt in range(1, ATTEMPTS + 1):
        p = get_project(opts.project, opts)
        dates, report = apply_changes(p["spec"].get("releaseDates", []), changes, opts.replace)
        for m, what, entry in report:
            print(f"{what:9} {m} {json.dumps({k: v for k, v in (entry or {}).items() if k != 'milestone'})}")
        if opts.dry_run or all(what == "unchanged" for _, what, _ in report):
            return
        # Saved as a whole, with the version that was read: Kubernetes refuses it if someone
        # changed the project meanwhile, and then everything is read again
        if dates:
            p["spec"]["releaseDates"] = dates
        else:
            p["spec"].pop("releaseDates", None)
        p.pop("status", None)
        try:
            kubectl(["replace", "--raw", projects_path(opts, opts.project), "-f", "-"], opts, stdin=json.dumps(p))
            print(f"saved {opts.project}")
            return
        except Failed as e:
            if not any(x in str(e) for x in ("has been modified", "Conflict", "409")) or attempt == ATTEMPTS:
                raise
            print("changed meanwhile, trying again", file=sys.stderr)


def cmd_projects(opts):
    items = json.loads(kubectl(["get", "--raw", projects_path(opts)], opts))["items"]
    for p in items:
        s = p["spec"]
        issues = (s.get("issues") or {}).get("repository") or s["repository"]
        print(f"{p['metadata']['name']}\t{s.get('displayName', '')}\t{s['repository']}\tissues: {issues}\t{len(s.get('releaseDates', []))} milestones with dates")


def cmd_show(opts):
    print(json.dumps(get_project(opts.project, opts)["spec"].get("releaseDates", []), indent=2))


def cmd_milestones(opts):
    path = f"api/projects/{opts.project}/milestones"
    if opts.backend:
        import urllib.request
        with urllib.request.urlopen(f"{opts.backend.rstrip('/')}/{path}", timeout=30) as r:
            body = r.read().decode()
    else:
        body = kubectl(["get", "--raw", f"/api/v1/namespaces/{opts.namespace}/services/http:{opts.service}:8080/proxy/{path}"], opts)
    out = []
    for m in json.loads(body)["milestones"]:
        out.append({"milestone": m["title"], "state": m["state"], "githubDueOn": (m.get("githubDueOn") or "")[:10] or None,
                    "releaseDate": (m.get("dueOn") or "")[:10] or None, "releaseDateFrom": m.get("dueSource"),
                    **{k: v[:10] for k, v in (m.get("steps") or {}).items()}})
    print(json.dumps(out, indent=2))


def main():
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("--namespace", "-n", default="workbench")
    ap.add_argument("--context")
    ap.add_argument("--kubeconfig")
    sub = ap.add_subparsers(dest="cmd", required=True)
    sub.add_parser("projects")
    for name in ("show", "milestones", "set"):
        s = sub.add_parser(name)
        s.add_argument("project", help="name of the SoftwareProject resource")
        if name == "milestones":
            s.add_argument("--backend", help="URL of the backend, e.g. http://127.0.0.1:8080")
            s.add_argument("--service", default="workbench", help="name of the backend's Service")
        if name == "set":
            s.add_argument("--replace", action="store_true", help="each milestone given gets exactly the dates given")
            s.add_argument("--dry-run", action="store_true", help="only print what would change")
    opts = ap.parse_args()
    try:
        {"projects": cmd_projects, "show": cmd_show, "milestones": cmd_milestones, "set": cmd_set}[opts.cmd](opts)
    except Failed as e:
        print(f"error: {e}", file=sys.stderr)
        sys.exit(1)
    except json.JSONDecodeError as e:
        print(f"error: the input is not JSON: {e}", file=sys.stderr)
        sys.exit(1)


if __name__ == "__main__":
    main()
