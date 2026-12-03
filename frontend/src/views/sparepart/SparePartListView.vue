<template>
  <div class="sparepart-view">
    <div class="header">
      <h2>备件管理</h2>
      <el-button type="primary" @click="resetForm(); showCreateDialog = true" v-if="canManage">
        <el-icon><Plus /></el-icon>
        新增备件
      </el-button>
    </div>

    <!-- Statistics -->
    <el-row :gutter="16" class="stats-row">
      <el-col :span="6">
        <el-card>
          <stat-item icon="Goods" label="备件总数" :value="stats.total_parts" color="#409eff" />
        </el-card>
      </el-col>
      <el-col :span="6">
        <el-card>
          <stat-item icon="Warning" label="库存预警" :value="stats.low_stock_count" color="#f56c6c" />
        </el-card>
      </el-col>
      <el-col :span="6">
        <el-card>
          <stat-item icon="ShoppingCart" label="本月消耗" :value="stats.monthly_consumption" color="#e6a23c" />
        </el-card>
      </el-col>
      <el-col :span="6">
        <el-card>
          <stat-item icon="Coin" label="库存总值" :value="formatCurrency(stats.total_stock_value)" color="#67c23a" />
        </el-card>
      </el-col>
    </el-row>

    <!-- Tabs -->
    <el-tabs v-model="activeTab" class="tabs" @tab-change="onTabChange">
      <!-- Parts List -->
      <el-tab-pane label="备件列表" name="parts">
        <el-card>
          <el-form :inline="true" :model="filterForm" class="filter-form">
            <el-form-item label="编码">
              <el-input v-model="filterForm.code" placeholder="请输入编码" clearable />
            </el-form-item>
            <el-form-item label="名称">
              <el-input v-model="filterForm.name" placeholder="请输入名称" clearable />
            </el-form-item>
            <el-form-item>
              <el-button type="primary" @click="handleSearch">查询</el-button>
              <el-button @click="handleReset">重置</el-button>
            </el-form-item>
          </el-form>

          <el-table :data="parts" v-loading="loading" stripe>
            <el-table-column prop="code" label="编码" width="120" />
            <el-table-column prop="name" label="名称" min-width="150" />
            <el-table-column prop="specification" label="规格" min-width="120" />
            <el-table-column prop="unit" label="单位" width="80" />
            <el-table-column prop="factory_name" label="所属工厂" width="120" />
            <el-table-column prop="safety_stock" label="安全库存" width="100" align="right" />
            <el-table-column prop="current_stock" label="当前库存" width="100" align="right">
              <template #default="{ row }">
                <span :class="{ 'low-stock': row.current_stock < row.safety_stock }">
                  {{ row.current_stock || 0 }}
                </span>
              </template>
            </el-table-column>
            <el-table-column label="操作" width="150" fixed="right" v-if="canManage">
              <template #default="{ row }">
                <el-button link type="primary" size="small" @click="handleEdit(row)">编辑</el-button>
                <el-button link type="primary" size="small" @click="showStockDialog(row)">入库</el-button>
                <el-popconfirm title="确定删除吗？" @confirm="handleDelete(row.id)">
                  <template #reference>
                    <el-button link type="danger" size="small">删除</el-button>
                  </template>
                </el-popconfirm>
              </template>
            </el-table-column>
          </el-table>

          <div class="pagination">
            <el-pagination
              v-model:current-page="pagination.page"
              v-model:page-size="pagination.pageSize"
              :total="pagination.total"
              :page-sizes="[10, 20, 50, 100]"
              layout="total, sizes, prev, pager, next"
              @size-change="loadParts"
              @current-change="loadParts"
            />
          </div>
        </el-card>
      </el-tab-pane>

      <!-- Inventory -->
      <el-tab-pane label="库存管理" name="inventory">
        <el-card>
          <el-table :data="inventory" v-loading="loading" stripe>
            <el-table-column prop="spare_part_code" label="备件编码" width="120" />
            <el-table-column prop="spare_part_name" label="备件名称" min-width="150" />
            <el-table-column prop="factory_name" label="工厂" width="120" />
            <el-table-column prop="quantity" label="库存数量" width="100" align="right">
              <template #default="{ row }">
                <span :class="{ 'low-stock': row.is_low_stock }">{{ row.quantity }}</span>
              </template>
            </el-table-column>
            <el-table-column label="状态" width="80">
              <template #default="{ row }">
                <el-tag v-if="row.is_low_stock" type="danger" size="small">低库存</el-tag>
                <el-tag v-else type="success" size="small">正常</el-tag>
              </template>
            </el-table-column>
            <el-table-column prop="updated_at" label="更新时间" width="160">
              <template #default="{ row }">{{ formatDateTime(row.updated_at) }}</template>
            </el-table-column>
          </el-table>
        </el-card>
      </el-tab-pane>

      <!-- Consumption Records -->
      <el-tab-pane label="消耗记录" name="consumption">
        <el-card>
          <el-table :data="consumptions" v-loading="loading" stripe>
            <el-table-column prop="spare_part_code" label="备件编码" width="120" />
            <el-table-column prop="spare_part_name" label="备件名称" min-width="150" />
            <el-table-column prop="quantity" label="消耗数量" width="100" align="right" />
            <el-table-column prop="user_name" label="操作人" width="100" />
            <el-table-column prop="created_at" label="消耗时间" width="160">
              <template #default="{ row }">{{ formatDateTime(row.created_at) }}</template>
            </el-table-column>
            <el-table-column prop="remark" label="备注" min-width="150" />
          </el-table>
        </el-card>
      </el-tab-pane>

      <!-- Alerts -->
      <el-tab-pane label="库存预警" name="alerts">
        <el-card>
          <el-table :data="alerts" v-loading="loading" stripe>
            <el-table-column prop="spare_part_code" label="备件编码" width="120" />
            <el-table-column prop="spare_part_name" label="备件名称" min-width="150" />
            <el-table-column prop="factory_name" label="工厂" width="120" />
            <el-table-column prop="current_stock" label="当前库存" width="100" align="right">
              <template #default="{ row }"><span class="low-stock">{{ row.current_stock }}</span></template>
            </el-table-column>
            <el-table-column prop="safety_stock" label="安全库存" width="100" align="right" />
            <el-table-column prop="shortage" label="缺货数量" width="100" align="right">
              <template #default="{ row }"><span class="shortage">{{ row.shortage }}</span></template>
            </el-table-column>
          </el-table>
        </el-card>
      </el-tab-pane>

      <!-- Requisitions -->
      <el-tab-pane label="备件申购" name="requisitions">
        <el-card>
          <div style="display: flex; justify-content: space-between; align-items: center; margin-bottom: 16px;">
            <el-select v-model="reqStatusFilter" placeholder="全部状态" clearable style="width: 180px" @change="loadRequisitions">
              <el-option label="待审批" value="pending_approval" />
              <el-option label="已批准待入库" value="ordered" />
              <el-option label="已入库" value="received" />
              <el-option label="已驳回" value="rejected" />
            </el-select>
            <el-button v-if="canManage" type="primary" @click="openReqDialog">发起申购</el-button>
          </div>
          <el-table :data="requisitions" v-loading="loading" stripe>
            <el-table-column prop="id" label="申购单号" width="90" />
            <el-table-column label="备件" min-width="150">
              <template #default="{ row }">{{ getPartDisplay(row.spare_part_id, row.spare_part) }}</template>
            </el-table-column>
            <el-table-column label="目标工厂" width="130">
              <template #default="{ row }">{{ getFactoryName(row.factory_id) }}</template>
            </el-table-column>
            <el-table-column label="申购/已收" width="110" align="right">
              <template #default="{ row }">{{ row.received_qty }} / {{ row.quantity }}</template>
            </el-table-column>
            <el-table-column prop="reason" label="申购原因" min-width="140" show-overflow-tooltip />
            <el-table-column label="状态" width="110">
              <template #default="{ row }">
                <el-tag :type="reqStatusTag(row.status)" size="small">{{ reqStatusLabel(row.status) }}</el-tag>
              </template>
            </el-table-column>
            <el-table-column label="创建时间" width="160">
              <template #default="{ row }">{{ formatDateTime(row.created_at) }}</template>
            </el-table-column>
            <el-table-column label="操作" width="180" fixed="right">
              <template #default="{ row }">
                <el-button v-if="canApprove && row.status === 'pending_approval'" link type="success" size="small" @click="handleApproveReq(row.id)">批准</el-button>
                <el-button v-if="canApprove && row.status === 'pending_approval'" link type="danger" size="small" @click="handleRejectReq(row.id)">驳回</el-button>
                <el-button v-if="canManage && row.status === 'ordered'" link type="primary" size="small" @click="handleReceiveReq(row)">收货入库</el-button>
              </template>
            </el-table-column>
          </el-table>
        </el-card>
      </el-tab-pane>

      <!-- Transfers -->
      <el-tab-pane label="跨厂调拨" name="transfers">
        <el-card>
          <div style="display: flex; justify-content: flex-end; margin-bottom: 16px;">
            <el-button v-if="canManage" type="primary" @click="openTransferDialog">发起调拨</el-button>
          </div>
          <el-table :data="transfers" v-loading="loading" stripe>
            <el-table-column prop="id" label="调拨单号" width="90" />
            <el-table-column label="备件" min-width="150">
              <template #default="{ row }">{{ getPartDisplay(row.spare_part_id, row.spare_part) }}</template>
            </el-table-column>
            <el-table-column label="调出工厂" width="130">
              <template #default="{ row }">{{ getFactoryName(row.from_factory_id) }}</template>
            </el-table-column>
            <el-table-column label="调入工厂" width="130">
              <template #default="{ row }">{{ getFactoryName(row.to_factory_id) }}</template>
            </el-table-column>
            <el-table-column prop="quantity" label="数量" width="90" align="right" />
            <el-table-column label="状态" width="100">
              <template #default="{ row }">
                <el-tag :type="row.status === 'received' ? 'success' : 'warning'" size="small">
                  {{ row.status === 'received' ? '已接收' : '在途' }}
                </el-tag>
              </template>
            </el-table-column>
            <el-table-column label="调拨时间" width="160">
              <template #default="{ row }">{{ formatDateTime(row.shipped_at || row.created_at) }}</template>
            </el-table-column>
            <el-table-column label="操作" width="120" fixed="right">
              <template #default="{ row }">
                <el-button v-if="canManage && row.status === 'shipped'" link type="primary" size="small" @click="handleReceiveTransfer(row.id)">确认接收</el-button>
              </template>
            </el-table-column>
          </el-table>
        </el-card>
      </el-tab-pane>
    </el-tabs>

    <!-- Create/Edit Dialog -->
    <el-dialog
      v-model="showCreateDialog"
      :title="editingPart ? '编辑备件' : '新增备件'"
      width="500px"
    >
      <el-form :model="partForm" :rules="partRules" ref="partFormRef" label-width="100px">
        <el-form-item label="编码" prop="code">
          <el-input v-model="partForm.code" placeholder="请输入编码" />
        </el-form-item>
        <el-form-item label="名称" prop="name">
          <el-input v-model="partForm.name" placeholder="请输入名称" />
        </el-form-item>
        <el-form-item label="规格">
          <el-input v-model="partForm.specification" placeholder="请输入规格" />
        </el-form-item>
        <el-form-item label="单位">
          <el-input v-model="partForm.unit" placeholder="如：个、件、套" />
        </el-form-item>
        <el-form-item label="安全库存">
          <el-input-number v-model="partForm.safety_stock" :min="0" style="width: 100%" />
        </el-form-item>
        <el-form-item label="所属工厂">
          <el-select v-model="partForm.factory_id" placeholder="可选：关联默认工厂" clearable style="width: 100%">
            <el-option
              v-for="factory in factories"
              :key="factory.id"
              :label="factory.name"
              :value="factory.id"
            />
          </el-select>
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="showCreateDialog = false">取消</el-button>
        <el-button type="primary" @click="handleSave" :loading="saving">确定</el-button>
      </template>
    </el-dialog>

    <!-- Stock In Dialog -->
    <el-dialog v-model="showStockInDialog" title="入库" width="400px">
      <el-form :model="stockForm" ref="stockFormRef" label-width="100px">
        <el-form-item label="备件">
          <span>{{ currentPart?.code }} - {{ currentPart?.name }}</span>
        </el-form-item>
        <el-form-item label="工厂" prop="factory_id">
          <el-select v-model="stockForm.factory_id" placeholder="请选择工厂" style="width: 100%">
            <el-option
              v-for="factory in factories"
              :key="factory.id"
              :label="factory.name"
              :value="factory.id"
            />
          </el-select>
        </el-form-item>
        <el-form-item label="数量" prop="quantity">
          <el-input-number v-model="stockForm.quantity" :min="1" style="width: 100%" />
        </el-form-item>
        <el-form-item label="备注">
          <el-input v-model="stockForm.remark" type="textarea" :rows="2" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="showStockInDialog = false">取消</el-button>
        <el-button type="primary" @click="handleStockIn" :loading="stocking">确定</el-button>
      </template>
    </el-dialog>

    <!-- Requisition Create Dialog -->
    <el-dialog v-model="showReqDialog" title="发起备件申购" width="460px">
      <el-form :model="reqForm" label-width="100px">
        <el-form-item label="目标工厂">
          <el-select v-model="reqForm.factory_id" placeholder="请选择工厂" style="width: 100%">
            <el-option v-for="f in factories" :key="f.id" :label="f.name" :value="f.id" />
          </el-select>
        </el-form-item>
        <el-form-item label="备件">
          <el-select v-model="reqForm.spare_part_id" filterable placeholder="请选择备件" style="width: 100%">
            <el-option v-for="p in partOptions" :key="p.id" :label="`${p.code} - ${p.name}`" :value="p.id" />
          </el-select>
        </el-form-item>
        <el-form-item label="申购数量">
          <el-input-number v-model="reqForm.quantity" :min="1" style="width: 100%" />
        </el-form-item>
        <el-form-item label="申购原因">
          <el-input v-model="reqForm.reason" type="textarea" :rows="2" placeholder="可选：如低于安全库存补货" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="showReqDialog = false">取消</el-button>
        <el-button type="primary" @click="handleCreateReq" :loading="submittingFlow">提交</el-button>
      </template>
    </el-dialog>

    <!-- Transfer Create Dialog -->
    <el-dialog v-model="showTransferDialog" title="发起跨厂调拨" width="460px">
      <el-form :model="transferForm" label-width="100px">
        <el-form-item label="备件">
          <el-select v-model="transferForm.spare_part_id" filterable placeholder="请选择备件" style="width: 100%">
            <el-option v-for="p in partOptions" :key="p.id" :label="`${p.code} - ${p.name}`" :value="p.id" />
          </el-select>
        </el-form-item>
        <el-form-item label="调出工厂">
          <el-select v-model="transferForm.from_factory_id" placeholder="请选择调出工厂" style="width: 100%">
            <el-option v-for="f in factories" :key="f.id" :label="f.name" :value="f.id" />
          </el-select>
        </el-form-item>
        <el-form-item label="调入工厂">
          <el-select v-model="transferForm.to_factory_id" placeholder="请选择调入工厂" style="width: 100%">
            <el-option v-for="f in factories" :key="f.id" :label="f.name" :value="f.id" />
          </el-select>
        </el-form-item>
        <el-form-item label="调拨数量">
          <el-input-number v-model="transferForm.quantity" :min="1" style="width: 100%" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="showTransferDialog = false">取消</el-button>
        <el-button type="primary" @click="handleCreateTransfer" :loading="submittingFlow">确定调出</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup lang="ts">
