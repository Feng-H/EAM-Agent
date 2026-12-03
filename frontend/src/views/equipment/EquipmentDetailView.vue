<template>
  <div class="equipment-detail">
    <el-page-header @back="() => $router.back()">
      <template #content>
        <span class="page-title">设备详情</span>
      </template>
    </el-page-header>

    <el-card v-loading="loading" style="margin-top: 16px">
      <el-descriptions v-if="equipment" :column="2" border>
        <el-descriptions-item label="设备编号">{{ equipment.code }}</el-descriptions-item>
        <el-descriptions-item label="设备名称">{{ equipment.name }}</el-descriptions-item>
        <el-descriptions-item label="设备类型">{{ equipment.type_name }}</el-descriptions-item>
        <el-descriptions-item label="所属工厂">{{ equipment.factory_name }}</el-descriptions-item>
        <el-descriptions-item label="所属车间">{{ equipment.workshop_name }}</el-descriptions-item>
        <el-descriptions-item label="运行状态">
          <el-tag :type="getStatusType(equipment.status)">
            {{ getStatusText(equipment.status) }}
          </el-tag>
        </el-descriptions-item>
        <el-descriptions-item label="生命周期阶段">
          <el-tag :type="lifecyclePhaseTag(equipment.lifecycle_phase)">
            {{ lifecyclePhaseText(equipment.lifecycle_phase) }}
          </el-tag>
        </el-descriptions-item>
        <el-descriptions-item label="二维码">{{ equipment.qr_code }}</el-descriptions-item>
        <el-descriptions-item label="采购日期">
          {{ equipment.purchase_date || '-' }}
        </el-descriptions-item>
        <el-descriptions-item label="专属维修工">
          {{ equipment.dedicated_maintenance_name || '-' }}
        </el-descriptions-item>
        <el-descriptions-item label="创建时间" :span="2">
          {{ formatDate(equipment.created_at) }}
        </el-descriptions-item>
        <el-descriptions-item label="技术参数" :span="2">
          {{ equipment.spec || '-' }}
        </el-descriptions-item>
      </el-descriptions>

      <el-divider />

      <div class="detail-actions">
        <el-button v-if="canEdit" type="primary" @click="handleEdit">
          <el-icon><Edit /></el-icon>
          编辑设备
        </el-button>
        <el-button @click="handleQRCode">
          <el-icon><Grid /></el-icon>
          查看二维码
        </el-button>
        <el-button @click="$router.push('/inspection/tasks')">
          <el-icon><CircleCheck /></el-icon>
          点检记录
        </el-button>
        <el-button @click="$router.push('/repair/orders')">
          <el-icon><Tools /></el-icon>
          维修记录
        </el-button>
        <el-button @click="$router.push('/equipment?tab=lifecycle')">
          生命周期管理
        </el-button>
        <el-button
          v-if="canEdit && equipment && equipment.status !== 'running' && equipment.lifecycle_phase !== 'scrapped'"
          type="success"
          plain
          @click="handleStatusAction('enable')"
        >
          启用设备
        </el-button>
        <el-button
          v-if="canEdit && equipment && equipment.status === 'running'"
          type="warning"
          plain
          @click="handleStatusAction('seal')"
        >
          封存设备
        </el-button>
        <el-button
          v-if="canEdit && equipment && equipment.status !== 'scrapped'"
          type="danger"
          plain
          @click="handleStatusAction('scrap')"
        >
          报废设备
        </el-button>
      </div>
    </el-card>

    <!-- QR Code Dialog -->
    <el-dialog v-model="showQRDialog" title="设备二维码" width="400px">
      <div class="qr-content" v-loading="loadingQR">
        <div class="qr-image-wrapper">
          <img v-if="currentQRCode" :src="currentQRCode" alt="QR Code" class="real-qr-image" />
          <div v-else class="qr-placeholder">
            <el-icon :size="150"><Grid /></el-icon>
          </div>
        </div>
        <p class="qr-code-text">{{ equipment?.code }}</p>
        <p class="qr-name">{{ equipment?.name }}</p>
      </div>
      <template #footer>
        <el-button @click="showQRDialog = false">关闭</el-button>
        <el-button type="primary" :disabled="!currentQRCode" @click="handleDownloadQR">下载二维码</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup lang="ts">
import { ref, computed, onMounted } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useAuthStore } from '@/stores/auth'
import { equipmentApi, lifecyclePhaseText, lifecyclePhaseTag, type Equipment } from '@/api/equipment'
import { ElMessage, ElMessageBox } from 'element-plus'

const route = useRoute()
const router = useRouter()
const authStore = useAuthStore()

const canEdit = computed(() => authStore.hasRole('admin', 'supervisor', 'engineer'))

const loading = ref(false)
const equipment = ref<Equipment | null>(null)
const showQRDialog = ref(false)
const currentQRCode = ref<string>('')
const loadingQR = ref(false)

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

function formatDate(dateStr: string) {
  return new Date(dateStr).toLocaleString('zh-CN')
}

async function loadData() {
  loading.value = true
  try {
    const id = Number(route.params.id)
    const response = await equipmentApi.getById(id)
    equipment.value = response.data
  } catch (error) {
    ElMessage.error('获取设备详情失败')
    router.back()
  } finally {
    loading.value = false
  }
}

function handleEdit() {
  router.push('/equipment')
}

async function handleStatusAction(action: 'enable' | 'seal' | 'scrap') {
  if (!equipment.value) return
  const labels = { enable: '启用', seal: '封存', scrap: '报废' }
  try {
    await ElMessageBox.confirm(`确定要${labels[action]}设备 "${equipment.value.name}" 吗？`, '提示', {
      confirmButtonText: '确定',
      cancelButtonText: '取消',
      type: action === 'scrap' ? 'error' : 'warning',
    })
    if (action === 'enable') await equipmentApi.enable(equipment.value.id)
    else if (action === 'seal') await equipmentApi.seal(equipment.value.id)
    else await equipmentApi.scrap(equipment.value.id)
    ElMessage.success(`${labels[action]}成功`)
    await loadData()
  } catch {
    // cancelled or handled by interceptor
  }
}

function handleQRCode() {
  showQRDialog.value = true
  fetchQRCode()
}

async function fetchQRCode() {
  if (!equipment.value) return
  loadingQR.value = true
  currentQRCode.value = ''
  try {
    const res = await equipmentApi.getQRCode(equipment.value.id)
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
  link.download = `QR_${equipment.value?.code}.png`
  document.body.appendChild(link)
  link.click()
  document.body.removeChild(link)
}

onMounted(() => {
  loadData()
})
</script>

<style scoped>
.equipment-detail {
  height: 100%;
}

.page-title {
  font-size: 18px;
  font-weight: bold;
}

.detail-actions {
  display: flex;
  gap: 12px;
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
  margin-top: 16px;
  font-size: 16px;
  font-weight: bold;
  color: #409eff;
}

.qr-name {
  margin-top: 8px;
  color: #606266;
}
</style>
