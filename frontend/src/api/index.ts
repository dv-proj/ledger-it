// Клиент API Legder It: JSON-RPC 2.0 через POST /rpc (контракт — api/proto/ledger/v1/*.proto, описание OpenRPC).
// Типы сообщений и описания сервисов генерирует ts-proto в ./gen (task gen): по описанию сервиса
// (XxxServiceDefinition) client() собирает объект с методами, например systemApi.version() вызывает
// "System.Version". Имена полей — snake_case как в protojson (UseProtoNames), int64 — строки (forceLong=string).
// Ошибка — исключение ApiError (код JSON-RPC, имя error.data.name, сообщение сервера).
// Данные читаются и меняются только здесь; fetch в компонентах не вызывается.
import {hasKey, t} from '../i18n'
import {logRpc} from '../rpcLog'
import {AccountServiceDefinition} from './gen/ledger/v1/account'
import {DictionaryServiceDefinition} from './gen/ledger/v1/dictionary'
import {ExportServiceDefinition} from './gen/ledger/v1/export'
import {OperationServiceDefinition} from './gen/ledger/v1/operation'
import {PeriodServiceDefinition} from './gen/ledger/v1/period'
import {PriceServiceDefinition} from './gen/ledger/v1/price'
import {ReportServiceDefinition} from './gen/ledger/v1/report'
import {TransactionServiceDefinition} from './gen/ledger/v1/transaction'
import {SettingsServiceDefinition} from './gen/ledger/v1/settings'
import {SystemServiceDefinition} from './gen/ledger/v1/system'

export type {Account, AccountTreeNode, SystemAccount} from './gen/ledger/v1/account'
export type {
  Commodity, Counterparty, CounterpartyKind, KindItem, RegeneratedAccount, Warehouse,
} from './gen/ledger/v1/dictionary'
export type {ClosePeriodResponse, Period} from './gen/ledger/v1/period'
export type {Price} from './gen/ledger/v1/price'
export type {Posting, Transaction, TransactionResponse} from './gen/ledger/v1/common'
export type {AccountTemplate, SettingItem} from './gen/ledger/v1/settings'
export type {InitRequest, PingResponse, VersionResponse} from './gen/ledger/v1/system'

// ApiError — ошибка вызова API: code — код JSON-RPC, name — error.data.name прикладной ошибки ("" у стандартных).
export class ApiError extends Error {
  constructor(message: string, readonly code: number, readonly name: string = '', readonly details?: unknown) {
    super(message)
  }
}

// fieldLabel — название поля для пользователя: путь вида "op.date" или "accounts[2].type" сводится
// к последнему имени; нет перевода — имя как есть.
function fieldLabel(field: string): string {
  const name = field.replace(/\[\d+\]/g, '').split('.').pop() ?? field
  return hasKey('field.' + name) ? t('field.' + name) : field
}

// reasonParams — скалярные details как параметры перевода причины.
function reasonParams(details: unknown): Record<string, string | number> {
  const r: Record<string, string | number> = {}
  for (const [k, v] of Object.entries((details ?? {}) as Record<string, unknown>)) {
    if (typeof v === 'string' || typeof v === 'number') r[k] = v
  }
  return r
}

// errorText — текст ошибки для показа пользователю: перевод по имени прикладной ошибки, иначе по коду
// JSON-RPC, иначе сообщение сервера.
export function errorText(e: unknown): string {
  if (e instanceof ApiError) {
    let text: string
    if (e.name && hasKey('error.' + e.name)) text = t('error.' + e.name)
    else if (hasKey('error.rpc.' + e.code)) text = t('error.rpc.' + e.code)
    else text = e.message || t('error.unknown')
    // Поле, на которое указывает сервер (error.data.details.field), и его пояснение.
    const d = e.details as { field?: string, reason?: string } | undefined
    if (d?.field) text += ` [${fieldLabel(d.field)}]`
    // Что именно не так: перевод по details.reason (параметры — остальные details), иначе сообщение сервера.
    // Перевод с незаполненным {параметром} (ошибка триггера БД без details) не показываем.
    const why = d?.reason && hasKey('reason.' + d.reason) ? t('reason.' + d.reason, reasonParams(e.details)) : ''
    if (why && !/\{\w+}/.test(why)) text += ': ' + why
    else if (e.message && e.message !== text && !text.includes(e.message)) text += `: ${e.message}`
    const refs = (e.details as { missing_refs?: unknown[] } | undefined)?.missing_refs
    if (Array.isArray(refs) && refs.length) text += '. ' + t('error.missingRefs', {refs: refs.map(String).join(', ')})
    return text
  }
  return e instanceof Error ? e.message : String(e)
}

