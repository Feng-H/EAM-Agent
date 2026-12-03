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
