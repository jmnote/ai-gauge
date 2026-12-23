import fs from "node:fs";
import path from "node:path";
import { spawnSync } from "node:child_process";
import { ensureImport } from "./lib/ensure-npm.mjs";
import { isMain } from "./lib/is-main.mjs";
import { repoRoot } from "./lib/paths.mjs";

const VERSION_FILE = "VERSION";
const OVERRIDES_FILE = "hack/msstore/submission-overrides.yaml";

export function parseVersion(text) {
  const version = String(text ?? "").trim();
  if (!/^(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)$/.test(version)) {
    throw new Error(`${VERSION_FILE} must use the X.Y.Z format. Received: ${JSON.stringify(version)}`);
  }
  return version;
}

export function compareVersions(a, b) {
  const left = a.split(".").map(Number);
  const right = b.split(".").map(Number);
  return left[0] - right[0] || left[1] - right[1] || left[2] - right[2];
}

export function parseTags(output) {
  const tags = new Map();
  for (const line of output.split(/\r?\n/)) {
    const match = /^([0-9a-f]+)\s+refs\/tags\/v(\d+\.\d+\.\d+)(\^\{\})?$/.exec(line.trim());
    if (match && (match[3] || !tags.has(match[2]))) tags.set(match[2], match[1]);
  }
  return tags;
}

function latestVersion(tags) {
  return [...tags.keys()].sort(compareVersions).at(-1);
}

export function planRelease({ version, tags, commit }) {
  const taggedCommit = tags.get(version);
  if (taggedCommit) return { version, tag: `v${version}`, release: taggedCommit === commit };
  const latest = latestVersion(tags);
  if (latest && compareVersions(version, latest) < 0) {
    throw new Error(`${VERSION_FILE} ${version} is older than the latest release v${latest}.`);
  }
  return { version, tag: `v${version}`, release: true };
}

export function checkReleaseChange({ baseVersion, version, baseNotes, notes, tags }) {
  const notesChanged = JSON.stringify(baseNotes) !== JSON.stringify(notes);
  if (baseVersion === null) {
    return tags.has(version) ? [] : [`A new ${VERSION_FILE} file must start at a released version, not ${version}.`];
  }
  if (baseVersion === version) {
    return notesChanged ? [`ReleaseNotes changed without ${VERSION_FILE}. Change both in the release pull request.`] : [];
  }
  const errors = [];
  if (compareVersions(version, baseVersion) <= 0) {
    errors.push(`${VERSION_FILE} must increase: ${baseVersion} -> ${version}.`);
  }
  if (tags.has(version)) errors.push(`v${version} is already released.`);
  for (const [language, text] of Object.entries(notes)) {
    if (!text || text === baseNotes[language]) {
      errors.push(`Update the ${language} ReleaseNotes in ${OVERRIDES_FILE} for ${version}.`);
    }
  }
  if (Object.keys(notes).length === 0) errors.push(`${OVERRIDES_FILE} has no ReleaseNotes.`);
  return errors;
}

export function releaseNotes(overrides) {
  return Object.fromEntries(Object.entries(overrides?.Listings ?? {})
    .map(([language, listing]) => [language, String(listing?.BaseListing?.ReleaseNotes ?? "").replace(/\s+/g, " ").trim()]));
}

function git(...args) {
  const result = spawnSync("git", args, { cwd: repoRoot, encoding: "utf8" });
  if (result.status !== 0) throw new Error(`git ${args.join(" ")} failed: ${result.stderr || result.error}`);
  return result.stdout;
}

function readAt(ref, file) {
  return git("ls-tree", "--name-only", ref, "--", file).trim() ? git("show", `${ref}:${file}`) : null;
}

function readFile(file) {
  return fs.readFileSync(path.join(repoRoot, file), "utf8");
}

async function main([command, base]) {
  const version = parseVersion(readFile(VERSION_FILE));
  const tags = parseTags(git("ls-remote", "--tags", "origin"));
  if (command === "plan") {
    const plan = planRelease({ version, tags, commit: git("rev-parse", "HEAD").trim() });
    console.log(Object.entries(plan).map(([key, value]) => `${key}=${value}`).join("\n"));
    return;
  }
  if (command === "check" && base) {
    const { default: yaml } = await ensureImport("yaml");
    const baseVersion = readAt(base, VERSION_FILE);
    const errors = checkReleaseChange({
      baseVersion: baseVersion === null ? null : parseVersion(baseVersion),
      version,
      baseNotes: releaseNotes(yaml.parse(readAt(base, OVERRIDES_FILE) ?? "")),
      notes: releaseNotes(yaml.parse(readFile(OVERRIDES_FILE))),
      tags,
    });
    if (errors.length > 0) throw new Error(errors.join("\n"));
    console.log(`Release check passed for ${version}.`);
    return;
  }
  throw new Error("Usage: node hack/release.mjs plan | check <base-ref>");
}

if (isMain(import.meta.url)) {
  main(process.argv.slice(2)).catch(error => {
    console.error(error.message);
    process.exit(1);
  });
}
