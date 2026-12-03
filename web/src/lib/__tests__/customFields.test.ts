/**
 * customFields 工具函数单元测试。
 *
 * 覆盖：serializeFieldValue / parseFieldValue 各 field_type 的往返一致性与边界、
 *       parseOptions 非法输入、propertiesOfCode / valuesMapOf 行为，
 *       以及 fetchProjectFieldSchema 对 API 返回值的索引构建。
 */
import { beforeEach, describe, expect, it, vi } from "vitest";

vi.mock("@/api/services/workitemtype", () => ({
  workItemTypeApi: {
    list: vi.fn(),
    listProperties: vi.fn(),
  },
}));

import { workItemTypeApi } from "@/api/services/workitemtype";

import {
  fetchProjectFieldSchema,
  parseFieldValue,
  parseOptions,
  propertiesOfCode,
  serializeFieldValue,
  valuesMapOf,
  type ProjectFieldSchema,
} from "../customFields";
import type { WorkItemType, WorkItemTypeProperty } from "@/api/services/workitemtype";

const listMock = vi.mocked(workItemTypeApi.list);
const listPropertiesMock = vi.mocked(workItemTypeApi.listProperties);

function makeType(id: number, code: string): WorkItemType {
  return {
    id,
    project_id: 1,
    name: code,
    code,
    color: "#000",
    icon: "",
    description: "",
    level: 0,
    is_active: true,
    is_default: false,
    created_at: "",
    updated_at: "",
  };
}

function makeProp(id: number, typeId: number, fieldType: string, options = "[]"): WorkItemTypeProperty {
  return {
    id,
    type_id: typeId,
    name: `p${id}`,
    code: `p${id}`,
    field_type: fieldType as WorkItemTypeProperty["field_type"],
    options,
    required: false,
    sort_order: 0,
    created_at: "",
  };
}

describe("serializeFieldValue / parseFieldValue 往返", () => {
  const cases: Array<[WorkItemTypeProperty["field_type"], unknown, string, unknown]> = [
    ["text", "hello", "hello", "hello"],
    ["url", "https://example.com", "https://example.com", "https://example.com"],
    ["date", "2026-09-05", "2026-09-05", "2026-09-05"],
    ["select", "opt-a", "opt-a", "opt-a"],
    ["number", 42, "42", 42],
    ["number", 3.5, "3.5", 3.5],
    ["checkbox", true, "true", true],
    ["checkbox", false, "false", false],
    ["multiselect", ["a", "b"], '["a","b"]', ["a", "b"]],
    ["multiselect", [], "[]", []],
  ];

  it.each(cases)("%s：%o 序列化后再解析得到等价值", (fieldType, input, expectedRaw) => {
    const raw = serializeFieldValue(fieldType, input);
    expect(raw).toBe(expectedRaw);
    expect(parseFieldValue(fieldType, raw)).toEqual(input);
  });

  it("text/url/date/select 空值统一序列化为空字符串", () => {
    for (const t of ["text", "url", "date", "select"] as const) {
      expect(serializeFieldValue(t, null)).toBe("");
      expect(serializeFieldValue(t, undefined)).toBe("");
    }
  });

  it("number：null/undefined/空串序列化为空串，反序列化为 null", () => {
    expect(serializeFieldValue("number", null)).toBe("");
    expect(serializeFieldValue("number", undefined)).toBe("");
    expect(serializeFieldValue("number", "")).toBe("");
    expect(parseFieldValue("number", "")).toBeNull();
    expect(parseFieldValue("number", null)).toBeNull();
    expect(parseFieldValue("number", undefined)).toBeNull();
  });

  it("number：非法字符串原样走 Number() 语义（NaN 往返）", () => {
    const raw = serializeFieldValue("number", "abc");
    expect(raw).toBe("NaN");
    expect(Number.isNaN(parseFieldValue("number", raw))).toBe(true);
  });

  it("checkbox：任意真值 -> \"true\"，假值 -> \"false\"；非 \"true\" 文本解析为 false", () => {
    expect(serializeFieldValue("checkbox", 1)).toBe("true");
    expect(serializeFieldValue("checkbox", "yes")).toBe("true");
    expect(serializeFieldValue("checkbox", 0)).toBe("false");
    expect(parseFieldValue("checkbox", "TRUE")).toBe(false);
    expect(parseFieldValue("checkbox", undefined)).toBe(false);
    expect(parseFieldValue("checkbox", null)).toBe(false);
  });

  it("multiselect：非数组输入序列化为 []", () => {
    expect(serializeFieldValue("multiselect", "not-array" as unknown)).toBe("[]");
    expect(serializeFieldValue("multiselect", null)).toBe("[]");
    expect(parseFieldValue("multiselect", serializeFieldValue("multiselect", null))).toEqual([]);
  });
});

