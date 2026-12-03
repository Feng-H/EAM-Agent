import request from './request'
import { statusText as sharedStatusText, statusType as sharedStatusType,
         priorityText as sharedPriorityText, priorityType as sharedPriorityType } from './workflow'

// Types
export type RepairStatus = 'pending' | 'assigned' | 'in_progress' | 'testing' | 'confirmed' | 'audited' | 'closed'

export interface RepairOrder {
  id: number
  equipment_id: number
  equipment_code?: string
  equipment_name?: string
  fault_description: string
  fault_code?: string
  reporter_id: number
  reporter_name?: string
  assigned_to?: number
  assignee_name?: string
  status: RepairStatus
  priority: number // 1=高,2=中,3=低
  photos?: string[]
  solution?: string
  spare_parts?: string
  actual_hours?: number
  spare_part_cost?: number
  labor_cost?: number
  other_cost?: number
  downtime_loss?: number
  created_at: string
  started_at?: string
  completed_at?: string
  confirmed_at?: string
  audited_at?: string
  response_deadline?: string
  resolution_deadline?: string
  sla_breached_at?: string
  escalation_level?: number
}

export interface RepairOrderListResponse {
  total: number
  items: RepairOrder[]
}

export interface RepairOrderDetail extends RepairOrder {
  logs?: RepairLog[]
}

export interface RepairLog {
  id: number
  order_id: number
  user_id: number
  user_name?: string
  action: string
  content: string
  created_at: string
}

export interface CreateRepairRequest {
  equipment_id: number
  fault_description: string
  fault_code?: string
  photos?: string[]
  priority?: number
}

export interface AssignRepairRequest {
  assign_to: number
}

export interface StartRepairRequest {
  latitude?: number
  longitude?: number
}

export interface UpdateRepairRequest {
  solution?: string
  spare_parts?: string
  actual_hours?: number
  spare_part_cost?: number
  labor_cost?: number
  other_cost?: number
  downtime_loss?: number
  photos?: string[]
  next_status?: string // testing, confirmed
}

export interface ConfirmRepairRequest {
  accepted: boolean
  comment?: string
  photos?: string[]
}

export interface AuditRepairRequest {
  approved: boolean
  comment?: string
  actual_hours?: number
  spare_part_cost?: number
  labor_cost?: number
  other_cost?: number
  downtime_loss?: number
}

export interface RepairStatistics {
  total_orders: number
  pending_orders: number
  in_progress_orders: number
  completed_orders: number
  today_completed: number
  today_created: number
  avg_repair_time: number
  avg_response_time: number
}

export interface MyRepairStatistics {
  pending_count: number
  in_progress_count: number
  completed_count: number
  today_completed: number
}

// Repair Order APIs
export const repairOrderApi = {
  getOrders: (params: {
    page?: number
    page_size?: number
    status?: string
    priority?: number
    assigned_to?: number
    date_from?: string
    date_to?: string
  }) => request.get<RepairOrderListResponse>('/repair/orders', { params }),

  getOrder: (id: number) => request.get<RepairOrderDetail>(`/repair/orders/${id}`),

  createOrder: (data: CreateRepairRequest) =>
    request.post<RepairOrder>('/repair/orders', data),

  assignOrder: (id: number, data: AssignRepairRequest) =>
    request.post<RepairOrder>(`/repair/orders/${id}/assign`, data),

  startRepair: (id: number, data: StartRepairRequest) =>
    request.post(`/repair/orders/${id}/start`, data),

  updateRepair: (id: number, data: UpdateRepairRequest) =>
    request.post(`/repair/orders/${id}/update`, data),

  confirmRepair: (id: number, data: ConfirmRepairRequest) =>
    request.post(`/repair/orders/${id}/confirm`, data),

  auditRepair: (id: number, data: AuditRepairRequest) =>
    request.post(`/repair/orders/${id}/audit`, data),

  autoAssign: (limit?: number) =>
    request.post<{ assigned_count: number; order_ids: number[] }>('/repair/orders/auto-assign', null, {
      params: limit ? { limit } : {},
    }),

  checkSLA: () =>
    request.post<{ escalated_count: number }>('/repair/orders/check-sla'),

  getMyTasks: () => request.get<RepairOrder[]>('/repair/my-tasks'),

  getMyStats: () => request.get<MyRepairStatistics>('/repair/my-stats'),

  getStatistics: () => request.get<RepairStatistics>('/repair/statistics'),
}

// Helper functions delegate to the shared workflow vocabulary (api/workflow.ts)
// so PC and H5 render identical status/priority words from one source.
export const getRepairStatusText = (status: RepairStatus): string => sharedStatusText(status)
export const getRepairStatusType = (status: RepairStatus): string => sharedStatusType(status)
export const getPriorityText = (priority: number): string => sharedPriorityText(priority)
export const getPriorityType = (priority: number): string => sharedPriorityType(priority)

// Alias exports for backward compatibility
export const getStatusType = getRepairStatusType
export const getStatusText = getRepairStatusText

export { statusText, statusVantType, priorityVantType } from './workflow'
