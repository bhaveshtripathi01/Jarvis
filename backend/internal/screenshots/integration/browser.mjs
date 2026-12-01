// Headless Chrome end-to-end check. Called by smoke.py with synthetic fixtures.
import assert from "node:assert/strict";
import { spawn } from "node:child_process";
import fs from "node:fs";
import path from "node:path";

const [fixtureDir, company, jobURL] = process.argv.slice(2);
assert(fixtureDir && /^Phase Six Fixture [a-f0-9]+$/.test(company));
const base = process.env.CAREERPILOT_TEST_URL ?? "http://127.0.0.1:3000";
assert(["localhost", "127.0.0.1", "[::1]"].includes(new URL(base).hostname));
const profile = fs.mkdtempSync("/tmp/careerpilot-phase6-chrome-");
const chrome = spawn(process.env.CHROME_BIN ?? "google-chrome", [
  "--headless", "--no-first-run", "--disable-background-networking", "--disable-dev-shm-usage",
  "--remote-debugging-port=0", "--user-data-dir=" + profile, "about:blank",
], { stdio: "ignore" });
const wait = (ms) => new Promise((resolve) => setTimeout(resolve, ms));
async function until(fn, label, limit = 250) {
  for (let i = 0; i < limit; i++) {
    const result = await fn();
    if (result) return result;
    await wait(200);
  }
  throw new Error("Timed out: " + label);
}

