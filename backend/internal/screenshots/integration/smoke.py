"""Exercise local screenshot OCR against a running Compose project with synthetic data."""
import collections
import json
import os
from pathlib import Path
import statistics
import subprocess
import sys
import time
from urllib.error import HTTPError
from urllib.parse import urlsplit
from urllib.request import Request, urlopen
import uuid

base = os.environ.get("CAREERPILOT_TEST_URL", "http://127.0.0.1:3000")
assert urlsplit(base).scheme == "http" and urlsplit(base).hostname in ("localhost", "127.0.0.1", "::1")
fixtures = Path(sys.argv[1] if len(sys.argv) > 1 else "/tmp/careerpilot-phase6-fixtures")
assets = []
prefix = "/internal/screenshots"
match_root = "/internal/matching"
manifest = json.loads((fixtures / "manifest.json").read_text())
# Put letters between the random groups so the synthetic employer name
# cannot accidentally contain a ten-digit sequence that looks like a phone.
suffix = uuid.uuid4().hex[:12]
marker = "Phase Six Fixture " + "a".join(suffix[i:i+4] for i in range(0, 12, 4))
job_url = "https://phase-six.example.org/jobs/" + marker.rsplit(" ", 1)[-1]


def call(path, method="GET", body=None, expected=200, headers=None):
    headers = dict(headers or {})
    if method != "GET":
        headers.setdefault("X-CareerPilot-Request", "1")
    if body is not None and not isinstance(body, bytes):
        headers["Content-Type"] = "application/json"
        body = json.dumps(body).encode()
    try:
        response = urlopen(Request(base + path, body, headers, method=method), timeout=15)
    except HTTPError as exc:
        response = exc
    with response:
        raw = response.read()
        if response.status not in (expected if isinstance(expected, tuple) else (expected,)):
            code = json.loads(raw).get("code") if "application/json" in response.headers.get("Content-Type", "") else None
            raise AssertionError((path, response.status, expected, code))
        if response.status in (200, 201, 202):
            assert response.headers.get("cache-control") == "no-store", path
        if "application/json" in response.headers.get("Content-Type", ""):
            return json.loads(raw)
        return raw


def upload(root, data, filename, content_type, expected=201):
    boundary = uuid.uuid4().hex
    body = (f'--{boundary}\r\nContent-Disposition: form-data; name="file"; filename="{filename}"\r\n'
            f'Content-Type: {content_type}\r\n\r\n').encode()
    return call(root, "POST", body + data + f"\r\n--{boundary}--\r\n".encode(), expected,
                {"Content-Type": f"multipart/form-data; boundary={boundary}"})


def wait(getter, predicate, seconds=60):
    start = time.monotonic()
    while time.monotonic() - start < seconds:
        value = getter()
        if predicate(value):
            return value, time.monotonic() - start
        time.sleep(.25)
    raise AssertionError("timed out waiting for local processing")


def field(review, name):
    return review["extraction"]["fields"].get(name, {}).get("value")


