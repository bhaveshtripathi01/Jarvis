"""Synthetic Phase 3 checks against the running, loopback-only Compose web endpoint."""
import hashlib
import json
import os
from pathlib import Path
import time
from urllib.error import HTTPError
from urllib.request import Request, urlopen
import uuid

root = os.environ.get("CAREERPILOT_TEST_URL", "http://127.0.0.1:3000")
fixtures = Path(__file__).resolve().parent.parent / "testdata"
created = []


def request(path, method="GET", body=None, headers=None, expected=200):
    req = Request(root + path, data=body, method=method, headers=headers or {})
    try:
        result = urlopen(req, timeout=20)
    except HTTPError as err:
        result = err
    with result:
        assert result.status == expected, (method, path, result.status, expected, result.read()[:200])
        data = result.read()
        return json.loads(data) if "application/json" in result.headers.get("Content-Type", "") else data


def upload(name, data, content_type, expected=201, path=""):
    boundary = uuid.uuid4().hex
    body = (f'--{boundary}\r\nContent-Disposition: form-data; name="file"; filename="{name}"\r\n'
            f'Content-Type: {content_type}\r\n\r\n').encode() + data + f'\r\n--{boundary}--\r\n'.encode()
    result = request("/internal/resumes" + path, "POST", body, {
        "Content-Type": "multipart/form-data; boundary=" + boundary,
        "X-CareerPilot-Request": "1",
    }, expected)
    if expected == 201 and result["resumeId"] not in created:
        created.append(result["resumeId"])
    return result


def wait(version, expected):
    path = f'/internal/resumes/{version["resumeId"]}/versions/{version["id"]}'
    for _ in range(60):
        item = request(path + "/status")
        if item["status"] in ("ready", "failed"):
            assert item["status"] == expected, item["status"] + " " + item.get("errorCode", "")
            return path, item
        time.sleep(1)
    raise AssertionError("processing did not finish")


changes = {"X-CareerPilot-Request": "1"}
mime = "application/vnd.openxmlformats-officedocument.wordprocessingml.document"
try:
    assert b"My Resume" in request("/resume")
    assert b"All services operational" in request("/dashboard")
    assert request("/internal/resumes/limits", headers={"Origin": "https://example.invalid"}, expected=403)["code"]
    assert request("/internal/resumes", "POST", b"", expected=403)["code"]
    pdf = (fixtures / "resume.pdf").read_bytes()
    docx = (fixtures / "resume.docx").read_bytes()
    a = upload("../synthetic.pdf", pdf, "application/pdf")
    assert a["filename"] == "synthetic.pdf" and a["sha256"] == hashlib.sha256(pdf).hexdigest()
    before = {item["id"] for item in request("/internal/resumes")}
    assert upload("duplicate.pdf", pdf, "application/pdf", 409)["code"] == "DUPLICATE_FILE"
    assert {item["id"] for item in request("/internal/resumes")} == before, "duplicate transaction left a resume"
    assert upload("invalid.pdf", b"invalid", "application/pdf", 415)["code"] == "UNSUPPORTED_DOCUMENT"
    assert upload("wrong.pdf", pdf, "image/png", 415)["code"] == "UNSUPPORTED_DOCUMENT"
    assert upload("broken.pdf", b"%PDF-1.7", "application/pdf", 422)["code"] == "MALFORMED_DOCUMENT"
    assert upload("broken.docx", b"PK\x03\x04broken", mime, 422)["code"] == "MALFORMED_DOCUMENT"
    limit = request("/internal/resumes/limits")["maxBytes"]
    assert upload("large.pdf", b"0" * (limit + 1), "application/pdf", 413)["code"] == "FILE_TOO_LARGE"
    path, _ = wait(a, "ready")
    profile = request(path + "/profile")
    assert profile["experienceMonths"] == 17 and profile["method"] == "pdf_text"
    assert any(c.get("canonical") == "PostgreSQL" and c["origin"] == "explicit" for c in profile["claims"])
    assert any(c.get("page") == 1 for c in request(path + "/evidence").values())
    assert request(path + "/file") == pdf
    assert request(path + "/preview").startswith(b"\x89PNG\r\n\x1a\n")
    headers = {**changes, "Content-Type": "application/json"}
    patch = json.dumps({"revision": 1, "edits": [{"section": "languages", "value": "English"}]}).encode()
    assert request(path + "/profile", "PATCH", patch, headers)["revision"] == 2
    assert request(path + "/profile", "PATCH", patch, headers, 409)["code"] == "PROFILE_REVISION_CONFLICT"
    assert [item["revision"] for item in request(path + "/profile/revisions")] == [2, 1]
    preview = json.dumps(request(path + "/privacy-preview"))
    for marker in ("candidate@", "Fictional Example", "2020", "PostgreSQL"):
        assert marker not in preview
    assert json.loads(preview)["externalProcessing"] is False
    b = upload("synthetic.docx", docx, mime, path=f'/{a["resumeId"]}/versions')
    second, _ = wait(b, "ready")
    assert b["number"] == 2 and request(second + "/profile")["method"] == "docx"
    assert any("page" not in c for c in request(second + "/evidence").values())
    assert len(request(f'/internal/resumes/{a["resumeId"]}/versions')) == 2
    assert request(path + "/file") == pdf
    assert request(path + "/profile")["revision"] == 2
    scan = upload("scan.pdf", (fixtures / "scanned.pdf").read_bytes(), "application/pdf")
    scan_path, _ = wait(scan, "ready")
    scanned = request(scan_path + "/profile")
    assert scanned["method"] == "pdf_ocr" and any(c.get("canonical") == "Docker" for c in scanned["claims"])
    secured = upload("protected.pdf", (fixtures / "encrypted.pdf").read_bytes(), "application/pdf")
    secured_path, failed = wait(secured, "failed")
    assert failed["errorCode"] == "ENCRYPTED_DOCUMENT"
    assert request(secured_path + "/analyze", "POST", headers=changes, expected=202)["status"] == "pending"
    assert wait(secured, "failed")[1]["errorCode"] == "ENCRYPTED_DOCUMENT"
    for resume in list(created):
        request(f"/internal/resumes/{resume}", "DELETE", headers=changes, expected=204)
        created.remove(resume)
        request(f"/internal/resumes/{resume}", expected=404)
    request(path + "/file", expected=404)
    request(second + "/profile", expected=404)
    print("PASS: Compose web proxy, uploads, validation, duplicate rollback, PDF/DOCX/OCR, evidence, review, privacy, versions, retry, and deletion")
finally:
    for resume in created:
        request(f"/internal/resumes/{resume}", "DELETE", headers=changes, expected=204)
