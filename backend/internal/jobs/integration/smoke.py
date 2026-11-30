"""Check the Compose web proxy and synthetic job workflow on loopback."""
import json
import os
from datetime import datetime, timedelta, timezone
import subprocess
from urllib.error import HTTPError
from urllib.request import Request, urlopen
from uuid import uuid4

base = os.environ.get("CAREERPILOT_TEST_URL", "http://127.0.0.1:3000")
marker = "cp-phase4-" + uuid4().hex
source_url = "https://jobs.example.org/" + marker


def call(path, method="GET", payload=None, status=200, headers=None):
    headers = dict(headers or {})
    data = None
    if payload is not None:
        headers.update({"Content-Type": "application/json", "X-CareerPilot-Request": "1"})
        data = json.dumps(payload).encode()
    try:
        response = urlopen(Request(base + path, data=data, headers=headers, method=method), timeout=10)
    except HTTPError as exc:
        response = exc
    with response:
        assert response.status == status, (path, response.status, status, response.read()[:160])
        raw = response.read()
        return json.loads(raw) if "application/json" in response.headers.get("Content-Type", "") else raw


try:
    assert b"Job discovery" in call("/jobs")
    assert b"All services operational" in call("/dashboard")
    assert call("/internal/jobs/sources", headers={"Origin": "https://external.example"}, status=403)["code"]
    assert call("/internal/jobs/imports", "POST", status=403)["code"]
    path = "/internal/jobs"
    assert call(path + "?status=invented", status=400)["code"] == "INVALID_REQUEST"
    assert call(path + "/sources", "PUT", {"provider": "ashby", "board": "../test", "company": marker}, 400)["code"]
    source = call(path + "/sources", "PUT", {
        "provider": "ashby", "board": marker, "company": marker, "enabled": False, "intervalMinutes": 45,
    })
    assert call(path + "/discover", "POST", {"sourceId": source["id"]}, 409)["code"] == "SOURCE_DISABLED"
    assert call(path + "/sources/" + source["id"] + "/runs") == []
    assert any(item["id"] == source["id"] and item["intervalMinutes"] == 45 for item in call(path + "/sources"))
    listing = {
        "company": marker,
        "title": "Synthetic Platform Specialist",
        "location": "Example City",
        "description": "Employment type: Full-time\nExperience: 3 years\nRequirements\nPostgreSQL and Docker\nPreferred skills\nTerraform",
        "workplace": "remote",
        "sourceUrl": source_url + "?utm_campaign=fixture",
        "applyUrl": source_url + "/apply",
    }
    invalid = {**listing, "sourceUrl": "http://127.0.0.1/admin"}
    assert call(path + "/imports", "POST", invalid, 400)["code"]
    first = call(path + "/imports", "POST", listing)
    assert call(path + "/imports", "POST", {**listing, "sourceUrl": source_url + "?utm_source=fixture"}) == first
    jobs = call(path + "?q=%22Synthetic%20Platform%20Specialist%22%20PostgreSQL&freshness=unknown&limit=100")
    job = next(item for item in jobs if item["id"] == first["id"])
    assert job["verification"] == "unverified" and job["postedAt"] is None
    assert {item["kind"] for item in job["skills"]} == {"required", "preferred"}
    browse = path + "?q=%22Synthetic%20Platform%20Specialist%22%20PostgreSQL&location=Example&workplace=remote&employment=full-time&experience=3"
    browse = browse.replace("?q=", "/browse?q=")
    filtered = call(browse + "&limit=1")
    assert filtered["total"] == 1 and filtered["items"][0]["id"] == first["id"]
    assert filtered["items"][0]["employment"] == "full-time" and filtered["items"][0]["experienceYears"] == 3
    assert call(browse + "&offset=10") == {"total": 1, "items": []}

    items = call(path + "/" + first["id"])
    assert len(items) == 1 and items[0]["applyUrl"] == listing["applyUrl"]
    now = datetime.now(timezone.utc)
    listing["postedAt"] = (now - timedelta(hours=2)).isoformat()
    listing["expiresAt"] = (now - timedelta(hours=1)).isoformat()
    assert call(path + "/imports", "POST", listing) == first
    assert any(item["id"] == first["id"] for item in call(path + "?status=closed&freshness=recent&limit=100"))
    assert all(item["id"] != first["id"] for item in call(path + "?status=open&limit=100"))
    print("PASS: web proxy, registry, security, import, dedup, search, dates, skill evidence and expiry")
finally:
    # Clean up only the uniquely named synthetic rows introduced by this run.
    subprocess.run(
        ["docker", "compose", "exec", "-T", "db", "psql", "-U", "careerpilot", "-d", "careerpilot",
         "-v", "ON_ERROR_STOP=1", "-q"],
        input=f"""BEGIN;
CREATE TEMP TABLE phase4_smoke_ids AS
 SELECT job_id FROM job_listings WHERE company='{marker}' AND canonical_url='{source_url}';
DELETE FROM job_listings WHERE company='{marker}' AND canonical_url='{source_url}';
DELETE FROM jobs WHERE id IN (SELECT job_id FROM phase4_smoke_ids)
 AND NOT EXISTS (SELECT 1 FROM job_listings WHERE job_id=jobs.id);
DELETE FROM job_sources WHERE provider='ashby' AND board='{marker}' AND company='{marker}';
COMMIT;
""", text=True, check=True,
    )
