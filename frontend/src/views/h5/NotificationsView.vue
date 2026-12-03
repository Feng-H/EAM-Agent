<template>
  <div class="h5-notifications-view">
    <mobile-header
      title="消息中心"
      :right-text="unreadCount > 0 ? '全部已读' : ''"
      @click-right="handleMarkAllRead"
    />

    <div class="notif-body">
      <van-tabs v-model:active="activeTab" sticky offset-top="46" @change="loadNotifications">
        <van-tab title="全部消息" name="all" />
        <van-tab :title="`未读 (${unreadCount})`" name="unread" />
      </van-tabs>

      <van-pull-refresh v-model="refreshing" @refresh="onRefresh">
        <div class="notif-list">
          <van-empty v-if="!loading && items.length === 0" description="暂无消息通知" />
          <div
            v-for="item in items"
            :key="item.id"
            class="notif-card"
            :class="{ unread: !item.is_read }"
            @click="handleOpen(item)"
          >
            <div class="notif-top">
              <div class="notif-title-row">
                <span v-if="!item.is_read" class="unread-dot" />
                <span class="notif-title">{{ item.title }}</span>
              </div>
              <van-tag :type="typeTag(item.type)" plain size="medium">
                {{ typeLabel(item.type) }}
              </van-tag>
            </div>
            <div class="notif-content">{{ item.content }}</div>
            <div class="notif-time">{{ formatTime(item.created_at) }}</div>
          </div>
        </div>
      </van-pull-refresh>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref, computed, onMounted, onActivated } from 'vue'
import { useRouter } from 'vue-router'
import { showToast } from 'vant'
import MobileHeader from '@/components/mobile/MobileHeader.vue'
import { notificationApi, resolveNotificationLink, type NotificationItem } from '@/api/notification'

const router = useRouter()
const activeTab = ref<'all' | 'unread'>('all')
const items = ref<NotificationItem[]>([])
const loading = ref(false)
const refreshing = ref(false)

const unreadCount = computed(() => items.value.filter(i => !i.is_read).length)

function typeLabel(t: string): string {
  const map: Record<string, string> = {
    repair_request: '新报修',
    repair_assigned: '已派单',
    sla_timeout: 'SLA 超时',
    ng_inspection: '点检异常',
    low_stock: '低库存',
    agent_proposal: 'AI 提案',
  }
  return map[t] || '通知'
}

function typeTag(t: string): 'primary' | 'success' | 'warning' | 'danger' | 'default' {
  if (t === 'sla_timeout' || t === 'ng_inspection') return 'danger'
  if (t === 'low_stock' || t === 'repair_request') return 'warning'
  if (t === 'repair_assigned' || t === 'agent_proposal') return 'primary'
  return 'default'
}

function formatTime(s: string): string {
  return s ? new Date(s).toLocaleString('zh-CN') : ''
}

async function loadNotifications() {
  loading.value = true
  try {
    const res = await notificationApi.list(activeTab.value === 'unread')
    items.value = res.data?.items || []
  } catch {
    showToast('加载消息失败')
  } finally {
    loading.value = false
  }
}

async function onRefresh() {
  await loadNotifications()
  refreshing.value = false
}

async function handleOpen(item: NotificationItem) {
  if (!item.is_read) {
    try {
      await notificationApi.markRead(item.id)
      item.is_read = true
    } catch {}
  }
  if (item.link) {
    router.push(resolveNotificationLink(item.link, true))
  }
}

async function handleMarkAllRead() {
  if (unreadCount.value === 0) return
  try {
    await notificationApi.markAllRead()
    items.value.forEach(i => { i.is_read = true })
    if (activeTab.value === 'unread') {
      items.value = []
    }
    showToast('已全部标为已读')
  } catch {
    showToast('操作失败')
  }
}

onMounted(loadNotifications)
onActivated(loadNotifications)
</script>

<style scoped>
.h5-notifications-view {
  min-height: 100vh;
  background: var(--color-bg-primary);
  padding-top: 46px;
  padding-bottom: 80px;
}

.notif-list {
  padding: 12px;
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.notif-card {
  background: var(--color-bg-card);
  border: 1px solid var(--color-border);
  border-radius: var(--radius-very, 10px);
  padding: 12px 14px;
}

.notif-card.unread {
  border-color: var(--color-terracotta, #e8753a);
  background: rgba(232, 117, 58, 0.04);
}

.notif-top {
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 8px;
}

.notif-title-row {
  display: flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
}

.unread-dot {
  width: 8px;
  height: 8px;
  border-radius: 50%;
  background: #e8753a;
  flex-shrink: 0;
}

.notif-title {
  font-size: 15px;
  font-weight: 600;
  color: var(--color-text-primary);
}

.notif-content {
  margin-top: 6px;
  font-size: 13px;
  color: var(--color-text-secondary);
  line-height: 1.5;
}

.notif-time {
  margin-top: 8px;
  font-size: 11px;
  color: var(--color-text-tertiary);
}
</style>
