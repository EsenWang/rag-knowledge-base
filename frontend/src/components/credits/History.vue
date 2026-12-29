<template>
  <div class="billing">
    <div class="bar">
      <div class="segments" role="group" aria-label="账单视图">
        <button v-if="!task" :aria-pressed="view === 'tasks'" @click="switchView('tasks')">任务账单</button>
        <button v-if="!task" :aria-pressed="view === 'ledger'" @click="switchView('ledger')">积分流水</button>
        <button :aria-pressed="calls" @click="switchView('calls')">
          {{ activeTask ? '查看全部调用' : '模型调用' }}
        </button>
      </div>
      <select v-if="view === 'ledger'" v-model="kind" aria-label="流水类型">
        <option value="">全部类型</option>
        <option
          v-for="k in ['recharge', 'gift', 'usage', 'deduct', 'refund', 'exempt', 'metered']"
          :key="k"
          :value="k"
        >
          {{ names[k] }}
        </option>
      </select>
      <button @click="load">刷新</button>
      <button v-if="admin && items.length" @click="download">导出本页</button>
    </div>
    <p v-if="error" role="alert">{{ error }}</p>
    <div class="scroll">
      <table>
        <thead>
          <tr>
            <th v-for="col in columns" :key="col" :class="columnStyle(col)">{{ col }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="(row, i) in rows" :key="i">
            <td v-for="(cell, j) in row" :key="j" :class="columnStyle(columns[j])">
              <button
                v-if="view === 'tasks' && j === row.length - 1"
                :title="String(cell)"
                @click="switchView('calls', items[i].task)"
              >
                查看明细</button
              ><span v-else-if="columns[j] === '状态'" class="status">{{ cell }}</span>
              <template v-else>{{ cell }}</template>
            </td>
          </tr>
        </tbody>
      </table>
      <p class="empty" v-if="!items.length">{{ loading ? '正在加载…' : '暂无记录' }}</p>
    </div>
    <div class="bar pagination">
      <button :disabled="page === 1 || loading" @click="page--">上一页</button> 第 {{ page }} 页<button
        :disabled="!more || loading"
        @click="page++"
      >
        下一页
      </button>
    </div>
  </div>
</template>
<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { get } from '@/utils/request'
import { names, points } from './format'
const props = defineProps<{ admin?: boolean; user?: string; task?: string; days?: number }>()
const view = ref(props.task ? 'calls' : 'tasks')
const activeTask = ref('')
const calls = computed(() => view.value === 'calls')
function switchView(mode: string, id = '') {
  view.value = mode
  activeTask.value = id
}
const page = ref(1),
  more = ref(false),
  loading = ref(false),
  error = ref(''),
  kind = ref('')
const items = ref<Record<string, any>[]>([])
function columnStyle(column: string) {
  if (['用户 ID', '任务编号', '操作人', '流水号', '备注', '模型'].includes(column)) return 'wrap'
  if (!['时间', '类型', '状态', '用途', '任务明细'].includes(column)) return 'numeric'
}
const columns = computed(() => [
  '时间',
  ...(props.admin ? ['用户 ID'] : []),
  ...(view.value === 'tasks'
    ? ['调用次数', 'Token', '模拟积分', '实际扣费', '状态', '任务明细']
    : calls.value
      ? ['模型', '用途', '输入', '其中缓存', '输出', '计价积分', '实扣', '状态', '任务编号', '规则版本']
      : ['类型', '变动', '余额', '备注', ...(props.admin ? ['实收金额（元）', '操作人'] : []), '流水号']),
])
const rows = computed(() =>
  items.value.map((r) => [
    new Date(r.created_at).toLocaleString(),
    ...(props.admin ? [r.user_id] : []),
    ...(view.value === 'tasks'
      ? [
          r.calls,
          r.tokens,
          points(r.simulated, true),
          points(r.charged, true),
          r.pending ? '进行中' : r.unresolved ? '待核对' : r.failed ? '含失败调用' : '已完成',
          r.task,
        ]
      : calls.value
        ? [
            r.model,
            names[r.kind],
            r.input,
            r.cached,
            r.output,
            points(r.cost, true),
            points(r.charged, true),
            names[r.status],
            r.task,
            r.version,
          ]
        : [
            names[r.kind],
            points(r.amount, true),
            points(r.balance, true),
            r.remark,
            ...(props.admin ? [(r.cents / 100).toFixed(2), r.operator_id] : []),
            r.id,
          ]),
  ]),
)
let seq = 0
async function load() {
  const id = ++seq
  loading.value = true
  error.value = ''
  items.value = []
  try {
    const url = props.admin ? '/api/v1/system/admin/credits/history' : '/api/v1/credits/history'
    const res = await get(url, {
      params: {
        user: props.user,
        page: page.value,
        view: view.value,
        kind: view.value === 'ledger' ? kind.value : '',
        task: props.task || activeTask.value,
        days: props.days,
      },
    })
    if (id === seq) {
      items.value = res.items
      more.value = res.more
    }
  } catch {
    if (id === seq) error.value = '查询失败，请重试'
  } finally {
    if (id === seq) loading.value = false
  }
}
function download() {
  const cell = (v: unknown) =>
    '"' +
    String(v ?? '')
      .replace(/^[\s]*[=+@-]/, (s) => "'" + s)
      .replaceAll('"', '""') +
    '"'
  const csv = [columns.value, ...rows.value].map((row) => row.map(cell).join(',')).join('\r\n')
  const link = document.createElement('a')
  link.href = URL.createObjectURL(new Blob(['\uFEFF' + csv], { type: 'text/csv;charset=utf-8' }))
  link.download = 'credit-history.csv'
  link.click()
  URL.revokeObjectURL(link.href)
}
watch([view, activeTask, kind, () => props.user, () => props.days, () => props.task], () => {
  page.value = 1
})
watch([page, view, activeTask, kind, () => props.user, () => props.days, () => props.task], load, {
  immediate: true,
})
</script>
<style scoped src="./panel.css"></style>
