<template>
  <div class="equipment-list">
    <el-card shadow="never" class="list-card">
      <template #header>
        <div class="card-header">
          <div class="title-wrapper">
            <el-icon class="title-icon"><Monitor /></el-icon>
            <span class="title-text">设备台账与生命周期</span>
          </div>
          <div style="display: flex; gap: 10px; align-items: center;">
            <el-button v-if="activeTab === 'list'" @click="activeTab = 'lifecycle'; onTabChange('lifecycle')">
              生命周期审批<span v-if="pendingLifecycleCount > 0"> ({{ pendingLifecycleCount }})</span>
            </el-button>
            <el-button type="primary" @click="resetForm(); showCreateDialog = true" v-if="canEdit">
              <el-icon><Plus /></el-icon>
              新增设备
            </el-button>
          </div>
        </div>
      </template>

      <el-tabs v-model="activeTab" @tab-change="onTabChange">
        <el-tab-pane label="设备台账" name="list">
          <!-- Search Form -->
          <div class="search-wrapper">
            <el-form :model="queryParams" label-width="80px">
              <el-row :gutter="20">
                <el-col :span="6">
                  <el-form-item label="设备编号">
                    <el-input v-model="queryParams.code" placeholder="输入编号搜索" clearable @keyup.enter="handleSearch" />
                  </el-form-item>
                </el-col>
                <el-col :span="6">
                  <el-form-item label="设备名称">
                    <el-input v-model="queryParams.name" placeholder="输入名称搜索" clearable @keyup.enter="handleSearch" />
                  </el-form-item>
                </el-col>
                <el-col :span="4">
                  <el-form-item label="设备类型">
                    <el-select v-model="queryParams.type_id" placeholder="全部类型" clearable class="full-width">
                      <el-option
                        v-for="type in equipmentTypes"
                        :key="type.id"
                        :label="type.name"
                        :value="type.id"
                      />
                    </el-select>
                  </el-form-item>
                </el-col>
                <el-col :span="4">
                  <el-form-item label="运行状态">
                    <el-select v-model="queryParams.status" placeholder="全部状态" clearable class="full-width">
                      <el-option label="运行中" value="running" />
                      <el-option label="已停机" value="stopped" />
                      <el-option label="维修中" value="maintenance" />
                      <el-option label="已报废" value="scrapped" />
                    </el-select>
                  </el-form-item>
                </el-col>
                <el-col :span="4">
                  <el-form-item label="生命周期">
                    <el-select v-model="queryParams.lifecycle_phase" placeholder="全部阶段" clearable class="full-width">
                      <el-option label="调试待验收" value="commissioning" />
                      <el-option label="在役运行" value="in_service" />
                      <el-option label="已封存" value="mothballed" />
                      <el-option label="已报废" value="scrapped" />
                    </el-select>
                  </el-form-item>
                </el-col>
              </el-row>
              <div class="search-buttons">
                <el-button type="primary" @click="handleSearch">
                  <el-icon><Search /></el-icon>
                  查询
                </el-button>
                <el-button @click="handleReset">
                  <el-icon><Refresh /></el-icon>
                  重置
                </el-button>
              </div>
            </el-form>
          </div>

          <!-- Equipment Table -->
          <el-table
            v-loading="loading"
            :data="tableData"
            border
            stripe
            class="custom-table"
          >
            <el-table-column type="index" label="序号" width="75" align="center" />
            <el-table-column prop="code" label="设备编号" width="140" show-overflow-tooltip />
            <el-table-column prop="name" label="设备名称" min-width="180" show-overflow-tooltip>
              <template #default="{ row }">
                <span class="equipment-name-link" @click="handleView(row)">{{ row.name }}</span>
              </template>
            </el-table-column>
            <el-table-column prop="type_name" label="设备类型" min-width="120" show-overflow-tooltip />
            <el-table-column prop="factory_name" label="工厂" min-width="120" show-overflow-tooltip />
            <el-table-column prop="workshop_name" label="车间" min-width="120" show-overflow-tooltip />
            <el-table-column label="运行状态" min-width="110" align="center">
              <template #default="{ row }">
                <el-tag :type="getStatusType(row.status)" effect="light" round>{{ getStatusText(row.status) }}</el-tag>
              </template>
            </el-table-column>
            <el-table-column label="生命周期" min-width="115" align="center">
              <template #default="{ row }">
                <el-tag :type="lifecyclePhaseTag(row.lifecycle_phase)" size="small">
                  {{ lifecyclePhaseText(row.lifecycle_phase) }}
                </el-tag>
              </template>
            </el-table-column>
            <el-table-column label="操作" width="245" align="center" fixed="right">
              <template #default="{ row }">
                <div class="operation-buttons">
                  <el-button size="small" type="primary" link @click="handleView(row)">
                    <el-icon><View /></el-icon>查看
                  </el-button>
                  <el-button size="small" type="primary" link @click="handleEdit(row)" v-if="canEdit">
                    <el-icon><Edit /></el-icon>编辑
                  </el-button>
                  <el-button
                    v-if="canEdit && row.lifecycle_phase !== 'scrapped'"
                    size="small"
                    type="warning"
                    link
                    @click="openLifecycleDialog(row)"
                  >
                    生命周期
                  </el-button>
                  <el-dropdown trigger="click" class="operation-dropdown">
                    <el-button size="small" type="info" link>
                      <el-icon><More /></el-icon>更多
                    </el-button>
                    <template #dropdown>
                      <el-dropdown-menu>
                        <el-dropdown-item @click="handleQRCode(row)">
                          <el-icon><Grid /></el-icon>二维码
                        </el-dropdown-item>
                        <el-dropdown-item v-if="canEdit && row.lifecycle_phase !== 'scrapped'" @click="openLifecycleDialog(row)">
                          生命周期申请
                        </el-dropdown-item>
                        <el-dropdown-item v-if="canEdit && row.status !== 'running' && row.lifecycle_phase !== 'scrapped'" @click="handleStatusAction(row, 'enable')">
                          启用设备
                        </el-dropdown-item>
                        <el-dropdown-item v-if="canEdit && row.status === 'running'" @click="handleStatusAction(row, 'seal')">
                          封存设备
                        </el-dropdown-item>
                        <el-dropdown-item v-if="canEdit && row.status !== 'scrapped'" @click="handleStatusAction(row, 'scrap')" divided>
                          报废设备
                        </el-dropdown-item>
                        <el-dropdown-item v-if="canDelete" @click="handleDelete(row)" divided style="color: var(--el-color-danger)">
                          <el-icon><Delete /></el-icon>删除设备
                        </el-dropdown-item>
                      </el-dropdown-menu>
                    </template>
                  </el-dropdown>
                </div>
              </template>
            </el-table-column>
          </el-table>

          <!-- Pagination -->
          <el-pagination
            v-model:current-page="queryParams.page"
            v-model:page-size="queryParams.page_size"
            :total="total"
            :page-sizes="[20, 50, 100]"
            layout="total, sizes, prev, pager, next, jumper"
            style="margin-top: 16px; justify-content: flex-end"
            @size-change="loadData"
            @current-change="loadData"
          />
        </el-tab-pane>

        <el-tab-pane :label="pendingLifecycleCount > 0 ? `生命周期审批 (${pendingLifecycleCount})` : '生命周期审批'" name="lifecycle">
          <div style="display: flex; justify-content: space-between; align-items: center; margin-bottom: 14px;">
            <el-select v-model="lifecycleStatusFilter" placeholder="全部状态" clearable style="width: 150px" @change="loadLifecycleOrders">
              <el-option label="待审批" value="pending" />
              <el-option label="已通过" value="approved" />
              <el-option label="已驳回" value="rejected" />
            </el-select>
            <el-button @click="loadLifecycleOrders" :loading="lifecycleLoading">刷新</el-button>
          </div>
          <el-table :data="lifecycleOrders" v-loading="lifecycleLoading" border stripe>
            <el-table-column prop="id" label="单号" width="75" />
            <el-table-column label="设备" min-width="180">
              <template #default="{ row }">
                {{ row.equipment ? `${row.equipment.code} - ${row.equipment.name}` : `#${row.equipment_id}` }}
              </template>
            </el-table-column>
            <el-table-column label="单据类型" width="110">
              <template #default="{ row }">
                <el-tag size="small">{{ orderTypeText(row.order_type) }}</el-tag>
              </template>
            </el-table-column>
            <el-table-column label="车间变动" min-width="160">
              <template #default="{ row }">
                <span v-if="row.order_type === 'transfer'">
                  {{ workshopName(row.from_workshop_id) }} → {{ workshopName(row.to_workshop_id) }}
                </span>
                <span v-else>-</span>
              </template>
            </el-table-column>
            <el-table-column prop="reason" label="申请原因" min-width="180" show-overflow-tooltip />
            <el-table-column label="状态" width="95">
              <template #default="{ row }">
                <el-tag size="small" :type="row.status === 'approved' ? 'success' : row.status === 'rejected' ? 'danger' : 'warning'">
                  {{ row.status === 'approved' ? '已通过' : row.status === 'rejected' ? '已驳回' : '待审批' }}
                </el-tag>
              </template>
            </el-table-column>
            <el-table-column label="操作" width="150" fixed="right">
              <template #default="{ row }">
                <template v-if="canApproveLifecycle && row.status === 'pending'">
                  <el-button type="success" link size="small" @click="handleApproveLifecycle(row.id)">通过</el-button>
                  <el-button type="danger" link size="small" @click="handleRejectLifecycle(row.id)">驳回</el-button>
                </template>
                <span v-else class="text-muted">-</span>
              </template>
            </el-table-column>
          </el-table>
        </el-tab-pane>
      </el-tabs>
    </el-card>

    <!-- Create/Edit Dialog -->
    <el-dialog
      v-model="showCreateDialog"
      :title="editingEquipment ? '编辑设备' : '新增设备'"
      width="600px"
    >
      <el-form
        ref="formRef"
        :model="form"
        :rules="formRules"
        label-width="120px"
      >
        <el-form-item label="设备编号" prop="code">
          <el-input v-model="form.code" placeholder="请输入设备编号" />
        </el-form-item>
        <el-form-item label="设备名称" prop="name">
          <el-input v-model="form.name" placeholder="请输入设备名称" />
        </el-form-item>
        <el-form-item label="设备类型" prop="type_id">
          <el-select v-model="form.type_id" placeholder="请选择设备类型" style="width: 100%">
            <el-option
              v-for="type in equipmentTypes"
              :key="type.id"
              :label="type.name"
              :value="type.id"
            />
          </el-select>
        </el-form-item>
        <el-form-item label="所属车间" prop="workshop_id">
          <el-cascader
            v-model="workshopValue"
            :options="organizationTree"
            :props="{ value: 'id', label: 'name', children: 'children' }"
            placeholder="请选择所属车间"
            style="width: 100%"
            @change="handleWorkshopChange"
          />
        </el-form-item>
        <el-form-item label="技术参数">
          <el-input v-model="form.spec" type="textarea" :rows="3" placeholder="请输入技术参数" />
        </el-form-item>
        <el-form-item label="采购日期">
          <el-date-picker
            v-model="form.purchase_date"
            type="date"
            placeholder="选择日期"
            value-format="YYYY-MM-DD"
            style="width: 100%"
          />
        </el-form-item>
        <el-form-item label="运行状态">
          <el-select v-model="form.status" placeholder="请选择状态" style="width: 100%">
            <el-option label="运行中" value="running" />
            <el-option label="已停机" value="stopped" />
            <el-option label="维修中" value="maintenance" />
            <el-option label="已报废" value="scrapped" />
          </el-select>
        </el-form-item>
        <el-form-item label="生命周期">
          <el-select v-model="form.lifecycle_phase" placeholder="请选择生命周期阶段" style="width: 100%">
            <el-option label="调试待验收" value="commissioning" />
            <el-option label="在役运行" value="in_service" />
            <el-option label="已封存" value="mothballed" />
            <el-option label="已报废" value="scrapped" />
          </el-select>
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="showCreateDialog = false">取消</el-button>
        <el-button type="primary" :loading="submitting" @click="handleSubmit">确定</el-button>
      </template>
    </el-dialog>

    <!-- QR Code Dialog -->
    <el-dialog v-model="showQRDialog" title="设备二维码" width="400px">
      <div class="qr-content" v-loading="loadingQR">
        <div class="qr-image-wrapper">
          <img v-if="currentQRCode" :src="currentQRCode" alt="QR Code" class="real-qr-image" />
          <div v-else class="qr-placeholder">
            <el-icon :size="150"><Grid /></el-icon>
          </div>
        </div>
        <p class="qr-code-text">{{ currentEquipment?.code }}</p>
        <p class="qr-name">{{ currentEquipment?.name }}</p>
      </div>
      <template #footer>
        <el-button @click="showQRDialog = false">关闭</el-button>
        <el-button type="primary" :disabled="!currentQRCode" @click="handleDownloadQR">下载二维码</el-button>
      </template>
    </el-dialog>

    <!-- Lifecycle Order Dialog -->
    <el-dialog v-model="showLifecycleDialog" title="发起生命周期变更申请" width="480px">
      <el-form :model="lifecycleForm" label-width="100px">
        <el-form-item label="目标设备">
          <span>{{ lifecycleTarget?.code }} - {{ lifecycleTarget?.name }}</span>
        </el-form-item>
        <el-form-item label="申请类型">
          <el-select v-model="lifecycleForm.order_type" style="width: 100%">
            <el-option v-if="lifecycleTarget?.lifecycle_phase === 'commissioning'" label="验收投产 (转在役)" value="acceptance" />
            <el-option label="跨车间/跨厂调拨" value="transfer" />
            <el-option v-if="lifecycleTarget?.lifecycle_phase !== 'mothballed'" label="申请封存" value="mothball" />
            <el-option v-if="lifecycleTarget?.lifecycle_phase === 'mothballed'" label="申请启封" value="unseal" />
            <el-option label="申请报废" value="scrap" />
          </el-select>
        </el-form-item>
        <el-form-item v-if="lifecycleForm.order_type === 'transfer'" label="目标车间">
          <el-select v-model="lifecycleForm.to_workshop_id" placeholder="请选择目标车间" filterable style="width: 100%">
            <el-option
              v-for="ws in allWorkshops"
              :key="ws.id"
              :label="`${ws.factory_name || ''} / ${ws.name}`"
              :value="ws.id"
              :disabled="ws.id === lifecycleTarget?.workshop_id"
            />
          </el-select>
        </el-form-item>
        <el-form-item label="申请原因">
          <el-input v-model="lifecycleForm.reason" type="textarea" :rows="3" placeholder="请输入申请说明" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="showLifecycleDialog = false">取消</el-button>
        <el-button type="primary" :loading="lifecycleSubmitting" @click="submitLifecycleOrder">提交审批</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup lang="ts">
