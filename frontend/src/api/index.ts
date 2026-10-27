// Клиент API HomeLedger: JSON-RPC 2.0 через POST /rpc (контракт — api/proto/ledger/v1/*.proto, описание OpenRPC).
// Типы сообщений и описания сервисов генерирует ts-proto в ./gen (task gen): по описанию сервиса
// (XxxServiceDefinition) client() собирает объект с методами, например systemApi.version() вызывает
// "System.Version". Имена полей — snake_case как в protojson (UseProtoNames), int64 — строки (forceLong=string).
// Ошибка — исключение ApiError (код JSON-RPC, имя error.data.name, сообщение сервера).
// Данные читаются и меняются только здесь; fetch в компонентах не вызывается.
import {hasKey, t} from '../i18n'
import {SystemServiceDefinition} from './gen/ledger/v1/system'

export type {PingResponse, VersionResponse} from './gen/ledger/v1/system'

// ApiError — ошибка вызова API: code — код JSON-RPC, name — error.data.name прикладной ошибки ("" у стандартных).
export class ApiError extends Error {
  constructor(message: string, readonly code: number, readonly name: string = '', readonly details?: unknown) {
    super(message)
  }
}

// errorText — текст ошибки для показа пользователю: перевод по имени прикладной ошибки, иначе по коду
// JSON-RPC, иначе сообщение сервера.
export function errorText(e: unknown): string {
  if (e instanceof ApiError) {
    if (e.name && hasKey('error.' + e.name)) return t('error.' + e.name)
    if (hasKey('error.rpc.' + e.code)) return t('error.rpc.' + e.code)
    return e.message || t('error.unknown')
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