import { ref, reactive, computed, onMounted } from 'vue'
import { ElMessage, type FormInstance, type FormRules } from 'element-plus'
import {
  getSpareParts,
  createSparePart,
  updateSparePart,
  deleteSparePart,
  getInventory,
  stockIn,
  getConsumptions,
  getLowStockAlerts,
  getRequisitions,
  createRequisition,
  approveRequisition,
  rejectRequisition,
  receiveRequisition,
  getTransfers,
  createTransfer,
  receiveTransfer,
  getSparePartStatistics,
  type SparePart,
  type CreateSparePartRequest,
  type SparePartStatistics,
  type SparePartRequisition,
  type SparePartTransfer
} from '@/api/sparepart'
import { equipmentApi } from '@/api/equipment'
import type { Factory } from '@/api/equipment'
import StatItem from '@/components/StatItem.vue'
import { useAuthStore } from '@/stores/auth'

const authStore = useAuthStore()
const canManage = computed(() => authStore.hasRole('admin', 'supervisor', 'engineer'))
const canApprove = computed(() => authStore.hasRole('admin', 'supervisor'))

const loading = ref(false)
const saving = ref(false)
const stocking = ref(false)
const activeTab = ref('parts')

const parts = ref<SparePart[]>([])
const inventory = ref<any[]>([])
const consumptions = ref<any[]>([])
const alerts = ref<any[]>([])
const requisitions = ref<SparePartRequisition[]>([])
const transfers = ref<SparePartTransfer[]>([])
const partOptions = ref<SparePart[]>([])
const factories = ref<Factory[]>([])
const reqStatusFilter = ref('')
const showReqDialog = ref(false)
const showTransferDialog = ref(false)
const submittingFlow = ref(false)
const reqForm = reactive({ factory_id: undefined as number | undefined, spare_part_id: undefined as number | undefined, quantity: 1, reason: '' })
const transferForm = reactive({ from_factory_id: undefined as number | undefined, to_factory_id: undefined as number | undefined, spare_part_id: undefined as number | undefined, quantity: 1 })