import { ref, reactive, computed, watch, onMounted } from 'vue'
import { useRouter, useRoute } from 'vue-router'
import { useAuthStore } from '@/stores/auth'
import {
  equipmentApi,
  equipmentTypeApi,
  orgApi,
  lifecycleApi,
  lifecyclePhaseText,
  lifecyclePhaseTag,
  type Equipment,
  type EquipmentType,
  type LifecycleOrder,
  type Workshop,
} from '@/api/equipment'
import { ElMessage, ElMessageBox, type FormInstance, type FormRules } from 'element-plus'

const router = useRouter()
const route = useRoute()
const authStore = useAuthStore()

const canEdit = computed(() => authStore.hasRole('admin', 'supervisor', 'engineer'))
const canApproveLifecycle = computed(() => authStore.hasRole('admin', 'supervisor'))
const canDelete = computed(() => authStore.hasRole('admin'))

const activeTab = ref(route.query.tab === 'lifecycle' ? 'lifecycle' : 'list')

watch(
  () => route.query.tab,
  (tab) => {
    activeTab.value = tab === 'lifecycle' ? 'lifecycle' : 'list'
    if (activeTab.value === 'lifecycle') {
      loadWorkshops()
      loadLifecycleOrders()
    }
  }
)
const loading = ref(false)
const tableData = ref<Equipment[]>([])
const total = ref(0)
const equipmentTypes = ref<EquipmentType[]>([])
const allWorkshops = ref<Workshop[]>([])
const lifecycleOrders = ref<LifecycleOrder[]>([])
const lifecycleLoading = ref(false)
const lifecycleStatusFilter = ref('pending')
const pendingLifecycleCount = ref(0)
const showLifecycleDialog = ref(false)
const lifecycleSubmitting = ref(false)
const lifecycleTarget = ref<Equipment | null>(null)
const lifecycleForm = reactive({
  order_type: 'transfer',
  to_workshop_id: undefined as number | undefined,
  reason: '',
})

