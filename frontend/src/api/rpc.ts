// Типизированный клиент JSON-RPC 2.0 поверх определений сервисов ts-proto (generic-definitions).
// Транспорт: POST /rpc (middleware ассет-сервера Wails). Привязки wailsjs здесь не используются.
import {AccountServiceDefinition} from './gen/account'
import {AccountActivityServiceDefinition} from './gen/account_activity'
import {AccountMovementServiceDefinition} from './gen/account_movement'
import {AnalyticServiceDefinition} from './gen/analytic'
import {BatchServiceDefinition} from './gen/batch'
import {ContractServiceDefinition} from './gen/contract'
import {ContractSalaryAccountServiceDefinition} from './gen/contract_salary_account'
import {CurrencyServiceDefinition} from './gen/currency'
import {DatabaseServiceDefinition} from './gen/database'
import {EnumServiceDefinition} from './gen/enum'
import {ExchangeServiceDefinition} from './gen/exchange'
import {ExchangeRateServiceDefinition} from './gen/exchangerate'
import {InventServiceDefinition} from './gen/invent'
import {IncomeExpenseServiceDefinition} from './gen/income_expense'
import {ItemServiceDefinition} from './gen/item'
import {ItemGroupServiceDefinition} from './gen/itemgroup'
import {ItemStockServiceDefinition} from './gen/itemstock'
import {ItemLotServiceDefinition} from './gen/itemlot'
import {LocationServiceDefinition} from './gen/location'
import {PeriodCloseServiceDefinition} from './gen/period_close'
import {PurchServiceDefinition} from './gen/purch'
import {RecountServiceDefinition} from './gen/recount'
import {ReferenceServiceDefinition} from './gen/reference'
import {ReportParamsServiceDefinition} from './gen/report_params'
import {SalesServiceDefinition} from './gen/sales'
import {TrialBalanceServiceDefinition} from './gen/trial_balance'
import {UnitServiceDefinition} from './gen/unit'

const RPC_PATH = '/rpc'

// Сообщения proto в терминах сгенерированных toJSON/fromJSON (параметры методов выводятся из определения сервиса)
interface MethodDefinition {
  readonly name: string
  readonly requestType: {toJSON(message: never): unknown}
  readonly responseType: {fromJSON(object: unknown): unknown}
}

interface ServiceDefinition {
  readonly fullName: string
  readonly methods: Readonly<Record<string, MethodDefinition>>
}

type RequestOf<M extends MethodDefinition> = Parameters<M['requestType']['toJSON']>[0]
type ResponseOf<M extends MethodDefinition> = ReturnType<M['responseType']['fromJSON']>

export type Client<D extends ServiceDefinition> = {
  [K in keyof D['methods']]: (request: RequestOf<D['methods'][K]>) => Promise<ResponseOf<D['methods'][K]>>
}

/** Ошибка JSON-RPC, возвращённая сервером. */
export class RpcError extends Error {
  readonly code: number
  readonly data: unknown

  constructor(code: number, message: string, data?: unknown) {
    super(message)
    this.name = 'RpcError'
    this.code = code
    this.data = data
  }
}

let nextId = 1

const isRecord = (v: unknown): v is Record<string, unknown> => typeof v === 'object' && v !== null

/** Задержка перед показом курсора ожидания: быстрые запросы его не мигают. */
export const BUSY_CURSOR_DELAY_MS = 200
/** Класс корневого элемента: курсор "часы" на всем окне (стиль — style.css). */
const BUSY_CLASS = 'rpc-busy'

let pending = 0
let busyTimer: ReturnType<typeof setTimeout> | undefined

/** Отмечает начало запроса: если ответа нет дольше задержки, включает курсор ожидания. */
function busyStart(): void {
  pending++
  if (pending === 1) {
    busyTimer = setTimeout(() => document.documentElement.classList.add(BUSY_CLASS), BUSY_CURSOR_DELAY_MS)
  }
}

