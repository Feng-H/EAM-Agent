import request from './request'

// Types
export interface Base {
  id: number
  code: string
  name: string
  created_at: string
  updated_at: string
}

export interface Factory {
  id: number
  base_id: number
  base_name?: string
  code: string
  name: string
  auto_assign_enabled?: boolean
  created_at: string
  updated_at: string
}

export interface Workshop {
  id: number
  factory_id: number
  factory_name?: string
  code: string
  name: string
  created_at: string
  updated_at: string
}

export interface EquipmentType {
  id: number
  name: string
  category?: string
  inspection_template_id?: number
  created_at: string
}

export interface Equipment {
  id: number
  code: string
  name: string
  type_id: number
  type_name?: string
  workshop_id: number
  workshop_name?: string
  factory_id?: number
  factory_name?: string
  qr_code: string
  spec?: string
  purchase_date?: string
  status: 'running' | 'stopped' | 'maintenance' | 'scrapped'
  lifecycle_phase?: 'commissioning' | 'in_service' | 'mothballed' | 'scrapped'
  dedicated_maintenance_id?: number
  dedicated_maintenance_name?: string
  position_x?: number
  position_y?: number
  created_at: string
  updated_at: string
}

export interface EquipmentListResponse {
  total: number
  items: Equipment[]
}

export interface EquipmentStatistics {
  total: number
  running: number
  stopped: number
  maintenance: number
  scrapped: number
}

export interface QRCodeResponse {
  equipment_id: number
  code: string
  name: string
  qr_code_data: string
}

// Organization APIs
export const orgApi = {
  // Bases
  getBases: () => request.get<Base[]>('/organization/bases'),
  createBase: (data: { code: string; name: string }) => request.post<Base>('/organization/bases', data),
  updateBase: (id: number, data: { code: string; name: string }) => request.put(`/organization/bases/${id}`, data),
  deleteBase: (id: number) => request.delete(`/organization/bases/${id}`),

  // Factories
  getFactories: (baseId?: number) =>
    request.get<Factory[]>('/organization/factories', { params: baseId ? { base_id: baseId } : {} }),
  createFactory: (data: { base_id: number; code: string; name: string; auto_assign_enabled?: boolean }) =>
    request.post<Factory>('/organization/factories', data),
  updateFactory: (id: number, data: { base_id: number; code: string; name: string; auto_assign_enabled?: boolean }) =>
    request.put(`/organization/factories/${id}`, data),
  deleteFactory: (id: number) => request.delete(`/organization/factories/${id}`),

  // Workshops
  getWorkshops: (factoryId?: number) =>
    request.get<Workshop[]>('/organization/workshops', {
      params: factoryId ? { factory_id: factoryId } : {},
    }),
  createWorkshop: (data: { factory_id: number; code: string; name: string }) =>
    request.post<Workshop>('/organization/workshops', data),
  updateWorkshop: (id: number, data: { factory_id: number; code: string; name: string }) =>
    request.put(`/organization/workshops/${id}`, data),
  deleteWorkshop: (id: number) => request.delete(`/organization/workshops/${id}`),
}

// Equipment Type APIs
export const equipmentTypeApi = {
  getTypes: () => request.get<EquipmentType[]>('/equipment/types'),
  createType: (data: { name: string; category?: string }) =>
    request.post<EquipmentType>('/equipment/types', data),
  updateType: (id: number, data: { name: string; category?: string }) =>
    request.put(`/equipment/types/${id}`, data),
  deleteType: (id: number) => request.delete(`/equipment/types/${id}`),
}

// Equipment APIs
export const equipmentApi = {
  getList: (params: {
    page?: number
    page_size?: number
    code?: string
    name?: string
    type_id?: number
    factory_id?: number
    workshop_id?: number
    status?: string
    lifecycle_phase?: string
  }) => request.get<EquipmentListResponse>('/equipment', { params }),

  getById: (id: number) => request.get<Equipment>(`/equipment/${id}`),

  getQRCode: (id: number) => request.get<QRCodeResponse>(`/equipment/${id}/qrcode`),

  getByQRCode: (code: string) => request.get<Equipment>(`/equipment/qr/${code}`),

  create: (data: {
    code: string
    name: string
    type_id: number
    workshop_id: number
    spec?: string
    purchase_date?: string
    status?: string
    lifecycle_phase?: string
    dedicated_maintenance_id?: number
    position_x?: number
    position_y?: number
  }) => request.post<Equipment>('/equipment', data),

  update: (
    id: number,
    data: {
      code: string
      name: string
      type_id: number
      workshop_id: number
      spec?: string
      purchase_date?: string
      status?: string
      lifecycle_phase?: string
      dedicated_maintenance_id?: number
      position_x?: number
      position_y?: number
    }
  ) => request.put<Equipment>(`/equipment/${id}`, data),

  delete: (id: number) => request.delete(`/equipment/${id}`),

  scrap: (id: number) => request.post(`/equipment/${id}/scrap`),
  seal: (id: number) => request.post(`/equipment/${id}/seal`),
  enable: (id: number) => request.post(`/equipment/${id}/enable`),

  getStatistics: () => request.get<EquipmentStatistics>('/equipment/statistics'),
  getTypes: equipmentTypeApi.getTypes,
}

export interface LifecycleOrder {
  id: number
  equipment_id: number
  equipment?: Equipment
  factory_id: number
  order_type: 'acceptance' | 'transfer' | 'mothball' | 'unseal' | 'scrap'
  from_workshop_id?: number
  to_workshop_id?: number
  reason: string
  status: 'pending' | 'approved' | 'rejected'
  requested_by: number
  approved_by?: number
  approved_at?: string
  created_at: string
}

export const lifecycleApi = {
  listOrders: (status?: string) =>
    request.get<{ items: LifecycleOrder[] }>('/equipment/lifecycle-orders', {
      params: status ? { status } : {},
    }),
  createOrder: (data: {
    equipment_id: number
    order_type: string
    to_workshop_id?: number
    reason?: string
  }) => request.post<LifecycleOrder>('/equipment/lifecycle-orders', data),
  approveOrder: (id: number) =>
    request.post<LifecycleOrder>(`/equipment/lifecycle-orders/${id}/approve`),
  rejectOrder: (id: number) =>
    request.post<LifecycleOrder>(`/equipment/lifecycle-orders/${id}/reject`),
}

export function lifecyclePhaseText(phase?: string): string {
  const map: Record<string, string> = {
    commissioning: '调试待验收',
    in_service: '在役运行',
    mothballed: '已封存',
    scrapped: '已报废',
  }
  return map[phase || 'in_service'] || phase || '在役运行'
}

export function lifecyclePhaseTag(phase?: string): 'primary' | 'success' | 'info' | 'danger' {
  if (phase === 'commissioning') return 'primary'
  if (phase === 'mothballed') return 'info'
  if (phase === 'scrapped') return 'danger'
  return 'success'
}