def evaluate():
    samples = {}
    measures, rss = [], []
    counts = {key: [0, 0, 0] for key in ("title", "jobId", "email")}
    misses = []
    for name, expected in manifest.items():
        content_type = "image/jpeg" if name.endswith(".jpg") else "image/png"
        asset = upload(prefix, (fixtures / name).read_bytes(), f"../{name}", content_type)
        asset_id = asset["id"]
        assets.append(asset_id)
        path = prefix + "/" + asset_id
        current, _ = wait(lambda: call(path), lambda item: item["status"] in ("review_required", "failed"))
        assert current["status"] == "review_required", (name, current)
        ocr = call(path + "/ocr")
        assert call(path + "/ocr?format=tsv").startswith(b"level\tpage_num")
        assert call(path + "/preview").startswith(b"\x89PNG")
        assert all(0 <= word["box"]["x"] <= 1.00001 and word["box"]["x"] + word["box"]["w"] <= 1.00001
                   for row in ocr["lines"] for word in row["words"]), name
        items = call(path + "/extractions")
        samples[name] = (asset_id, items)
        if name == "recipients.png":
            assert field(items[0], "email") is None, "Ambiguous recipient was selected automatically"
        if name == "ambiguous.png":
            assert all(field(item, "email") is None for item in items), "OCR-corrected address was selected automatically"
        actual = {
            "title": [field(item, "title") for item in items if field(item, "title")],
            "jobId": [field(item, "jobId") for item in items if field(item, "jobId")],
            "email": [email["value"] for item in items for email in item["extraction"]["emails"]],
        }
        for key in counts:
            observed, truth = collections.Counter(actual[key]), collections.Counter(expected[key])
            tp = sum((observed & truth).values())
            fp, fn = sum(observed.values()) - tp, sum(truth.values()) - tp
            for n, count in enumerate((tp, fp, fn)):
                counts[key][n] += count
            if fp or fn:
                misses.append((name, key, fp, fn))
        warning_union = {warning for item in items for warning in item["extraction"]["warnings"]}
        assert set(expected["warnings"]) <= warning_union, (name, warning_union)
        measures.append(ocr["durationMs"])
        rss.append(ocr.get("peakRssKiB", 0))
        print(f"{name}: reviews={len(items)} rotation={ocr['rotation']} OCR={ocr['durationMs']} ms peak_child_RSS={rss[-1]} KiB")
    for key, (tp, fp, fn) in counts.items():
        print(f"{key}: TP={tp} FP={fp} FN={fn} exact_precision={tp/max(1,tp+fp):.3f} exact_recall={tp/max(1,tp+fn):.3f}")
    print(f"accuracy_misses={misses}")
    print(f"ocr_latency_ms: min={min(measures)} median={statistics.median(measures)} max={max(measures)}; peak child RSS={max(rss)} KiB")
    return samples


def delete_fixture_catalog():
    # Never remove an existing job. Only this run's unique reserved URL and
    # synthetic company qualify for cleanup.
    cleanup = f"""
BEGIN;
CREATE TEMP TABLE phase6_fixture_catalog AS SELECT job_id,matching_revision FROM job_listings
WHERE company='{marker}' AND source_url='{job_url}';
DELETE FROM job_listings WHERE company='{marker}' AND source_url='{job_url}';
DELETE FROM jobs WHERE id IN (SELECT job_id FROM phase6_fixture_catalog)
 AND NOT EXISTS (SELECT 1 FROM job_listings WHERE job_id=jobs.id);
DELETE FROM matching_requirements WHERE job_revision IN (SELECT matching_revision FROM phase6_fixture_catalog)
 AND NOT EXISTS (SELECT 1 FROM job_listings WHERE matching_revision=matching_requirements.job_revision);
DELETE FROM matching_job_revisions WHERE id IN (SELECT matching_revision FROM phase6_fixture_catalog)
 AND NOT EXISTS (SELECT 1 FROM job_listings WHERE matching_revision=matching_job_revisions.id);
COMMIT;
"""
    subprocess.run(["docker", "compose", "exec", "-T", "db", "psql", "-U", "careerpilot", "-d", "careerpilot",
                    "-v", "ON_ERROR_STOP=1", "-q"], input=cleanup, text=True, check=True)


