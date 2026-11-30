// Repair action orchestration shared by PC (dialogs) and H5 (ExecuteView).
//
// The API layer (api/repair.ts) owns "how to call the backend"; this composable
// owns "what an action involves": GPS capture for starts, spare-part
// consumption before an update, pending-state tracking. Views keep only their
// UI kit (dialog vs page, ElMessage vs Vant).
import { ref } from 'vue'
import { repairOrderApi, type ConfirmRepairRequest, type AuditRepairRequest } from '@/api/repair'
import { sparePartApi } from '@/api/sparepart'

export interface SparePartSelection {
  id: number
  quantity: number
}

export interface StartOptions {
  /** Capture geolocation before starting (mobile flow). Failures are ignored. */
  gps?: boolean
}

export interface UpdatePayload {
  solution: string
  actual_hours?: number
  spare_parts?: string
  spare_part_cost?: number
  labor_cost?: number
  other_cost?: number
  downtime_loss?: number
  next_status: string
  photos?: string[]
}

export function useRepairActions() {
  const processing = ref(false)

  /** Start work on an order. Optionally attaches the current position. */
  const start = async (orderID: number, opts: StartOptions = {}): Promise<void> => {
    processing.value = true
    try {
      let latitude: number | undefined
      let longitude: number | undefined
      if (opts.gps) {
        try {
          const position = await getCurrentPosition()
          latitude = position.coords.latitude
          longitude = position.coords.longitude
        } catch {
          // GPS 获取失败不阻塞开工
        }
      }
      await repairOrderApi.startRepair(orderID, { latitude, longitude })
    } finally {
      processing.value = false
    }
  }

  /** Record spare-part consumption, then submit the repair update. */
  const update = async (
    orderID: number,
    payload: UpdatePayload,
    spareParts: SparePartSelection[] = [],
  ): Promise<void> => {
    processing.value = true
    try {
      for (const part of spareParts) {
        await sparePartApi.createConsumption({
          spare_part_id: part.id,
          quantity: part.quantity,
          order_id: orderID,
        })
      }
      await repairOrderApi.updateRepair(orderID, { ...payload })
    } finally {
      processing.value = false
    }
  }

  /** Reporter's sign-off on a testing order. */
  const confirm = async (orderID: number, req: ConfirmRepairRequest): Promise<void> => {
    processing.value = true
    try {
      await repairOrderApi.confirmRepair(orderID, req)
    } finally {
      processing.value = false
    }
  }

  /** Supervisor/engineer audit. */
  const audit = async (orderID: number, req: AuditRepairRequest): Promise<void> => {
    processing.value = true
    try {
      await repairOrderApi.auditRepair(orderID, req)
    } finally {
      processing.value = false
    }
  }

  return { processing, start, update, confirm, audit }
}

function getCurrentPosition(): Promise<GeolocationPosition> {
  return new Promise((resolve, reject) => {
    if (!navigator.geolocation) {
      reject(new Error('geolocation unavailable'))
      return
    }
    navigator.geolocation.getCurrentPosition(resolve, reject)
  })
}
