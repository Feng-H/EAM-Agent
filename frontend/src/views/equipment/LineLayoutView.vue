<template>
  <div class="line-layout">
    <el-card>
      <template #header>
        <div class="card-header">
          <div>
            <span class="title">产线布局看板</span>
            <span class="subtitle">按车间查看设备摆放位置与实时状态</span>
          </div>
          <div class="header-actions">
            <el-select v-model="factoryId" placeholder="请选择工厂" clearable style="width: 220px" @change="loadData">
              <el-option v-for="f in factories" :key="f.id" :label="f.name" :value="f.id" />
            </el-select>
            <el-button v-if="canEdit" @click="toggleEdit">
              {{ editMode ? '完成布局' : '编辑布局' }}
            </el-button>
            <el-button @click="loadData" :loading="loading">刷新</el-button>
          </div>
        </div>
      </template>

      <div class="stats">
        <div class="stat"><b>{{ counts.total }}</b><span>设备总数</span></div>
        <div class="stat running"><b>{{ counts.running }}</b><span>运行中</span></div>
        <div class="stat maintenance"><b>{{ counts.maintenance }}</b><span>维修中</span></div>
        <div class="stat stopped"><b>{{ counts.stopped }}</b><span>停机/封存</span></div>
        <div class="stat scrapped"><b>{{ counts.scrapped }}</b><span>已报废</span></div>
      </div>

      <div class="flow">
        <button
          v-for="(w, i) in workshops"
          :key="w.id"
          class="flow-step"
          :class="{ active: w.id === activeWorkshopId }"
          @click="activeWorkshopId = w.id"
        >
          <span class="flow-num">{{ i + 1 }}</span>{{ w.name }}
          <span class="flow-count">{{ (itemsByWorkshop[w.id] || []).length }}</span>
        </button>
      </div>

      <div v-if="editMode" class="edit-tip">
        拖动设备卡片即可调整摆放位置，松开后自动保存；状态来自设备台账，编辑需要工程师或管理员权限。
      </div>

      <div class="board-wrap">
        <div class="board" :style="boardStyle">
          <div
            v-for="node in visibleNodes"
            :key="node.id"
            class="node"
            :class="[statusClass(node.status), { dragging: dragging?.id === node.id }]"
            :style="{ left: node.x + 'px', top: node.y + 'px' }"
            @pointerdown="onPointerDown($event, node)"
            @pointermove="onPointerMove($event, node)"
            @pointerup="onPointerUp($event, node)"
            @click="onClick(node)"
          >
            <div class="node-head">
              <span class="dot"></span>
              <span class="node-code">{{ node.code }}</span>
            </div>
            <div class="node-name">{{ node.name }}</div>
            <div class="node-status">{{ statusText(node.status) }}</div>
          </div>
          <el-empty v-if="visibleNodes.length === 0" description="该车间暂无设备" />
        </div>
      </div>

      <div class="legend">
        <span><i class="dot running"></i>运行中</span>
        <span><i class="dot maintenance"></i>维修中</span>
        <span><i class="dot stopped"></i>停机/封存</span>
        <span><i class="dot scrapped"></i>已报废</span>
      </div>
    </el-card>

    <el-dialog v-model="detailVisible" title="设备信息" width="460px">
      <el-descriptions v-if="selected" :column="1" border>
        <el-descriptions-item label="设备编号">{{ selected.code }}</el-descriptions-item>
        <el-descriptions-item label="设备名称">{{ selected.name }}</el-descriptions-item>
        <el-descriptions-item label="设备类型">{{ selected.type_name || '-' }}</el-descriptions-item>
        <el-descriptions-item label="车间">{{ selected.workshop_name || '-' }}</el-descriptions-item>
        <el-descriptions-item label="状态">{{ statusText(selected.status) }}</el-descriptions-item>
        <el-descriptions-item label="责任维修工">{{ selected.dedicated_maintenance_name || '未分配' }}</el-descriptions-item>
        <el-descriptions-item label="二维码">{{ selected.qr_code }}</el-descriptions-item>
      </el-descriptions>
      <template #footer>
        <el-button @click="detailVisible = false">关闭</el-button>
        <el-button v-if="selected" type="primary" @click="goDetail">查看设备详情</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import { equipmentApi, orgApi, type Equipment, type Factory, type Workshop } from '@/api/equipment'
