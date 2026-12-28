<script setup>
import { computed, onBeforeUnmount, ref } from 'vue'
import UModal from '@/components/ui/UModal.vue'
import api from '@/api'
import { useAppStore } from '@/store'

const appStore = useAppStore()

const forgetFlag = computed({
  get: () => appStore.forgetFlag,
  set: val => appStore.setForgetFlag(val),
})

const form = ref({
  email: '',
  code: '',
  password: '',
  confirmPassword: '',
})

const cooldown = ref(0)
let cooldownTimer = null

function startCooldown() {
  cooldown.value = 60
  cooldownTimer = setInterval(() => {
    cooldown.value--
    if (cooldown.value <= 0) {
      clearInterval(cooldownTimer)
      cooldownTimer = null
    }
  }, 1000)
}

onBeforeUnmount(() => {
  if (cooldownTimer) {
    clearInterval(cooldownTimer)
    cooldownTimer = null
  }
})

async function handleSendCode() {
  const email = form.value.email.trim()
  if (!email) {
    window.$message?.warning('请先输入邮箱')
    return
  }
  if (/\s/.test(form.value.email)) {
    window.$message?.warning('不可以有空格字符')
    return
  }
  const emailReg = /^([a-zA-Z0-9])(\w|\-)+@[a-zA-Z0-9]+\.([a-zA-Z]{2,4})$/
  if (!emailReg.test(email)) {
    window.$message?.warning('请输入正确的邮箱')
    return
  }

  try {
    await api.sendCode({ email })
    window.$message?.success('验证码已发送，请查收邮件')
    startCooldown()
  }
  catch {}
}

async function handleReset() {
  const { email, code, password, confirmPassword } = form.value

  for (const val of [email, code, password, confirmPassword]) {
    if (/\s/.test(val)) {
      window.$message?.warning('不可以有空格字符')
      return
    }
  }
  if (!email || !code || !password || !confirmPassword) {
    window.$message?.warning('请填写所有字段')
    return
  }
  if (password.length < 4 || password.length > 20) {
    window.$message?.warning('密码长度需为 4~20 位')
    return
  }
  if (password !== confirmPassword) {
    window.$message?.warning('两次密码必须相同')
    return
  }
  const emailReg = /^([a-zA-Z0-9])(\w|\-)+@[a-zA-Z0-9]+\.([a-zA-Z]{2,4})$/
  if (!emailReg.test(email)) {
    window.$message?.warning('请输入正确的邮箱')
    return
  }

  try {
    await api.resetPassword({
      email: email.toLowerCase(),
      code: code.trim(),
      password,
    })
    window.$message?.success('密码重置成功，请使用新密码登录')
    form.value = { email: '', code: '', password: '', confirmPassword: '' }
    forgetFlag.value = false
    appStore.setLoginFlag(true)
  }
  catch {}
}

function openLogin() {
  forgetFlag.value = false
  appStore.setLoginFlag(true)
}
</script>

<template>
  <UModal v-model="forgetFlag" :width="480">
    <div class="mx-2 my-1">
      <div class="mb-4 text-xl font-bold">
        找回密码
      </div>
      <div class="my-5 space-y-4">
        <!-- 邮箱 -->
        <div class="flex items-center">
          <span class="mr-4 inline-block w-20 shrink-0 text-right">邮箱</span>
          <input
            v-model="form.email"
            placeholder="请输入注册邮箱"
            class="block w-full border-0 rounded-md p-2 text-gray-900 shadow-sm outline-none ring-1 ring-gray-300 ring-inset placeholder:text-gray-400 focus:ring-2 focus:ring-emerald"
          >
        </div>
        <!-- 验证码 -->
        <div class="flex items-center">
          <span class="mr-4 inline-block w-20 shrink-0 text-right">验证码</span>
          <input
            v-model="form.code"
            placeholder="请输入验证码（5分钟内有效）"
            class="block w-full border-0 rounded-md p-2 text-gray-900 shadow-sm outline-none ring-1 ring-gray-300 ring-inset placeholder:text-gray-400 focus:ring-2 focus:ring-emerald"
          >
          <button
            :disabled="cooldown > 0"
            class="ml-2 shrink-0 rounded px-3 py-2 text-sm text-white transition-colors"
            :class="cooldown > 0 ? 'bg-gray-400 cursor-not-allowed' : 'bg-emerald hover:bg-emerald/80'"
            @click="handleSendCode"
          >
            {{ cooldown > 0 ? `${cooldown}s` : '发送验证码' }}
          </button>
        </div>
        <!-- 新密码 -->
        <div class="flex items-center">
          <span class="mr-4 inline-block w-20 shrink-0 text-right">新密码</span>
          <input
            v-model="form.password"
            type="password"
            placeholder="请输入新密码（4~20位）"
            class="block w-full border-0 rounded-md p-2 text-gray-900 shadow-sm outline-none ring-1 ring-gray-300 ring-inset placeholder:text-gray-400 focus:ring-2 focus:ring-emerald"
          >
        </div>
        <!-- 确认新密码 -->
        <div class="flex items-center">
          <span class="mr-4 inline-block w-20 shrink-0 text-right">确认密码</span>
          <input
            v-model="form.confirmPassword"
            type="password"
            placeholder="请再次输入新密码"
            class="block w-full border-0 rounded-md p-2 text-gray-900 shadow-sm outline-none ring-1 ring-gray-300 ring-inset placeholder:text-gray-400 focus:ring-2 focus:ring-emerald"
          >
        </div>
      </div>
      <div class="my-2 text-center">
        <button
          class="w-full rounded bg-blue py-2 text-white hover:bg-light-blue"
          @click="handleReset"
        >
          重置密码
        </button>
        <div class="mb-2 mt-6 text-left">
          想起来了？
          <button class="duration-300 hover:text-emerald" @click="openLogin">
            返回登录
          </button>
        </div>
      </div>
    </div>
  </UModal>
</template>