original = None
resume_id = None
selected = False
browser = os.environ.get("CAREERPILOT_PHASE6_BROWSER")
browser_only = "--browser-only" in sys.argv
assert not browser_only or browser, "Browser-only requires CAREERPILOT_PHASE6_BROWSER."
clean_id = None
try:
    limits = call(prefix + "/limits")
    assert call(prefix, headers={"Origin": "https://external.example"}, expected=403)["code"] == "LOCAL_ACCESS_REQUIRED"
    assert call(prefix + "/limits", headers={"Sec-Fetch-Site": "cross-site"}, expected=403)["code"]
    assert call(prefix + "/bad-id/preview", expected=404)["code"] == "NOT_FOUND"
    for name, status, code in [
        ("malformed.png", 400, "INVALID_IMAGE"),
        ("oversized.png", 413, "IMAGE_DIMENSIONS_EXCEEDED"),
    ]:
        assert upload(prefix, (fixtures / name).read_bytes(), name, "image/png", status)["code"] == code
    assert upload(prefix, b"not an image", "pretend.png", "image/png", 415)["code"] == "UNSUPPORTED_IMAGE"
    assert upload(prefix, b"x" * (limits["maxBytes"] + 1), "large.png", "image/png", 413)["code"] == "FILE_TOO_LARGE"

    if not browser_only:
        ocr_samples = evaluate()
        clean_id, items = ocr_samples["clean.png"]
        assert items[0]["status"] == "review_required" and items[0]["revision"] == 1
        assert field(items[0], "title") == "Backend Engineer"
        duplicate = upload(prefix, (fixtures / "clean.png").read_bytes(), "renamed.jpg", "image/jpeg", 409)
        assert duplicate["code"] == "DUPLICATE_SCREENSHOT" and duplicate["existingId"] == clean_id
        assert call(prefix + "/" + clean_id + "/preview", headers={"Origin": "https://external.example"}, expected=403)["code"]

    if "--evaluate-only" not in sys.argv:
        original = call(match_root + "/preferences")
        assert not original["profileVersion"] and not original["paused"], "Use a stack with no selected or paused profile."
        resume_fixture = Path(__file__).resolve().parents[2] / "resume/testdata/resume.docx"
        resume = upload("/internal/resumes", resume_fixture.read_bytes(), "synthetic-phase6.docx",
                        "application/vnd.openxmlformats-officedocument.wordprocessingml.document")
        resume_id = resume["resumeId"]
        version = resume["id"]
        wait(lambda: call(f"/internal/resumes/{resume_id}/versions/{version}/status"), lambda item: item["status"] == "ready")
        call(match_root + "/preferences", "PUT", {"profileVersion": version,
             "weights": original["weights"], "preferences": original["preferences"]})
        selected = True
        if browser:
            # The Chrome run starts from a fresh upload of this same fixture.
            if clean_id:
                call(prefix + "/" + clean_id, "DELETE", expected=204)
                assets.remove(clean_id)
            subprocess.run(["node", browser, str(fixtures), marker, job_url], check=True)
        else:
            path = prefix + "/" + clean_id + "/opportunities/1"
            assert call(path + "/import", "POST", {"revision": 1}, 409)["code"] == "SCREENSHOT_CONFIRMATION_REQUIRED"
            assert call(path, "PATCH", {"revision": 1, "fields": {"applicationUrl": "https://127.0.0.1/unsafe"}}, 400)["code"]
            changes = {"revision": 1, "fields": {"company": marker, "applicationUrl": job_url, "title": "Backend Platform Engineer"}}
            edited = call(path, "PATCH", changes)
            assert edited["revision"] == 2 and edited["extraction"]["fields"]["title"]["origin"] == "user"
            assert call(path + "/confirm", "POST", {"revision": 1}, 409)["code"] == "SCREENSHOT_REVISION_CONFLICT"
            assert call(path + "/confirm", "POST", {"revision": 2})["status"] == "confirmed"
            start = time.monotonic()
            imported = call(path + "/import", "POST", {"revision": 2})
            job_id = imported["jobId"]
            assert job_id == call(path + "/import", "POST", {"revision": 2})["jobId"]
            rows = call("/internal/jobs/" + job_id)
            assert rows[0]["title"] == "Backend Platform Engineer" and rows[0]["applyUrl"] == job_url
            serialized = json.dumps(rows)
            assert "Taylor Example" not in serialized and "careers@meridian" not in serialized and "Mention the job reference" not in serialized
            match, _ = wait(lambda: call(path + "/match", expected=(200, 202)), lambda item: item["status"] == "ready")
            assert match["match"]["jobId"] == job_id and match["match"]["profileVersion"] == version
            call(prefix + "/" + clean_id, "DELETE", expected=204)
            assets.remove(clean_id)
            assert call(prefix + "/" + clean_id + "/ocr", expected=404)["code"] == "NOT_FOUND"
            assert call("/internal/jobs/" + job_id)[0]["id"] == job_id
            print(f"PASS: correction, optimistic revision check, confirmation, idempotent import, privacy, deletion, automatic matching in {time.monotonic()-start:.2f} s")
finally:
    for asset_id in assets:
        call(prefix + "/" + asset_id, "DELETE", expected=204)
    if selected:
        call(match_root + "/preferences", "PUT", {"profileVersion": "", "weights": original["weights"], "preferences": original["preferences"]})
    if resume_id:
        call("/internal/resumes/" + resume_id, "DELETE", expected=204)
    if "--evaluate-only" not in sys.argv:
        delete_fixture_catalog()