let ws;
let page;
let assetID;
const created = new Set();
const network = new Set();
const screenshotStatuses = [];
const exceptions = [];
let duplicateResponses = 0;
try {
  const port = await until(() => {
    const file = path.join(profile, "DevToolsActivePort");
    return fs.existsSync(file) && fs.readFileSync(file, "utf8").split("\n")[0];
  }, "Chromium debug port");
  const targets = await (await fetch(`http://127.0.0.1:${port}/json/list`)).json();
  ws = new WebSocket(targets[0].webSocketDebuggerUrl);
  await new Promise((resolve, reject) => { ws.onopen = resolve; ws.onerror = reject; });
  const responses = new Map();
  const uploads = new Set();
  let next = 0;
  ws.onmessage = ({ data }) => {
    const value = JSON.parse(data);
    const task = responses.get(value.id);
    if (task) {
      responses.delete(value.id);
      if (value.error) task.reject(new Error(value.error.message));
      else task.resolve(value.result);
    }
    if (value.method === "Network.requestWillBeSent") {
      network.add(new URL(value.params.request.url).origin);
    }
    if (value.method === "Runtime.exceptionThrown") {
      exceptions.push(value.params.exceptionDetails.exception?.description?.split("\n")[0] ?? value.params.exceptionDetails.text);
    }
    if (value.method === "Network.responseReceived" && value.params.response.url.includes("/internal/screenshots")) {
      screenshotStatuses.push(value.params.response.status);
    }
    if (value.method === "Network.responseReceived" &&
        value.params.response.url === base + "/internal/screenshots" && value.params.response.status === 201) {
      uploads.add(value.params.requestId);
    }
    if (value.method === "Network.responseReceived" &&
        value.params.response.url === base + "/internal/screenshots" && value.params.response.status === 409) {
      duplicateResponses++;
    }
    if (value.method === "Network.loadingFinished" && uploads.delete(value.params.requestId)) {
      void page("Network.getResponseBody", { requestId: value.params.requestId }).then(({ body }) => {
        created.add(JSON.parse(body).id);
      }).catch(() => undefined);
    }
  };
  page = (method, params = {}) => new Promise((resolve, reject) => {
    const id = ++next;
    responses.set(id, { resolve, reject });
    ws.send(JSON.stringify({ id, method, params }));
  });
  async function evaluate(expression) {
    const result = await page("Runtime.evaluate", { expression, returnByValue: true, awaitPromise: true });
    if (result.exceptionDetails) throw new Error(result.exceptionDetails.exception?.description ?? "Browser evaluation failed");
    return result.result.value;
  }
  async function click(label) {
    await until(() => evaluate(`(() => {
      const button = [...document.querySelectorAll("button")].find((b) => b.textContent.trim() === ${JSON.stringify(label)});
      if (!button || button.disabled) return false;
      button.click(); return true;
    })()`), label);
  }
  async function change(field, value) {
    await evaluate(`(() => {
      const input = document.getElementById("review-field-" + ${JSON.stringify(field)});
      Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, "value").set.call(input, ${JSON.stringify(value)});
      input.dispatchEvent(new Event("input", { bubbles:true }));
    })()`);
  }
  await page("Page.enable");
  await page("DOM.enable");
  await page("Network.enable");
  await page("Runtime.enable");
  await page("Emulation.setDeviceMetricsOverride", {width: 1440, height: 1000, deviceScaleFactor: 1, mobile: false});
  await page("Page.navigate", {url: base + "/dashboard"});
  await until(() => evaluate(`(() => {
    const entry = document.querySelector('a[aria-label="Screenshot Intelligence"]');
    if (!entry) return false;
    entry.click(); return true;
  })()`), "Screenshot Intelligence navigation");
  await until(() => evaluate(`document.querySelector("h1")?.textContent === "Screenshot Intelligence" &&
    Object.keys(document.querySelector('input[type=file]') ?? {}).some(k => k.startsWith("__reactProps"))`), "hydrated screenshot workspace");

  const { root } = await page("DOM.getDocument");
  const { nodeId } = await page("DOM.querySelector", { nodeId: root.nodeId, selector: "input[type=file]" });
  await page("DOM.setFileInputFiles", { nodeId, files: [path.resolve(fixtureDir, "clean.png")] });
  assetID = await until(() => evaluate(`(() => {
    const img = document.querySelector('img[alt="Private recruitment screenshot"]');
    if (!img || img.naturalWidth === 0) return null;
    const route = new URL(img.src, location.href).pathname.split("/");
    return route.at(-1) === "preview" ? route.at(-2) : null;
  })()`), "private preview", 80);
  assert(/^[a-f0-9-]{36}$/.test(assetID));
  created.add(assetID);
  await until(() => evaluate(`document.getElementById("review-field-title")?.value === "Backend Engineer"`), "OCR job title");
  await evaluate(`document.querySelector('button[aria-label="Show job title evidence"]').click()`);
  await until(() => evaluate(`document.querySelectorAll('.pointer-events-none.absolute.border-amber-500').length > 0`), "word evidence boxes");
  await change("company", company);
  await change("applicationUrl", jobURL);
  await change("title", "Backend Platform Engineer");
  await click("Save corrections");
  await until(() => evaluate('document.body.textContent.includes("Revision 2")'), "saved review revision");
  await evaluate(`[...document.querySelectorAll('input[type=checkbox]')].find(x => x.parentNode.textContent.includes("I reviewed")).click()`);
  await click("Confirm review");
  await until(() => evaluate('document.body.textContent.includes("Import to job catalog")'), "confirmed UI");
  const confirmed = await (await fetch(base + `/internal/screenshots/${assetID}/extractions`)).json();
  assert.equal(confirmed[0].status, "confirmed");
  assert.equal(confirmed[0].extraction.fields.title.origin, "user");
  await click("Import to job catalog");
  await until(() => evaluate('document.body.textContent.includes("Resume compatibility")'), "job import");
  const imported = await (await fetch(base + `/internal/screenshots/${assetID}/extractions`)).json();
  assert.equal(imported[0].status, "imported");
  assert(imported[0].jobId);
  const started = performance.now();
  await until(() => evaluate(`document.body.textContent.includes("Requirements and evidence") &&
    document.body.textContent.includes("Backend Platform Engineer")`), "automatic resume compatibility", 1100);
  const listing = await (await fetch(base + `/internal/jobs/${imported[0].jobId}`)).json();
  assert.equal(listing[0].applyUrl, jobURL);
  assert(!JSON.stringify(listing).includes("careers@meridian.example.org"));
  assert(!JSON.stringify(listing).includes("Taylor Example"));
  console.log(`Chrome upload, OCR evidence, correction, confirmation and match passed. Browser match wait ${((performance.now()-started)/1000).toFixed(2)} s.`);

  const bytes = fs.readFileSync(path.join(fixtureDir, "clean.png")).toString("base64");
  for (const event of ["paste", "drop"]) {
    const previous = duplicateResponses;
    await evaluate(`(() => {
      const element = document.querySelector('[aria-label="Paste or drop screenshot images"]');
      const payload = new DataTransfer();
      payload.items.add(new File([Uint8Array.from(atob(${JSON.stringify(bytes)}), c => c.charCodeAt(0))], "copy.png", {type:"image/png"}));
      element.dispatchEvent(${event === "paste" ? 'new ClipboardEvent("paste",{clipboardData:payload,bubbles:true,cancelable:true})' :
        'new DragEvent("drop",{dataTransfer:payload,bubbles:true,cancelable:true})'});
    })()`);
    await until(async () => duplicateResponses > previous && await evaluate('document.body.textContent.includes("1 already in history")'), event + " duplicate handling");
  }
  await click("Delete screenshot");
  await click("Confirm deletion");
  await until(() => evaluate('document.body.textContent.includes("extraction history deleted")'), "screenshot deletion");
  assert.equal((await fetch(base + `/internal/screenshots/${assetID}/preview`)).status, 404);
  assert.equal((await fetch(base + `/internal/jobs/${imported[0].jobId}`)).status, 200);
  assert([...network].every(origin => origin === new URL(base).origin || origin === "null"), "page requested an external origin");
  console.log("Chrome clipboard, drop, duplicate suppression, local-only network and deletion passed.");
} catch (error) {
  console.error("Screenshot responses", screenshotStatuses, "Browser exceptions", exceptions);
  throw error;
} finally {
  ws?.close();
  chrome.kill("SIGTERM");
  for (const id of created) {
    const result = await fetch(base + `/internal/screenshots/${id}`, {method:"DELETE",headers:{"X-CareerPilot-Request":"1"}});
    assert([204,404].includes(result.status), "synthetic screenshot cleanup failed");
  }
}