const queryParams = reactive({
  page: 1,
  page_size: 20,
  code: '',
  name: '',
  type_id: undefined as number | undefined,
  status: '',
  lifecycle_phase: '',
})

const showCreateDialog = ref(false)
const showQRDialog = ref(false)
const currentEquipment = ref<Equipment | null>(null)
const currentQRCode = ref<string>('')
const loadingQR = ref(false)

const submitting = ref(false)

const formRef = ref<FormInstance>()
const form = reactive({
  code: '',
  name: '',
  type_id: undefined as number | undefined,
  workshop_id: undefined as number | undefined,
  spec: '',
  purchase_date: '',
  status: 'running',
  lifecycle_phase: 'in_service',
  dedicated_maintenance_id: undefined as number | undefined,
})

const workshopValue = ref<number[]>([])

const formRules: FormRules = {
  code: [{ required: true, message: '请输入设备编号', trigger: 'blur' }],
  name: [{ required: true, message: '请输入设备名称', trigger: 'blur' }],
  type_id: [{ required: true, message: '请选择设备类型', trigger: 'change' }],
  workshop_id: [{ required: true, message: '请选择所属车间', trigger: 'change' }],
}

// Organization tree for cascader
interface TreeNode {
  id: number
  name: string
  code: string
  type: 'base' | 'factory' | 'workshop'
  children?: TreeNode[]
}