const stats = ref<SparePartStatistics>({
  total_parts: 0,
  low_stock_count: 0,
  total_stock_value: 0,
  monthly_consumption: 0
})

const filterForm = reactive({
  code: '',
  name: ''
})

const pagination = reactive({
  page: 1,
  pageSize: 20,
  total: 0
})

// Dialogs
const showCreateDialog = ref(false)
const showStockInDialog = ref(false)
const editingPart = ref<SparePart | null>(null)
const currentPart = ref<SparePart | null>(null)

const partFormRef = ref<FormInstance>()
const partForm = reactive<CreateSparePartRequest>({
  code: '',
  name: '',
  specification: '',
  unit: '',
  safety_stock: 10,
  factory_id: undefined
})

const stockForm = reactive({
  spare_part_id: 0,
  factory_id: 0,
  quantity: 1,
  remark: ''
})

const partRules: FormRules = {
  code: [{ required: true, message: '请输入编码', trigger: 'blur' }],
  name: [{ required: true, message: '请输入名称', trigger: 'blur' }]
}

// Methods
const formatCurrency = (val: number) => {
  return new Intl.NumberFormat('zh-CN').format(val)
}

const formatDateTime = (dateStr: string) => {
  if (!dateStr) return '-'
  return new Date(dateStr).toLocaleString('zh-CN')
}

