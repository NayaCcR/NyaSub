// Install the official optional diagnostic core in this checkout, never PATH.
// Node.js 22+; downloaded assets must match GitHub's SHA-256 release digest.
import { createHash } from "node:crypto";
import { execFile } from "node:child_process";
import { promisify } from "node:util";
import { mkdir, readFile, rename, rm, writeFile, chmod } from "node:fs/promises";
import { dirname, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import { gunzipSync } from "node:zlib";

const root = resolve(dirname(fileURLToPath(import.meta.url)), "..");
const args = process.argv.slice(2);
if (args.length && (args.length !== 2 || args[0] !== "--version")) throw new Error("Usage: node scripts/install-probe-core.mjs [--version v1.19.30]");
const version = args[1] || "v1.19.30";
if (!/^v\d+\.\d+\.\d+$/.test(version)) throw new Error("Expected an official stable version tag");
const os = { win32: "windows", linux: "linux", darwin: "darwin" }[process.platform];
const arch = { x64: "amd64-v1", arm64: "arm64" }[process.arch];
if (!os || !arch) throw new Error("Install an official Mihomo executable manually and set NYASUB_PROBE_CORE_PATH on this platform");
const extension = os === "windows" ? "zip" : "gz";
const assetName = `mihomo-${os}-${arch}-${version}.${extension}`;
async function download(url, limit) {
  const response = await fetch(url, { signal: AbortSignal.timeout(120000), headers: { Accept: "application/vnd.github+json" }, credentials: "omit", referrerPolicy: "no-referrer" });
  const reader = response.body?.getReader();
  try {
    if (!response.ok) throw new Error(`Official download returned HTTP ${response.status}`);
    if (Number(response.headers.get("content-length")) > limit) throw new Error("Release asset exceeds size limit");
    if (!reader) throw new Error("Official download returned an empty response");
    const chunks = []; let length = 0;
    while (true) {
      const { done, value } = await reader.read();
      if (done) break;
      length += value.byteLength;
      if (length > limit) throw new Error("Release asset exceeds size limit");
      chunks.push(value);
    }
    return Buffer.concat(chunks, length);
  } finally {
    // Also release bodies rejected before reading (HTTP errors or excessive
    // Content-Length), rather than leaving the connection until its timeout.
    if (reader) {
      await reader.cancel().catch(() => {});
      reader.releaseLock();
    }
  }
}
const metadata = JSON.parse((await download(`https://api.github.com/repos/MetaCubeX/mihomo/releases/tags/${version}`, 4 * 1024 * 1024)).toString("utf8"));
if (metadata.tag_name !== version || metadata.draft || metadata.prerelease) throw new Error("Release is not the requested stable version");
const asset = metadata.assets.find((entry) => entry.name === assetName);
if (!asset || !/^sha256:[a-f0-9]{64}$/.test(asset.digest || "")) throw new Error(`Verified official asset unavailable: ${assetName}`);
const officialURL = `https://github.com/MetaCubeX/mihomo/releases/download/${version}/${assetName}`;
if (asset.browser_download_url !== officialURL) throw new Error("Unexpected release asset URL");
console.log(`Downloading official ${assetName}…`);
const archive = await download(officialURL, 80 * 1024 * 1024);
if (`sha256:${createHash("sha256").update(archive).digest("hex")}` !== asset.digest) throw new Error("Release checksum mismatch; existing core was not changed");
const directory = resolve(root, "data/tools");
await mkdir(directory, { recursive: true });
const destination = resolve(directory, os === "windows" ? "mihomo.exe" : "mihomo");
const temp = `${destination}.installing-${process.pid}`;
const zipPath = `${temp}.zip`;
try {
  if (os === "windows") {
    await writeFile(zipPath, archive);
    // Extract exactly one executable to a fixed destination; ZIP entry paths
    // never become filesystem destinations. No untrusted shell interpolation.
    await promisify(execFile)("powershell.exe", ["-NoProfile", "-NonInteractive", "-Command", "$ErrorActionPreference='Stop'; Add-Type -AssemblyName System.IO.Compression.FileSystem; $zip=[IO.Compression.ZipFile]::OpenRead($env:NYASUB_INSTALL_ZIP); try { $entries=@($zip.Entries | Where-Object { $_.Name -match '^mihomo.*\.exe$' }); if($entries.Count -ne 1 -or $entries[0].Length -gt 160MB){ throw 'Invalid executable archive' }; [IO.Compression.ZipFileExtensions]::ExtractToFile($entries[0],$env:NYASUB_INSTALL_TARGET,$false) } finally { $zip.Dispose() }"], { windowsHide: true, env: { ...process.env, NYASUB_INSTALL_ZIP: zipPath, NYASUB_INSTALL_TARGET: temp } });
  } else {
    await writeFile(temp, gunzipSync(archive, { maxOutputLength: 160 * 1024 * 1024 }), { mode: 0o755 });
    await chmod(temp, 0o755);
  }
  const binaryHash = createHash("sha256").update(await readFile(temp)).digest("hex");
  await rename(temp, destination);
  await writeFile(resolve(directory, "mihomo-release.json"), JSON.stringify({ version, asset: assetName, archive_sha256: asset.digest.slice(7), binary_sha256: binaryHash, source: metadata.html_url }, null, 2) + "\n");
  console.log(`Installed ${version} in data/tools; archive SHA-256 verified. Restart NyaSub to enable proxy diagnostics.`);
} finally {
  await rm(zipPath, { force: true });
  await rm(temp, { force: true });
}
