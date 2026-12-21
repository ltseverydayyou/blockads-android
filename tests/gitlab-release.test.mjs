import assert from "node:assert/strict";
import crypto from "node:crypto";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import test from "node:test";
import { publishFiles } from "../scripts/publish-gitlab-release.mjs";

function fixture(t, options = {}) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), "windows-release-"));
  t.after(() => fs.rmSync(dir, { recursive: true, force: true }));
  const file = path.join(dir, "Example-Windows-v1.0.1.exe");
  const bytes = Buffer.from("MZ verified Windows release fixture");
  fs.writeFileSync(file, bytes);
  const calls = [];
  const fetchImpl = async (url, init) => {
    calls.push({ url, ...init });
    if (url.includes("/packages/generic/")) return new Response("", { status: options.uploadStatus ?? 201 });
    if (init.method === "GET") return options.exists
      ? Response.json({ assets: { links: [{ id: 91, name: path.basename(file) }] } })
      : Response.json({}, { status: 404 });
    return Response.json({ assets: { links: [] } });
  };
  return { file, bytes, calls, args: {
    apiUrl: "https://gitlab.com/api/v4", projectId: "1", projectUrl: "https://gitlab.com/example/windows",
    token: "fixture-token", ref: "a".repeat(40), tag: "windows-v1.0.1", title: "Windows v1.0.1",
    packageId: "windows", files: [file], fetchImpl,
  } };
}

test("release bytes, checksum and size metadata agree before links are published", async t => {
  const f = fixture(t);
  const urls = await publishFiles(f.args);
  assert.deepEqual(urls, ["https://gitlab.com/example/windows/-/releases/windows-v1.0.1/downloads/Example-Windows-v1.0.1.exe"]);
  const uploads = f.calls.filter(call => call.url.includes("/packages/generic/"));
  assert.equal(uploads.length, 3);
  const hash = crypto.createHash("sha256").update(f.bytes).digest("hex");
  assert.deepEqual(uploads[0].body, f.bytes);
  assert.ok(uploads[0].url.includes(`windows-v1.0.1-aaaaaaaaaaaa-${hash.slice(0, 12)}`));
  assert.equal(uploads[1].body.toString(), `${hash}  ${path.basename(f.file)}\n`);
  assert.deepEqual(JSON.parse(uploads[2].body), { schema: 1, name: path.basename(f.file), digest: `sha256:${hash}`, size: f.bytes.length });
  const links = f.calls.filter(call => call.url.endsWith("/assets/links"));
  assert.equal(links.length, 3);
  assert.ok(f.calls.indexOf(links[0]) > f.calls.indexOf(uploads[2]));
  for (const call of links) {
    const link = JSON.parse(call.body);
    assert.equal(link.direct_asset_path, `/${link.name}`);
    assert.equal(call.headers["JOB-TOKEN"], "fixture-token");
  }
});

test("reruns use deterministic package paths and update existing links", async t => {
  const f = fixture(t, { exists: true });
  await publishFiles(f.args);
  const first = f.calls.find(call => call.url.includes("/packages/generic/")).url;
  await publishFiles(f.args);
  assert.ok(f.calls.some(call => call.method === "PUT" && call.url.endsWith("/assets/links/91")));
  const uploads = f.calls.filter(call => call.url.includes("/packages/generic/"));
  assert.equal(uploads[3].url, first);
  assert.ok(!f.calls.some(call => call.method === "POST" && call.url.endsWith("/releases")));
});

test("failed uploads cannot publish incomplete releases", async t => {
  const f = fixture(t, { uploadStatus: 403 });
  await assert.rejects(publishFiles(f.args), /HTTP 403/);
  assert.equal(f.calls.length, 1);
  assert.ok(f.calls[0].url.includes("/packages/generic/"));
});

test("empty files and missing credentials are rejected before uploading", async t => {
  const f = fixture(t);
  await assert.rejects(publishFiles({ ...f.args, token: "" }), /CI job token/);
  fs.writeFileSync(f.file, "");
  await assert.rejects(publishFiles(f.args), /empty/);
  assert.equal(f.calls.length, 0);
});
