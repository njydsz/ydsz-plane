/**
 * 自定义字段（EAV）前端工具集。
 *
 * 后端模型：
 *  - `work_item_type_properties`：属性定义（field_type = text/number/select/multiselect/date/checkbox/url，options 为 JSON 字符串）；
 *  - `work_item_custom_values`：EAV 值，value 统一 TEXT，UNIQUE(property_id, work_item_id)。
 *
 * 本模块负责：拉取项目级属性模式、类型化序列化/反序列化、批量取值，供列表/详情等消费端复用。
 */
import {
  workItemTypeApi,
  type FieldType,
  type WorkItemType,
  type WorkItemTypeProperty,
} from "@/api/services/workitemtype";

/** 项目级自定义字段模式：类型 + 按类型的属性定义 + code→类型映射。 */
export interface ProjectFieldSchema {
  types: WorkItemType[];
  codeToType: Map<string, WorkItemType>;
  propertiesByType: Map<number, WorkItemTypeProperty[]>;
}

/** 属性值批量查询结果：workItemId → 值列表。 */
export type CustomValuesByIssue = Record<string, WorkItemTypeProperty[] | unknown[]>;

/** 解析 select / multiselect 的 options（后端存 JSON 字符串）。 */
export function parseOptions(raw: string | null | undefined): string[] {
  if (!raw) return [];
  try {
    const v = JSON.parse(raw);
    return Array.isArray(v) ? v.map(String) : [];
  } catch {
    return [];
  }
}

/** 将界面值序列化为后端 TEXT 存储格式。 */
export function serializeFieldValue(fieldType: FieldType, value: unknown): string {
  switch (fieldType) {
    case "number":
      return value === null || value === undefined || value === "" ? "" : String(Number(value));
    case "checkbox":
      return value ? "true" : "false";
    case "multiselect":
      return JSON.stringify(Array.isArray(value) ? value.map(String) : []);
    case "select":
    case "date":
    case "url":
    case "text":
    default:
      return value === null || value === undefined ? "" : String(value);
  }
}

/** 将后端 TEXT 值反序列化为类型化值。 */
export function parseFieldValue(fieldType: FieldType, raw: string | null | undefined): unknown {
  switch (fieldType) {
    case "number":
      return raw === null || raw === undefined || raw === "" ? null : Number(raw);
    case "checkbox":
      return raw === "true";
    case "multiselect":
      return parseOptions(raw);
    default:
      return raw ?? "";
  }
}

/**
 * 拉取项目下全部工作项类型及其属性定义。
 * 列表页/详情页共用，避免逐类型重复请求。
 */
export async function fetchProjectFieldSchema(
  workspaceId: number | string,
  projectId: number | string,
): Promise<ProjectFieldSchema> {
  const { items: types } = await workItemTypeApi.list(workspaceId, projectId);
  const codeToType = new Map<string, WorkItemType>();
  const propertiesByType = new Map<number, WorkItemTypeProperty[]>();

  await Promise.all(
    types.map(async (t) => {
      codeToType.set(t.code, t);
      const { items } = await workItemTypeApi.listProperties(workspaceId, projectId, t.id);
      propertiesByType.set(t.id, items);
    }),
  );

  return { types, codeToType, propertiesByType };
}

/** 按类型 code 取其属性定义（未命中返回空数组）。 */
export function propertiesOfCode(schema: ProjectFieldSchema | null, code: string): WorkItemTypeProperty[] {
  if (!schema) return [];
  const type = schema.codeToType.get(code);
  if (!type) return [];
  return schema.propertiesByType.get(type.id) ?? [];
}

/** 取某工作项在某类型下的属性值 map：propertyId → 原始 TEXT 值。 */
export function valuesMapOf(
  values: Array<{ property_id: number; value: string | null }> | undefined,
): Map<number, string> {
  const m = new Map<number, string>();
  for (const v of values ?? []) m.set(v.property_id, v.value ?? "");
  return m;
}