describe("parseOptions", () => {
  it("解析 JSON 数组并将元素转为字符串", () => {
    expect(parseOptions('["a","b"]')).toEqual(["a", "b"]);
    expect(parseOptions("[1,true,null]")).toEqual(["1", "true", "null"]);
  });

  it("空输入返回空数组", () => {
    expect(parseOptions(null)).toEqual([]);
    expect(parseOptions(undefined)).toEqual([]);
    expect(parseOptions("")).toEqual([]);
  });

  it("非法 JSON 返回空数组", () => {
    expect(parseOptions("{not json")).toEqual([]);
    expect(parseOptions('["a",')).toEqual([]);
  });

  it("合法但非数组的 JSON 返回空数组", () => {
    expect(parseOptions('{"a":1}')).toEqual([]);
    expect(parseOptions('"str"')).toEqual([]);
    expect(parseOptions("42")).toEqual([]);
  });
});

describe("propertiesOfCode", () => {
  const schema: ProjectFieldSchema = {
    types: [makeType(1, "issue"), makeType(2, "task")],
    codeToType: new Map([
      ["issue", makeType(1, "issue")],
      ["task", makeType(2, "task")],
    ]),
    propertiesByType: new Map([[1, [makeProp(11, 1, "text")]]]),
  };

  it("按 code 命中类型并返回其属性定义", () => {
    expect(propertiesOfCode(schema, "issue").map((p) => p.id)).toEqual([11]);
  });

  it("code 未知或 schema 为 null 时返回空数组", () => {
    expect(propertiesOfCode(schema, "nope")).toEqual([]);
    expect(propertiesOfCode(null, "issue")).toEqual([]);
  });

  it("类型存在但未登记属性时返回空数组", () => {
    expect(propertiesOfCode(schema, "task")).toEqual([]);
  });
});

describe("valuesMapOf", () => {
  it("undefined 返回空 map", () => {
    expect(valuesMapOf(undefined).size).toBe(0);
  });

  it("按 property_id 建索引，null 值归一为空串", () => {
    const m = valuesMapOf([
      { property_id: 1, value: "x" },
      { property_id: 2, value: null },
      { property_id: 1, value: "overwrite" },
    ]);
    expect(m.get(1)).toBe("overwrite");
    expect(m.get(2)).toBe("");
    expect(m.size).toBe(2);
  });
});

describe("fetchProjectFieldSchema", () => {
  beforeEach(() => {
    listMock.mockReset();
    listPropertiesMock.mockReset();
  });

  it("并发拉取各类型属性并构建 code→类型、类型→属性映射", async () => {
    const types = [makeType(1, "issue"), makeType(2, "task")];
    listMock.mockResolvedValue({ items: types });
    listPropertiesMock.mockImplementation(async (_ws, _pid, typeId) => ({
      items: [makeProp(typeId * 10 + 1, typeId, "text")],
    }));

    const schema = await fetchProjectFieldSchema(7, 3);

    expect(listMock).toHaveBeenCalledWith(7, 3);
    expect(listPropertiesMock).toHaveBeenCalledTimes(2);
    expect(schema.types.map((t) => t.code)).toEqual(["issue", "task"]);
    expect(schema.codeToType.get("task")?.id).toBe(2);
    expect(schema.propertiesByType.get(2)?.map((p) => p.id)).toEqual([21]);
  });
});