const loadStats = async () => {
  try {
    const res = await getSparePartStatistics()
    stats.value = res.data || {
      total_parts: 0,
      low_stock_count: 0,
      total_stock_value: 0,
      monthly_consumption: 0
    }
  } catch (err) {
    console.error('Failed to load stats:', err)
  }
}

const loadParts = async () => {
  loading.value = true
  try {
    const res = await getSpareParts({
      code: filterForm.code || undefined,
      name: filterForm.name || undefined,
      page: pagination.page,
      page_size: pagination.pageSize
    })
    parts.value = res.data.items
    pagination.total = res.data.total
  } catch (err) {
    ElMessage.error('加载备件列表失败')
  } finally {
    loading.value = false
  }
}

const loadInventory = async () => {
  loading.value = true
  try {
    const res = await getInventory({ page: 1, page_size: 100 })
    inventory.value = res.data.items
  } catch (err) {
    ElMessage.error('加载库存失败')
  } finally {
    loading.value = false
  }
}

const loadConsumptions = async () => {
  loading.value = true
  try {
    const res = await getConsumptions({ page: 1, page_size: 50 })
    consumptions.value = res.data.items
  } catch (err) {
    ElMessage.error('加载消耗记录失败')
  } finally {
    loading.value = false
  }
}

const loadAlerts = async () => {
  loading.value = true
  try {
    const res = await getLowStockAlerts()
    alerts.value = res.data
  } catch (err) {
    ElMessage.error('加载预警失败')
  } finally {
    loading.value = false
  }
}

