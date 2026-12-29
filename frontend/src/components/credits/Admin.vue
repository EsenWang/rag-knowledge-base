<template>
  <div class="billing">
    <div class="bar toolbar">
      <div class="segments" role="group" aria-label="积分管理">
        <button v-for="s in tabs" :key="s" :aria-pressed="tab === s" @click="tab = s">{{ s }}</button>
      </div>
      <button :disabled="busy" @click="load">刷新</button>
    </div>
    <p v-if="error" role="alert">{{ error }}</p>
    <template v-if="data">
      <template v-if="tab === '概览'">
        <div class="bar toolbar">
          <span class="status">{{ names[data.config.mode] }}{{ data.config.mode === 'simulate' ? '计费' : '' }}</span>
          <select v-model.number="days" aria-label="统计周期" @change="load">
            <option v-for="d in [1, 7, 30, 90]" :key="d" :value="d">近 {{ d }} 天</option>
          </select>
        </div>
        <div class="cards">
          <div>
            全部用户余额<strong>{{ points(total(data.users, 'balance')) }}</strong>
          </div>
          <div>
            期间实际扣除<strong>{{ points(total(data.trend, 'charged')) }}</strong>
          </div>
          <div>
            模拟消耗<strong>{{ points(total(data.trend, 'simulated')) }}</strong>
          </div>
          <div>
            调用 Token<strong>{{ total(data.trend, 'tokens').toLocaleString() }}</strong>
          </div>
        </div>
        <p>
          累计发放 {{ points(data.totals[0].issued) }} 分 · 累计实扣 {{ points(data.totals[0].consumed) }} 分
          · 记录实收 ¥{{ (data.totals[0].cents / 100).toFixed(2) }}
        </p>
        <h4>模型消耗</h4>
        <div class="scroll">
          <table class="metrics">
            <thead>
              <tr>
                <th>模型</th>
                <th>用途</th>
                <th>状态</th>
                <th>调用</th>
                <th>Token</th>
                <th>计价积分</th>
                <th>实扣</th>
              </tr>
            </thead>
            <tbody>
              <tr v-if="!data.stats.length">
                <td colspan="7" class="empty">本周期暂无模型消耗</td>
              </tr>
              <tr v-for="(r, i) in data.stats" :key="i">
                <td>{{ r.model }}</td>
                <td>{{ names[r.kind] }}</td>
                <td>
                  <span class="status">{{ names[r.status] }}</span>
                </td>
                <td>{{ r.calls }}</td>
                <td>{{ r.tokens }}</td>
                <td>{{ points(r.cost, true) }}</td>
                <td>{{ points(r.charged, true) }}</td>
              </tr>
            </tbody>
          </table>
        </div>
        <template v-if="data.kb.length">
          <h4>知识库处理消耗 · 前 20 项</h4>
          <div class="scroll">
            <table class="metrics">
              <thead>
                <tr>
                  <th>知识库 ID</th>
                  <th>调用次数</th>
                  <th>模拟</th>
                  <th>实扣</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="r in data.kb" :key="r.knowledge_base_id">
                  <td>{{ r.knowledge_base_id }}</td>
                  <td>{{ r.calls }}</td>
                  <td>{{ points(r.simulated) }}</td>
                  <td>{{ points(r.charged) }}</td>
                </tr>
              </tbody>
            </table>
          </div>
        </template>
        <h4>每日用量</h4>
        <div class="scroll">
          <table class="metrics">
            <thead>
              <tr>
                <th>日期</th>
                <th>用户</th>
                <th>Token</th>
                <th>模拟</th>
                <th>实扣</th>
              </tr>
            </thead>
            <tbody>
              <tr v-if="!data.trend.length">
                <td colspan="5" class="empty">本周期暂无模型调用记录</td>
              </tr>
              <tr v-for="r in data.trend" :key="r.day">
                <td>{{ r.day }}</td>
                <td>{{ r.users }}</td>
                <td>{{ r.tokens }}</td>
                <td>{{ points(r.simulated) }}</td>
                <td>{{ points(r.charged) }}</td>
              </tr>
            </tbody>
          </table>
        </div>
      </template>
      <template v-if="tab === '用户积分'">
        <div class="bar">
          <input class="search" aria-label="搜索用户" v-model.trim="search" placeholder="用户名、邮箱或 ID" />
          <select aria-label="用户排序" v-model="sort">
            <option value="balance">余额排序</option>
            <option value="consumed">累计消费排序</option>
          </select>
          <button class="chosen" :disabled="!selected.length" @click="begin(selected)">
            批量调整（{{ selected.length }}）
          </button>
          <button @click="selected = []">清空选择</button>
        </div>
        <div class="scroll">
          <table>
            <thead>
              <tr>
                <th>
                  <input
                    type="checkbox"
                    aria-label="选择搜索结果"
                    :checked="!!filtered.length && filtered.every((u) => selected.includes(u.user_id))"
                    @change="toggle"
                  />
                </th>
                <th>用户</th>
                <th>可用 / 预占</th>
                <th>累计充值</th>
                <th>累计消费</th>
                <th>操作</th>
              </tr>
            </thead>
            <tbody>
              <tr v-if="!filtered.length">
                <td colspan="6" class="empty">未找到用户</td>
              </tr>
              <tr v-for="u in filtered" :key="u.user_id">
                <td>
                  <input v-model="selected" type="checkbox" :value="u.user_id" :aria-label="u.username" />
                </td>
                <td>
                  {{ u.username }} {{ u.exempt ? '· 免计费' : '' }}<br /><small>{{ u.email }}</small>
                </td>
                <td>{{ points(u.balance - u.frozen, true) }} / {{ points(u.frozen) }}</td>
                <td>{{ points(u.recharged) }}</td>
                <td>{{ points(u.consumed) }}</td>
                <td class="actions">
                  <button @click="begin([u.user_id])">充值 / 调整</button>
                  <button @click="showHistory(u.user_id)">明细</button>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
        <t-dialog v-model:visible="editing" header="调整用户积分" width="min(480px, 94vw)" :footer="false">
          <form class="billing adjustment" @submit.prevent="submit">
            <p>{{ targets.map((id) => data?.users.find((u) => u.user_id === id)?.username).join('、') }}</p>
            <label
              >操作类型<select v-model="kind">
                <option
                  v-for="k in ['recharge', 'gift', 'refund', 'deduct', 'exempt', 'metered']"
                  :key="k"
                  :value="k"
                >
                  {{ names[k] }}
                </option>
              </select></label
            >
            <label v-if="monetary"
              >每人积分<input
                v-model.number="amount"
                type="number"
                step="0.000001"
                min="0.000001"
                max="1000000"
                required
            /></label>
            <label v-if="kind === 'recharge'"
              >每人实收（元）<input v-model.number="cash" type="number" min="0" step="0.01" required
            /></label>
            <label
              >操作备注<input
                v-model.trim="remark"
                required
                maxlength="150"
                placeholder="填写原因或收款凭据编号"
            /></label>
            <p>
              共 {{ targets.length }} 人，{{ names[kind] }}
              {{ monetary ? points(amount * scale * targets.length, true) + ' 积分' : '' }}
            </p>
            <button class="chosen" :disabled="busy">确认{{ names[kind] }}</button>
          </form>
        </t-dialog>
      </template>
      <template v-if="tab === '积分流水'">
        <select v-model="filterUser" aria-label="选择用户">
          <option value="">全部用户</option>
          <option v-for="u in data.users" :key="u.user_id" :value="u.user_id">{{ u.username }}</option>
        </select>
        <History :user="filterUser" admin />
      </template>
      <form v-if="tab === '模型倍率' || tab === '计费设置'" @submit.prevent="save">
        <div v-if="tab === '计费设置'" class="settings">
          <label
            ><span>运行模式<small>模拟计费只记录消耗，正式计费会扣除用户积分。</small></span
            ><select v-model="draft.mode">
              <option value="off">关闭</option>
              <option value="simulate">模拟计费</option>
              <option value="live">正式计费</option>
            </select></label
          >
          <label
            ><span>每积分基础 Token<small>模型倍率为 1 时，每积分对应的 Token 数。</small></span
            ><input v-model.number="draft.unit" type="number" min="1" max="1000000" required
          /></label>
          <label
            ><span>首次开户赠送<small>新开通钱包时自动发放的积分。</small></span
            ><input v-model.number="draft.gift" type="number" min="0" step="0.01" required
          /></label>
          <label
            ><span>单任务消费上限<small>单个任务可使用的积分额度。</small></span
            ><input v-model.number="draft.limit" type="number" min="0.01" step="0.01" required
          /></label>
          <label
            ><span>低余额提醒<small>可用积分降至该值时提醒用户充值。</small></span
            ><input v-model.number="draft.low" type="number" min="0" step="0.01" required
          /></label>
          <label><span>超级管理员免计费</span><input v-model="draft.admin_free" type="checkbox" /></label>
          <label
            ><span>充值或二维码链接<small>用户可在「我的积分」中打开此链接。</small></span
            ><input v-model.trim="draft.link" type="url" placeholder="仅 HTTPS"
          /></label>
          <label
            ><span>充值说明<small>向用户展示联系方式和充值流程。</small></span
            ><textarea
              v-model="draft.contact"
              rows="3"
              maxlength="500"
              placeholder="联系渠道、充值比例和操作说明"
            />
          </label>
        </div>
        <template v-else>
          <p>
            每 {{ draft.unit }} Token 的积分数。倍率为 0 表示免费，未配置的模型在正式模式下暂停计费用户调用。
          </p>
          <div class="scroll">
            <table class="metrics rates">
              <thead>
                <tr>
                  <th>模型 / 用途</th>
                  <th>未命中输入</th>
                  <th>输出</th>
                  <th>缓存命中</th>
                  <th>试算积分</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="(r, i) in draft.rates" :key="i">
                  <td>
                    {{ r.model }}<small>{{ names[r.kind] }}</small>
                  </td>
                  <td v-for="key in keys" :key="key">
                    <input
                      v-if="key === 'input' || isChat(r)"
                      v-model.number="r[key]"
                      type="number"
                      min="0"
                      max="1000"
                      step="0.001"
                      required
                      :aria-label="r.model + key"
                    /><span v-else>—</span>
                  </td>
                  <td>
                    {{
                      points(
                        ((r.input * input + (isChat(r) ? r.output * output + r.cache * cached : 0)) * scale) /
                          draft.unit,
                        true,
                      )
                    }}
                  </td>
                </tr>
              </tbody>
            </table>
          </div>
          <h4>积分试算</h4>
          <div class="estimate">
            <label>未命中输入 Token<input v-model.number="input" type="number" min="0" /></label>
            <label>输出 Token<input v-model.number="output" type="number" min="0" /></label>
            <label>缓存命中 Token<input v-model.number="cached" type="number" min="0" /></label>
          </div>
          <div v-for="m in pending" :key="m.kind + m.model" class="bar">
            {{ m.model }} · {{ names[m.kind] }}
            <button type="button" @click="draft.rates.push({ ...m, input: 0, output: 0, cache: 0 })">
              添加计价规则
            </button>
          </div>
        </template>
        <div class="bar publish">
          <p>当前版本 v{{ data.version }} · 保存会同时发布倍率与计费设置。已开始的任务保留原版本。</p>
          <button class="chosen" :disabled="busy">保存并发布</button>
        </div>
      </form>
    </template>
  </div>
