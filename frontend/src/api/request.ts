import axios from 'axios'
import { ElMessage } from 'element-plus'
import { showFailToast } from 'vant'
import { useAuthStore } from '@/stores/auth'
import router from '@/router'

const request = axios.create({
  baseURL: import.meta.env.VITE_API_BASE_URL || '/api/v1',
  timeout: 30000,
})

// One notification seam for both UIs: the transport reports "something the
// user should see", the active UI kit decides how it looks. Without this, H5
// screens showed an Element Plus toast (PC styling, wrong breakpoint) on top
// of their own Vant toast — two toasts per failure.
//
// Route path is the truth: /h5/* is the mobile UI, by construction. Window
// width is wrong here (a narrow desktop window is still the PC UI).
const notifyUser = (message: string) => {
  if (router.currentRoute.value.path.startsWith('/h5')) {
    showFailToast(message)
  } else {
    ElMessage.error(message)
  }
}

// Request interceptor
request.interceptors.request.use(
  (config) => {
    const authStore = useAuthStore()
    if (authStore.token) {
      config.headers.Authorization = `Bearer ${authStore.token}`
    }
    return config
  },
  (error) => {
    return Promise.reject(error)
  }
)

// Response interceptor
request.interceptors.response.use(
  (response) => {
    return response
  },
  (error) => {
    const authStore = useAuthStore()

    if (error.response) {
      switch (error.response.status) {
        case 401:
          notifyUser('未授权，请重新登录')
          authStore.logout()
          break
        case 403:
          notifyUser('没有权限访问该资源')
          break
        case 404:
          notifyUser('请求的资源不存在')
          break
        case 500: {
          const errorData = error.response.data
          const errorMsg = (typeof errorData?.error === 'object' ? errorData.error.message : errorData?.error) || 
                          errorData?.message || '服务器错误，请稍后重试'
          notifyUser(errorMsg)
          break
        }
        default: {
          const errorData = error.response.data
          const errorMsg = (typeof errorData?.error === 'object' ? errorData.error.message : errorData?.error) || 
                          errorData?.message || '请求失败'
          notifyUser(errorMsg)
        }
      }
    } else {
      notifyUser('网络错误，请检查网络连接')
    }

    return Promise.reject(error)
  }
)

export default request
