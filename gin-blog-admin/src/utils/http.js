import axios from 'axios'
import { useAuthStore } from '@/store'

export const request = axios.create(
  {
    baseURL: import.meta.env.VITE_BASE_API,
    timeout: 12000,
  },
)

// access 过期/无效相关业务码（后端统一以 HTTP 200 + 业务码返回，兼容 HTTP 401）
const TOKEN_EXPIRED_CODES = [1201, 1202, 1203, 401]

// 单飞刷新 Promise：并发 401 共享同一次 refresh，只刷新一次
let refreshPromise = null

function isAuthEndpoint(url = '') {
  return ['/login', '/logout', '/auth/refresh'].some(p => url.includes(p))
}

function canSilentRefresh(config) {
  if (!config || config._retry || config.noNeedToken || isAuthEndpoint(config.url)) {
    return false
  }
  const authStore = useAuthStore()
  return Boolean(authStore.refreshToken)
}

function refreshAccessToken() {
  if (!refreshPromise) {
    const authStore = useAuthStore()
    const refreshUrl = `${request.defaults.baseURL}/auth/refresh`
    refreshPromise = axios.post(refreshUrl, { refresh_token: authStore.refreshToken }, { timeout: 12000 })
      .then((res) => {
        const body = res?.data
        if (body?.code === 0 && body.data?.token) {
          authStore.setToken(body.data.token)
          if (body.data.refresh_token) {
            authStore.setRefreshToken(body.data.refresh_token)
          }
          return body.data.token
        }
        return Promise.reject(body || new Error('refresh failed'))
      })
      .finally(() => {
        refreshPromise = null
      })
  }
  return refreshPromise
}

function handleAccessTokenExpired(config, rejectWith) {
  const authStore = useAuthStore()
  return refreshAccessToken()
    .then((newToken) => {
      return request({
        ...config,
        _retry: true,
        headers: {
          ...config.headers,
          Authorization: `Bearer ${newToken}`,
        },
      })
    })
    .catch(() => {
      // refresh 也失效才清理登录态并跳转登录页
      authStore.forceOffline()
      return Promise.reject(rejectWith)
    })
}

request.interceptors.request.use(
  // 请求成功拦截
  (config) => {
    if (config.noNeedToken) {
      return config
    }

    const { token } = useAuthStore()
    if (token) {
      config.headers.Authorization = `Bearer ${token}`
    }
    return config
  },
  // 请求失败拦截
  (error) => {
    return Promise.reject(error)
  },
)

request.interceptors.response.use(
  // 响应成功拦截
  (response) => {
    // 业务信息
    const responseData = response.data
    const { code, message, data } = responseData
    if (code !== 0) { // ! 与后端约定业务状态码
      const authStore = useAuthStore()
      // 1202-Token 过期等可静默刷新场景，先刷新再重放，不弹错误提示
      if (TOKEN_EXPIRED_CODES.includes(code) && canSilentRefresh(response.config)) {
        return handleAccessTokenExpired(response.config, responseData)
      }

      if (data && message !== data) {
        window.$message.error(`${message} ${data}`)
      }
      else {
        window.$message.error(message)
      }
      console.error(responseData) // 控制台输出错误信息

      if (code === 1207) { // 被强制下线
        authStore.forceOffline()
        return Promise.reject(responseData)
      }
      if (code === 1201 || code === 1202 || code === 1203) { // Token 失效且无法刷新
        authStore.forceOffline()
        return Promise.reject(responseData)
      }
      return Promise.reject(responseData)
    }
    return Promise.resolve(responseData)
  },
  // 响应失败拦截
  (error) => {
    // 主要使用业务状态码决定状态, 一般不根据 HTTP 状态码进行操作
    const responseData = error.response?.data
    const { message, data } = responseData || {}
    if (error.response?.status === 401 && canSilentRefresh(error.config)) {
      return handleAccessTokenExpired(error.config, error)
    }
    if (error.response?.status === 401) {
      useAuthStore().forceOffline()
    }
    if (error.response?.status === 500) {
      if (message && data) {
        window.$message.error(`${message} ${data}`)
      }
      else {
        window.$message.error('服务端异常')
      }
    }
    return Promise.reject(error)
  },
)