</template>
<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { MessagePlugin } from 'tdesign-vue-next'
import { get, post } from '@/utils/request'
import { names, points, scale, notifyWallet } from './format'
import History from './History.vue'
type Model = { model: string; kind: string }
type Rate = Model & { input: number; output: number; cache: number }
type Config = {
  unit: number
  gift: number
  low: number
  limit: number
  rates: Rate[]
  admin_free: boolean
  mode: string
  contact: string
  link?: string
}
type User = {
  user_id: string
  username: string
  email: string
  balance: number
  frozen: number
  consumed: number
  recharged: number
  exempt: boolean
}
type Overview = {
  kb: Record<string, any>[]
  totals: { issued: number; consumed: number; cents: number }[]
  users: User[]
  stats: Record<string, any>[]
  trend: Record<string, any>[]
  models: Model[]
  config: Config
  version: number
}
const tabs = ['概览', '用户积分', '积分流水', '模型倍率', '计费设置']
const tab = ref(tabs[0]),
  error = ref(''),
  busy = ref(false),
  days = ref(30)
const data = ref<Overview>(),
  draft = ref<Config>({} as Config)
const selected = ref<string[]>([]),
  targets = ref<string[]>([]),
  search = ref(''),
  filterUser = ref('')
const sort = ref<'balance' | 'consumed'>('balance')
const editing = ref(false),
  kind = ref('recharge'),
  amount = ref(100),
  cash = ref(0),
  remark = ref(''),
  requestId = ref('')