const organizationTree = ref<TreeNode[]>([])

function getStatusType(status: string) {
  const map: Record<string, any> = {
    running: 'success',
    stopped: 'info',
    maintenance: 'warning',
    scrapped: 'danger',
  }
  return map[status] || ''
}

function getStatusText(status: string) {
  const map: Record<string, string> = {
    running: '运行中',
    stopped: '已停机',
    maintenance: '维修中',
    scrapped: '已报废',
  }
  return map[status] || status
}

async function loadData() {
  loading.value = true
  try {
    const response = await equipmentApi.getList(queryParams)
    tableData.value = response.data.items
    total.value = response.data.total
  } catch (error) {
    // Error handled by interceptor
  } finally {
    loading.value = false
  }
}

async function loadEquipmentTypes() {
  try {
    const response = await equipmentTypeApi.getTypes()
    equipmentTypes.value = response.data
  } catch (error) {
    // Error handled by interceptor
  }
}

async function loadOrganization() {
  try {
    const bases = await orgApi.getBases()

    const factoryPromises = bases.map(async (base: any) => {
      const factories = await orgApi.getFactories(base.id)

      const workshopPromises = factories.map(async (factory: any) => {
        const workshops = await orgApi.getWorkshops(factory.id)
        return workshops.map((w: any) => ({
          id: w.id,
          name: w.name,
          code: w.code,
          type: 'workshop' as const,
        }))
      })

      const workshopResults = await Promise.all(workshopPromises)

      return {
        id: base.id,
        name: base.name,
        code: base.code,
        type: 'base' as const,
        children: factories.map((factory: any, idx: number) => ({
          id: factory.id,
          name: factory.name,
          code: factory.code,
          type: 'factory' as const,
          children: workshopResults[idx] || []
        }))
      }
    })

    organizationTree.value = await Promise.all(factoryPromises)
  } catch (error) {
    // Error handled by interceptor
  }
}