import { useAuthStore } from '@/stores/auth'

interface Node extends Equipment {
  x: number
  y: number
}

const router = useRouter()
const authStore = useAuthStore()
const canEdit = computed(() => authStore.hasRole('admin', 'engineer'))

const factories = ref<Factory[]>([])
const workshops = ref<Workshop[]>([])
const factoryId = ref<number | undefined>()
const activeWorkshopId = ref<number | undefined>()
const allEquipment = ref<Equipment[]>([])
const loading = ref(false)
const editMode = ref(false)
const detailVisible = ref(false)
const selected = ref<Node | null>(null)
const dragging = ref<{ id: number; startX: number; startY: number; origX: number; origY: number } | null>(null)

const statusText = (s: string) => ({
  running: '运行中', stopped: '停机/封存', maintenance: '维修中', scrapped: '已报废',
}[s] || s)
const statusClass = (s: string) => `s-${s}`

const itemsByWorkshop = computed(() => {
  const map: Record<number, Node[]> = {}
  for (const eq of allEquipment.value) {
    const list = (map[eq.workshop_id] ||= [])
    const i = list.length
    list.push({
      ...eq,
      x: eq.position_x || 40 + (i % 5) * 160,
      y: eq.position_y || 40 + Math.floor(i / 5) * 110,
    })
  }
  return map
})

const visibleNodes = computed(() => (activeWorkshopId.value ? itemsByWorkshop.value[activeWorkshopId.value] || [] : []))
const boardStyle = computed(() => {
  let w = 700, h = 320
  for (const n of visibleNodes.value) {
    w = Math.max(w, n.x + 190)
    h = Math.max(h, n.y + 130)
  }
  return { width: `${w}px`, height: `${h}px` }
})
const counts = computed(() => {
  const c = { total: allEquipment.value.length, running: 0, maintenance: 0, stopped: 0, scrapped: 0 }
  for (const e of allEquipment.value) {
    if (e.status === 'running') c.running++
    else if (e.status === 'maintenance') c.maintenance++
    else if (e.status === 'stopped') c.stopped++
    else if (e.status === 'scrapped') c.scrapped++
  }
  return c
})

async function loadData() {
  loading.value = true
  try {
    factories.value = (await orgApi.getFactories()).data
    if (!factoryId.value) {
      const mine = authStore.user?.factory_ids || []
      factoryId.value = mine.length === 1 ? mine[0] : factories.value[0]?.id
    }
    workshops.value = factoryId.value ? (await orgApi.getWorkshops(factoryId.value)).data : []
    if (!workshops.value.some(w => w.id === activeWorkshopId.value)) {
      activeWorkshopId.value = workshops.value[0]?.id
    }
    const res = await equipmentApi.getList({
      page: 1, page_size: 500,
      factory_id: factoryId.value,
    })
    allEquipment.value = res.data.items
  } catch (e: any) {
    ElMessage.error(e?.response?.data?.error || e?.message || '加载产线布局失败')
  } finally {
    loading.value = false
  }
}

function toggleEdit() {
  editMode.value = !editMode.value
  if (!editMode.value) dragging.value = null
}

function onPointerDown(e: PointerEvent, node: Node) {
  if (!editMode.value) return
  dragging.value = { id: node.id, startX: e.clientX, startY: e.clientY, origX: node.x, origY: node.y }
  ;(e.currentTarget as HTMLElement).setPointerCapture(e.pointerId)
}

function onPointerMove(e: PointerEvent, node: Node) {
  const d = dragging.value
  if (!d || d.id !== node.id) return
  node.x = Math.max(0, d.origX + e.clientX - d.startX)
  node.y = Math.max(0, d.origY + e.clientY - d.startY)
}

async function onPointerUp(_e: PointerEvent, node: Node) {
  const d = dragging.value
  dragging.value = null
  if (!d || d.id !== node.id) return
  if (node.x === d.origX && node.y === d.origY) return
  try {
    await equipmentApi.update(node.id, {
      code: node.code,
      name: node.name,
      type_id: node.type_id,
      workshop_id: node.workshop_id,
      spec: node.spec,
      purchase_date: node.purchase_date,
      status: node.status,
      dedicated_maintenance_id: node.dedicated_maintenance_id,
      position_x: node.x,
      position_y: node.y,
    })
    ElMessage.success('布局已保存')
  } catch (err: any) {
    ElMessage.error(err?.response?.data?.error || '保存布局失败')
    node.x = d.origX
    node.y = d.origY
  }
}