/** Отмечает конец запроса (с ответом или ошибкой): когда ожидающих не осталось, возвращает обычный курсор. */
function busyEnd(): void {
  pending--
  if (pending === 0) {
    clearTimeout(busyTimer)
    document.documentElement.classList.remove(BUSY_CLASS)
  }
}

/** Вызывает метод JSON-RPC и возвращает «сырой» result; пока ответа нет, курсор - "часы". */
async function call(method: string, params: unknown): Promise<unknown> {
  busyStart()
  try {
    return await callRaw(method, params)
  } finally {
    busyEnd()
  }
}

async function callRaw(method: string, params: unknown): Promise<unknown> {
  let response: Response
  try {
    response = await fetch(RPC_PATH, {
      method: 'POST',
      headers: {'Content-Type': 'application/json'},
      body: JSON.stringify({jsonrpc: '2.0', id: nextId++, method, params}),
    })
  } catch (e) {
    throw new Error(`RPC transport failure: ${e instanceof Error ? e.message : String(e)}`)
  }
  if (!response.ok) {
    throw new Error(`RPC HTTP error: ${response.status} ${response.statusText}`.trim())
  }
  let payload: unknown
  try {
    payload = await response.json()
  } catch {
    throw new Error('RPC response is not valid JSON')
  }
  if (!isRecord(payload)) {
    throw new Error('RPC response is not a JSON object')
  }
  const err = payload.error
  if (isRecord(err)) {
    const code = typeof err.code === 'number' ? err.code : -32603
    const message = typeof err.message === 'string' ? err.message : 'Unknown RPC error'
    throw new RpcError(code, message, err.data)
  }
  return payload.result
}

/** Создаёт клиент сервиса: по функции на каждый rpc из определения. */
export function createClient<D extends ServiceDefinition>(definition: D): Client<D> {
  const client: Record<string, (request: never) => Promise<unknown>> = {}
  for (const [key, method] of Object.entries(definition.methods)) {
    client[key] = async (request) => {
      const result = await call(`${definition.fullName}.${method.name}`, method.requestType.toJSON(request))
      return method.responseType.fromJSON(result)
    }
  }
  return client as Client<D>
}

export const accountService = createClient(AccountServiceDefinition)
export const accountActivityService = createClient(AccountActivityServiceDefinition)
export const accountMovementService = createClient(AccountMovementServiceDefinition)
export const analyticService = createClient(AnalyticServiceDefinition)
export const batchService = createClient(BatchServiceDefinition)
export const contractSalaryAccountService = createClient(ContractSalaryAccountServiceDefinition)
export const contractService = createClient(ContractServiceDefinition)
export const currencyService = createClient(CurrencyServiceDefinition)
export const databaseService = createClient(DatabaseServiceDefinition)
export const enumService = createClient(EnumServiceDefinition)
export const exchangeRateService = createClient(ExchangeRateServiceDefinition)
export const exchangeService = createClient(ExchangeServiceDefinition)
export const inventService = createClient(InventServiceDefinition)
export const itemGroupService = createClient(ItemGroupServiceDefinition)
export const incomeExpenseService = createClient(IncomeExpenseServiceDefinition)
export const itemService = createClient(ItemServiceDefinition)
export const itemStockService = createClient(ItemStockServiceDefinition)
export const itemLotService = createClient(ItemLotServiceDefinition)
export const locationService = createClient(LocationServiceDefinition)
export const periodCloseService = createClient(PeriodCloseServiceDefinition)
export const purchService = createClient(PurchServiceDefinition)
export const recountService = createClient(RecountServiceDefinition)
export const referenceService = createClient(ReferenceServiceDefinition)
export const reportParamsService = createClient(ReportParamsServiceDefinition)
export const salesService = createClient(SalesServiceDefinition)
export const trialBalanceService = createClient(TrialBalanceServiceDefinition)
export const unitService = createClient(UnitServiceDefinition)