function handleSearch() {
  queryParams.page = 1
  loadData()
}

function handleReset() {
  queryParams.code = ''
  queryParams.name = ''
  queryParams.type_id = undefined
  queryParams.status = ''
  queryParams.lifecycle_phase = ''
  queryParams.page = 1
  loadData()
}

function handleView(row: Equipment) {
  router.push(`/equipment/detail/${row.id}`)
}

function handleEdit(row: Equipment) {
  editingEquipment.value = row
  form.code = row.code
  form.name = row.name
  form.type_id = row.type_id
  form.workshop_id = row.workshop_id
  form.spec = row.spec || ''
  form.purchase_date = row.purchase_date || ''
  form.status = row.status
  form.lifecycle_phase = row.lifecycle_phase || 'in_service'
  form.dedicated_maintenance_id = row.dedicated_maintenance_id

  // Set cascader value
  workshopValue.value = [row.factory_id!, row.workshop_id]

  showCreateDialog.value = true
}

function handleWorkshopChange(value: number[]) {
  if (value && value.length > 0) {
    form.workshop_id = value[value.length - 1]
  }
}

async function handleDelete(row: Equipment) {
  try {
    await ElMessageBox.confirm(`确定要删除设备 "${row.name}" 吗？`, '提示', {
      confirmButtonText: '确定',
      cancelButtonText: '取消',
      type: 'warning',
    })

    await equipmentApi.delete(row.id)
    ElMessage.success('删除成功')
    loadData()
  } catch {
    // User cancelled or error
  }
}

