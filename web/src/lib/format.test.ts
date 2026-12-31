import assert from "node:assert/strict";
import { describe, it } from "node:test";
import {
  errorMessage,
  extractHighlightTerms,
  formatBytes,
  getIndexStaleness,
  highlightLineSegments,
  parseSnippetSegments,
} from "./format.ts";

describe("formatBytes", () => {
  it("formats zero, bytes, KB, MB, GB", () => {
    assert.equal(formatBytes(0), "0 B");
    assert.equal(formatBytes(512), "512 B");
    assert.equal(formatBytes(1024), "1.0 KB");
    assert.equal(formatBytes(1536), "1.5 KB");
    assert.equal(formatBytes(1024 * 1024), "1.0 MB");
  });
});

describe("errorMessage", () => {
  it("extracts Error.message or returns fallback", () => {
    assert.equal(errorMessage(new Error("boom"), "fallback"), "boom");
    assert.equal(errorMessage(new Error(""), "fallback"), "fallback");
    assert.equal(errorMessage("nope", "fallback"), "fallback");
  });
});

describe("getIndexStaleness", () => {
  const now = Date.parse("2026-12-31T12:00:00Z");

  it("classifies unknown, fresh, aging, and stale timestamps", () => {
    assert.deepEqual(getIndexStaleness("", now), { level: "unknown", label: "Not indexed" });
    assert.deepEqual(getIndexStaleness("bad-date", now), { level: "unknown", label: "Unknown" });
    assert.deepEqual(getIndexStaleness("2026-12-31T08:00:00Z", now), {
      level: "fresh",
      label: "Fresh",
    });
    assert.deepEqual(getIndexStaleness("2026-12-28T12:00:00Z", now), {
      level: "aging",
      label: "3d old",
    });
    assert.deepEqual(getIndexStaleness("2026-12-20T12:00:00Z", now), {
      level: "stale",
      label: "Stale (11d)",
    });
  });
});

describe("parseSnippetSegments", () => {
  it("splits <mark> tags safely without HTML injection", () => {
    assert.deepEqual(parseSnippetSegments("hello <mark>world</mark>!"), [
      { text: "hello ", highlighted: false },
      { text: "world", highlighted: true },
      { text: "!", highlighted: false },
    ]);
    assert.deepEqual(parseSnippetSegments("<script>alert(1)</script>"), [
      { text: "<script>alert(1)</script>", highlighted: false },
    ]);
  });
});

describe("extractHighlightTerms", () => {
  it("handles phrases, deduplication, and longest-first sorting", () => {
    assert.deepEqual(extractHighlightTerms('log "console.log" LOG'), ["console.log", "log"]);
    assert.deepEqual(extractHighlightTerms("   "), []);
  });
});

describe("highlightLineSegments", () => {
  it("highlights escaped terms case-insensitively or case-sensitively", () => {
    assert.deepEqual(highlightLineSegments("call console.log('hi')", ["console.log"]), [
      { text: "call ", highlighted: false },
      { text: "console.log", highlighted: true },
      { text: "('hi')", highlighted: false },
    ]);
    assert.deepEqual(highlightLineSegments("Log log", ["log"], true), [
      { text: "Log ", highlighted: false },
      { text: "log", highlighted: true },
    ]);
  });
});
