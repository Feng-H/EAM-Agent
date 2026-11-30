// Shared workflow vocabulary for PC (Element Plus) and H5 (Vant).
//
// Before this module the seven repair states had three hand-maintained
// vocabularies: api/repair.ts (correct), h5/TasksView (drifted — it invented
// "completed"/"rejected", states the backend does not have, so audited/closed
// orders showed raw English words on phones). This file is now the single
// source; both UIs render from it.

import type { RepairStatus } from './repair'

/** The seven states, in workflow order. */
export const REPAIR_STATES: RepairStatus[] = [
  'pending',
  'assigned',
  'in_progress',
  'testing',
  'confirmed',
  'audited',
  'closed',
]

interface StatusView {
  text: string
  /** Element Plus tag type. */
  type: string
  /** Vant tag type. */
  vantType: 'primary' | 'success' | 'danger' | 'warning' | 'default'
}

const STATUS_VIEW: Record<RepairStatus, StatusView> = {
  pending: { text: '待派单', type: 'info', vantType: 'primary' },
  assigned: { text: '已派单', type: 'primary', vantType: 'primary' },
  in_progress: { text: '维修中', type: 'warning', vantType: 'warning' },
  testing: { text: '待测试', type: 'warning', vantType: 'primary' },
  confirmed: { text: '待审核', type: 'success', vantType: 'success' },
  audited: { text: '已审核', type: 'success', vantType: 'success' },
  closed: { text: '已关闭', type: 'info', vantType: 'default' },
}

const PRIORITY_VIEW: Record<number, { text: string; type: string; vantType: 'danger' | 'warning' | 'primary' }> = {
  1: { text: '高', type: 'danger', vantType: 'danger' },
  2: { text: '中', type: 'warning', vantType: 'warning' },
  3: { text: '低', type: 'primary', vantType: 'primary' },
}

/** Chinese label for a repair status. Unknown values render as-is. */
export const statusText = (status: string): string =>
  STATUS_VIEW[status as RepairStatus]?.text ?? status

/** Element Plus tag type for a repair status. */
export const statusType = (status: string): string =>
  STATUS_VIEW[status as RepairStatus]?.type ?? 'info'

/** Vant tag type for a repair status. */
export const statusVantType = (status: string): StatusView['vantType'] =>
  STATUS_VIEW[status as RepairStatus]?.vantType ?? 'default'

/** Chinese label for a priority (1 高 / 2 中 / 3 低). */
export const priorityText = (priority: number): string =>
  PRIORITY_VIEW[priority]?.text ?? '中'

/** Element Plus tag type for a priority. */
export const priorityType = (priority: number): string =>
  PRIORITY_VIEW[priority]?.type ?? 'info'

/** Vant tag type for a priority. */
export const priorityVantType = (priority: number): StatusView['vantType'] =>
  PRIORITY_VIEW[priority]?.vantType ?? 'default'