async function handleStatusAction(row: Equipment, action: 'scrap' | 'seal' | 'enable') {
  const actionMap = {
    scrap: { title: '报废设备', message: `确定要报废设备 "${row.name}" 吗？此操作不可逆。`, success: '设备已报废' },
    seal: { title: '封存设备', message: `确定要封存设备 "${row.name}" 吗？`, success: '设备已封存' },
    enable: { title: '启用设备', message: `确定要重新启用设备 "${row.name}" 吗？`, success: '设备已启用' },
  }
  const config = actionMap[action]

  try {
    await ElMessageBox.confirm(config.message, config.title, {
      confirmButtonText: '确定',
      cancelButtonText: '取消',
      type: action === 'scrap' ? 'warning' : 'info',
    })

    if (action === 'scrap') await equipmentApi.scrap(row.id)
    else if (action === 'seal') await equipmentApi.seal(row.id)
    else if (action === 'enable') await equipmentApi.enable(row.id)

    ElMessage.success(config.success)
    loadData()
  } catch {
    // Cancelled
  }
}

async function handleQRCode(row: Equipment) {
  currentEquipment.value = row
  showQRDialog.value = true
  loadingQR.value = true
  currentQRCode.value = ''
  
  try {
    const res = await equipmentApi.getQRCode(row.id)
    currentQRCode.value = res.data.qr_code_data
  } catch (error) {
    ElMessage.error('生成二维码失败')
  } finally {
    loadingQR.value = false
  }
}

