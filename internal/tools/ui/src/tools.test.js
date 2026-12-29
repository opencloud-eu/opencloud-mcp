// the tool lists of the server as both TypeScript SDKs of MCP parse them: LibreChat and others take
// the whole list or nothing, and the Go SDK of the server's tests lets through what they refuse.
// TestTheClientsOnTheTypeScriptSDKGetTheToolList of internal/tools writes them.
import { readdirSync, readFileSync } from "node:fs";
import { basename, resolve } from "node:path";
import { ListToolsResultSchema as v2 } from "@modelcontextprotocol/core";
import { ListToolsResultSchema as v1 } from "@modelcontextprotocol/sdk/types.js";
import { describe, expect, test } from "vitest";

const lists = resolve(import.meta.dirname, "../../testdata/tools");

describe.each(readdirSync(lists).map((f) => [basename(f, ".json"), resolve(lists, f)]))("the tools searching by %s", (_, file) => {
  const list = JSON.parse(readFileSync(file, "utf8"));

  test.each([
    ["v1", v1],
    ["v2", v2],
  ])("parse with the SDK %s", (_, schema) => {
    const parsed = schema.safeParse(list);
    expect(parsed.success ? [] : parsed.error.issues.map((i) => `${i.path.join(".")}: ${i.message}`)).toEqual([]);
    expect(parsed.data.tools).toHaveLength(list.tools.length);
  });
});