function onClick(node: Node) {
  if (editMode.value || dragging.value) return
  selected.value = node
  detailVisible.value = true
}

function goDetail() {
  detailVisible.value = false
  if (selected.value) router.push(`/equipment/detail/${selected.value.id}`)
}

onMounted(loadData)
</script>

<style scoped>
.card-header { display: flex; justify-content: space-between; align-items: center; gap: 1rem; flex-wrap: wrap; }
.title { font-size: 1.05rem; font-weight: 600; color: var(--el-text-color-primary); }
.subtitle { font-size: .8rem; color: var(--el-text-color-secondary); margin-left: .8rem; }
.header-actions { display: flex; gap: .6rem; align-items: center; flex-wrap: wrap; }
.stats { display: flex; gap: 1rem; flex-wrap: wrap; margin-bottom: 1rem; }
.stat { min-width: 120px; border: 1px solid var(--el-border-color-lighter); border-radius: 6px; padding: .6rem .9rem; }
.stat b { display: block; font-size: 1.5rem; line-height: 1.2; }
.stat span { font-size: .75rem; color: var(--el-text-color-secondary); }
.stat.running b { color: #18a058; } .stat.maintenance b { color: #e6a23c; }
.stat.stopped b { color: #909399; } .stat.scrapped b { color: #f56c6c; }
.flow { display: flex; gap: .4rem; overflow-x: auto; padding-bottom: .5rem; margin-bottom: .8rem; }
.flow-step { flex: 0 0 auto; border: 1px solid var(--el-border-color-lighter); background: var(--el-bg-color-page); border-radius: 4px; padding: .45rem .7rem; font-size: .8rem; cursor: pointer; color: var(--el-text-color-regular); }
.flow-step.active { border-color: #e8753a; color: #e8753a; background: rgba(232,117,58,.08); }
.flow-num { font-family: monospace; opacity: .6; margin-right: .35rem; }
.flow-count { margin-left: .5rem; opacity: .6; }
.edit-tip { background: rgba(232,117,58,.08); border-left: 2px solid #e8753a; padding: .5rem .8rem; font-size: .8rem; margin-bottom: .8rem; }
.board-wrap { overflow: auto; border: 1px dashed var(--el-border-color); border-radius: 6px; background: repeating-linear-gradient(0deg, transparent, transparent 29px, var(--el-border-color-lighter) 30px), repeating-linear-gradient(90deg, transparent, transparent 29px, var(--el-border-color-lighter) 30px); }
.board { position: relative; min-width: 100%; min-height: 320px; }
.node { position: absolute; width: 160px; min-height: 78px; border: 1px solid var(--el-border-color); border-radius: 6px; background: var(--el-bg-color); padding: .55rem .65rem; cursor: pointer; user-select: none; box-shadow: 0 2px 8px rgba(0,0,0,.06); }
.node:hover { box-shadow: 0 6px 18px rgba(0,0,0,.12); }
.node.dragging { opacity: .8; cursor: grabbing; }
.node-head { display: flex; align-items: center; gap: .35rem; }
.node-code { font-family: monospace; font-size: .75rem; opacity: .8; }
.node-name { font-size: .85rem; font-weight: 600; margin: .3rem 0 .15rem; }
.node-status { font-size: .72rem; color: var(--el-text-color-secondary); }
.dot { width: 9px; height: 9px; border-radius: 50%; background: #909399; display: inline-block; flex: 0 0 auto; }
.s-running { border-left: 3px solid #18a058; } .s-running .dot { background: #18a058; }
.s-maintenance { border-left: 3px solid #e6a23c; } .s-maintenance .dot { background: #e6a23c; }
.s-stopped { border-left: 3px solid #909399; } .s-stopped .dot { background: #909399; }
.s-scrapped { border-left: 3px solid #f56c6c; } .s-scrapped .dot { background: #f56c6c; }
.legend { display: flex; gap: 1rem; font-size: .75rem; color: var(--el-text-color-secondary); margin-top: .8rem; flex-wrap: wrap; }
.legend span { display: flex; align-items: center; gap: .3rem; }
</style>
