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
    if (url.includes("uploads.github.com")) {
      if (options.uploadStatus) return new Response("", { status: options.uploadStatus });
      return Response.json({state:"uploaded", digest:"sha256:"+crypto.createHash("sha256").update(init.body).digest("hex")});
    }
    if (url.includes("/tags/")) return new Response(null, {status:404});
    if (url.includes("?per_page=")) return Response.json([]);
    return Response.json({ id: 8, draft: true, assets: [] });
  };
  return {file, bytes, calls, args:{token:"fixture", ref:"a".repeat(40), files:[file], tag:"windows-v1.0.1", fetchImpl}};
}

test("publishes only after verifying release bytes, size and digest", async t => {
  const f = fixture(t);
  const links = await publishFiles(f.args);
  assert.deepEqual(links,["https://github.com/ltseverydayyou/blockads-android/releases/download/windows-v1.0.1/Example-Windows-v1.0.1.exe"]);
  const uploads=f.calls.filter(c=>c.url.includes("uploads.github.com"));
  assert.equal(uploads.length,3);
  assert.deepEqual(uploads[0].body,f.bytes);
  const hash=crypto.createHash("sha256").update(f.bytes).digest("hex");
  assert.equal(JSON.parse(uploads[2].body).digest,"sha256:"+hash);
  assert.equal(JSON.parse(uploads[2].body).size,f.bytes.length);
  assert.equal(uploads[1].body.toString(),hash+"  "+path.basename(f.file)+"\n");
  assert.equal(f.calls.at(-1).method,"PATCH");
});

test("reruns skip matching assets", async t => {
  const f=fixture(t);
  await publishFiles(f.args);
  const assets=f.calls.filter(c=>c.url.includes("uploads.github.com")).map(c=>({
    name:new URL(c.url).searchParams.get("name"),state:"uploaded",digest:"sha256:"+crypto.createHash("sha256").update(c.body).digest("hex")
  }));
  f.args.fetchImpl=async (url,init)=>{
    assert.equal(init.method,"GET");
    return Response.json(url.includes("/commits/")?{sha:f.args.ref}:{id:8,draft:false,assets});
  };
  await publishFiles(f.args);
  assets[0].digest="sha256:bad";
  await assert.rejects(publishFiles(f.args),/overwrite/);
});

test("failed uploads leave the release unpublished",async t=>{
  const f=fixture(t,{uploadStatus:403});
  await assert.rejects(publishFiles(f.args),/HTTP 403/);
  assert.ok(!f.calls.some(c=>c.method==="PATCH"));
});

test("empty files and absent credentials fail before network access",async t=>{
  const f=fixture(t);
  await assert.rejects(publishFiles({...f.args,token:""}),/authentication/);
  fs.writeFileSync(f.file,"");
  await assert.rejects(publishFiles(f.args),/empty/);
  assert.equal(f.calls.length,0);
});
