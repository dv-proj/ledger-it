import {ref} from 'vue'

// Запрос выбрать операцию в списке проводок (например, из документа по кнопке "Перейти"): вкладка проводок,
// открывшись или уже будучи открытой, забирает его, находит операцию и выбирает ее
export interface BatchFocusRequest {
  id: string
  seq: number
}

export const batchFocusRequest = ref<BatchFocusRequest | null>(null)
let seq = 0

export function postBatchFocusRequest(id: string): void {
  batchFocusRequest.value = {id, seq: ++seq}
}

// Забирает ожидающий запрос: возвращает id операции и очищает запрос
export function takeBatchFocusRequest(): string | undefined {
  const req = batchFocusRequest.value
  batchFocusRequest.value = null
  return req?.id
}
