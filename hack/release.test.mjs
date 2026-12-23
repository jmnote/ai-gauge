import assert from "node:assert/strict";
import test from "node:test";
import { checkReleaseChange, compareVersions, parseTags, parseVersion, planRelease, releaseNotes } from "./release.mjs";

const tags = new Map([["0.9.0", "aaa"], ["0.14.1", "bbb"]]);

test("version accepts only X.Y.Z", () => {
  assert.equal(parseVersion("0.15.0\r\n"), "0.15.0");
  for (const value of ["", "v0.15.0", "0.15", "0.15.0-beta1", "0.15.0.0", "0.015.0"]) {
    assert.throws(() => parseVersion(value), /X\.Y\.Z/);
  }
});

test("versions compare numerically", () => {
  assert.ok(compareVersions("0.10.0", "0.9.9") > 0);
  assert.ok(compareVersions("0.14.1", "0.14.2") < 0);
  assert.equal(compareVersions("1.0.0", "1.0.0"), 0);
});

test("tags resolve to commits, including annotated tags", () => {
  const parsed = parseTags("a1\trefs/tags/v0.1.0\nb2\trefs/tags/v0.2.0\nc3\trefs/tags/v0.2.0^{}\nd4\trefs/tags/other\n");
  assert.deepEqual([...parsed], [["0.1.0", "a1"], ["0.2.0", "c3"]]);
});

test("a release is planned only for a new version or a rerun of its commit", () => {
  assert.equal(planRelease({ version: "0.15.0", tags, commit: "ccc" }).release, true);
  assert.equal(planRelease({ version: "0.14.1", tags, commit: "bbb" }).release, true);
  assert.equal(planRelease({ version: "0.14.1", tags, commit: "ccc" }).release, false);
  assert.equal(planRelease({ version: "0.15.0", tags, commit: "ccc" }).tag, "v0.15.0");
  assert.throws(() => planRelease({ version: "0.13.5", tags, commit: "ccc" }), /older/);
});

test("version and release notes must change together", () => {
  const check = change => checkReleaseChange({
    baseVersion: "0.14.1", version: "0.14.1", baseNotes: { "en-us": "old" }, notes: { "en-us": "old" }, tags, ...change,
  });
  const notes = { "en-us": "new" };
  assert.deepEqual(check({}), []);
  assert.deepEqual(check({ version: "0.15.0", notes }), []);
  assert.match(check({ version: "0.15.0" })[0], /en-us ReleaseNotes/);
  assert.match(check({ version: "0.15.0", notes: { "en-us": "" } })[0], /en-us ReleaseNotes/);
  assert.match(check({ version: "0.15.0", notes: {} })[0], /no ReleaseNotes/);
  assert.match(check({ notes })[0], /without VERSION/);
  assert.match(check({ version: "0.14.0", notes })[0], /must increase/);
  assert.match(check({ version: "0.14.1", baseVersion: "0.14.0", notes })[0], /already released/);
  assert.deepEqual(check({ baseVersion: null }), []);
  assert.equal(check({ baseVersion: null, version: "0.15.0" }).length, 1);
});

test("release notes ignore whitespace-only changes", () => {
  assert.deepEqual(
    releaseNotes({ Listings: { "en-us": { BaseListing: { ReleaseNotes: " One\n  two " } } } }),
    { "en-us": "One two" },
  );
  assert.deepEqual(releaseNotes(null), {});
});