const loadFactories = async () => {
  try {
    const res = await equipmentApi.getFactories()
    factories.value = res.data
  } catch (err) {
    console.error('Failed to load factories:', err)
  }
}

const onTabChange = (name: any) => {
  if (name === 'inventory') loadInventory()
  else if (name === 'consumption') loadConsumptions()
  else if (name === 'alerts') loadAlerts()
  else if (name === 'requisitions') loadRequisitions()
  else if (name === 'transfers') loadTransfers()
  else if (name === 'parts') loadParts()
}

const getFactoryName = (id: number) => {
  return factories.value.find(f => f.id === id)?.name || `#${id}`
}

const getPartDisplay = (id: number, part?: SparePart) => {
  const target = part || partOptions.value.find(p => p.id === id) || parts.value.find(p => p.id === id)
  return target ? `${target.code} - ${target.name}` : `#${id}`
}

const reqStatusLabel = (status: string) => {
  const map: Record<string, string> = {
    pending_approval: '待审批',
    draft: '草稿',
    ordered: '已批准',
    received: '已入库',
    rejected: '已驳回'
  }
  return map[status] || status
}

const reqStatusTag = (status: string): 'warning' | 'primary' | 'success' | 'danger' | 'info' => {
  const map: Record<string, 'warning' | 'primary' | 'success' | 'danger' | 'info'> = {
    pending_approval: 'warning',
    ordered: 'primary',
    received: 'success',
    rejected: 'danger'
  }
  return map[status] || 'info'
}