const monetary = computed(() => !['exempt', 'metered'].includes(kind.value))
const keys = ['input', 'output', 'cache'] as const
const input = ref(10000),
  output = ref(1000),
  cached = ref(0)
const isChat = (r: Rate) => ['vision', 'chat'].includes(r.kind)
const total = (rows: Record<string, any>[], key: string) => rows.reduce((v, r) => v + Number(r[key] || 0), 0)
const filtered = computed(() =>
  (data.value?.users || [])
    .filter((u) =>
      [u.username, u.email, u.user_id].join(' ').toLowerCase().includes(search.value.toLowerCase()),
    )
    .sort((a, b) => b[sort.value] - a[sort.value]),
)
const pending = computed(
  () =>
    data.value?.models.filter(
      (m) =>
        !draft.value.rates.some((r) => r.kind === m.kind && r.model.toLowerCase() === m.model.toLowerCase()),
    ) || [],
)
const base = '/api/v1/system/admin/credits'
function convert(c: Config, out = false): Config {
  const units = (v: number, f: number) => (out ? Math.round(v * f) : v / f)
  return {
    ...c,
    gift: units(c.gift, scale),
    limit: units(c.limit, scale),
    low: units(c.low, scale),
    rates: c.rates.map((r) => ({
      ...r,
      input: units(r.input, 1000),
      output: units(r.output, 1000),
      cache: units(r.cache, 1000),
    })),
  }
}
async function load() {
  busy.value = true
  error.value = ''
  try {
    const res = await get<Overview>(base, { params: { days: days.value } })
    data.value = res
    draft.value = convert(res.config)
  } catch (e: any) {
    error.value = e?.message || '积分服务尚未就绪，请检查迁移 141'
  } finally {
    busy.value = false
  }
}
function showHistory(id: string) {
  filterUser.value = id
  tab.value = '积分流水'
}
function toggle(e: Event) {
  selected.value = (e.target as HTMLInputElement).checked ? filtered.value.map((u) => u.user_id) : []
}
function begin(ids: string[]) {
  if (ids.length > 500) {
    MessagePlugin.warning('一次最多调整 500 人')
    return
  }
  targets.value = [...ids]
  kind.value = ids.length > 1 ? 'gift' : 'recharge'
  amount.value = 100
  cash.value = 0
  remark.value = ''
  const hex = Array.from(crypto.getRandomValues(new Uint8Array(16)), (x) =>
    x.toString(16).padStart(2, '0'),
  ).join('')
  requestId.value = [
    hex.slice(0, 8),
    hex.slice(8, 12),
    hex.slice(12, 16),
    hex.slice(16, 20),
    hex.slice(20),
  ].join('-')
  editing.value = true
}
async function publish(path: string, body: object) {
  if (busy.value) return
  busy.value = true
  try {
    await post(base + path, body)
    editing.value = false
    selected.value = []
    MessagePlugin.success('操作成功')
    notifyWallet()
    await load()
  } catch (e: any) {
    MessagePlugin.error(e?.message || '请检查流水和当前版本后重试')
  } finally {
    busy.value = false
  }
}
function submit() {
  if (
    !remark.value ||
    !window.confirm('确认对 ' + targets.value.length + ' 位用户执行' + names[kind.value] + '？')
  )
    return
  publish('/adjust', {
    users: targets.value,
    ref: requestId.value,
    kind: kind.value,
    remark: remark.value,
    amount: monetary.value ? Math.round(amount.value * scale) : 0,
    cents: kind.value === 'recharge' ? Math.round(cash.value * 100) : 0,
  })
}
function save() {
  if (!window.confirm('确认发布为「' + names[draft.value.mode] + '」？新任务将使用本次配置。')) return
  publish('/settings', { version: data.value?.version, config: convert(draft.value, true) })
}
onMounted(load)
</script>
<style scoped src="./panel.css"></style>
<style lang="less">
@media (max-width: 720px) {
  .all-settings-overlay .settings-container:has(#system-settings-tab-credits[aria-selected='true']) {
    flex-direction: column;

    .settings-sidebar {
      width: 100%;
      border-right: 0;
      border-bottom: 1px solid var(--td-component-stroke);
    }

    .settings-nav {
      display: flex;
      flex: none;
      overflow-x: auto;
      white-space: nowrap;
      align-items: center;
      padding: 6px 10px;

      > * {
        flex-shrink: 0;
      }

      .nav-group-title {
        display: none;
      }
    }

    .content-wrapper--full {
      padding: 18px 16px 32px;
    }
  }
}
</style>