let lastId = 0

const successListeners: ((method: string) => void)[] = []

// onSuccess подписывает fn на успешные вызовы API (method — "Сервис.Метод"): по ним кэш справочников
// узнает, что данные изменились.
export function onSuccess(fn: (method: string) => void) {
  successListeners.push(fn)
}

interface RpcReply {
  result?: unknown
  error?: { code: number, message: string, data?: { name?: string, details?: unknown } }
}

// rpc вызывает метод JSON-RPC 2.0 с параметрами params и возвращает result.
async function rpc(method: string, params: unknown): Promise<unknown> {
  const at = Date.now()
  const t0 = performance.now()
  try {
    const result = await call(method, params)
    logRpc({at, method, request: params, ok: true, response: result, ms: performance.now() - t0})
    return result
  } catch (e) {
    const response = e instanceof ApiError
        ? {code: e.code, message: e.message, data: {name: e.name, details: e.details}}
        : {message: e instanceof Error ? e.message : String(e)}
    logRpc({at, method, request: params, ok: false, response, ms: performance.now() - t0})
    throw e
  }
}

async function call(method: string, params: unknown): Promise<unknown> {
  const id = ++lastId
  let r: Response
  try {
    r = await fetch('/rpc', {
      method: 'POST',
      headers: {'Content-Type': 'application/json'},
      body: JSON.stringify({jsonrpc: '2.0', id, method, params}),
    })
  } catch (e) {
    throw new ApiError(t('error.network', {message: e instanceof Error ? e.message : String(e)}), -32603)
  }
  const text = await r.text()
  let data: RpcReply
  try {
    data = JSON.parse(text)
  } catch {
    throw new ApiError(text || r.statusText, -32700)
  }
  if (data.error) throw new ApiError(data.error.message, data.error.code, data.error.data?.name ?? '', data.error.data?.details)
  for (const fn of successListeners) fn(method)
  return data.result
}

// Описание метода и сервиса, как их генерирует ts-proto (outputServices=generic-definitions).
interface MethodDef {
  name: string
  requestType: { toJSON(m: never): unknown }
  responseType: { fromJSON(o: unknown): unknown }
}

interface ServiceDef {
  name: string
  methods: Record<string, MethodDef>
}

type Req<M extends MethodDef> = Parameters<M['requestType']['toJSON']>[0]
type Resp<M extends MethodDef> = ReturnType<M['responseType']['fromJSON']>

// Методы сервиса: запрос без полей можно не передавать.
type Client<S extends ServiceDef> = {
  [K in keyof S['methods']]: (...req: {} extends Req<S['methods'][K]>
      ? [req?: Req<S['methods'][K]>]
      : [req: Req<S['methods'][K]>]) => Promise<Resp<S['methods'][K]>>
}

// client собирает клиент сервиса: метод вызывает "<Сервис без Service>.<Метод>" и разбирает result типом ответа.
function client<S extends ServiceDef>(def: S): Client<S> {
  const service = def.name.replace(/Service$/, '')
  const res: Record<string, (req?: unknown) => Promise<unknown>> = {}
  for (const [key, m] of Object.entries(def.methods)) {
    res[key] = async (req = {}) =>
        m.responseType.fromJSON(await rpc(`${service}.${m.name}`, m.requestType.toJSON(req as never)))
  }
  return res as Client<S>
}

// Сервис System — связь, версии.
export const systemApi = client(SystemServiceDefinition)
// Сервис Settings — настройки и шаблоны кодов автосчетов.
export const settingsApi = client(SettingsServiceDefinition)
// Сервис Dictionary — справочники: перечисления, единицы учёта, склады, контрагенты.
export const dictionaryApi = client(DictionaryServiceDefinition)
// Сервис Account — план счетов.
export const accountApi = client(AccountServiceDefinition)
// Сервис Transaction — журнал операций.
export const transactionApi = client(TransactionServiceDefinition)
// Сервис Operation — бизнес-операции.
export const operationApi = client(OperationServiceDefinition)
// Сервис Price — курсы и цены.
export const priceApi = client(PriceServiceDefinition)
// Сервис Period — периоды учёта.
export const periodApi = client(PeriodServiceDefinition)
// Сервис Report — отчёты.
export const reportApi = client(ReportServiceDefinition)
export const exportApi = client(ExportServiceDefinition)
