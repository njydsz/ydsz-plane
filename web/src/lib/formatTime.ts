/**
 * 时间格式化工具 —— 提供相对时间与绝对时间的友好展示。
 *
 * 约定：
 *  - < 60s         → "刚刚"
 *  - < 60min       → "N 分钟前"
 *  - < 24h         → "N 小时前"
 *  - < 7d          → "N 天前"
 *  - < 30d         → "N 周前"
 *  - < 365d        → "N 个月前"
 *  - >= 365d       → "N 年前"
 *  - 超过 30 天也可回退为 YYYY/MM/DD。
 *
 * 相对时间文案走 i18n（复用基础包 `time.*`），切换语言时自动跟随。
 */
import { i18n } from "@/locales";

const SECOND = 1000
const MINUTE = 60 * SECOND
const HOUR = 60 * MINUTE
const DAY = 24 * HOUR
const WEEK = 7 * DAY
const MONTH = 30 * DAY
const YEAR = 365 * DAY

/** 将 ISO 时间戳或 Date 格式化为相对时间文字列 */
export function formatRelativeTime(input: string | Date | number): string {
  const date = typeof input === 'string' ? new Date(input) : new Date(input)
  const now = Date.now()
  const diff = now - date.getTime()
  const t = i18n.global.t

  if (diff < MINUTE) return t('time.justNow')
  if (diff < HOUR) return t('time.minutesAgo', { n: Math.floor(diff / MINUTE) })
  if (diff < DAY) return t('time.hoursAgo', { n: Math.floor(diff / HOUR) })
  if (diff < WEEK) return t('time.daysAgo', { n: Math.floor(diff / DAY) })
  if (diff < MONTH) return t('time.weeksAgo', { n: Math.floor(diff / WEEK) })
  if (diff < YEAR) return t('time.monthsAgo', { n: Math.floor(diff / MONTH) })
  return t('time.yearsAgo', { n: Math.floor(diff / YEAR) })
}

/**
 * 将 ISO 时间戳格式化为绝对日期（YYYY/MM/DD），
 * 用于超过 30 天的通知的 fallback 展示。
 */
export function formatAbsoluteDate(input: string | Date | number): string {
  const date = typeof input === 'string' ? new Date(input) : new Date(input)
  const y = date.getFullYear()
  const m = String(date.getMonth() + 1).padStart(2, '0')
  const d = String(date.getDate()).padStart(2, '0')
  return `${y}/${m}/${d}`
}