const loadPartOptions = async () => {
  if (partOptions.value.length > 0) return
  try {
    const res = await getSpareParts({ page: 1, page_size: 200 })
    partOptions.value = res.data?.items || []
  } catch {
    partOptions.value = parts.value
  }
}

const loadRequisitions = async () => {
  loading.value = true
  try {
    await loadPartOptions()
    const res = await getRequisitions(reqStatusFilter.value ? { status: reqStatusFilter.value } : undefined)
    requisitions.value = res.data?.items || []
  } catch (err: any) {
    ElMessage.error(err?.response?.data?.error || '加载申购单失败')
  } finally {
    loading.value = false
  }
}

const loadTransfers = async () => {
  loading.value = true
  try {
    await loadPartOptions()
    const res = await getTransfers()
    transfers.value = res.data?.items || []
  } catch (err: any) {
    ElMessage.error(err?.response?.data?.error || '加载调拨单失败')
  } finally {
    loading.value = false
  }
}

const openReqDialog = async () => {
  await loadPartOptions()
  Object.assign(reqForm, {
    factory_id: factories.value[0]?.id,
    spare_part_id: undefined,
    quantity: 1,
    reason: ''
  })
  showReqDialog.value = true
}

const handleCreateReq = async () => {
  if (!reqForm.factory_id || !reqForm.spare_part_id) {
    ElMessage.warning('请选择工厂和备件')
    return
  }
  submittingFlow.value = true
  try {
    await createRequisition({
      factory_id: reqForm.factory_id,
      spare_part_id: reqForm.spare_part_id,
      quantity: reqForm.quantity,
      reason: reqForm.reason || undefined
    })
    ElMessage.success('申购单已提交')
    showReqDialog.value = false
    await loadRequisitions()
  } catch (err: any) {
    ElMessage.error(err?.response?.data?.error || '提交申购失败')
  } finally {
    submittingFlow.value = false
  }
}

const handleApproveReq = async (id: number) => {
  try {
    await approveRequisition(id)
    ElMessage.success('已批准')
    await loadRequisitions()
  } catch (err: any) {
    ElMessage.error(err?.response?.data?.error || '审批失败')
  }
}

const handleRejectReq = async (id: number) => {
  try {
    await rejectRequisition(id)
    ElMessage.success('已驳回')
    await loadRequisitions()
  } catch (err: any) {
    ElMessage.error(err?.response?.data?.error || '驳回失败')
  }
}

const handleReceiveReq = async (row: SparePartRequisition) => {
  try {
    await receiveRequisition(row.id)
    ElMessage.success('收货入库成功')
    await Promise.all([loadRequisitions(), loadStats()])
  } catch (err: any) {
    ElMessage.error(err?.response?.data?.error || '收货失败')
  }
}

const openTransferDialog = async () => {
  await loadPartOptions()
  Object.assign(transferForm, {
    from_factory_id: factories.value[0]?.id,
    to_factory_id: factories.value[1]?.id,
    spare_part_id: undefined,
    quantity: 1
  })
  showTransferDialog.value = true
}

