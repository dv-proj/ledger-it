import {ref} from 'vue'
import type {Transaction, TransactionResponse} from './api'
import {operations, OpSpec} from './operations'
import {t} from './i18n'

// Черновики документов. Transaction.params хранит исходный запрос документа {method, params} (JSON с именами полей
// proto, как params JSON-RPC); диалог документа заполняется из него и проводит черновик с op.draft_id.
// «Записать» (op.save_draft) сохраняет черновик без проведения; «Провести» проводит его, id сохраняется.

export interface DocParams {
  method: string
  params: Record<string, any>
}

export function docParams(x: Transaction): DocParams | null {
  if (!x.params) return null
  try {
    const p = JSON.parse(x.params)
    return typeof p?.method === 'string' ? {method: p.method, params: p.params ?? {}} : null
  } catch {
    return null
  }
}

export const MANUAL_METHOD = 'Transaction.Create'

// Описание операции по методу API ("Operation.Salary" → spec с method 'salary').
export const specOfMethod = (method: string): OpSpec | undefined =>
    operations.find(o => 'Operation.' + o.method[0].toUpperCase() + o.method.slice(1) === method)

// Можно ли отменить проведение (closing и сторно — нельзя; API проверит остальное).
export const canUnpost = (x: Transaction) => !x.is_draft && x.kind !== 'closing' && x.kind !== 'reversal'

// useDocSubmit — служебные поля op документа: ключ идемпотентности (новый после каждой записи черновика, иначе
// повторная запись вернула бы прежний ответ), id черновика и признак «Записать».
export function useDocSubmit(draft?: Transaction) {
  const draftId = ref(draft?.id ?? '0')
  const saved = ref('')
  let key = crypto.randomUUID()
  const lineMemos: string[] = draft ? docParams(draft)?.params.op?.line_memos ?? [] : []

  const op = (save: boolean, dry: boolean) => ({
    idempotency_key: key, dry_run: dry && !save, save_draft: save, draft_id: draftId.value, line_memos: lineMemos,
  })

  function wasSaved(r: TransactionResponse) {
    if (!r.transaction) return
    draftId.value = r.transaction.id
    key = crypto.randomUUID()
    saved.value = t('txn.draftSaved', {id: r.transaction.id})
  }

  return {draftId, saved, op, wasSaved}
}
