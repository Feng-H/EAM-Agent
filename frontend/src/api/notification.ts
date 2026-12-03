import request from './request'

export interface NotificationItem {
  id: number
  user_id: number
  title: string
  content: string
  type: string
  target_type: string
  target_id: number
  link: string
  is_read: boolean
  created_at: string
}

export function resolveNotificationLink(link: string, mobile: boolean): string {
  if (!link) return mobile ? '/h5' : '/dashboard'
  if (mobile) {
    if (link.startsWith('/h5')) return link
    if (link.startsWith('/repair/orders')) return '/h5/repair/execute'
    if (link.startsWith('/spareparts')) return '/h5/spareparts'
    if (link.startsWith('/equipment')) return '/h5/equipment'
    if (link.startsWith('/inspection')) return '/h5/tasks'
    if (link.startsWith('/agent')) return '/h5'
    return '/h5'
  }
  if (link === '/agent') return '/agent/assistant'
  return link
}

export const notificationApi = {
  list: (unreadOnly = false) =>
    request.get<{ items: NotificationItem[] }>('/notifications', { params: { unread_only: unreadOnly } }),
  unreadCount: () =>
    request.get<{ unread_count: number }>('/notifications/unread-count'),
  markRead: (id: number) =>
    request.put(`/notifications/${id}/read`),
  markAllRead: () =>
    request.put('/notifications/read-all')
}