function handleDownloadQR() {
  if (!currentQRCode.value) return
  
  const link = document.createElement('a')
  link.href = currentQRCode.value
  link.download = `QR_${currentEquipment.value?.code}.png`
  document.body.appendChild(link)
  link.click()
  document.body.removeChild(link)
}

async function handleSubmit() {
  if (!formRef.value) return

  await formRef.value.validate(async (valid) => {
    if (!valid) return

    submitting.value = true
    try {
      const submitData = { ...form }
      if (submitData.purchase_date && submitData.purchase_date.length === 10) {
        submitData.purchase_date = `${submitData.purchase_date}T00:00:00Z`
      }

      if (editingEquipment.value) {
        await equipmentApi.update(editingEquipment.value.id, submitData)
        ElMessage.success('更新成功')
      } else {
        await equipmentApi.create(submitData)
        ElMessage.success('创建成功')
      }

      showCreateDialog.value = false
      resetForm()
      loadData()
    } catch (error) {
      // Error handled by interceptor
    } finally {
      submitting.value = false
    }
  })
}

function resetForm() {
  editingEquipment.value = null
  form.code = ''
  form.name = ''
  form.type_id = undefined
  form.workshop_id = undefined
  form.spec = ''
  form.purchase_date = ''
  form.status = 'running'
  form.lifecycle_phase = 'in_service'
  form.dedicated_maintenance_id = undefined
  workshopValue.value = []
  formRef.value?.clearValidate()
}

function orderTypeText(t: string) {
  return ({
    acceptance: '验收投产',
    transfer: '设备调拨',
    mothball: '设备封存',
    unseal: '设备启封',
    scrap: '设备报废',
  }[t] || t)
}

function workshopName(id?: number) {
  if (!id) return '-'
  const ws = allWorkshops.value.find(w => w.id === id)
  return ws ? `${ws.factory_name ? ws.factory_name + '/' : ''}${ws.name}` : `#${id}`
}

async function loadWorkshops() {
  try {
    allWorkshops.value = (await orgApi.getWorkshops()).data || []
  } catch {}
}

async function loadLifecycleOrders() {
  lifecycleLoading.value = true
  try {
    const res = await lifecycleApi.listOrders(lifecycleStatusFilter.value || undefined)
    lifecycleOrders.value = res.data?.items || []
    if (lifecycleStatusFilter.value === 'pending') {
      pendingLifecycleCount.value = lifecycleOrders.value.length
    } else {
      const pendingRes = await lifecycleApi.listOrders('pending')
      pendingLifecycleCount.value = (pendingRes.data?.items || []).length
    }
  } catch {
    ElMessage.error('加载生命周期单据失败')
  } finally {
    lifecycleLoading.value = false
  }
}

function onTabChange(name: string | number) {
  const nextTab = name === 'lifecycle' ? 'lifecycle' : 'list'
  if (nextTab === 'lifecycle') {
    loadWorkshops()
    loadLifecycleOrders()
    if (route.query.tab !== 'lifecycle') {
      router.replace({ path: '/equipment', query: { ...route.query, tab: 'lifecycle' } })
    }
  } else if (route.query.tab) {
    const q = { ...route.query }
    delete q.tab
    router.replace({ path: '/equipment', query: q })
  }
}

function openLifecycleDialog(row: Equipment) {
  lifecycleTarget.value = row
  lifecycleForm.order_type = row.lifecycle_phase === 'commissioning'
    ? 'acceptance'
    : row.lifecycle_phase === 'mothballed'
      ? 'unseal'
      : 'transfer'
  lifecycleForm.to_workshop_id = undefined
  lifecycleForm.reason = ''
  if (allWorkshops.value.length === 0) loadWorkshops()
  showLifecycleDialog.value = true
}

