"""Verify local matching against Compose with only synthetic inputs."""
import json
import os
from pathlib import Path
import subprocess
import time
from urllib.error import HTTPError
from urllib.request import Request, urlopen
from uuid import uuid4

base = os.environ.get("CAREERPILOT_TEST_URL", "http://127.0.0.1:3000")
marker = "cp-match-" + uuid4().hex
root = "/internal/matching"
headers = {"X-CareerPilot-Request": "1"}


def call(path, method="GET", payload=None, status=200, extra=None):
    request_headers = dict(extra or {})
    body = payload
    if payload is not None and not isinstance(payload, bytes):
        request_headers["Content-Type"] = "application/json"
        body = json.dumps(payload).encode()
    if method != "GET":
        request_headers.update(headers)
    try:
        response = urlopen(Request(base + path, body, request_headers, method=method), timeout=10)
    except HTTPError as exc:
        response = exc
    with response:
        assert response.status == status, (path, response.status, status)
        raw = response.read()
        return json.loads(raw) if "application/json" in response.headers.get("Content-Type", "") else raw


def wait(fetch, ready):
    start = time.monotonic()
    while time.monotonic() - start < 40:
        value = fetch()
        if ready(value):
            return value, time.monotonic() - start
        time.sleep(0.3)
    raise AssertionError("local processing did not complete within 40 seconds")


original = call(root + "/preferences")
if original["profileVersion"] or original["paused"]:
    raise SystemExit("Run matching smoke on a workspace with no selected or paused profile.")
resume_id = None
changed = False
try:
    assert b"Personalized recommendations" in call("/recommendations")
    assert b"All services operational" in call("/dashboard")
    assert call(root + "/preferences", extra={"Origin": "https://external.example"}, status=403)["code"] == "LOCAL_ACCESS_REQUIRED"
    assert call(root + "/recommendations?confidence=101", status=400)["code"] == "INVALID_REQUEST"
    assert call(root + "/runs", "POST", status=409)["code"] == "PROFILE_REQUIRED"
    fixture = Path(__file__).parents[2] / "resume" / "testdata" / "resume.docx"
    boundary = uuid4().hex
    descriptor = (f'--{boundary}\r\nContent-Disposition: form-data; name="file"; filename="{marker}.docx"\r\n'
                  "Content-Type: application/vnd.openxmlformats-officedocument.wordprocessingml.document\r\n\r\n").encode()
    document = call("/internal/resumes", "POST",
                    descriptor + fixture.read_bytes() + f"\r\n--{boundary}--\r\n".encode(), 201,
                    {"Content-Type": "multipart/form-data; boundary=" + boundary})
    resume_id, version = document["resumeId"], document["id"]
    resume_path = f"/internal/resumes/{resume_id}/versions/{version}"
    wait(lambda: call(resume_path + "/status"), lambda v: v["status"] == "ready")
    listing = {"company": marker, "title": "Synthetic Matching Backend Engineer", "location": "Example City",
               "workplace": "remote", "description": "Requirements\nGo or Java\nPostgreSQL",
               "sourceUrl": f"https://example.org/{marker}/a"}
    first = call("/internal/jobs/imports", "POST", listing)["id"]
    second_listing = {**listing, "title": "Synthetic Matching Data Engineer",
                      "description": "Requirements\nPython\nPreferred skills\nRust",
                      "sourceUrl": f"https://example.org/{marker}/b"}
    second = call("/internal/jobs/imports", "POST", second_listing)["id"]
    assert call("/internal/jobs/imports", "POST", {**listing, "sourceUrl": listing["sourceUrl"] + "?utm_source=test"})["id"] == first
    settings = {"profileVersion": version, "weights": [35, 15, 20, 15, 5, 10],
                "preferences": {"workplaces": {"values": ["remote"], "strict": True}}}
    plan = call(root + "/preferences", "PUT", settings)
    changed = True
    assert plan["profileRevision"] == 1
    call(root + "/runs", "POST", status=202)
    if os.environ.get("CAREERPILOT_MATCH_RESTART") == "1":
        subprocess.run(["docker", "compose", "restart", "api"], check=True)
    url = root + f"/compare?ids={first},{second}"

    def compare():
        try:
            return call(url)
        except AssertionError as error:
            if len(error.args) == 1 and error.args[0][1] in (404, 502):
                return []
            raise

    rows, latency = wait(compare, lambda values: len(values) == 2)
    assert rows[0]["jobId"] == first and rows[0]["match"]["eligibility"] == "eligible"
    assert any(f.get("candidateEvidence") and f["state"] == "matched" for f in rows[0]["match"]["findings"])
    assert any(f["state"] == "not_evidenced" for f in call(root + f"/matches/{second}/gaps"))
    count = call(root + "/summary")["saved"]
    call(root + f"/matches/{first}/saved", "PUT", {"saved": True})
    assert call(root + "/summary")["saved"] == count + 1
    assert any(item["id"] == first for item in call("/internal/jobs/browse?saved=true&status=all")["items"])
    assert any(item["jobId"] == first for item in call(root + "/recommendations?saved=true&confidence=1"))
    patched = call(resume_path + "/profile", "PATCH", {"revision": 1, "edits": [{"section": "skills", "value": "Python"}]})
    assert patched["revision"] == 2
    now = compare()
    assert all(row["profileRevision"] == 2 for row in now), "old profile revision served"

    corrected, _ = wait(compare, lambda values: len(values) == 2 and all(v["profileRevision"] == 2 for v in values))
    assert next(row for row in corrected if row["jobId"] == second)["match"]["eligibility"] == "eligible"
    listing["description"] = "Requirements\nRust"
    old = rows[0]["jobRevision"]
    assert call("/internal/jobs/imports", "POST", listing)["id"] == first
    assert all(r["jobRevision"] != old for r in compare() if r["jobId"] == first)
    updated, _ = wait(compare, lambda values: len(values) == 2 and all(v["jobRevision"] != old for v in values))
    assert next(v for v in updated if v["jobId"] == first)["match"]["eligibility"] != "eligible"
    browser = os.environ.get("CAREERPILOT_MATCH_BROWSER")
    if browser:
        subprocess.run(["node", browser, marker], check=True)
    print(f"PASS: local settings, queue, ranking, evidence, gaps, filters, compare and revision invalidation; initial two-job wait {latency:.2f}s")
finally:
    if changed:
        call(root + "/preferences", "PUT", {"profileVersion": "", "preferences": original["preferences"], "weights": original["weights"]})
    if resume_id:
        call("/internal/resumes/" + resume_id, "DELETE", status=204)
    subprocess.run(["docker", "compose", "exec", "-T", "db", "psql", "-U", "careerpilot", "-d", "careerpilot",
                    "-v", "ON_ERROR_STOP=1", "-q"], input=f"""BEGIN;
CREATE TEMP TABLE match_smoke_ids AS SELECT job_id FROM job_listings WHERE company='{marker}';
DELETE FROM job_listings WHERE company='{marker}';
DELETE FROM jobs WHERE id IN(SELECT job_id FROM match_smoke_ids)
 AND NOT EXISTS(SELECT 1 FROM job_listings WHERE job_id=jobs.id);
DELETE FROM matching_requirements WHERE job_revision IN(
 SELECT id FROM matching_job_revisions WHERE document->>'company'='{marker}');
DELETE FROM matching_job_revisions WHERE document->>'company'='{marker}';
COMMIT;
""", text=True, check=True)
