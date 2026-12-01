"""Bounded live public-source workflow on the running local Compose stack.

This retains public source rows and their permitted public job data.
The optional matching probe uses a temporary synthetic resume.
"""
import json
import os
import sys
import time
from pathlib import Path
from urllib.error import HTTPError
from urllib.parse import urlencode
from urllib.request import Request, urlopen
from uuid import uuid4

base = os.environ.get("CAREERPILOT_TEST_URL", "http://127.0.0.1:3000")
root = "/internal/jobs"
headers = {"X-CareerPilot-Request": "1"}


def call(path, method="GET", payload=None, expected=200):
    request_headers = dict(headers)
    body = None
    if payload is not None:
        request_headers["Content-Type"] = "application/json"
        body = json.dumps(payload).encode()
    try:
        response = urlopen(Request(base + path, body, request_headers, method=method), timeout=20)
    except HTTPError as exc:
        response = exc
    with response:
        data = response.read()
        assert response.status == expected, (path, response.status, expected, data[:160])
        return json.loads(data) if data else None


sources = call(root + "/sources")
assert len(sources) >= 31, f"verified source catalog too small: {len(sources)}"
targets = {
    ("greenhouse", "figma"), ("greenhouse", "gitlab"),
    ("lever", "palantir"), ("lever", "wealthfront"),
    ("ashby", "linear"), ("ashby", "cursor"), ("himalayas", "india"),
}
selected = {}
for src in sources:
    key = (src["provider"], src["board"])
    if key in targets:
        selected[key] = src
assert set(selected) == targets, f"missing verified live board(s): {targets - set(selected)}"

runs = {}
for key, src in (() if "--report-only" in sys.argv else selected.items()):
    if not src["enabled"]:
        src = call(root + "/sources", "PUT", {
            "provider": src["provider"], "board": src["board"], "company": src["company"],
            "enabled": True, "intervalMinutes": 360,
        })
    result = call(root + "/discover", "POST", {"sourceId": src["id"]}, 202)
    runs[key] = (src["id"], result["id"])

started = time.monotonic()
final = {}
while runs and time.monotonic() - started < 300:
    for key, (source_id, run_id) in list(runs.items()):
        history = call(root + f"/sources/{source_id}/runs")
        current = next((run for run in history if run["id"] == run_id), None)
        if current and current["status"] in ("succeeded", "failed"):
            final[key] = current
            del runs[key]
    if runs:
        time.sleep(1)
assert not runs, f"live synchronization deadline exceeded: {sorted(runs)}"
for key, run in final.items():
    print(f"source={key[0]}/{key[1]} status={run['status']} fetched={run['fetchedCount']} inserted={run['insertedCount']} updated={run['updatedCount']} closed={run['closedCount']} duration_ms={run['durationMs']} error={run.get('errorCode')}")

failed = {key: value.get("errorCode") for key, value in final.items() if value["status"] != "succeeded"}
if failed:
    print(f"live_source_failures={failed}")
if final:
    assert {key[0] for key, run in final.items() if run["status"] == "succeeded"} == {
        "greenhouse", "lever", "ashby", "himalayas",
    }, "at least one successful live sync per provider is required"

queries = ["Software Engineer", "Associate Software Engineer", "Backend Developer", "Java Developer",
           "Golang Developer", "Rust Developer", "Python Developer", "AI Engineer", "DevOps Engineer",
           "Graduate Engineer Trainee"]
for query in queries:
    totals = []
    for filters in ({}, {"eligibility": "based"}, {"eligibility": "eligible"}, {"level": "entry"}):
        result = call(root + "/browse?" + urlencode({"q": query, "status": "open", "limit": 1, **filters}))
        totals.append(result["total"])
    print(f"search={query!r} total={totals[0]} india_based={totals[1]} india_eligible_remote={totals[2]} entry_level={totals[3]}")

all_jobs = call(root + "/browse?" + urlencode({"status": "open", "sort": "discovered", "limit": 50}))
print(f"recently_discovered_page={len(all_jobs['items'])} first_page_total={all_jobs['total']}")
india = call(root + "/browse?" + urlencode({"status": "open", "country": "IN", "limit": 1}))
based = call(root + "/browse?status=open&eligibility=based&limit=1")
eligible = call(root + "/browse?" + urlencode({"status": "open", "eligibility": "eligible", "limit": 1}))
entry = call(root + "/browse?" + urlencode({"status": "open", "level": "entry", "limit": 1}))
print(f"india_location_or_eligibility={india['total']} india_based={based['total']} india_eligible_remote={eligible['total']} entry_level={entry['total']}")
print(f"elapsed_seconds={time.monotonic() - started:.2f}; source registrations and public listings intentionally retained")

if "--match" in sys.argv:
    match_root = "/internal/matching"
    original = call(match_root + "/preferences")
    assert not original["profileVersion"] and not original["paused"], "Use a local stack with no selected or paused profile."
    marker = "phase52-live-" + uuid4().hex
    resume = Path(__file__).resolve().parents[2] / "resume/testdata/resume.docx"
    body = (f'--{marker}\r\nContent-Disposition: form-data; name="file"; filename="{marker}.docx"\r\n'
            "Content-Type: application/vnd.openxmlformats-officedocument.wordprocessingml.document\r\n\r\n").encode()
    body += resume.read_bytes() + f"\r\n--{marker}--\r\n".encode()
    request = Request(base + "/internal/resumes", body, {
        **headers, "Content-Type": "multipart/form-data; boundary=" + marker,
    }, method="POST")
    with urlopen(request, timeout=20) as result:
        assert result.status == 201
        document = json.load(result)
    resume_id, version = document["resumeId"], document["id"]
    resume_path = f"/internal/resumes/{resume_id}/versions/{version}"
    selected_profile = False
    try:
        for _ in range(30):
            if call(resume_path + "/status")["status"] == "ready":
                break
            time.sleep(1)
        else:
            raise AssertionError("synthetic resume did not process within 30 seconds")
        start_match = time.monotonic()
        call(match_root + "/preferences", "PUT", {
            "profileVersion": version, "preferences": original["preferences"], "weights": original["weights"],
        })
        selected_profile = True
        # Leave queue creation to the automatic matching worker.
        for _ in range(30):
            ranked = call(match_root + "/recommendations?limit=10")
            if ranked:
                break
            time.sleep(1)
        else:
            raise AssertionError("automatic matching returned no results within 30 seconds")
        elapsed = time.monotonic() - start_match
        assert all(a["match"]["score"] >= b["match"]["score"] for a, b in zip(ranked, ranked[1:]))
        first = ranked[0]
        assert first["profileVersion"] == version and first["profileRevision"] == 1 and first["jobRevision"]
        detail = call(root + "/" + first["jobId"])
        assert detail[0]["provider"] in {"greenhouse", "lever", "ashby", "himalayas"}
        assert call(match_root + f"/matches/{first['jobId']}")["jobRevision"] == first["jobRevision"]
        print(f"automatic_ranking_first_page={len(ranked)} provider={detail[0]['provider']} latency_seconds={elapsed:.2f}")
    finally:
        if selected_profile:
            call(match_root + "/preferences", "PUT", {
                "profileVersion": "", "preferences": original["preferences"], "weights": original["weights"],
            })
        call("/internal/resumes/" + resume_id, "DELETE", expected=204)