async function submitLifecycleOrder() {
  if (!lifecycleTarget.value) return
  if (lifecycleForm.order_type === 'transfer' && !lifecycleForm.to_workshop_id) {
    ElMessage.warning('请选择目标车间')
    return
  }
  lifecycleSubmitting.value = true
  try {
    await lifecycleApi.createOrder({
      equipment_id: lifecycleTarget.value.id,
      order_type: lifecycleForm.order_type,
      to_workshop_id: lifecycleForm.order_type === 'transfer' ? lifecycleForm.to_workshop_id : undefined,
      reason: lifecycleForm.reason || undefined,
    })
    ElMessage.success('生命周期申请已提交，等待审批')
    showLifecycleDialog.value = false
    loadLifecycleOrders()
  } catch (err: any) {
    ElMessage.error(err?.response?.data?.error || '提交申请失败')
  } finally {
    lifecycleSubmitting.value = false
  }
}

async function handleApproveLifecycle(id: number) {
  try {
    await lifecycleApi.approveOrder(id)
    ElMessage.success('已审批通过')
    loadLifecycleOrders()
    loadData()
  } catch (err: any) {
    ElMessage.error(err?.response?.data?.error || '审批失败')
  }
}

async function handleRejectLifecycle(id: number) {
  try {
    await lifecycleApi.rejectOrder(id)
    ElMessage.success('已驳回申请')
    loadLifecycleOrders()
  } catch (err: any) {
    ElMessage.error(err?.response?.data?.error || '驳回失败')
  }
}

onMounted(() => {
  loadData()
  loadEquipmentTypes()
  loadOrganization()
  loadWorkshops()
  loadLifecycleOrders()
})
</script>

<style scoped>
.equipment-list {
  padding: 20px;
}

.list-card {
  border-radius: 8px;
  border: 1px solid #ebeef5;
}

.card-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
}

.title-wrapper {
  display: flex;
  align-items: center;
  gap: 10px;
}

.title-icon {
  font-size: 20px;
  color: var(--el-color-primary);
}

.title-text {
  font-size: 18px;
  font-weight: 600;
  color: #303133;
}

.search-wrapper {
  background-color: #f8f9fb;
  padding: 24px 20px 0;
  border-radius: 8px;
  margin-bottom: 24px;
}

.full-width {
  width: 100%;
}

.search-buttons {
  display: flex;
  justify-content: center;
  gap: 12px;
  padding-bottom: 20px;
  margin-top: 10px;
}

.custom-table {
  width: 100%;
  margin-top: 8px;
  border-radius: 8px;
  overflow: hidden;
}

.equipment-name-link {
  color: var(--el-color-primary);
  cursor: pointer;
  font-weight: 500;
}

.equipment-name-link:hover {
  text-decoration: underline;
}

.operation-buttons {
  display: flex;
  justify-content: center;
  align-items: center;
  gap: 4px;
}

.operation-dropdown {
  margin: 0 4px;
}

.operation-buttons :deep(.el-button) {
  padding: 4px 8px;
  margin-left: 0 !important;
}

.qr-content {
  text-align: center;
  padding: 20px 0;
}

.qr-image-wrapper {
  margin: 0 auto;
  width: 200px;
  height: 200px;
  display: flex;
  justify-content: center;
  align-items: center;
}

.real-qr-image {
  width: 100%;
  height: 100%;
  object-fit: contain;
}

.qr-placeholder {
  display: flex;
  justify-content: center;
  align-items: center;
  height: 200px;
  background-color: #f5f7fa;
  border-radius: 8px;
  width: 200px;
}

.qr-code-text {
  margin-top: 20px;
  font-size: 18px;
  font-weight: bold;
  color: var(--el-color-primary);
  letter-spacing: 1px;
}

.qr-name {
  margin-top: 10px;
  font-size: 14px;
  color: #909399;
}
</style>