const handleCreateTransfer = async () => {
  if (!transferForm.from_factory_id || !transferForm.to_factory_id || !transferForm.spare_part_id) {
    ElMessage.warning('请完整填写备件与调出/调入工厂')
    return
  }
  if (transferForm.from_factory_id === transferForm.to_factory_id) {
    ElMessage.warning('调出工厂和调入工厂不能相同')
    return
  }
  submittingFlow.value = true
  try {
    await createTransfer({
      from_factory_id: transferForm.from_factory_id,
      to_factory_id: transferForm.to_factory_id,
      spare_part_id: transferForm.spare_part_id,
      quantity: transferForm.quantity
    })
    ElMessage.success('调拨已发出')
    showTransferDialog.value = false
    await Promise.all([loadTransfers(), loadStats()])
  } catch (err: any) {
    ElMessage.error(err?.response?.data?.error || '发起调拨失败')
  } finally {
    submittingFlow.value = false
  }
}

const handleReceiveTransfer = async (id: number) => {
  try {
    await receiveTransfer(id)
    ElMessage.success('调拨已确认接收并入库')
    await Promise.all([loadTransfers(), loadStats()])
  } catch (err: any) {
    ElMessage.error(err?.response?.data?.error || '接收失败')
  }
}

const resetForm = () => {
  editingPart.value = null
  Object.assign(partForm, {
    code: '',
    name: '',
    specification: '',
    unit: '',
    safety_stock: 10,
    factory_id: undefined
  })
}

const handleSearch = () => {
  pagination.page = 1
  loadParts()
}

const handleReset = () => {
  filterForm.code = ''
  filterForm.name = ''
  pagination.page = 1
  loadParts()
}

const handleEdit = (part: SparePart) => {
  editingPart.value = part
  Object.assign(partForm, {
    code: part.code,
    name: part.name,
    specification: part.specification || '',
    unit: part.unit || '',
    safety_stock: part.safety_stock,
    factory_id: part.factory_id
  })
  showCreateDialog.value = true
}

const handleSave = async () => {
  if (!partFormRef.value) return
  await partFormRef.value.validate(async (valid) => {
    if (!valid) return
    saving.value = true
    try {
      if (editingPart.value) {
        await updateSparePart(editingPart.value.id, partForm)
        ElMessage.success('更新成功')
      } else {
        await createSparePart(partForm)
        ElMessage.success('创建成功')
      }
      showCreateDialog.value = false
      resetForm()
      loadParts()
      loadStats()
    } catch (err: any) {
      ElMessage.error(err.response?.data?.error || '操作失败')
    } finally {
      saving.value = false
    }
  })
}

const handleDelete = async (id: number) => {
  try {
    await deleteSparePart(id)
    ElMessage.success('删除成功')
    loadParts()
    loadStats()
  } catch (err: any) {
    ElMessage.error(err.response?.data?.error || '删除失败')
  }
}

const showStockDialog = (part: SparePart) => {
  currentPart.value = part
  stockForm.spare_part_id = part.id
  stockForm.factory_id = 0
  stockForm.quantity = 1
  stockForm.remark = ''
  showStockInDialog.value = true
}

const handleStockIn = async () => {
  if (stockForm.factory_id === 0) {
    ElMessage.warning('请选择工厂')
    return
  }
  stocking.value = true
  try {
    await stockIn(stockForm)
    ElMessage.success('入库成功')
    showStockInDialog.value = false
    loadInventory()
    loadStats()
  } catch (err: any) {
    ElMessage.error(err.response?.data?.error || '入库失败')
  } finally {
    stocking.value = false
  }
}

onMounted(() => {
  loadStats()
  loadParts()
  loadFactories()
})
</script>

<style scoped>
.sparepart-view {
  padding: 20px;
}

.header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: 20px;
}

.header h2 {
  margin: 0;
  font-size: 20px;
  color: #303133;
}

.stats-row {
  margin-bottom: 20px;
}

.tabs {
  margin-bottom: 20px;
}

.filter-form {
  margin-bottom: 16px;
}

.pagination {
  display: flex;
  justify-content: flex-end;
  margin-top: 16px;
}

.low-stock {
  color: #f56c6c;
  font-weight: bold;
}

.shortage {
  color: #f56c6c;
  font-weight: bold;
}
</style>
