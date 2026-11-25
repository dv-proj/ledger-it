import {ref} from 'vue'

// Запрос на создание продажи от команды реестра (меню, панель): вкладка продаж, открывшись или уже будучи открытой, забирает его и открывает редактор
export interface SalesNewRequest {
  seq: number
}

export const salesNewRequest = ref<SalesNewRequest | null>(null)
let seq = 0

export function postSalesNewRequest(): void {
  salesNewRequest.value = {seq: ++seq}
}
