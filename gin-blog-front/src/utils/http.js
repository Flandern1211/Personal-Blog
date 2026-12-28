import axios from 'axios'
import { useAppStore, useUserStore } from '@/store'

// 通用请求
export const baseRequest = axios.create(
  {
    baseURL: import.meta.env.VITE_API,
    timeout: 12000,
  },
)

baseRequest.interceptors.request.use(requestSuccess, requestFail)
baseRequest.interceptors.response.use(responseSuccess, responseFail)

// 前台请求
export const request = axios.create(
  {
    baseURL: `${import.meta.env.VITE_API}/front`,
    timeout: 12000,
  },
)

request.interceptors.request.use(requestSuccess, requestFail)
request.interceptors.response.use(responseSuccess, responseFail)

// access 过期/无效相关业务码（后端统一以 HTTP 200 + 业务码返回，兼容 HTTP 401）
const TOKEN_EXPIRED_CODES = [1201, 1202, 1203, 401]

// 单飞刷新 Promise：并发请求共享同一次 refresh，只刷新一次
let refreshPromise = null

function isAuthEndpoint(url = '') {
  return ['/login', '/logout', '/auth/refresh', '/register'].some(p => url.includes(p))
}

function canSilentRefresh(config) {
  if (!config || config._retry || config.noAuthRefresh || isAuthEndpoint(config.url)) {
    return false
  }
  const userStore = useUserStore()
  return Boolean(userStore.refreshToken)
}

function refreshAccessToken() {
  if (!refreshPromise) {
    const userStore = useUserStore()
    const refreshUrl = `${baseRequest.defaults.baseURL}/auth/refresh`
    refreshPromise = axios.post(refreshUrl, { refresh_token: userStore.refreshToken }, { timeout: 12000 })
      .then((res) => {
        const body = res?.data
        if (body?.code === 0 && body.data?.token) {
          userStore.setToken(body.data.token)
          if (body.data.refresh_token) {
            userStore.setRefreshToken(body.data.refresh_token)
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

function clearLoginAndPrompt() {
  const userStore = useUserStore()
  userStore.resetLoginState()
  const appStore = useAppStore()
  appStore.setLoginFlag(true)
}

function replayOriginal(config, token) {
  const instance = config.baseURL === request.defaults.baseURL ? request : baseRequest
  return instance({
    ...config,
    _retry: true,
    headers: {
      ...config.headers,
      Authorization: `Bearer ${token}`,
    },
  })
}

function handleAccessTokenExpired(config, rejectWith) {
  return refreshAccessToken()
    .then(newToken => replayOriginal(config, newToken))
    .catch(() => {
      clearLoginAndPrompt()
      return Promise.reject(rejectWith)
    })
}

/**
 * 请求成功拦截
 * @param {import('axios').InternalAxiosRequestConfig} config
 */
function requestSuccess(config) {
  if (config.needToken) {
    const { token } = useUserStore()
    if (!token) {
      return Promise.reject(new axios.AxiosError('当前没有登录，请先登录！', '401'))
    }
    config.headers.Authorization = config.headers.Authorization || `Bearer ${token}`
  }
  return config
}

/**
 * 请求失败拦截
 * @param {any} error
 */
function requestFail(error) {
  return Promise.reject(error)
}

/**
 * 响应成功拦截
 * @param {import('axios').AxiosResponse} response
 */
function responseSuccess(response) {
  const responseData = response.data
  const { code, message } = responseData
  if (code !== 0) { // 与后端约定业务状态码
    if (TOKEN_EXPIRED_CODES.includes(code) && code !== 1207 && canSilentRefresh(response.config)) {
      return handleAccessTokenExpired(response.config, responseData)
    }
    if (code === 1203 || code === 401) {
      // 移除 token
      const userStore = useUserStore()
      userStore.resetLoginState()
    }
    window.$message?.error(message)
    return Promise.reject(responseData)
  }
  return Promise.resolve(responseData)
}

/**
 * 响应失败拦截
 * @param {any} error
 */
function responseFail(error) {
  const status = error?.response?.status
  const bizCode = error?.response?.data?.code
  const message = error?.response?.data?.message || error?.message
  if ((status === 401 || bizCode === 401 || bizCode === 1202) && canSilentRefresh(error?.config || {})) {
    return handleAccessTokenExpired(error.config, error)
  }
  if (status === 401) {
    window.$message?.error(message)
    clearLoginAndPrompt()
  }
  return Promise.reject(error)
}
