export const scale = 1_000_000
export function points(amount: number, _precise = false) {
  const n = Number(amount || 0) / scale
  return n.toLocaleString('zh-CN', { minimumFractionDigits: 2, maximumFractionDigits: 2 })
}
export const names: Record<string, string> = {
  chat: '对话',
  vision: '视觉',
  embedding: '向量化',
  rerank: '重排序',
  recharge: '充值',
  gift: '赠送',
  deduct: '扣减',
  refund: '补偿',
  usage: '消费',
  exempt: '免计费',
  metered: '恢复计费',
  live: '正式计费',
  simulate: '历史未扣费',
  off: '关闭',
  capped: '达到预占上限',
  missing: '用量待核对',
  failed: '失败',
  expired: '已释放',
  pending: '预占中',
  unpriced: '待定价',
  free: '免费',
}
export function notifyWallet() {
  window.dispatchEvent(new Event('credits-updated'))
}
export interface TaskSummary {
  task: string
  charged: number
  calls: number
}
