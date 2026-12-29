<template>
  <button v-if="wallet && wallet.mode !== 'off'" class="credit-badge" :class="{ low }" @click="open()">
    <t-icon name="wallet" size="16px" /> {{ wallet.exempt ? '免计费' : points(available) + ' 积分' }}
  </button>
  <t-dialog v-model:visible="visible" header="我的积分" :footer="false" width="min(960px, 94vw)">
    <div v-if="visible && wallet" class="billing wallet">
      <div class="cards">
        <div>
          可用积分<strong>{{ points(available, true) }}</strong>
        </div>
        <div>
          预占中<strong>{{ points(wallet.frozen, true) }}</strong>
        </div>
        <div>
          计费状态<strong>{{ wallet.exempt ? '免计费' : names[wallet.mode] }}</strong>
        </div>
      </div>
      <p v-if="wallet.totals">
        累计获得 {{ points(wallet.totals[0].issued) }} · 累计消费 {{ points(wallet.totals[0].consumed) }}
      </p>
      <p v-if="wallet.mode === 'simulate'">当前为模拟计费，模型调用仅记录预计消耗，不扣除余额。</p>
      <p v-else-if="low" role="alert">可用积分较低，请及时联系管理员充值。</p>
      <details :open="low">
        <summary>联系充值</summary>
        <p>{{ wallet.contact || '请联系平台管理员办理积分充值。' }}</p>
        <a v-if="wallet.link" :href="wallet.link" target="_blank" rel="noopener noreferrer">查看充值方式</a>
      </details>
      <button v-if="task" @click="task = ''">返回全部流水</button>
      <History :key="task" :task="task" />
    </div>
  </t-dialog>
</template>
<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { get } from '@/utils/request'
import { useAuthStore } from '@/stores/auth'
import { names, points } from './format'
import History from './History.vue'
const auth = useAuthStore()
const wallet = ref<{
  balance: number
  frozen: number
  low: number
  mode: string
  exempt: boolean
  contact: string
  link?: string
  totals?: { issued: number; consumed: number }[]
}>()
const visible = ref(false),
  task = ref('')
const available = computed(() => (wallet.value ? wallet.value.balance - wallet.value.frozen : 0))
const low = computed(
  () =>
    !!wallet.value &&
    !wallet.value.exempt &&
    wallet.value.mode === 'live' &&
    available.value <= wallet.value.low,
)
async function refresh() {
  const uid = auth.currentUserId
  if (!uid || document.hidden) return
  try {
    const data = await get('/api/v1/credits', { params: { detail: visible.value ? 1 : 0 } })
    if (uid === auth.currentUserId) wallet.value = data
  } catch {
    wallet.value = undefined
  }
}
function open(id = '') {
  task.value = id
  visible.value = true
  refresh()
}
function details(event: Event) {
  open((event as CustomEvent).detail)
}
let timer: ReturnType<typeof setInterval>
watch(
  () => auth.currentUserId,
  () => {
    wallet.value = undefined
    visible.value = false
    refresh()
  },
  { immediate: true },
)
onMounted(() => {
  timer = setInterval(refresh, 60000)
  window.addEventListener('credits-updated', refresh)
  window.addEventListener('credit-details', details)
  document.addEventListener('visibilitychange', refresh)
})
onUnmounted(() => {
  clearInterval(timer)
  window.removeEventListener('credits-updated', refresh)
  window.removeEventListener('credit-details', details)
  document.removeEventListener('visibilitychange', refresh)
})
</script>
<style scoped src="./panel.css"></style>
<style scoped>
.credit-badge {
  background: transparent;
  display: inline-flex;
  align-items: center;
  gap: 5px;
  cursor: pointer;
  border: 0;
  color: var(--td-brand-color);
  font-size: 13px;
  white-space: nowrap;
  padding: 5px;
}
.credit-badge.low {
  color: var(--td-warning-color);
}
@media (max-width: 760px) {
  .credit-badge {
    font-size: 11px;
    max-width: 90px;
    overflow: hidden;
  }
}
</style>
