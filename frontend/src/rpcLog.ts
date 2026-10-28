// Журнал трафика JSON-RPC (окно «История команд»): запрос, ответ или ошибка, время и длительность.
// Пишет только клиент API (api/index.ts); живёт до перезапуска приложения, окно его только показывает.
import {reactive} from 'vue'

export interface RpcLogEntry {
  n: number
  // время начала вызова, мс с эпохи
  at: number
  method: string
  request: unknown
  ok: boolean
  // result или error ответа
  response: unknown
  ms: number
}

const limit = 1000

export const rpcLog = reactive({entries: [] as RpcLogEntry[], paused: false})

let seq = 0

// logRpc добавляет запись в конец журнала; на паузе ничего не пишет. Старые записи сверх limit отбрасываются.
export function logRpc(e: Omit<RpcLogEntry, 'n'>) {
  if (rpcLog.paused) return
  rpcLog.entries.push({...e, n: ++seq})
  if (rpcLog.entries.length > limit) rpcLog.entries.splice(0, rpcLog.entries.length - limit)
}

export function clearRpcLog() {
  rpcLog.entries.splice(0)
}
